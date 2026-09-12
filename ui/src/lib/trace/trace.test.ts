import { describe, it, expect } from 'vitest';
import { createTimeline, type TimelineState } from '../timeline/timeline';
import {
	traceRange,
	valueToY,
	traceSegments,
	valueAt,
	traceTicks,
	rangeLabel,
	tickLabelY,
	tickCountFor
} from './trace';

const RATE = 10000;

/** A layer on the absolute grid (C9): frame k centred at k * hop from sample 0. */
function layer(values: number[], hop = 100) {
	return { t0: values.map((_, i) => i * hop), values, hop_samples: hop };
}

function whole(totalSamples: number, widthPx: number): TimelineState {
	return createTimeline(RATE, totalSamples, widthPx);
}

describe('traceRange', () => {
	it('spans the values it is given', () => {
		expect(traceRange([-40, -12, -30])).toEqual({ min: -40, max: -12 });
	});

	it('excludes readings below the gap threshold', () => {
		// F0: 0 is unvoiced, not a pitch. Letting it in would put every real
		// pitch in the top sliver of the lane.
		expect(traceRange([0, 120, 0, 240, 0], 0)).toEqual({ min: 120, max: 240 });
	});

	it('survives a layer with nothing to draw', () => {
		// A zero-height range divides by zero and draws a lane of NaN, which
		// renders as nothing at all and reports no error.
		expect(traceRange([])).toEqual({ min: 0, max: 1 });
		expect(traceRange([0, 0, 0], 0)).toEqual({ min: 0, max: 1 });
	});

	it('gives a flat layer a range it can divide by', () => {
		const r = traceRange([-20, -20, -20]);
		expect(r.max).toBeGreaterThan(r.min);
	});

	it('ignores NaN rather than poisoning the range', () => {
		expect(traceRange([10, NaN, 30])).toEqual({ min: 10, max: 30 });
	});
});

describe('valueToY', () => {
	it('puts the maximum at the top and the minimum at the bottom', () => {
		// Larger is higher. Inverted, the lane would read as a well rather
		// than a contour and nothing would flag it.
		expect(valueToY(100, 0, 100, 40)).toBe(0);
		expect(valueToY(0, 0, 100, 40)).toBe(40);
		expect(valueToY(50, 0, 100, 40)).toBe(20);
	});

	it('is monotonic', () => {
		let previous = Infinity;
		for (let v = 0; v <= 100; v += 5) {
			const y = valueToY(v, 0, 100, 60);
			expect(y).toBeLessThanOrEqual(previous);
			previous = y;
		}
	});

	it('does not divide by zero on a flat range', () => {
		expect(valueToY(7, 7, 7, 40)).toBe(20);
	});
});

describe('traceSegments', () => {
	it('breaks the line at a gap instead of drawing through it', () => {
		// The property this whole module exists for. Connecting the pitch
		// before an unvoiced stretch to the pitch after invents a glide that
		// was never spoken.
		const l = layer([120, 130, 0, 0, 200, 210], 100);
		const segs = traceSegments(l, whole(600, 600), 600, 0);
		expect(segs.length).toBe(2);
		expect(segs[0].map((p) => p.value)).toEqual([120, 130]);
		expect(segs[1].map((p) => p.value)).toEqual([200, 210]);
	});

	it('keeps a lone reading between two gaps', () => {
		const l = layer([0, 150, 0], 100);
		const segs = traceSegments(l, whole(300, 300), 300, 0);
		expect(segs.length).toBe(1);
		expect(segs[0].map((p) => p.value)).toEqual([150]);
	});

	it('draws one continuous segment when nothing is a gap', () => {
		const l = layer([-40, -20, -30, -25], 100);
		const segs = traceSegments(l, whole(400, 400), 400);
		expect(segs.length).toBe(1);
		expect(segs[0].length).toBe(4);
	});

	it('positions points through the timeline, not by index', () => {
		// W6: no lane computes its own value/duration ratio. If it did, this
		// lane would drift from the waveform under zoom and scroll.
		const l = layer([1, 2, 3], 100);
		const t = whole(300, 300);
		const segs = traceSegments(l, t, 300);
		expect(segs[0].map((p) => p.x)).toEqual([0, 100, 200]);
	});

	it('costs the width of the lane, not the length of the recording', () => {
		// W27. A twenty-minute file at a 10 ms hop is 120,000 frames; a path
		// with 120,000 points in it is a frozen tab, and 119,000 of them
		// cannot be drawn anyway.
		const many = Array.from({ length: 120_000 }, (_, i) => -50 + (i % 40));
		const l = layer(many, 100);
		const segs = traceSegments(l, whole(12_000_000, 800), 800);
		const points = segs.reduce((n, s) => n + s.length, 0);
		expect(points).toBeLessThanOrEqual(800);
		expect(points).toBeGreaterThan(0);
	});

	it('draws nothing rather than throwing on an empty layer', () => {
		expect(traceSegments(layer([]), whole(1000, 500), 500)).toEqual([]);
		expect(traceSegments(layer([1, 2]), whole(1000, 500), 0)).toEqual([]);
	});

	it('only walks the frames that are visible', () => {
		// Zoomed into the tail, the head of the layer must not be drawn - it
		// would land at negative x and paint over the gutter.
		const l = layer([10, 20, 30, 40, 50, 60, 70, 80], 100);
		const t: TimelineState = {
			sampleRate: RATE,
			totalSamples: 800,
			viewStartSample: 400,
			samplesPerPixel: 1
		};
		const segs = traceSegments(l, t, 400);
		const xs = segs.flat().map((p) => p.x);
		expect(Math.min(...xs)).toBeGreaterThanOrEqual(0);
	});
});

describe('valueAt', () => {
	it('reads the frame the cursor is on', () => {
		expect(valueAt(layer([-40, -20, -30], 100), 100)).toBe(-20);
		// Nearest frame, not the one before: the grid is centres, not spans.
		expect(valueAt(layer([-40, -20, -30], 100), 149)).toBe(-20);
	});

	it('is null off either end', () => {
		const l = layer([-40, -20], 100);
		expect(valueAt(l, -500)).toBeNull();
		expect(valueAt(l, 9999)).toBeNull();
	});

	it('is null in a gap, so the gutter says nothing rather than zero', () => {
		// "0 Hz" is a reading nobody made. The lane shows no line there and
		// the readout has to agree with the lane.
		expect(valueAt(layer([120, 0, 200], 100), 100, 0)).toBeNull();
		expect(valueAt(layer([120, 0, 200], 100), 200, 0)).toBe(200);
	});
});

describe('traceTicks', () => {
	it('lands on round values inside the range', () => {
		const ticks = traceTicks(-60, 0, 3);
		expect(ticks.every((v) => v >= -60 && v <= 0)).toBe(true);
		expect(ticks.every((v) => Number.isInteger(v))).toBe(true);
	});

	it('uses the 1-2-5 ladder the other axes use', () => {
		const ticks = traceTicks(0, 100, 3);
		const steps = ticks.slice(1).map((v, i) => v - ticks[i]);
		expect(new Set(steps).size).toBe(1);
		expect([1, 2, 5, 10, 20, 25, 50].includes(steps[0])).toBe(true);
	});

	it('does not drift on a fractional step', () => {
		for (const v of traceTicks(0, 1, 3)) {
			expect(Math.abs(v * 100 - Math.round(v * 100))).toBeLessThan(1e-6);
		}
	});

	it('returns nothing for an empty range', () => {
		expect(traceTicks(5, 5)).toEqual([]);
		expect(traceTicks(10, 0)).toEqual([]);
	});
});

describe('rangeLabel', () => {
	it('reads as a span, in the lane own unit', () => {
		expect(rangeLabel(-54, -14, 'dB')).toBe('-54 … -14 dB');
		expect(rangeLabel(82, 302, 'Hz')).toBe('82 … 302 Hz');
	});

	it('separates negative bounds readably', () => {
		// The reason for the ellipsis. A dash here gives "-54 - -14", which is
		// three minus signs in six characters and reads as arithmetic.
		const label = rangeLabel(-54, -14, 'dB');
		expect(label).not.toMatch(/-\s*-\s*-/);
		expect(label).toContain('…');
	});

	it('omits the unit when there is none', () => {
		expect(rangeLabel(0, 1)).toBe('0 … 1');
	});

	it('honours decimals', () => {
		expect(rangeLabel(1.234, 5.678, 'Hz', 2)).toBe('1.23 … 5.68 Hz');
	});

	it('describes the axis it is given, never the data', () => {
		// It takes the RANGE, not the values. That is what stops the legend
		// and the gridlines being computed twice and drifting - traceRange
		// pads a flat layer, and a legend built from the raw values would then
		// claim a span the axis does not have.
		const flat = traceRange([-20, -20, -20]);
		expect(rangeLabel(flat.min, flat.max, 'dB')).toBe('-21 … -19 dB');
	});
});

describe('tickLabelY', () => {
	it('sits above its line in the body of the lane', () => {
		expect(tickLabelY(20, 38)).toBe(14);
	});

	it('clamps rather than clipping off the top', () => {
		// The defect a 38px lane exposes: a tick near the top drew its label
		// at a negative y, where it is simply not there. Nothing errors, and
		// the lane looks like it has an unlabelled gridline.
		expect(tickLabelY(4, 38)).toBeGreaterThanOrEqual(6);
		expect(tickLabelY(0, 38)).toBeGreaterThanOrEqual(6);
	});

	it('does not move a collision instead of fixing it', () => {
		// Flipping the top label UNDER its line was the first attempt. It put
		// energy's two labels 7px apart in a 38px lane - two 10px labels 7px
		// apart are one smudge - so clamping is not a detail, it is the fix.
		const [min, max, height] = [-54, -14, 38];
		const ys = traceTicks(min, max, tickCountFor(height)).map((v) =>
			tickLabelY(Math.round(valueToY(v, min, max, height)) + 0.5, height)
		);
		expect(ys.length).toBeGreaterThan(1);
		for (let i = 1; i < ys.length; i++) {
			expect(Math.abs(ys[i] - ys[i - 1]), `labels at ${ys}`).toBeGreaterThanOrEqual(12);
		}
	});

	it('never runs past the bottom into the lane below', () => {
		for (const y of [30, 36, 38, 44]) {
			expect(tickLabelY(y, 38)).toBeLessThanOrEqual(36);
		}
	});

	it('stays inside the lane at every position', () => {
		const height = 38;
		for (let y = -4; y <= height + 4; y++) {
			const at = tickLabelY(y, height);
			expect(at).toBeGreaterThanOrEqual(0);
			expect(at).toBeLessThanOrEqual(height);
		}
	});
});

describe('tickCountFor', () => {
	it('gives a short lane fewer gridlines', () => {
		expect(tickCountFor(38)).toBeLessThan(tickCountFor(160));
	});

	it('never asks for fewer than two', () => {
		// One gridline is a scale you cannot read a slope against.
		for (const h of [1, 10, 26, 38]) expect(tickCountFor(h)).toBeGreaterThanOrEqual(2);
	});

	it('a sparkline gets a readable number of them', () => {
		const ticks = traceTicks(-54, -14, tickCountFor(38));
		expect(ticks.length).toBeGreaterThan(0);
		expect(ticks.length).toBeLessThanOrEqual(3);
	});
});

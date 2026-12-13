import { describe, it, expect } from 'vitest';
import { pinIsAlt } from '../view/pins';
import { binHz, dbRange, dbTicks, dbToY, f0Marker, hzToX, hzTicks, labelRows, maxLabelRows, peakMarker, pinMarks,
	envelopeFlags,
	envelopeMode,
	type EnvelopeMode
} from './plot';

describe('the frequency axis', () => {
	it('spans zero to Nyquist across the bins', () => {
		expect(binHz(0, 256, 16000)).toBe(0);
		expect(binHz(255, 256, 16000)).toBe(8000);
		expect(binHz(128, 257, 16000)).toBeCloseTo(4000, 6);
	});

	it('follows the file rate, not a fixed 8 kHz', () => {
		// The corpus spans 10, 16 and 44.1 kHz (C10/C16).
		expect(binHz(255, 256, 44100)).toBe(22050);
		expect(binHz(255, 256, 10000)).toBe(5000);
	});

	it('maps Hz to x linearly', () => {
		expect(hzToX(0, 8000, 400)).toBe(0);
		expect(hzToX(4000, 8000, 400)).toBe(200);
		expect(hzToX(8000, 8000, 400)).toBe(400);
	});

	it('survives a degenerate axis', () => {
		expect(hzToX(1000, 0, 400)).toBe(0);
		expect(binHz(3, 0, 16000)).toBe(0);
	});
});

describe('the dB axis', () => {
	it('puts louder HIGHER on the screen', () => {
		// y grows downward, so more dB must give a smaller y. Getting this
		// backwards draws a spectrum upside down and looks almost plausible.
		expect(dbToY(80, 0, 80, 200)).toBe(0);
		expect(dbToY(0, 0, 80, 200)).toBe(200);
		expect(dbToY(40, 0, 80, 200)).toBe(100);
	});

	it('clamps rather than drawing outside the plot', () => {
		expect(dbToY(200, 0, 80, 200)).toBe(0);
		expect(dbToY(-50, 0, 80, 200)).toBe(200);
	});

	it('rounds the range out to whole decades', () => {
		// A scale that rescales every frame cannot be read against itself, so
		// the range must not follow the data exactly.
		const { minDb, maxDb } = dbRange([[13, 47, 62]], 5);
		expect(minDb % 10).toBe(0);
		expect(maxDb % 10).toBe(0);
		expect(minDb).toBeLessThanOrEqual(13);
		expect(maxDb).toBeGreaterThanOrEqual(62);
	});

	it('is stable across small changes in the data', () => {
		// Two neighbouring frames must usually share an axis, or the plot
		// jumps while the cursor moves.
		const a = dbRange([[12, 47, 61]]);
		const b = dbRange([[13, 46, 62]]);
		expect(a).toEqual(b);
	});

	it('covers every curve it is given', () => {
		const { minDb, maxDb } = dbRange([[20, 30], [5, 70]]);
		expect(minDb).toBeLessThanOrEqual(5);
		expect(maxDb).toBeGreaterThanOrEqual(70);
	});

	it('falls back for empty input rather than producing Infinity', () => {
		expect(dbRange([])).toEqual({ minDb: 0, maxDb: 80 });
		expect(dbRange([[]])).toEqual({ minDb: 0, maxDb: 80 });
	});
});

describe('gridlines', () => {
	it('lands on round numbers', () => {
		expect(dbTicks(0, 40, 10)).toEqual([0, 10, 20, 30, 40]);
		expect(dbTicks(-5, 25, 10)).toEqual([0, 10, 20]);
	});

	it('gives one per kHz, excluding the edges', () => {
		expect(hzTicks(8000, 1000)).toEqual([1000, 2000, 3000, 4000, 5000, 6000, 7000]);
		expect(hzTicks(8000, 1000)).not.toContain(0);
		expect(hzTicks(8000, 1000)).not.toContain(8000);
	});

	it('returns nothing for a degenerate range', () => {
		expect(dbTicks(40, 10)).toEqual([]);
		expect(dbTicks(0, 40, 0)).toEqual([]);
	});
});

describe('peak markers', () => {
	it('places a peak at its frequency and amplitude', () => {
		const m = peakMarker(4000, 40, 8000, 400, 0, 80, 200);
		expect(m.x).toBe(200);
		expect(m.y).toBe(100);
		expect(m.inferred).toBe(false);
	});

	it('reads a NEGATIVE frequency as inferred, not as a position', () => {
		// A negative frequency is how the port marks a peak taken from the
		// derivative rather than located as a maximum - the "*" in the Motif
		// list. Plotted literally it would land off the left edge.
		const m = peakMarker(-2200, 35, 8000, 400, 0, 80, 200);
		expect(m.hz).toBe(2200);
		expect(m.x).toBeGreaterThan(0);
		expect(m.inferred).toBe(true);
	});

	it('agrees with the axis it is drawn on', () => {
		// The marker must land where the curve's own bin lands, or the arrow
		// points next to the peak instead of at it.
		const bins = 256;
		const rate = 16000;
		for (const bin of [10, 64, 200, 255]) {
			const hz = binHz(bin, bins, rate);
			expect(peakMarker(hz, 50, rate / 2, 500, 0, 80, 200).x).toBeCloseTo(
				hzToX(hz, rate / 2, 500),
				9
			);
		}
	});
});

describe('the f0 tick', () => {
	it('draws nothing for an unvoiced frame', () => {
		// f0 = 0 is a READING - unvoiced, or detection declining to guess -
		// and a tick at 0 Hz would put a confident mark on the y axis for a
		// frame that has no pitch at all.
		expect(f0Marker(0, 8000, 400)).toBeNull();
	});

	it('draws nothing for a negative or absent value', () => {
		expect(f0Marker(-120, 8000, 400)).toBeNull();
		expect(f0Marker(Number.NaN, 8000, 400)).toBeNull();
	});

	it('places a real f0 on the frequency axis', () => {
		const m = f0Marker(2000, 8000, 400);
		expect(m).not.toBeNull();
		expect(m!.x).toBe(100);
		expect(m!.hz).toBe(2000);
	});

	it('agrees with the axis the curve is drawn on', () => {
		for (const hz of [98, 131, 170, 400]) {
			expect(f0Marker(hz, 8000, 500)!.x).toBeCloseTo(hzToX(hz, 8000, 500), 9);
		}
	});

	it('refuses an f0 above Nyquist rather than drawing off the plot', () => {
		// Not reachable from a correct analysis, but a marker past the right
		// edge would be drawn over the panel beside it.
		expect(f0Marker(9000, 8000, 400)).toBeNull();
	});

	it('carries no y, because f0 has no amplitude', () => {
		// It comes from the DFT by way of getf0, not from the envelope, so
		// there is no dB value to place it at. A marker with a y would invite
		// a caller to draw it against a curve it does not belong to.
		expect(Object.keys(f0Marker(150, 8000, 400)!).sort()).toEqual(['hz', 'x']);
	});
});

describe('the envelope mode and its two switches', () => {
	const MODES: EnvelopeMode[] = ['none', 'smoothed', 'lpc', 'both'];

	it('round-trips through the flags', () => {
		// The property that matters: the checkboxes and the fetch must never
		// disagree about what is on screen. Anything lost here shows up as a
		// curve drawn with no box ticked, or a box ticked with no curve.
		for (const mode of MODES) {
			const { smoothed, lpc } = envelopeFlags(mode);
			expect(envelopeMode(smoothed, lpc), mode).toBe(mode);
		}
	});

	it('reads each mode the way the name says', () => {
		expect(envelopeFlags('none')).toEqual({ smoothed: false, lpc: false });
		expect(envelopeFlags('smoothed')).toEqual({ smoothed: true, lpc: false });
		expect(envelopeFlags('lpc')).toEqual({ smoothed: false, lpc: true });
		expect(envelopeFlags('both')).toEqual({ smoothed: true, lpc: true });
	});

	it('clearing both leaves the DFT, not an empty plot', () => {
		// 'none' still draws the raw DFT. If this returned something that
		// suppressed every curve, unticking the second box would blank the
		// lane and look like a failure rather than a choice.
		expect(envelopeMode(false, false)).toBe('none');
	});

	it('covers every mode the union allows', () => {
		// Guards the test itself: a fifth mode added to the type without a
		// case here would leave that mode unexercised above.
		expect(new Set(MODES).size).toBe(4);
		for (const mode of MODES) expect(typeof envelopeFlags(mode)).toBe('object');
	});
});

describe('pinMarks: where the pinned values are drawn on the plot (design 21)', () => {
	const area = { maxHz: 8000, plotW: 800, minDb: -10, maxDb: 60, plotH: 200, windowMs: 25.6 };
	const f0 = { label: 'F0', freq_hz: 400, amp: null, hidden: false };
	const f2 = { label: 'F2', freq_hz: 2000, amp: 40, hidden: true };
	it('puts a pin at the same x as the arrow the plot draws for that peak', () => {
		const [m] = pinMarks([f2], area);
		expect(m.x).toBe(peakMarker(2000, 40, 8000, 800, -10, 60, 200).x);
		expect(m.x).toBe(200);
	});
	it('gives a peak its y, and F0 none (it is a rate, with no level)', () => {
		const [a, b] = pinMarks([f0, f2], area);
		expect(a.y).toBeNull();
		expect(b.y).toBe(peakMarker(2000, 40, 8000, 800, -10, 60, 200).y);
	});
	it('is a band as wide as the analysis resolves (1/window), and at least 3 px', () => {
		const [m] = pinMarks([f2], area);
		// 1000 / 25.6 = 39 Hz of 8000 across 800 px: 3.9 px
		expect(m.right - m.left).toBeCloseTo(3.90625, 3);
		expect(m.left + (m.right - m.left) / 2).toBeCloseTo(m.x, 6);
		const [narrow] = pinMarks([f2], { ...area, windowMs: 200 });
		expect(narrow.right - narrow.left).toBe(3);
	});
	it('keeps the band inside the plot at either edge', () => {
		const [lo] = pinMarks([{ ...f0, freq_hz: 1 }], area);
		expect(lo.left).toBe(0);
		const [hi] = pinMarks([{ ...f2, freq_hz: 7999 }], area);
		expect(hi.right).toBe(800);
	});
	it('leaves out a value beyond the axis, and says value and unit in the text', () => {
		expect(pinMarks([{ ...f2, freq_hz: 9000 }], area)).toEqual([]);
		expect(pinMarks([f0, f2], area).map((m) => m.text)).toEqual(['F0 400 Hz', 'F2 2000 Hz']);
	});
	it('agrees with the chips about the shade', () => {
		for (const label of ['F0', 'F1', 'F2', 'F3', 'F4', 'F5', 'F6']) expect(pinMarks([{ ...f2, label }], area)[0].alt, label).toBe(pinIsAlt(label));
	});
	it('carries the shade of the chip: F0 and the odd formants the pin colour, F2, F4 the other', () => {
		const marks = pinMarks([f0, { ...f2, label: 'F1' }, f2, { ...f2, label: 'F4' }], area);
		expect(marks.map((m) => m.alt)).toEqual([false, false, true, true]);
	});
});

describe('labelRows: pinned labels that do not cover each other (design 21)', () => {
	it('keeps labels that have room on the first row, at their own x', () => {
		expect(labelRows([{ x: 100, w: 60 }, { x: 300, w: 60 }], 800)).toEqual([{ x: 100, row: 0 }, { x: 300, row: 0 }]);
	});
	it('puts a label that would cover the one before it on the next row', () => {
		// F0 at 239 Hz and F1 at 713 Hz on a 650 px plot are 58 px apart, and a label is about 60 wide
		expect(labelRows([{ x: 19, w: 60 }, { x: 58, w: 60 }], 650).map((r) => r.row)).toEqual([0, 1]);
	});
	it('stacks three that all overlap, and comes back to row 0 when there is room again', () => {
		const rows = labelRows([{ x: 100, w: 60 }, { x: 110, w: 60 }, { x: 120, w: 60 }, { x: 400, w: 60 }], 800).map((r) => r.row);
		expect(rows).toEqual([0, 1, 2, 0]);
	});
	it('clamps a label inside the plot before it decides, so two at the left edge are two rows', () => {
		const r = labelRows([{ x: 2, w: 60 }, { x: 10, w: 60 }], 800);
		expect(r.map((m) => m.x)).toEqual([30, 30]);
		expect(r.map((m) => m.row)).toEqual([0, 1]);
		expect(labelRows([{ x: 799, w: 60 }], 800)[0].x).toBe(770);
	});
	it('answers in the order it was given, whatever the x order', () => {
		expect(labelRows([{ x: 400, w: 60 }, { x: 390, w: 60 }], 800).map((r) => r.row)).toEqual([1, 0]);
	});
	it('no two labels on one row ever overlap', () => {
		const items = Array.from({ length: 7 }, (_, i) => ({ x: 20 + i * 17, w: 62 }));
		const out = labelRows(items, 650);
		for (let i = 0; i < items.length; i++)
			for (let j = i + 1; j < items.length; j++)
				if (out[i].row === out[j].row) expect(Math.abs(out[i].x - out[j].x), `${i},${j}`).toBeGreaterThanOrEqual((items[i].w + items[j].w) / 2);
	});
});

describe('maxLabelRows: the labels never take more than two fifths of the plot', () => {
	it('is the rows of 13 px that fit in 40% of the plot height, and at least one', () => {
		expect(maxLabelRows(270)).toBe(8);
		expect(maxLabelRows(100)).toBe(3);
		expect(maxLabelRows(20)).toBe(1);
		expect(maxLabelRows(0)).toBe(1);
	});
});

import { describe, it, expect } from 'vitest';
import type { TimelineState } from '../timeline/timeline';
import {
	amplitudeTicks,
	bridgeColumns,
	columns,
	samplePoints,
	showsIndividualSamples,
	windowCurve,
	wheelPixels,
	xklAmplitude,
	XKL_FULL_SCALE
} from './render';

const RATE = 16000;
function at(spp: number, viewStartSample = 0, total = RATE * 6): TimelineState {
	return { sampleRate: RATE, totalSamples: total, viewStartSample, samplesPerPixel: spp };
}

describe('the signal keeps its sign', () => {
	it('a column reports where the samples actually are, not their magnitude', () => {
		// The wavesurfer behaviour this replaces mirrors |amplitude| about the
		// axis. Speech is asymmetric there - that asymmetry is the glottal
		// pulse - so a band from -max to +max is not the same waveform.
		const data = new Float32Array([0.9, 0.7, 0.8, 0.75]);
		const [col] = columns(data, at(4), 1);
		// Float32 cannot hold 0.7 exactly, so compare as floats.
		expect(col!.min).toBeCloseTo(0.7, 6);
		expect(col!.max).toBeCloseTo(0.9, 6);
		expect(col!.min).toBeGreaterThan(0); // wholly above the axis, and stays so
	});

	it('an all-negative column stays wholly below the axis', () => {
		const data = new Float32Array([-0.4, -0.9, -0.5, -0.6]);
		const [col] = columns(data, at(4), 1);
		expect(col!.max).toBeLessThan(0);
	});
});

describe('samples versus envelope', () => {
	it('switches to samples once there is a pixel each', () => {
		expect(showsIndividualSamples(at(2))).toBe(false);
		expect(showsIndividualSamples(at(1))).toBe(false);
		expect(showsIndividualSamples(at(0.5))).toBe(true);
		// The zoom in the report: 0.1 samples/px is ten pixels per sample,
		// where a min/max band spans less than one sample and means nothing.
		expect(showsIndividualSamples(at(0.1))).toBe(true);
	});

	it('gives one point per sample, not per pixel', () => {
		// At ten pixels per sample the line between two samples is straight.
		// A point per pixel would invent a curve the data does not have.
		const data = new Float32Array(100);
		const pts = samplePoints(data, at(0.1), 200); // 200px covers 20 samples
		const spans = pts.filter((p) => p.x >= 0 && p.x <= 200);
		expect(spans.length).toBeLessThan(30);
		expect(spans.length).toBeGreaterThan(15);
	});

	it('places consecutive samples one pixel-step apart', () => {
		const data = new Float32Array(50);
		const pts = samplePoints(data, at(0.25), 100);
		expect(pts[1].x - pts[0].x).toBeCloseTo(4, 9); // 1 / 0.25
	});

	it('starts outside the lane so the line enters rather than begins', () => {
		const data = new Float32Array(1000);
		const pts = samplePoints(data, at(0.5, 100), 200);
		expect(pts[0].x).toBeLessThan(0);
		expect(pts[pts.length - 1].x).toBeGreaterThan(200);
	});

	it('reports a gap past the end of the signal rather than silence', () => {
		// A flat line at zero reads as recorded silence. Nothing is not zero.
		const data = new Float32Array(10);
		const cols = columns(data, at(1, 5), 20);
		expect(cols[0]).not.toBeNull();
		expect(cols[19]).toBeNull();
	});
});

describe('xkl amplitude units', () => {
	it('full scale is 9997.56, which is why the axis reads 6000', () => {
		expect(XKL_FULL_SCALE).toBeCloseTo(9997.56, 6);
		expect(xklAmplitude(1)).toBeCloseTo(9997.56, 6);
		expect(xklAmplitude(-1)).toBeCloseTo(-9997.56, 6);
		expect(xklAmplitude(0)).toBe(0);
	});
});

describe('the analysis window overlay', () => {
	it('is the 1 - cos the original computes, not a true Hamming', () => {
		// xklspec.c:1826. Zero at both ends and one at the centre; a real
		// Hamming would sit at 0.08 at the ends and would not match the curve
		// the Motif application draws.
		const pts = windowCurve(at(1), 500, 400, 4);
		expect(pts[0].y).toBeCloseTo(0, 9);
		expect(pts[2].y).toBeCloseTo(1, 9);
		expect(pts[4].y).toBeCloseTo(0, 9);
		expect(pts.every((p) => p.y >= -1e-9 && p.y <= 1 + 1e-9)).toBe(true);
	});

	it('is centred on the cursor', () => {
		const t = at(1, 0);
		const pts = windowCurve(t, 500, 400, 64);
		const peak = pts.reduce((a, b) => (b.y > a.y ? b : a));
		expect(peak.x).toBeCloseTo(500, 0);
	});

	it('spans the window, so it shows what the slice actually weights', () => {
		const t = at(1, 0);
		const pts = windowCurve(t, 500, 410, 64); // 25.6 ms at 16 kHz
		expect(pts[pts.length - 1].x - pts[0].x).toBeCloseTo(410, 6);
	});

	it('is empty for a window of nothing', () => {
		expect(windowCurve(at(1), 100, 0)).toEqual([]);
	});
});

describe('amplitude gridlines', () => {
	it('reproduces the original 6000/3000/0/-3000/-6000 axis', () => {
		// The reason the ladder carries a 3 and rounds down: this exact axis
		// is what the Motif application shows, and neither a 1-2-5 ladder nor
		// rounding up can produce it.
		expect(amplitudeTicks(7000)).toEqual([6000, 3000, 0, -3000, -6000]);
	});

	it('reads in round numbers a person would choose', () => {
		expect(amplitudeTicks(9997.56)).toEqual([9000, 6000, 3000, 0, -3000, -6000, -9000]);
		expect(amplitudeTicks(1000)).toEqual([1000, 500, 0, -500, -1000]);
	});

	it('gives a real scale, not one line either side', () => {
		for (const peak of [137, 1000, 2500, 7000, 9997.56]) {
			const positive = amplitudeTicks(peak).filter((v) => v > 0);
			expect(positive.length, `peak ${peak}`).toBeGreaterThanOrEqual(2);
		}
	});

	it('is symmetric about zero and always includes it', () => {
		for (const peak of [10, 137, 2500, 9997.56]) {
			const ticks = amplitudeTicks(peak);
			expect(ticks).toContain(0);
			for (const v of ticks) expect(ticks).toContain(-v);
		}
	});

	it('never puts a gridline outside the signal it is scaling', () => {
		for (const peak of [10, 137, 2500, 9997.56]) {
			for (const v of amplitudeTicks(peak)) expect(Math.abs(v)).toBeLessThanOrEqual(peak);
		}
	});

	it('degrades to a single line for a silent signal', () => {
		expect(amplitudeTicks(0)).toEqual([0]);
	});
});

describe('the outline is continuous', () => {
	// The bug this fixes, from a screenshot at 1.5 samples/px: each column was
	// drawn as its own min-max bar, so where two adjacent columns did not
	// overlap vertically the waveform became a field of disconnected marks.
	// The Motif application draws a continuous line at that same zoom.
	const gaps = (cols: ({ min: number; max: number } | null)[]) => {
		let n = 0;
		for (let i = 1; i < cols.length; i++) {
			const a = cols[i - 1];
			const b = cols[i];
			if (!a || !b) continue;
			if (b.min > a.max || b.max < a.min) n++;
		}
		return n;
	};

	it('joins columns that would otherwise not touch', () => {
		const before = [
			{ min: 0.8, max: 0.9 },
			{ min: -0.9, max: -0.8 }, // nowhere near the one before it
			{ min: 0.5, max: 0.6 }
		];
		expect(gaps(before)).toBe(2);
		expect(gaps(bridgeColumns(before))).toBe(0);
	});

	it('never hides an extreme while joining', () => {
		// Columns are only ever widened. Narrowing one to meet its neighbour
		// would drop a peak, which is worse than the gap it fixes.
		const before = [
			{ min: 0.8, max: 0.9 },
			{ min: -0.9, max: -0.8 },
			{ min: 0.5, max: 0.6 }
		];
		const after = bridgeColumns(before) as { min: number; max: number }[];
		for (let i = 0; i < before.length; i++) {
			expect(after[i].min).toBeLessThanOrEqual(before[i].min);
			expect(after[i].max).toBeGreaterThanOrEqual(before[i].max);
		}
	});

	it('leaves columns that already overlap untouched', () => {
		const before = [
			{ min: -0.5, max: 0.5 },
			{ min: -0.4, max: 0.6 }
		];
		expect(bridgeColumns(before)).toEqual(before);
	});

	it('does not bridge across the end of the signal', () => {
		// Past the last sample there is nothing to join to, and a line drawn
		// there would assert a signal that was never recorded.
		const before = [{ min: 0.8, max: 0.9 }, null, { min: -0.9, max: -0.8 }];
		const after = bridgeColumns(before);
		expect(after[1]).toBeNull();
		expect(after[2]).toEqual({ min: -0.9, max: -0.8 });
	});

	it('leaves no gaps on real alternating signal at the reported zoom', () => {
		// 1.5 samples/px, the zoom from the report: a 400 Hz tone at 16 kHz,
		// which swings sign faster than one column spans.
		const data = new Float32Array(4000);
		for (let i = 0; i < data.length; i++) data[i] = Math.sin((2 * Math.PI * 400 * i) / 16000);
		const t: TimelineState = {
			sampleRate: 16000,
			totalSamples: data.length,
			viewStartSample: 0,
			samplesPerPixel: 1.5
		};
		const raw = columns(data, t, 800);
		expect(gaps(raw)).toBeGreaterThan(0); // the bug is reproducible
		expect(gaps(bridgeColumns(raw))).toBe(0);
	});

	it('holds across the zooms where the envelope path is used', () => {
		const data = new Float32Array(20000);
		for (let i = 0; i < data.length; i++) data[i] = Math.sin(i / 3) * (1 - i / 40000);
		for (const spp of [1, 1.5, 3, 10, 50, 200]) {
			const t: TimelineState = {
				sampleRate: 16000,
				totalSamples: data.length,
				viewStartSample: 0,
				samplesPerPixel: spp
			};
			expect(gaps(bridgeColumns(columns(data, t, 600))), `spp ${spp}`).toBe(0);
		}
	});
});

describe('a wheel notch means the same distance in every browser', () => {
	// The regression behind "mouse scrolling stopped working". deltaY is not
	// pixels; deltaMode says what it is, and browsers disagree.
	const notch = (deltaY: number, deltaMode: number) =>
		wheelPixels({ deltaX: 0, deltaY, deltaMode }, 950);

	it('treats a Firefox line-mode notch as a real distance', () => {
		// Firefox: 3 lines. Taken raw that pans 3 px, which is invisible and
		// is what made the wheel look dead.
		expect(notch(3, 1)).toBe(48);
		expect(notch(3, 1)).toBeGreaterThan(notch(3, 0));
	});

	it('leaves a Chrome pixel-mode notch alone', () => {
		expect(notch(100, 0)).toBe(100);
	});

	it('reads a page-mode notch as a screenful', () => {
		expect(notch(1, 2)).toBe(950);
	});

	it('brings the browsers within sight of each other', () => {
		// Not identical - the OS decides how far a notch goes - but the same
		// order of magnitude, rather than 30x apart.
		const chrome = Math.abs(notch(100, 0));
		const firefox = Math.abs(notch(3, 1));
		expect(Math.max(chrome, firefox) / Math.min(chrome, firefox)).toBeLessThan(3);
	});

	it('keeps direction, in both axes and both modes', () => {
		expect(notch(-3, 1)).toBe(-48);
		expect(wheelPixels({ deltaX: -100, deltaY: 0, deltaMode: 0 }, 950)).toBe(-100);
	});

	it('follows the dominant axis, so a trackpad swipe pans too', () => {
		expect(wheelPixels({ deltaX: 40, deltaY: 5, deltaMode: 0 }, 950)).toBe(40);
		expect(wheelPixels({ deltaX: 5, deltaY: 40, deltaMode: 0 }, 950)).toBe(40);
	});

	it('is zero only when the wheel did not move', () => {
		expect(wheelPixels({ deltaX: 0, deltaY: 0, deltaMode: 0 }, 950)).toBe(0);
		expect(wheelPixels({ deltaX: 0, deltaY: 0, deltaMode: 1 }, 950)).toBe(0);
	});
});

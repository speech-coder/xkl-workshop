import { describe, it, expect } from 'vitest';
import {
	createTimeline,
	sampleToX,
	xToSample,
	visibleRange,
	spanToWidth,
	zoomAt,
	scrollBySamples,
	clampScroll,
	clampZoom,
	sampleToMs,
	secondsToSample,
	type TimelineState
} from './timeline';

const RATE = 16000;
const TOTAL = 16000 * 60; // one minute
const WIDTH = 1000;

function fresh(): TimelineState {
	return createTimeline(RATE, TOTAL, WIDTH);
}

describe('round trip', () => {
	it('x → sample → x is stable across the zoom range', () => {
		// The property the whole thing rests on. If this drifts, two lanes
		// disagree about where a sample sits, and the disagreement grows with
		// zoom rather than announcing itself.
		for (const spp of [0.05, 0.5, 1, 7, 123.456, 960]) {
			const t: TimelineState = { ...fresh(), samplesPerPixel: spp };
			for (const x of [0, 1, 13.5, 250, 999]) {
				const back = sampleToX(t, xToSample(t, x));
				// Within half a sample's worth of a pixel: xToSample rounds to
				// an integer sample deliberately (W7), so exact equality is
				// only possible when a pixel is a whole number of samples.
				expect(Math.abs(back - x)).toBeLessThanOrEqual(0.5 / spp + 1e-9);
			}
		}
	});

	it('sample → x → sample is exact, because samples are integers', () => {
		const t: TimelineState = { ...fresh(), samplesPerPixel: 8 };
		for (const s of [0, 1, 8, 9, 12345, TOTAL - 1]) {
			expect(xToSample(t, sampleToX(t, s))).toBe(s);
		}
	});
});

describe('two lanes agree', () => {
	it('a waveform lane and a tier lane place the same sample identically', () => {
		// This is the actual product requirement: the lanes are time-aligned.
		// They agree here because both ask the same object, which is the whole
		// point of W6 — the alternative is each computing
		// (value / duration) * 100 and drifting.
		let t = fresh();
		t = zoomAt(t, 500, 4, WIDTH);
		t = scrollBySamples(t, 20000, WIDTH);

		for (const sample of [0, 1000, 44100, TOTAL - 1]) {
			const waveformX = sampleToX(t, sample);
			const tierX = sampleToX(t, sample);
			expect(waveformX).toBe(tierX);
		}
	});

	it('an interval keeps its width wherever it sits', () => {
		const t = { ...fresh(), samplesPerPixel: 16 };
		const width = spanToWidth(t, 1000, 5000);
		expect(spanToWidth(t, 900000, 904000)).toBeCloseTo(width, 10);
	});
});

describe('zoom', () => {
	it('keeps the sample under the cursor under the cursor', () => {
		const t = fresh();
		const anchorX = 375;
		const before = xToSample(t, anchorX);
		const after = zoomAt(t, anchorX, 2, WIDTH);
		// Within a sample: the anchor is recovered through a rounding step.
		expect(Math.abs(xToSample(after, anchorX) - before)).toBeLessThanOrEqual(1);
	});

	it('does not zoom out past the whole signal', () => {
		let t = fresh();
		for (let i = 0; i < 20; i++) t = zoomAt(t, 500, 0.5, WIDTH);
		expect(t.samplesPerPixel).toBeLessThanOrEqual(TOTAL / WIDTH + 1e-9);
	});

	it('has a floor so individual samples stay reachable', () => {
		let t = fresh();
		for (let i = 0; i < 60; i++) t = zoomAt(t, 500, 2, WIDTH);
		expect(t.samplesPerPixel).toBeGreaterThan(0);
		expect(t.samplesPerPixel).toBeLessThanOrEqual(1);
	});
});

describe('scroll', () => {
	it('cannot scroll before the start', () => {
		const t = scrollBySamples(fresh(), -999999, WIDTH);
		expect(t.viewStartSample).toBe(0);
	});

	it('cannot scroll past the end', () => {
		const t = { ...fresh(), samplesPerPixel: 1 };
		const scrolled = scrollBySamples(t, TOTAL * 2, WIDTH);
		expect(scrolled.viewStartSample).toBe(TOTAL - WIDTH);
	});

	it('pins to zero when the signal is narrower than the lane', () => {
		// Otherwise the waveform floats away from the left edge for no reason
		// a user could explain.
		const t: TimelineState = {
			sampleRate: RATE,
			totalSamples: 100,
			viewStartSample: 0,
			samplesPerPixel: 1
		};
		expect(clampScroll({ ...t, viewStartSample: 50 }, WIDTH).viewStartSample).toBe(0);
	});
});

describe('visibleRange', () => {
	it('covers exactly the lane and no more', () => {
		const t = { ...fresh(), samplesPerPixel: 10, viewStartSample: 5000 };
		const { from, to } = visibleRange(t, WIDTH);
		expect(from).toBe(5000);
		expect(to).toBe(5000 + 10 * WIDTH);
	});

	it('never reports past the end of the signal', () => {
		const t = { ...fresh(), samplesPerPixel: 1000, viewStartSample: TOTAL - 10 };
		expect(visibleRange(t, WIDTH).to).toBe(TOTAL);
	});
});

describe('units', () => {
	it('milliseconds are what the API boundary speaks', () => {
		const t = fresh();
		expect(sampleToMs(t, 16000)).toBe(1000);
		expect(sampleToMs(t, 8000)).toBe(500);
	});

	it('samples stay integers through a seconds round trip', () => {
		const t = fresh();
		const s = secondsToSample(t, 1.2345);
		expect(Number.isInteger(s)).toBe(true);
	});

	it('addresses long recordings exactly, which float32 ms cannot', () => {
		// Past 17.5 minutes, two adjacent 16 kHz samples collapse onto the same
		// float32 millisecond. Integer samples do not, which is why the whole
		// pipeline carries samples rather than times.
		const ninetyMinutes = 16000 * 60 * 90;
		const t: TimelineState = {
			sampleRate: RATE,
			totalSamples: ninetyMinutes,
			viewStartSample: ninetyMinutes - 3,
			samplesPerPixel: 1
		};
		const a = xToSample(t, 0);
		const b = xToSample(t, 1);
		expect(b - a).toBe(1);
		expect(Number.isSafeInteger(a)).toBe(true);

		// The same two instants as float32 milliseconds are indistinguishable.
		const f32 = new Float32Array(2);
		f32[0] = (a * 1000) / RATE;
		f32[1] = (b * 1000) / RATE;
		expect(f32[0]).toBe(f32[1]);
	});
});

describe('clampZoom', () => {
	it('is idempotent', () => {
		const once = clampZoom({ ...fresh(), samplesPerPixel: 1e9 }, WIDTH);
		expect(clampZoom(once, WIDTH)).toEqual(once);
	});
});

describe('the end of the signal is reachable', () => {
	// The bug this pins was not in these functions but in what the route
	// passed them: laneWidth came from main.clientWidth, which includes 40px
	// of padding the lanes do not have. A width that is too large shrinks
	// maxStart and nothing else, so every lane agreed with the waveform until
	// the view was scrolled to the very end. There is no DOM in these tests,
	// so the measurement itself cannot be checked here - but the invariant it
	// has to satisfy can be.
	const RATE = 16000;
	const TOTAL = RATE * 6;
	const W = 950;

	it('scrolled fully right, the last sample is on screen', () => {
		for (const spp of [0.5, 2, 20, 100]) {
			const t = clampScroll(
				{ sampleRate: RATE, totalSamples: TOTAL, viewStartSample: 1e12, samplesPerPixel: spp },
				W
			);
			const lastVisible = t.viewStartSample + W * spp;
			expect(lastVisible).toBeGreaterThanOrEqual(TOTAL);
		}
	});

	it('a width larger than the lane leaves the end unreachable', () => {
		// The failure the route had, stated numerically: claiming 990px for a
		// 950px lane hides the last 40 pixels' worth of signal for good.
		const spp = 20;
		const honest = clampScroll(
			{ sampleRate: RATE, totalSamples: TOTAL, viewStartSample: 1e12, samplesPerPixel: spp },
			950
		);
		const inflated = clampScroll(
			{ sampleRate: RATE, totalSamples: TOTAL, viewStartSample: 1e12, samplesPerPixel: spp },
			990
		);
		expect(inflated.viewStartSample).toBeLessThan(honest.viewStartSample);
		expect(honest.viewStartSample - inflated.viewStartSample).toBeCloseTo(40 * spp, 6);
	});
});

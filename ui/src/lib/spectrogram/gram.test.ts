import { describe, it, expect } from 'vitest';
import type { TimelineState } from '../timeline/timeline';
import {
	buildImage,
	channelHz,
	chooseParams,
	DEFAULT_WINDOW_MS,
	intensity,
	MIN_HOP_MS,
	nextWindowMs,
	parseRgb,
	rampColor,
	maxOf,
	shadingFrom,
	shape,
	WINDOWS_MS,
	type Rgb
} from './gram';

const RATE = 16000;
function at(spp: number, rate = RATE): TimelineState {
	return { sampleRate: rate, totalSamples: rate * 20, viewStartSample: 0, samplesPerPixel: spp };
}

describe('the DFT has to cover the window, at every rate', () => {
	// The bug this replaces: sizfft was hardcoded at 128. A 6.4 ms window is
	// 64 samples at 10 kHz and 282 at 44.1 kHz, so no single value covers
	// both, and loading a 44.1 kHz file failed outright.
	it('never asks for a window larger than the DFT', () => {
		for (const rate of [10000, 16000, 44100, 96000]) {
			for (const spp of [0.03, 1, 20, 500, 5000]) {
				const p = chooseParams(at(spp, rate), 950);
				const windowSamples = Math.round((p.window_ms * rate) / 1000);
				expect(p.sizfft, `rate ${rate} spp ${spp}`).toBeGreaterThanOrEqual(windowSamples);
			}
		}
	});

	it('reproduces the original 128-point DFT at 10 kHz', () => {
		// set_defaults(): winms 6.4, slice 128. A 64-sample window with a
		// 128-point DFT is the oversampling the original chose.
		expect(chooseParams(at(20, 10000), 950).sizfft).toBe(128);
	});

	it('grows the DFT with the rate rather than the zoom', () => {
		expect(chooseParams(at(20, 16000), 950).sizfft).toBe(256);
		expect(chooseParams(at(20, 44100), 950).sizfft).toBe(512);
	});

	it('always uses a power of two the service will accept', () => {
		for (const rate of [10000, 16000, 44100, 96000]) {
			const { sizfft } = chooseParams(at(20, rate), 950);
			expect(Number.isInteger(Math.log2(sizfft))).toBe(true);
			expect(sizfft).toBeGreaterThanOrEqual(16);
			expect(sizfft).toBeLessThanOrEqual(4096);
		}
	});
});

describe('the window is fixed; the hop decimates', () => {
	it('keeps the original 6.4 ms window at every zoom', () => {
		// An earlier version widened the window with the hop, which changed
		// the analysis to suit the pixel count. What the original does at low
		// zoom is sample the same spectrum less often.
		for (const spp of [0.03, 1, 20, 500, 5000]) {
			expect(chooseParams(at(spp), 950).window_ms).toBe(DEFAULT_WINDOW_MS);
		}
	});

	it('lets the hop exceed the window when zoomed out', () => {
		// A sampled spectrogram, which is what decimation is. The service
		// permits it for exactly this reason.
		const p = chooseParams(at(2000), 950); // 125 ms per pixel at 16 kHz
		expect(p.hop_ms).toBeGreaterThan(p.window_ms);
	});

	it('asks for about one frame per pixel while that is affordable', () => {
		for (const spp of [20, 96, 400]) {
			const p = chooseParams(at(spp), 950);
			expect(p.hop_ms).toBeCloseTo((spp / RATE) * 1000, 9);
		}
	});

	it('never asks for a finer grid than the original computes', () => {
		expect(chooseParams(at(0.03125), 950).hop_ms).toBe(MIN_HOP_MS);
		expect(chooseParams(at(1), 950).hop_ms).toBe(MIN_HOP_MS);
	});
});

describe('a request stays inside the inline limit', () => {
	const frames = (t: TimelineState, w: number) => {
		const p = chooseParams(t, w);
		const pixelMs = (t.samplesPerPixel / t.sampleRate) * 1000;
		return (w * pixelMs) / p.hop_ms;
	};

	it('bounds frames x channels however wide the view', () => {
		// C13 refuses an inline result over 1 MB, and channels grow with the
		// rate - 950 frames x 256 channels at 44.1 kHz is about 1.2 MB.
		for (const rate of [10000, 16000, 44100]) {
			for (const spp of [1, 96, 869, 5000]) {
				const t = at(spp, rate);
				const p = chooseParams(t, 950);
				const values = frames(t, 950) * (p.sizfft / 2);
				expect(values, `rate ${rate} spp ${spp}`).toBeLessThanOrEqual(150_000 * 1.01);
			}
		}
	});

	it('costs a wide 44.1 kHz view some time resolution, and nothing else', () => {
		// The trade is deliberate and it is one-sided: only the case that
		// cannot fit pays for it.
		const wide = chooseParams(at(869, 44100), 950); // LDN_II_1 at full view
		const pixelMs = (869 / 44100) * 1000;
		expect(wide.hop_ms).toBeGreaterThan(pixelMs);

		const narrow = chooseParams(at(869, 16000), 950);
		expect(narrow.hop_ms).toBeCloseTo((869 / 16000) * 1000, 9);
	});
});

describe('shading', () => {
	it('anchors the top on the value it is given', () => {
		const { floorDb, ceilDb } = shadingFrom(40, 50);
		expect(ceilDb).toBe(40);
		expect(floorDb).toBe(-10);
	});

	it('maxOf finds the loudest value, or null for nothing', () => {
		expect(maxOf([10, 40, 25])).toBe(40);
		expect(maxOf([])).toBeNull();
	});

	it('maps the range to 0..1 and clamps outside it', () => {
		expect(intensity(0, 0, 50)).toBe(0);
		expect(intensity(25, 0, 50)).toBe(0.5);
		expect(intensity(50, 0, 50)).toBe(1);
		expect(intensity(-20, 0, 50)).toBe(0);
		expect(intensity(80, 0, 50)).toBe(1);
	});

	it('does not divide by zero on a flat signal', () => {
		expect(intensity(5, 5, 5)).toBe(0);
		expect(() => shadingFrom(0, 0)).not.toThrow();
	});
});

describe('the image', () => {
	// Two frames, three channels; values are dB.
	const values = [0, 25, 50, 50, 25, 0];
	const MONO: Rgb[] = [
		[255, 255, 255],
		[0, 0, 0]
	];
	const px = (img: Uint8ClampedArray, row: number, col: number, frames: number) =>
		img[(row * frames + col) * 4];

	it('puts low frequencies at the BOTTOM', () => {
		// Row 0 is the top of the image and channel 0 is the lowest frequency.
		// Getting this backwards produces an upside-down spectrogram that
		// nothing downstream would notice.
		const img = buildImage(values, 2, 3, 0, 50, MONO);
		expect(px(img, 2, 0, 2)).toBe(255); // bottom row, lowest channel, quiet
		expect(px(img, 0, 0, 2)).toBe(0); // top row, highest channel, loud
	});

	it('shades along the ramp', () => {
		const img = buildImage(values, 2, 3, 0, 50, MONO);
		expect(px(img, 1, 0, 2)).toBeCloseTo(127, -1); // mid channel, 25 dB
	});

	it('works in the other direction for a dark ground', () => {
		// Light-on-dark must come out of the same code, or the dark theme
		// needs a second renderer nobody maintains.
		const img = buildImage(values, 2, 3, 0, 50, [
			[15, 15, 18],
			[230, 230, 238]
		]);
		expect(px(img, 2, 0, 2)).toBe(15); // quiet -> the ramp's low end
		expect(px(img, 0, 0, 2)).toBe(230); // loud -> its high end
	});

	it('is fully opaque everywhere', () => {
		const img = buildImage(values, 2, 3, 0, 50, MONO);
		for (let i = 3; i < img.length; i += 4) expect(img[i]).toBe(255);
	});

	it('has exactly one pixel per frame and channel', () => {
		expect(buildImage(values, 2, 3, 0, 50, MONO).length).toBe(2 * 3 * 4);
	});
});

describe('the ramp', () => {
	const RAMP: Rgb[] = [
		[0, 0, 0],
		[100, 0, 0],
		[200, 0, 0],
		[255, 0, 0]
	];

	it('hits each stop exactly', () => {
		expect(rampColor(RAMP, 0)).toEqual([0, 0, 0]);
		expect(rampColor(RAMP, 1 / 3)).toEqual([100, 0, 0]);
		expect(rampColor(RAMP, 2 / 3)).toEqual([200, 0, 0]);
		expect(rampColor(RAMP, 1)).toEqual([255, 0, 0]);
	});

	it('interpolates between them', () => {
		expect(rampColor(RAMP, 1 / 6)[0]).toBeCloseTo(50, 6);
	});

	it('clamps outside 0..1 rather than extrapolating', () => {
		// An extrapolated colour would leave the palette entirely.
		expect(rampColor(RAMP, -5)).toEqual([0, 0, 0]);
		expect(rampColor(RAMP, 5)).toEqual([255, 0, 0]);
	});

	it('is monotonic along a monotonic ramp', () => {
		// The property that makes the picture readable: more ink is more
		// energy. A ramp that dips would break it, so this catches a palette
		// edited without that in mind.
		let previous = -1;
		for (let t = 0; t <= 1.0001; t += 0.05) {
			const v = rampColor(RAMP, Math.min(1, t))[0];
			expect(v).toBeGreaterThanOrEqual(previous - 1e-9);
			previous = v;
		}
	});

	it('degenerates safely', () => {
		expect(rampColor([], 0.5)).toEqual([0, 0, 0]);
		expect(rampColor([[7, 8, 9]], 0.5)).toEqual([7, 8, 9]);
	});
});

describe('the frequency axis', () => {
	it('spans zero to Nyquist', () => {
		expect(channelHz(0, 64, 16000)).toBeCloseTo(62.5, 6);
		expect(channelHz(63, 64, 16000)).toBeCloseTo(7937.5, 6);
		expect(channelHz(63, 64, 16000)).toBeLessThan(8000);
	});

	it('follows the file’s own rate', () => {
		// C10/C16: rates differ per file, so a fixed 8 kHz axis would be wrong
		// for the 44.1 kHz material in the corpus.
		expect(channelHz(31, 32, 44100)).toBeLessThan(44100 / 2);
		expect(channelHz(31, 32, 44100)).toBeGreaterThan(44100 / 2 - 1000);
	});
});

describe('parseRgb', () => {
	it('reads the hex a custom property actually returns', () => {
		// The bug that painted the whole spectrogram black. getComputedStyle
		// normalises REAL properties to rgb(), but hands back a CUSTOM
		// property as authored - so --surface reads "#f9f2e4", and a number
		// regex finds 9, 2 and 4 in it: a near-black ground.
		expect(parseRgb('#f9f2e4', [0, 0, 0])).toEqual([249, 242, 228]);
		expect(parseRgb('#3b3226', [0, 0, 0])).toEqual([59, 50, 38]);
		expect(parseRgb(' #0f0f12 ', [0, 0, 0])).toEqual([15, 15, 18]);
	});

	it('reads short hex and hex with alpha', () => {
		expect(parseRgb('#fff', [0, 0, 0])).toEqual([255, 255, 255]);
		expect(parseRgb('#abc', [0, 0, 0])).toEqual([170, 187, 204]);
		expect(parseRgb('#3b322680', [0, 0, 0])).toEqual([59, 50, 38]);
	});

	it('reads what getComputedStyle returns for a resolved property', () => {
		expect(parseRgb('rgb(255, 255, 255)', [0, 0, 0])).toEqual([255, 255, 255]);
		expect(parseRgb('rgb(15 15 18)', [0, 0, 0])).toEqual([15, 15, 18]);
		expect(parseRgb('rgba(1, 2, 3, 0.5)', [0, 0, 0])).toEqual([1, 2, 3]);
	});

	it('falls back rather than producing NaN pixels', () => {
		expect(parseRgb('', [9, 9, 9])).toEqual([9, 9, 9]);
		expect(parseRgb('transparent', [9, 9, 9])).toEqual([9, 9, 9]);
		// A form it cannot read must fall back, not half-parse: an oklch()
		// would otherwise yield its three numbers as if they were 0..255.
		expect(parseRgb('oklch(0.7 0.1 250)', [9, 9, 9])).toEqual([9, 9, 9]);
		expect(parseRgb('#12345', [9, 9, 9])).toEqual([9, 9, 9]);
	});

	it('never returns a component outside 0..255 for a colour it accepts', () => {
		for (const css of ['#000', '#fff', '#f9f2e4', 'rgb(0,0,0)', 'rgb(255,255,255)']) {
			for (const c of parseRgb(css, [0, 0, 0])) {
				expect(c).toBeGreaterThanOrEqual(0);
				expect(c).toBeLessThanOrEqual(255);
			}
		}
	});

	it('every theme token in the stylesheet parses', () => {
		// The real guard: these are the exact strings the lane will see if it
		// ever reads a custom property again.
		for (const token of ['#f2e8d5', '#f9f2e4', '#3b3226', '#0f0f12', '#16161a', '#e6e6ee']) {
			expect(parseRgb(token, [-1, -1, -1]), token).not.toEqual([-1, -1, -1]);
		}
	});
});

describe('wideband and narrowband are two pictures, not two qualities', () => {
	it('cycles between them and returns', () => {
		expect(nextWindowMs(6.4)).toBe(25.6);
		expect(nextWindowMs(25.6)).toBe(6.4);
	});

	it('recovers from a window that is not in the cycle', () => {
		// Otherwise a stale stored value would leave 'u' doing nothing.
		expect(WINDOWS_MS).toContain(nextWindowMs(12.3));
	});

	it('carries the chosen window through to the request', () => {
		expect(chooseParams(at(20), 950, 25.6).window_ms).toBe(25.6);
		expect(chooseParams(at(20), 950).window_ms).toBe(6.4);
	});

	it('grows the DFT for the longer window, at every rate', () => {
		// 25.6 ms is 1129 samples at 44.1 kHz; a 512-point DFT cannot hold it,
		// and the cap must not stop the DFT covering the window.
		for (const rate of [10000, 16000, 44100]) {
			const p = chooseParams(at(20, rate), 950, 25.6);
			expect(p.sizfft, `rate ${rate}`).toBeGreaterThanOrEqual(
				Math.round((25.6 * rate) / 1000)
			);
		}
	});

	it('pays for narrowband in time resolution, not in payload', () => {
		// More channels means fewer frames within the same budget. That is the
		// right trade: narrowband is a picture of frequency detail.
		const wide = chooseParams(at(96, 16000), 950, 6.4);
		const narrow = chooseParams(at(96, 16000), 950, 25.6);
		expect(narrow.sizfft).toBeGreaterThan(wide.sizfft);
		expect(narrow.hop_ms).toBeGreaterThanOrEqual(wide.hop_ms);
	});
});

describe('the contrast curve, and the Motif look', () => {
	it('leaves the value alone by default', () => {
		// gamma 1, no quantisation: the smooth rendering.
		for (const v of [0, 0.25, 0.5, 0.75, 1]) expect(shape(v)).toBeCloseTo(v, 9);
	});

	it('quantises to the requested number of levels', () => {
		// xkl's numcol is 9. Turning a gradient into hard-edged bands is most
		// of what reads as "stylised" in its spectrogram.
		const seen = new Set<number>();
		for (let v = 0; v <= 1.0001; v += 0.01) seen.add(shape(Math.min(1, v), 1, 9));
		expect(seen.size).toBe(9);
	});

	it('keeps both ends after quantising', () => {
		// The quietest band must still be the ground and the loudest full ink,
		// or the picture loses its contrast to the very thing meant to add it.
		for (const levels of [3, 5, 9]) {
			expect(shape(0, 1, levels)).toBe(0);
			expect(shape(1, 1, levels)).toBe(1);
		}
	});

	it('gamma below 1 lifts quiet detail, above 1 suppresses it', () => {
		expect(shape(0.25, 0.5)).toBeGreaterThan(0.25);
		expect(shape(0.25, 2)).toBeLessThan(0.25);
		expect(shape(0, 0.5)).toBe(0);
		expect(shape(1, 2)).toBe(1);
	});

	it('is monotonic under every setting', () => {
		// More energy must never be drawn lighter, whatever the knobs say.
		for (const gamma of [0.5, 1, 2]) {
			for (const levels of [0, 3, 9]) {
				let previous = -1;
				for (let v = 0; v <= 1.0001; v += 0.02) {
					const got = shape(Math.min(1, v), gamma, levels);
					expect(got, `gamma ${gamma} levels ${levels}`).toBeGreaterThanOrEqual(previous);
					previous = got;
				}
			}
		}
	});

	it('clamps rather than extrapolating', () => {
		expect(shape(-3, 1, 9)).toBe(0);
		expect(shape(4, 1, 9)).toBe(1);
	});

	it('treats fewer than two levels as no quantisation', () => {
		expect(shape(0.37, 1, 1)).toBeCloseTo(0.37, 9);
		expect(shape(0.37, 1, 0)).toBeCloseTo(0.37, 9);
	});
});

describe('lighten and darken slide the window', () => {
	// The original moves minmag and maxmag TOGETHER by 2 dB (xkl.c:2647).
	// Widening instead would change how much dynamic range is shown, which is
	// a different knob and not the one those keys mean.
	const ANCHOR = 300;

	it('keeps the width and moves both ends', () => {
		const base = shadingFrom(ANCHOR, 50);
		const up = shadingFrom(ANCHOR, 50, 10);
		expect(up.ceilDb - up.floorDb).toBe(base.ceilDb - base.floorDb);
		expect(up.ceilDb).toBe(base.ceilDb + 10);
		expect(up.floorDb).toBe(base.floorDb + 10);
	});

	it('raising the window lightens the picture', () => {
		// A value that filled the frame before now falls short of the ceiling.
		const base = shadingFrom(ANCHOR, 50);
		const lighter = shadingFrom(ANCHOR, 50, 20);
		expect(intensity(300, lighter.floorDb, lighter.ceilDb)).toBeLessThan(
			intensity(300, base.floorDb, base.ceilDb)
		);
	});

	it('width is still the range argument', () => {
		for (const range of [10, 20, 50]) {
			const r = shadingFrom(ANCHOR, range, 7);
			expect(r.ceilDb - r.floorDb).toBeCloseTo(range, 9);
		}
	});
});

describe('the shading anchor holds across zooms', () => {
	// The bug: anchoring on each view's own maximum lost the white as you
	// zoomed in, because a narrow view spans less than the shading range and
	// nothing in it reaches the floor. Measured on one file, 57% of cells were
	// near-white over the whole signal and 0% over 40 ms.
	const FILE_MAX = 609; // dB x10, the loudest frame in the file
	const RANGE = 500; // 50 dB

	it('a quiet cell stays quiet however narrow the view', () => {
		const quiet = 25; // 2.5 dB, near-silence
		const whole = shadingFrom(FILE_MAX, RANGE);
		// A 40 ms view whose own maximum is much lower.
		const narrow = shadingFrom(FILE_MAX, RANGE);
		expect(intensity(quiet, whole.floorDb, whole.ceilDb)).toBe(0);
		expect(intensity(quiet, narrow.floorDb, narrow.ceilDb)).toBe(0);
	});

	it('is what a per-view anchor would have got wrong', () => {
		// The same cell, anchored on a narrow view's own maximum, is no
		// longer at the floor - which is the whole defect.
		const perView = shadingFrom(499, RANGE); // 49.9 dB, the 40 ms maximum
		expect(intensity(103, perView.floorDb, perView.ceilDb)).toBeGreaterThan(0);
		const anchored = shadingFrom(FILE_MAX, RANGE);
		expect(intensity(103, anchored.floorDb, anchored.ceilDb)).toBe(0);
	});

	it('the same dB maps to the same ink at every zoom', () => {
		// The property that makes two views comparable at all.
		for (const db of [100, 300, 500, 600]) {
			const a = shadingFrom(FILE_MAX, RANGE);
			const b = shadingFrom(FILE_MAX, RANGE);
			expect(intensity(db, a.floorDb, a.ceilDb)).toBe(intensity(db, b.floorDb, b.ceilDb));
		}
	});

	it('still answers to lighten, darken and the range', () => {
		// Holding the anchor must not take away the controls.
		const base = shadingFrom(FILE_MAX, RANGE);
		expect(shadingFrom(FILE_MAX, RANGE, 20).ceilDb).toBeGreaterThan(base.ceilDb);
		expect(shadingFrom(FILE_MAX, 200).floorDb).toBeGreaterThan(base.floorDb);
	});
});

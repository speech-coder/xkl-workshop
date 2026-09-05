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
	shadingRange,
	WINDOWS_MS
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
	it('anchors the top on the loudest value present', () => {
		// So a quiet recording is not drawn blank and a loud one not saturated.
		const { floorDb, ceilDb } = shadingRange([10, 40, 25], 50);
		expect(ceilDb).toBe(40);
		expect(floorDb).toBe(-10);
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
		expect(() => shadingRange([], 50)).not.toThrow();
	});
});

describe('the image', () => {
	// Two frames, three channels; values are dB.
	const values = [0, 25, 50, 50, 25, 0];
	const GROUND: [number, number, number] = [255, 255, 255];
	const INK: [number, number, number] = [0, 0, 0];
	const px = (img: Uint8ClampedArray, row: number, col: number, frames: number) =>
		img[(row * frames + col) * 4];

	it('puts low frequencies at the BOTTOM', () => {
		// Row 0 is the top of the image and channel 0 is the lowest frequency.
		// Getting this backwards produces an upside-down spectrogram that
		// nothing downstream would notice.
		const img = buildImage(values, 2, 3, 0, 50, GROUND, INK);
		// frame 0: channel 0 = 0 dB (ground), channel 2 = 50 dB (ink)
		expect(px(img, 2, 0, 2)).toBe(255); // bottom row, lowest channel, quiet
		expect(px(img, 0, 0, 2)).toBe(0); // top row, highest channel, loud
	});

	it('shades between the theme’s ground and ink', () => {
		const img = buildImage(values, 2, 3, 0, 50, GROUND, INK);
		expect(px(img, 1, 0, 2)).toBeCloseTo(127, -1); // mid channel, 25 dB
	});

	it('works in the other direction for a dark ground', () => {
		// Light-on-dark must come out of the same code, or the dark theme
		// needs a second palette nobody maintains.
		const img = buildImage(values, 2, 3, 0, 50, [15, 15, 18], [230, 230, 238]);
		expect(px(img, 2, 0, 2)).toBe(15); // quiet -> the ground
		expect(px(img, 0, 0, 2)).toBe(230); // loud -> the ink
	});

	it('is fully opaque everywhere', () => {
		const img = buildImage(values, 2, 3, 0, 50, GROUND, INK);
		for (let i = 3; i < img.length; i += 4) expect(img[i]).toBe(255);
	});

	it('has exactly one pixel per frame and channel', () => {
		expect(buildImage(values, 2, 3, 0, 50, GROUND, INK).length).toBe(2 * 3 * 4);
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

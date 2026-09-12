/**
 * Spectrogram geometry and shading, decided away from any canvas.
 *
 * Pure functions, for the same reason the waveform's are: there is no DOM in
 * the tests, so anything computed inline in a renderer is unverifiable.
 */
import type { TimelineState } from '../timeline/timeline';

/**
 * Window lengths, and what each one shows.
 *
 * A spectrogram's window is a trade between time and frequency resolution,
 * and the two settings are different pictures of the same signal rather than
 * a better and a worse one:
 *
 *   WIDEBAND, 6.4 ms - the original's default (set_defaults, xspec_util.c).
 *   Short enough to resolve individual glottal pulses, which appear as
 *   vertical striations, and too short to separate harmonics - so formants
 *   show as broad horizontal bands. This is the picture for reading formant
 *   transitions, and it is what xkl draws.
 *
 *   NARROWBAND, 25.6 ms - the slice's own window. Long enough to resolve
 *   individual harmonics as horizontal lines, so it shows pitch and voicing
 *   clearly, and too long to see a pulse: stops and transitions smear.
 *
 * Neither is right in general. 'u' cycles them, as the original's Spectrum
 * menu does with "u Set msec in spectrogram".
 */
export const WINDOWS_MS = [6.4, 25.6] as const;
// Typed as number, not the literal 6.4 that `as const` would infer:
// callers hold it in state and cycle it.
export const DEFAULT_WINDOW_MS: number = WINDOWS_MS[0];

/** The next window in the cycle, for 'u'. */
export function nextWindowMs(current: number): number {
	const i = WINDOWS_MS.indexOf(current as (typeof WINDOWS_MS)[number]);
	return WINDOWS_MS[(i + 1) % WINDOWS_MS.length];
}
/** Its default hop, and the finest the service is ever asked for. */
export const MIN_HOP_MS = 1;

export interface GramParams {
	window_ms: number;
	hop_ms: number;
	sizfft: number;
}

/** The DFT must cover the window; 4096 is the port's structural ceiling. */
export function nextPow2AtLeast(n: number): number {
	let v = 16;
	while (v < n && v < 4096) v *= 2;
	return v;
}

/**
 * Channels are capped here, not by the DFT the window needs.
 *
 * sizfft/2 channels are drawn into a lane a couple of hundred pixels tall, so
 * past ~256 the extra rows are averaged away by the scaling and paid for in
 * the payload. 512 also happens to be what a 6.4 ms window needs at 44.1 kHz,
 * so the cap does not bite on any rate in the corpus.
 */
const MAX_SIZFFT = 512;

/**
 * Total values one request may return.
 *
 * A spectrogram is frames x channels, and channels grow with the sample rate:
 * 32 at 10 kHz, 256 at 44.1 kHz. One frame per pixel is affordable at the low
 * rates and is not at the high ones - 950 frames x 256 channels is about
 * 1.2 MB of JSON, over C13's inline limit. So the hop is widened until the
 * product fits, which costs a little time resolution on wide views of
 * high-rate material and nothing at all elsewhere.
 */
const MAX_VALUES = 150_000;

/**
 * Analysis parameters for the current zoom.
 *
 * The window is FIXED at the original's 6.4 ms. An earlier version widened it
 * with the hop, which was wrong twice over: it changed the analysis to suit
 * the pixel count, and at 44.1 kHz it asked for a window no permitted DFT
 * could hold. What the original actually does at low zoom is DECIMATE - it
 * samples the same 6.4 ms spectrum less often - and that is what a hop longer
 * than the window means.
 *
 * sizfft follows the window and the rate rather than being a constant: 6.4 ms
 * is 64 samples at 10 kHz and 282 at 44.1 kHz, so no single value covers both.
 */
export function chooseParams(
	t: TimelineState,
	widthPx = 1000,
	window_ms: number = DEFAULT_WINDOW_MS
): GramParams {
	const windowSamples = Math.round((window_ms * t.sampleRate) / 1000);

	// Must cover the window; beyond that, a little oversampling for frequency
	// resolution - which is how the original gets 128 for its 64-sample window.
	const cover = nextPow2AtLeast(windowSamples);
	const generous = Math.min(nextPow2AtLeast(windowSamples * 2), MAX_SIZFFT);
	const sizfft = Math.max(cover, generous);

	const pixelMs = (t.samplesPerPixel / t.sampleRate) * 1000;
	let hop_ms = Math.max(MIN_HOP_MS, pixelMs);

	// Keep the payload bounded: widen the hop until frames * channels fits.
	const channels = sizfft / 2;
	const spanMs = widthPx * pixelMs;
	const maxFrames = Math.max(1, Math.floor(MAX_VALUES / channels));
	if (spanMs / hop_ms > maxFrames) hop_ms = spanMs / maxFrames;

	return { window_ms, hop_ms, sizfft };
}

/**
 * Where a value sits between the floor and the ceiling of the shown range,
 * clamped to 0..1. Below the floor is silence, above the ceiling is saturated.
 */
export function intensity(db: number, floorDb: number, ceilDb: number): number {
	if (!(ceilDb > floorDb)) return 0;
	const v = (db - floorDb) / (ceilDb - floorDb);
	return v < 0 ? 0 : v > 1 ? 1 : v;
}

/**
 * The contrast curve, applied after the range and before the ramp.
 *
 * This is what makes a spectrogram look like the Motif application's rather
 * than like a smooth heat map. xkl maps dB to grey as (xspec_util.c:428, 1443):
 *
 *     numcol = 9
 *     cinc   = (maxmag - minmag) / (numcol - 2)
 *     m <= minmag            not drawn at all
 *     m >= maxmag            gv = numcol
 *     otherwise              gv = (m - minmag) / cinc + 2
 *
 * A linear stretch over a 20 dB window, hard-thresholded at both ends, then
 * QUANTISED to nine grey levels. The quantisation is most of the look: it
 * turns a gradient into hard-edged blobs, which is what reads as "stylised".
 *
 * `gamma` shapes the curve before quantising - below 1 lifts quiet detail,
 * above 1 suppresses it. `levels` of 0 means no quantisation at all, which is
 * the smooth rendering.
 */
export function shape(v: number, gamma = 1, levels = 0): number {
	let out = v < 0 ? 0 : v > 1 ? 1 : v;
	if (gamma > 0 && gamma !== 1) out = Math.pow(out, gamma);
	if (levels >= 2) {
		// Round to the nearest of `levels` steps INCLUDING both ends, so the
		// quietest band is still the ground and the loudest is still full ink.
		out = Math.round(out * (levels - 1)) / (levels - 1);
	}
	return out;
}

/** The loudest value present, or null for no data. */
export function maxOf(values: ArrayLike<number>): number | null {
	let max = -Infinity;
	for (let i = 0; i < values.length; i++) if (values[i] > max) max = values[i];
	return Number.isFinite(max) ? max : null;
}

/**
 * The dB window to shade across, from an ANCHOR rather than from the data in
 * view.
 *
 * Anchoring on the visible maximum looked right until you zoomed: the data's
 * own span shrinks with the window, so a 50 dB range around a 40 ms view of a
 * vowel contains nothing quiet enough to reach the floor and the picture has
 * no white in it at all. Measured on one file:
 *
 *     whole file   58.4 dB span   57% of cells near-white
 *     300 ms       54.4 dB        9%
 *     40 ms        39.6 dB        0%
 *
 * The original does not have this, because its minmag and maxmag are absolute
 * - the mapping does not move when the view does. An anchor held across zooms
 * gives the same stability without asking anyone to choose dB values.
 *
 * shiftDb slides the window, as the original's lighten and darken do
 * (xkl.c:2647); it moves both ends and never changes the width.
 */
export function shadingFrom(
	anchorDb: number,
	rangeDb: number,
	shiftDb = 0
): { floorDb: number; ceilDb: number } {
	const ceilDb = anchorDb + shiftDb;
	return { floorDb: ceilDb - rangeDb, ceilDb };
}

export type Rgb = [number, number, number];

/**
 * A colour from a ramp, at 0..1.
 *
 * Two stops give a straight fade from ground to ink, which is what this drew
 * before and which wastes most of its range: everything quiet is nearly the
 * ground and everything loud is nearly the ink. Several stops let the ramp
 * spend luminance where the detail is, and carry a hue shift as well, which
 * the eye separates far better than lightness alone.
 *
 * The stops must be monotonic in luminance or the picture stops reading as
 * "more ink is more energy"; that is a property of the palette, checked when
 * the palette is chosen rather than here.
 */
export function rampColor(stops: Rgb[], t: number): Rgb {
	if (stops.length === 0) return [0, 0, 0];
	if (stops.length === 1) return stops[0];
	const clamped = t < 0 ? 0 : t > 1 ? 1 : t;
	const scaled = clamped * (stops.length - 1);
	const i = Math.min(stops.length - 2, Math.floor(scaled));
	const f = scaled - i;
	const a = stops[i];
	const b = stops[i + 1];
	return [a[0] + (b[0] - a[0]) * f, a[1] + (b[1] - a[1]) * f, a[2] + (b[2] - a[2]) * f];
}

/**
 * RGBA pixels for the frames, one image column per frame and one row per
 * channel, ready for putImageData.
 *
 * Row 0 is the TOP of the image and channel 0 is the LOWEST frequency, so the
 * rows are filled in reverse: a spectrogram with its low frequencies at the
 * top would be upside down, and nothing downstream would notice.
 *
 * The ramp comes from the theme, so the picture reads as dark-on-light on the
 * paper themes and light-on-dark in the dark one, without the caller choosing
 * a palette per theme.
 */
export function buildImage(
	values: ArrayLike<number>,
	frames: number,
	channels: number,
	floorDb: number,
	ceilDb: number,
	stops: Rgb[],
	gamma = 1,
	levels = 0
): Uint8ClampedArray<ArrayBuffer> {
	// Backed by a plain ArrayBuffer, not the ArrayBufferLike the constructor
	// infers: ImageData will not accept a possibly-shared buffer.
	const out = new Uint8ClampedArray(new ArrayBuffer(frames * channels * 4));
	for (let f = 0; f < frames; f++) {
		for (let c = 0; c < channels; c++) {
			const v = shape(intensity(values[f * channels + c], floorDb, ceilDb), gamma, levels);
			const [r, g, b] = rampColor(stops, v);
			const row = channels - 1 - c;
			const i = (row * frames + f) * 4;
			out[i] = r;
			out[i + 1] = g;
			out[i + 2] = b;
			out[i + 3] = 255;
		}
	}
	return out;
}

/** Frequency of a channel's centre, for the axis labels. */
export function channelHz(channel: number, channels: number, sampleRate: number): number {
	return ((channel + 0.5) / channels) * (sampleRate / 2);
}

/**
 * A CSS colour as three 0..255 components.
 *
 * Handles hex as well as rgb()/rgba(), and the hex case is not hypothetical:
 * getComputedStyle normalises REAL properties to rgb(), but returns a CUSTOM
 * property as the token was authored. Reading `--surface` therefore yields
 * "#f9f2e4", and pulling digits out of that with a number regex gives
 * [9, 2, 4] - a near-black ground - which painted the whole spectrogram black
 * while every test passed, because the tests only ever fed it rgb() strings.
 *
 * Prefer resolving a real property (see the lane) so the browser does the
 * conversion; this handles the rest.
 */
export function parseRgb(css: string, fallback: [number, number, number]): [number, number, number] {
	const text = css.trim();

	const hex = text.match(/^#([0-9a-f]{3,8})$/i);
	if (hex) {
		const h = hex[1];
		if (h.length === 3 || h.length === 4) {
			return [
				parseInt(h[0] + h[0], 16),
				parseInt(h[1] + h[1], 16),
				parseInt(h[2] + h[2], 16)
			];
		}
		if (h.length === 6 || h.length === 8) {
			return [
				parseInt(h.slice(0, 2), 16),
				parseInt(h.slice(2, 4), 16),
				parseInt(h.slice(4, 6), 16)
			];
		}
		return fallback;
	}

	if (/^rgba?\(/i.test(text)) {
		const m = text.match(/-?\d+(\.\d+)?/g);
		if (m && m.length >= 3) return [Number(m[0]), Number(m[1]), Number(m[2])];
	}
	return fallback;
}

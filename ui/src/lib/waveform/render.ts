/**
 * Waveform geometry: what to draw, decided away from any canvas.
 *
 * Split out so the part that can be wrong is the part that can be tested.
 * There is no DOM in the test environment, so a renderer that computed its
 * geometry inline would be unverifiable; these functions take numbers and
 * return numbers, and the component only strokes what they say.
 *
 * The rules come from the Motif application, which draws things a general
 * waveform widget does not:
 *
 *   - the SIGNED sample values, not a mirrored envelope. Speech is asymmetric
 *     about zero - that asymmetry is the shape of the glottal pulse - and a
 *     widget that plots |amplitude| on both sides throws it away.
 *   - actual samples once there is room for them, rather than a min/max band
 *     over a column that contains less than one sample.
 *   - amplitude in xkl's own units: the 16-bit value over 32767 times 9997.56
 *     (help.h:37), which is why its axis reads 6000 and not 19660.
 */
import type { TimelineState } from '../timeline/timeline';

/** help.h:37. Full scale is 9997.56, not 32767, and not 1.0. */
export const XKL_FULL_SCALE = 9997.56;

/** Decoded samples arrive as floats in [-1, 1]. */
export function xklAmplitude(sample: number): number {
	return sample * XKL_FULL_SCALE;
}

/**
 * One pixel column's vertical extent, in sample units.
 *
 * Used only when a column covers more than one sample. Signed: `min` may be
 * above zero and `max` below it, and a renderer must not assume otherwise.
 */
export interface Column {
	min: number;
	max: number;
}

/** True when there is at least one pixel per sample - draw the samples. */
export function showsIndividualSamples(t: TimelineState): boolean {
	return t.samplesPerPixel < 1;
}

/**
 * The samples visible in the lane, as [x, value] pairs, for the polyline.
 *
 * One point per SAMPLE, not per pixel: at ten pixels per sample the shape
 * between two samples is a straight line, and drawing per-pixel would invent
 * a curve the data does not have. Extends one sample beyond each edge so the
 * line enters and leaves the lane rather than starting inside it.
 */
export function samplePoints(
	data: Float32Array,
	t: TimelineState,
	widthPx: number
): { x: number; v: number }[] {
	const first = Math.max(0, Math.floor(t.viewStartSample) - 1);
	const last = Math.min(data.length - 1, Math.ceil(t.viewStartSample + widthPx * t.samplesPerPixel) + 1);
	const out: { x: number; v: number }[] = [];
	for (let i = first; i <= last; i++) {
		out.push({ x: (i - t.viewStartSample) / t.samplesPerPixel, v: data[i] });
	}
	return out;
}

/**
 * Signed min/max per pixel column, for when samples outnumber pixels.
 *
 * Returns one entry per column. A column with no samples in it - possible
 * past the end of the signal - is null rather than a zero band, so the
 * renderer can leave a gap instead of drawing a flat line that looks like
 * silence.
 */
export function columns(
	data: Float32Array,
	t: TimelineState,
	widthPx: number
): (Column | null)[] {
	const out: (Column | null)[] = [];
	for (let px = 0; px < widthPx; px++) {
		const lo = Math.floor(t.viewStartSample + px * t.samplesPerPixel);
		const hi = Math.floor(t.viewStartSample + (px + 1) * t.samplesPerPixel);
		let min = Infinity;
		let max = -Infinity;
		for (let i = Math.max(0, lo); i < Math.min(data.length, Math.max(hi, lo + 1)); i++) {
			if (data[i] < min) min = data[i];
			if (data[i] > max) max = data[i];
		}
		out.push(min === Infinity ? null : { min, max });
	}
	return out;
}

/**
 * Join adjacent columns so the outline is continuous.
 *
 * Without this each column is drawn as its own min-max bar, and two adjacent
 * columns whose sample ranges do not overlap leave a vertical gap - so a
 * signal changing faster than one column's span renders as a field of
 * disconnected marks rather than a waveform. That is what the Motif
 * application does NOT do: at 1.47 samples per pixel it draws a continuous
 * line.
 *
 * The signal really is continuous between the last sample of one column and
 * the first of the next, so the ink should be too. Each column is widened just
 * far enough to meet the one before it - never narrowed, so no extreme is ever
 * hidden, and a column that already overlaps is left alone.
 *
 * A null column breaks the chain deliberately: past the end of the signal
 * there is nothing to join to, and bridging across would draw a line through
 * a region that has no samples.
 */
export function bridgeColumns(cols: (Column | null)[]): (Column | null)[] {
	const out: (Column | null)[] = cols.map((c) => (c ? { ...c } : null));
	for (let i = 1; i < out.length; i++) {
		const prev = out[i - 1];
		const cur = out[i];
		if (!prev || !cur) continue;
		// Joins to the ink already drawn for the previous column, not to its
		// original extent, so the overlap survives a run of bridged columns.
		if (cur.min > prev.max) cur.min = prev.max;
		else if (cur.max < prev.min) cur.max = prev.min;
	}
	return out;
}

/**
 * The analysis window the spectral slice integrates, as the original draws it.
 *
 * xklspec.c:1826 computes `1 - cos(2*pi*i/sizwin)`, which is a HANN window
 * scaled to 0..2 - the code calls it Hamming throughout and its own comment
 * says "non-raised cosine". Reproduced as written rather than as named: a real
 * Hamming (0.54 - 0.46 cos) would not sit where the original's curve sits, and
 * the point of drawing it is to show exactly what the slice is weighting.
 *
 * Returns points normalised to 0..1, positioned in lane pixels.
 */
export function windowCurve(
	t: TimelineState,
	centreSample: number,
	windowSamples: number,
	steps = 128
): { x: number; y: number }[] {
	if (windowSamples <= 0) return [];
	const first = centreSample - Math.floor(windowSamples / 2);
	const out: { x: number; y: number }[] = [];
	for (let s = 0; s <= steps; s++) {
		const i = (s / steps) * windowSamples;
		// 1 - cos over the window, divided by 2 to land in 0..1.
		const y = (1 - Math.cos((2 * Math.PI * i) / windowSamples)) / 2;
		out.push({ x: (first + i - t.viewStartSample) / t.samplesPerPixel, y });
	}
	return out;
}

/**
 * A 1-2-3-5 ladder. The 3 is there because the original's axis reads
 * 6000/3000/0/-3000/-6000, and no 1-2-5 ladder can produce 3000.
 */
const NICE = [1, 2, 3, 5];

/**
 * Gridline values for the amplitude axis, in xkl units, symmetric about zero.
 *
 * The step is the largest nice value NOT EXCEEDING half the peak - rounding
 * down rather than up. Rounding up overshoots and leaves a single gridline
 * either side of the axis, which is not a scale so much as a decoration.
 */
export function amplitudeTicks(peak: number, target = 2): number[] {
	if (!(peak > 0)) return [0];
	const raw = peak / target;
	const decade = Math.pow(10, Math.floor(Math.log10(raw)));
	let step = decade * NICE[0];
	for (const n of NICE) {
		if (decade * n <= raw) step = decade * n;
	}
	const positive: number[] = [];
	for (let v = step; v <= peak; v += step) positive.unshift(v);
	// Descending, so the array reads down the axis as it is drawn.
	return [...positive, 0, ...[...positive].reverse().map((v) => -v)];
}

/**
 * A wheel notch in PIXELS, whatever units the browser reported it in.
 *
 * WheelEvent.deltaY is not pixels. deltaMode says what it is, and browsers
 * disagree: Chrome and Edge report pixels (mode 0, around 100 per notch) while
 * Firefox reports LINES (mode 1, 3 per notch). Multiplying the raw number by
 * samples-per-pixel therefore pans about 3 pixels per notch in Firefox where
 * it pans 100 in Chrome, which reads as "the scroll wheel does nothing".
 *
 * This went unnoticed while wavesurfer drew the waveform: its wrapper was a
 * natively scrollable element, so the BROWSER converted lines to pixels and
 * scrolled it, and our handler's contribution was invisible. Replacing it with
 * a canvas removed that conversion while leaving the handler unchanged - which
 * is why the regression does not appear anywhere in that commit's diff.
 *
 * `pagePx` is what one page-mode notch means; for panning a lane that is a
 * screenful of it.
 */
const PIXELS_PER_LINE = 16;

export function wheelPixels(
	event: { deltaX: number; deltaY: number; deltaMode: number },
	pagePx: number
): number {
	// The dominant axis: a trackpad swipe reports deltaX, a wheel deltaY, and
	// either should pan.
	const raw = Math.abs(event.deltaX) > Math.abs(event.deltaY) ? event.deltaX : event.deltaY;
	switch (event.deltaMode) {
		case 1:
			return raw * PIXELS_PER_LINE;
		case 2:
			return raw * pagePx;
		default:
			return raw;
	}
}

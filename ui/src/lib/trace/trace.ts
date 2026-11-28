import { sampleToX, visibleRange, type TimelineState } from '../timeline/timeline';

/**
 * Geometry for a scalar trace: one number per analysis frame, drawn as a line
 * over the shared timeline.
 *
 * Energy was the first of these and was drawn as text boxes — every
 * twenty-fifth frame, labelled in dB. That is a readout pretending to be a
 * lane: it cannot show a contour, and at 25 frames a box the label is wrong
 * for everything but the instant it was sampled from. A line shows the shape,
 * and the gutter shows the number.
 *
 * Written against a LAYER rather than an array so F0 can reuse it unchanged:
 * the two differ only in their range and in what counts as no reading.
 */
export interface TraceLayer {
	t0: number[];
	values: number[];
	hop_samples: number;
}

export interface TracePoint {
	x: number;
	value: number;
}

/**
 * The value range to draw against.
 *
 * Taken over the WHOLE layer, not the visible part — the same rule the
 * spectrogram's contrast follows (W26). A range that re-fits as you scroll
 * makes a quiet passage look as loud as a shout, and the eye has no way to
 * know the axis moved underneath it.
 *
 * `gapBelow` excludes readings that are not readings. For F0, 0 Hz means
 * unvoiced rather than "no pitch detected at 0 Hz", and letting it into the
 * range would flatten every real pitch into the top of the lane.
 */
export function traceRange(
	values: ArrayLike<number>,
	gapBelow = -Infinity
): { min: number; max: number } {
	let min = Infinity;
	let max = -Infinity;
	for (let i = 0; i < values.length; i++) {
		const v = values[i];
		if (!Number.isFinite(v) || v <= gapBelow) continue;
		if (v < min) min = v;
		if (v > max) max = v;
	}
	// Nothing to draw, or one flat value: give the caller a range it can
	// divide by. A zero-height range would put every point on one edge or
	// produce NaN, and a lane of NaN draws nothing at all with no error.
	if (min === Infinity) return { min: 0, max: 1 };
	if (min === max) return { min: min - 1, max: max + 1 };
	return { min, max };
}

/** Where a value sits in the lane. Larger is higher, so y counts down. */
export function valueToY(value: number, min: number, max: number, height: number): number {
	if (max === min) return height / 2;
	const t = (value - min) / (max - min);
	return height - t * height;
}

/**
 * The visible trace, split into segments at every gap.
 *
 * Segments rather than one path because a gap must BREAK the line. Drawing
 * through an unvoiced stretch would connect the pitch before it to the pitch
 * after and invent a glide that was never spoken — the same class of error as
 * the waveform's bridging, in the opposite direction.
 *
 * Cost is bounded by the width of the lane, never by the length of the
 * recording (W27): past one frame per pixel the trace is sampled, because a
 * second point in the same column cannot be drawn anyway.
 */
export function traceSegments(
	layer: TraceLayer,
	t: TimelineState,
	widthPx: number,
	gapBelow = -Infinity
): TracePoint[][] {
	const segments: TracePoint[][] = [];
	if (widthPx <= 0 || layer.t0.length === 0 || layer.hop_samples <= 0) return segments;

	const { from, to } = visibleRange(t, widthPx);
	const first = Math.max(0, Math.floor((from - layer.t0[0]) / layer.hop_samples));
	const last = Math.min(
		layer.t0.length - 1,
		Math.ceil((to - layer.t0[0]) / layer.hop_samples)
	);
	if (last < first) return segments;

	// One frame per pixel at most. `step` is what keeps a twenty-minute file
	// from building a path with a million points in it.
	const step = Math.max(1, Math.ceil((last - first + 1) / widthPx));

	let current: TracePoint[] = [];
	for (let i = first; i <= last; i += step) {
		const v = layer.values[i];
		if (!Number.isFinite(v) || v <= gapBelow) {
			// A gap ends the run. A single point on its own is kept: it is a
			// real reading between two silences, and a lane that dropped it
			// would show nothing where something was measured.
			if (current.length) segments.push(current);
			current = [];
			continue;
		}
		current.push({ x: sampleToX(t, layer.t0[i]), value: v });
	}
	if (current.length) segments.push(current);
	return segments;
}

/** The reading at a sample, or null if the cursor is off the layer or in a gap. */
export function valueAt(
	layer: TraceLayer,
	sample: number,
	gapBelow = -Infinity
): number | null {
	const n = layer.t0.length;
	if (n === 0 || layer.hop_samples <= 0) return null;
	const i = Math.round((sample - layer.t0[0]) / layer.hop_samples);
	if (i < 0 || i >= n) return null;
	const v = layer.values[i];
	if (!Number.isFinite(v) || v <= gapBelow) return null;
	return v;
}

/**
 * Where a gridline's label sits, kept inside the lane.
 *
 * The label is drawn ABOVE its line, which is right in the middle of the lane
 * and wrong at either end: a tick near the top has its label clipped off, and
 * one near the bottom would sit on the lane below. Harmless in a 160px
 * waveform and immediately visible in a 38px sparkline, which is what made it
 * worth a function of its own rather than a `y - 6` at the call site.
 *
 * It CLAMPS rather than flipping the label under its line. Flipping was the
 * first attempt and it moved the collision instead of fixing it: in a 38px
 * lane the top label landed 7px from the one below it, and two 10px labels
 * 7px apart are one smudge. Clamped, the same pair sits 13px apart.
 */
export function tickLabelY(lineY: number, height: number, inset = 6): number {
	return Math.min(Math.max(lineY - inset, inset), height - 2);
}

/**
 * The number of gridlines a lane of this height can carry.
 *
 * Derived rather than fixed, because these lanes are deliberately short - the
 * waveform and the spectrogram are the picture, and a contour crowded with
 * six labels competes with them for attention it does not deserve. Never
 * fewer than two: one gridline in a lane is a scale you cannot read a slope
 * against.
 */
export function tickCountFor(height: number): number {
	return Math.max(2, Math.round(height / 26));
}

/**
 * The legend for the y axis: the span the lane is drawn against.
 *
 * Takes the range rather than the values, so it cannot report anything but
 * what the axis actually shows. Computing it from the layer a second time
 * would let the legend and the gridlines disagree, and a legend that can
 * disagree with its own axis is worse than no legend at all.
 *
 * An ellipsis rather than a dash, because these ranges are routinely negative
 * and "-54 - -14 dB" is three minus signs in six characters.
 */
export function rangeLabel(min: number, max: number, unit = '', decimals = 0): string {
	const suffix = unit ? ` ${unit}` : '';
	return `${min.toFixed(decimals)} … ${max.toFixed(decimals)}${suffix}`;
}

/**
 * Gridlines for the lane: a few round values inside the range.
 *
 * The same 1-2-5 ladder the time axis and the amplitude scale use, so every
 * lane in the stack divides its axis the same way.
 */
export function traceTicks(min: number, max: number, want = 3): number[] {
	if (!(max > min) || want < 1) return [];
	const raw = (max - min) / want;
	const magnitude = 10 ** Math.floor(Math.log10(raw));
	const normalised = raw / magnitude;
	const stepFactor = normalised <= 1 ? 1 : normalised <= 2 ? 2 : normalised <= 5 ? 5 : 10;
	const step = stepFactor * magnitude;

	const out: number[] = [];
	for (let v = Math.ceil(min / step) * step; v <= max + step * 1e-9; v += step) {
		// Snap: repeated addition of a fractional step drifts, and a tick
		// labelled 99.99999999 is a bug the reader has to look at.
		out.push(Math.round(v / step) * step);
	}
	return out;
}

/** What the settings file's `ui.annotation.f0.range` says (design 19, §2): a name, or a pair of Hz. */
export type F0RangeSetting = 'auto' | 'low' | 'mid' | 'high' | [number, number];

export interface F0AxisSettings {
	range: F0RangeSetting;
	floorHz: number;
	ceilingHz: number;
}

export const F0_DEFAULTS: F0AxisSettings = { range: 'auto', floorHz: 50, ceilingHz: 500 };

const F0_PRESETS = { low: [50, 300], mid: [75, 500], high: [100, 800] } as const;

/**
 * The span of the F0 lane's y axis, in Hz, and whether the data was cut by it.
 *
 * `auto` is the voiced values of the WHOLE layer (W26: scrolling or zooming must never move the axis), with a margin of
 * a tenth of the span each side, limited to the floor and the ceiling. A preset or a pair replaces it, and the floor and
 * ceiling do not apply to those: whoever wrote `high` or [100, 800] chose the span. Nothing voiced gives the floor to
 * the ceiling (or the preset), so that an empty lane still has a scale.
 */
export function f0Axis(values: ArrayLike<number>, s: F0AxisSettings = F0_DEFAULTS): { min: number; max: number } {
	if (Array.isArray(s.range)) return { min: s.range[0], max: s.range[1] };
	if (s.range !== 'auto') return { min: F0_PRESETS[s.range][0], max: F0_PRESETS[s.range][1] };
	let lo = Infinity;
	let hi = -Infinity;
	for (let i = 0; i < values.length; i++) {
		const v = values[i];
		if (!Number.isFinite(v) || v <= 0) continue;
		if (v < lo) lo = v;
		if (v > hi) hi = v;
	}
	if (lo === Infinity) return { min: s.floorHz, max: s.ceilingHz };
	const margin = Math.max((hi - lo) * 0.1, 5);
	const min = Math.max(lo - margin, s.floorHz);
	const max = Math.min(hi + margin, s.ceilingHz);
	// Voiced values all beyond the floor or the ceiling, or hardly inside: cut to that sliver every point would lie on one
	// edge under a legend of a few Hz. The whole window says more, and the range setting is the way to move it.
	if (!(max - min >= (s.ceilingHz - s.floorHz) * 0.1)) return { min: s.floorHz, max: s.ceilingHz };
	return { min, max };
}

/** A value held inside the axis, for drawing: a pitch beyond a fixed range sits on its edge rather than off the lane. */
export const clipToAxis = (v: number, min: number, max: number): number => Math.min(Math.max(v, min), max);

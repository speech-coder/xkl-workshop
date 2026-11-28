/**
 * The boundary lines of the chosen lane over the signal tracks (design 19, §1).
 *
 * Pure: a sorted list of the lane's boundary samples in, the lines to draw out. Positions come from the Timeline (W6).
 * A boundary is one line: the end of an interval is the start of the next, and the lane's `boundaries` already list each
 * once (a landmark lane's points are one each).
 *
 * Thinning is by cells of time anchored at sample 0, `minSpacingPx` wide at this zoom, the first boundary in each cell
 * kept. Anchored at 0 rather than at the left edge, so panning does not change which lines are drawn: lines do not
 * flicker as the view moves. Only the boundary nearest the cursor (within NEAR_PX) is exempt, and it is drawn stronger.
 */
import { sampleToX, visibleRange, type TimelineState } from '../timeline/timeline';

/** How close the cursor or the pointer must be to a boundary for it to be the emphasised one, in CSS pixels. */
export const NEAR_PX = 6;

export interface FocusLine {
	sample: number;
	x: number;
	/** The boundary the cursor (or the pointer) is at. */
	near: boolean;
}

/** The index of the first element >= `value` in a sorted list. */
function lowerBound(sorted: readonly number[], value: number): number {
	let lo = 0;
	let hi = sorted.length;
	while (lo < hi) {
		const mid = (lo + hi) >>> 1;
		if (sorted[mid] < value) lo = mid + 1;
		else hi = mid;
	}
	return lo;
}

export function focusLines(
	samples: readonly number[],
	t: TimelineState,
	widthPx: number,
	opts: { minSpacingPx: number; nearSample: number | null }
): FocusLine[] {
	if (samples.length === 0 || widthPx <= 0 || !(t.samplesPerPixel > 0)) return [];
	const { from, to } = visibleRange(t, widthPx);
	const first = lowerBound(samples, from);
	const cell = Math.max(1, opts.minSpacingPx) * t.samplesPerPixel;

	// the one boundary nearest the cursor, if any is near enough
	let nearSample: number | null = null;
	if (opts.nearSample !== null) {
		const reach = NEAR_PX * t.samplesPerPixel;
		const i = lowerBound(samples, opts.nearSample);
		let best = Infinity;
		for (const j of [i - 1, i]) {
			if (j < 0 || j >= samples.length) continue;
			const d = Math.abs(samples[j] - opts.nearSample);
			if (d <= reach && d < best) {
				best = d;
				nearSample = samples[j];
			}
		}
	}

	const out: FocusLine[] = [];
	let lastCell = NaN;
	for (let i = first; i < samples.length && samples[i] <= to; i++) {
		const s = samples[i];
		const c = Math.floor(s / cell);
		const near = s === nearSample;
		if (c === lastCell && !near) continue;
		if (c === lastCell && near && out.length > 0) out.pop(); // the emphasised one takes its cell
		lastCell = c;
		out.push({ sample: s, x: sampleToX(t, s), near });
	}
	return out;
}

/** `ui.annotation.boundary_lines` of the settings file, as the page uses it. */
export interface BoundaryLinesSetting {
	enabled: boolean;
	alpha: number;
	alphaNear: number;
	minSpacingPx: number;
	thicknessPx: number;
}

export const BOUNDARY_LINES_DEFAULTS: BoundaryLinesSetting = { enabled: true, alpha: 0.45, alphaNear: 0.8, minSpacingPx: 4, thicknessPx: 1 };

/** From the server's reading; absent (an older server) or out of bounds is the default, so a bad file cannot draw an invisible or heavy line. */
export function boundaryLinesFrom(
	b: { enabled: boolean; alpha: number; alpha_near: number; min_spacing_px: number; thickness_px: number } | undefined
): BoundaryLinesSetting {
	if (!b) return BOUNDARY_LINES_DEFAULTS;
	const d = BOUNDARY_LINES_DEFAULTS;
	const within = (v: number, lo: number, hi: number, fallback: number) => (Number.isFinite(v) && v >= lo && v <= hi ? v : fallback);
	return {
		enabled: b.enabled !== false,
		alpha: within(b.alpha, 0.01, 1, d.alpha),
		alphaNear: within(b.alpha_near, 0.01, 1, d.alphaNear),
		minSpacingPx: within(b.min_spacing_px, 1, 50, d.minSpacingPx),
		thicknessPx: within(b.thickness_px, 0.5, 4, d.thicknessPx)
	};
}

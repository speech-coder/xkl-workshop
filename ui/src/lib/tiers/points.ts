import { sampleToX, visibleRange, type TimelineState } from '../timeline/timeline';

/**
 * Geometry for a point tier: annotations at an instant rather than over a span.
 *
 * Praat calls these TextTiers, and in this corpus they carry the Klatt/Stevens
 * landmark alphabet — G, V, Nc, Nr and the rest — which is the layer this
 * application exists to look at. They were read and thrown away: the richest
 * LaMIT level has two interval tiers and EIGHT point tiers, so the lanes were
 * showing two annotations out of ten.
 *
 * A landmark is NOT a zero-length interval. It marks an event, so it draws as
 * a tick on the axis rather than as a box with two edges, and nothing about it
 * invites being dragged to a width it does not have.
 *
 * The hard part is labels. `VG Place` in MGDB_003 holds 195 marks across 4.1
 * seconds — four of them inside three milliseconds — with labels like
 * `<m_back>`. Every tick is drawn, because the density IS information; a label
 * is drawn only where one fits.
 */
export interface TierPoint {
	t_s: number;
	text: string;
	/** Changed (its label or its place) and not yet saved: drawn in the edit colour. Set by the page. */
	edited?: boolean;
}

export interface Mark {
	x: number;
	sample: number;
	text: string;
	/** Whether there was room to write the label since the last one drawn. */
	labelled: boolean;
	edited: boolean;
}

/**
 * The visible marks, with labels thinned to those that fit.
 *
 * `widthOf` measures a label in pixels — the caller passes a canvas or DOM
 * measurement, because this module cannot know the font. Thinning is
 * left-to-right and greedy: the first mark of a cluster keeps its label and the
 * rest lose theirs, which at least means the label you can read belongs to the
 * tick you are looking at.
 *
 * Cost is bounded by the number of VISIBLE points, and the caller is expected
 * to have a lane's worth rather than a corpus's.
 */
export function marks(
	points: readonly TierPoint[],
	t: TimelineState,
	widthPx: number,
	widthOf: (text: string) => number,
	gapPx = 4
): Mark[] {
	const out: Mark[] = [];
	if (widthPx <= 0 || points.length === 0) return out;

	const { from, to } = visibleRange(t, widthPx);
	let lastLabelEnd = -Infinity;

	for (const p of points) {
		const sample = Math.round(p.t_s * t.sampleRate);
		// A tick exactly at the right edge belongs to the next screenful, but
		// one at `from` is on screen: the range is half-open.
		if (sample < from || sample >= to) continue;
		const x = sampleToX(t, sample);

		// An empty mark is a real annotation - "something happens here and it
		// is not yet named" - so it gets a tick and never a label.
		const text = p.text;
		let labelled = false;
		if (text !== '') {
			const w = widthOf(text);
			if (x >= lastLabelEnd + gapPx) {
				labelled = true;
				lastLabelEnd = x + w;
			}
		}
		out.push({ x, sample, text, labelled, edited: p.edited === true });
	}
	return out;
}

/** The mark nearest a sample, for a readout. Null when the tier is empty. */
export function nearest(points: readonly TierPoint[], sampleRate: number, sample: number): TierPoint | null {
	let best: TierPoint | null = null;
	let bestDistance = Infinity;
	for (const p of points) {
		const d = Math.abs(p.t_s * sampleRate - sample);
		if (d < bestDistance) {
			best = p;
			bestDistance = d;
		}
	}
	return best;
}

/**
 * The mark at a sample, within a tolerance in pixels.
 *
 * Used for the gutter readout, which must say "nothing here" rather than name
 * a landmark half a second away — a readout that always shows something is a
 * readout nobody can trust.
 */
export function at(
	points: readonly TierPoint[],
	t: TimelineState,
	sample: number,
	tolerancePx = 6
): TierPoint | null {
	const near = nearest(points, t.sampleRate, sample);
	if (!near) return null;
	const distancePx = Math.abs(near.t_s * t.sampleRate - sample) / t.samplesPerPixel;
	return distancePx <= tolerancePx ? near : null;
}

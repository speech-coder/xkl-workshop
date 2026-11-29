/**
 * What the chosen lane has under the pointer when the pointer is over the signal (design 19, §3.2).
 *
 * Pure: the lane's items and the time in, the item out. An interval lane is searched for the interval that contains the
 * time, and a time exactly on a boundary belongs to the interval that STARTS there (design 08, Q63). A landmark lane is
 * searched for the landmark within a hit area of the pointer, in samples (the page turns 6 CSS pixels into samples through
 * the Timeline): a hit area is what a click uses, not a guess at the nearest one. Nothing found is null, and nothing is
 * shown.
 */
export interface TipInterval {
	start_sample: number;
	end_sample: number;
	label: string;
	/** The word for an interval with no label ("silence"), drawn in the lane being edited. */
	empty?: string;
}

export interface TipLandmark {
	sample: number;
	label: string;
}

export type TipItem =
	| { kind: 'interval'; start: number; end: number; label: string; empty?: string }
	| { kind: 'landmark'; sample: number; label: string };

/** The index of the first element whose key is > `value`, in a list sorted by key. */
function upperBound<T>(list: readonly T[], key: (x: T) => number, value: number): number {
	let lo = 0;
	let hi = list.length;
	while (lo < hi) {
		const mid = (lo + hi) >>> 1;
		if (key(list[mid]) <= value) lo = mid + 1;
		else hi = mid;
	}
	return lo;
}

export function intervalAt(intervals: readonly TipInterval[], sample: number): TipItem | null {
	// the last interval that starts at or before the sample; it holds the sample if the sample is before its end
	const i = upperBound(intervals, (x) => x.start_sample, sample) - 1;
	const iv = intervals[i];
	if (!iv || sample >= iv.end_sample) return null;
	return { kind: 'interval', start: iv.start_sample, end: iv.end_sample, label: iv.label, empty: iv.empty };
}

export function landmarkAt(points: readonly TipLandmark[], sample: number, hitSamples: number): TipItem | null {
	let best: TipLandmark | null = null;
	let d = Infinity;
	const i = upperBound(points, (x) => x.sample, sample);
	for (const j of [i - 1, i]) {
		const p = points[j];
		if (!p) continue;
		const dd = Math.abs(p.sample - sample);
		if (dd <= hitSamples && dd < d) {
			best = p;
			d = dd;
		}
	}
	return best ? { kind: 'landmark', sample: best.sample, label: best.label } : null;
}

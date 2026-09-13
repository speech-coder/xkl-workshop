/**
 * Stepping the cursor from one annotation to the next.
 *
 * Interval tiers and point tiers look like different problems - spans against
 * instants - and they are not. Both reduce to a sorted list of SAMPLES the
 * cursor can land on: an interval tier offers its starts, a point tier offers
 * its marks. One function serves both, which is what keeps the two lanes
 * behaving identically under the same key.
 *
 * Strictly greater / strictly less, never "nearest". Landing on a boundary and
 * pressing forward again must move: a step that can return where it started is
 * a step that appears to have done nothing, and the reader presses harder.
 */

/** Positions in ascending order, deduplicated. Input need not be sorted. */
export function stops(samples: readonly number[]): number[] {
	const seen = new Set<number>();
	for (const s of samples) {
		if (Number.isFinite(s)) seen.add(Math.round(s));
	}
	return [...seen].sort((a, b) => a - b);
}

/**
 * The next stop after `from`, or null at the end.
 *
 * Null rather than wrapping, and rather than clamping to the last stop.
 * Wrapping would send a reader stepping through a tier back to the beginning
 * without saying so; clamping would make the key look broken at exactly the
 * moment it is telling the truth.
 */
export function next(sorted: readonly number[], from: number): number | null {
	for (const s of sorted) {
		if (s > from) return s;
	}
	return null;
}

/** The previous stop before `from`, or null at the start. */
export function previous(sorted: readonly number[], from: number): number | null {
	for (let i = sorted.length - 1; i >= 0; i--) {
		if (sorted[i] < from) return sorted[i];
	}
	return null;
}

/** `direction` is +1 or -1, so a caller can pass a key's sign straight in. */
export function step(
	sorted: readonly number[],
	from: number,
	direction: number
): number | null {
	return direction >= 0 ? next(sorted, from) : previous(sorted, from);
}

/**
 * Which stop the cursor is ON, if any, within a tolerance in SAMPLES.
 *
 * Used to say "you are at annotation 3 of 51" rather than to find something to
 * jump to. Exact equality would be right after a step and wrong after a click,
 * which lands on whichever sample the pixel covered.
 */
export function indexAt(
	sorted: readonly number[],
	sample: number,
	tolerance = 0
): number | null {
	for (let i = 0; i < sorted.length; i++) {
		if (Math.abs(sorted[i] - sample) <= tolerance) return i;
	}
	return null;
}

/**
 * The span containing a sample, or null between spans.
 *
 * The interval counterpart of points.at(): together they answer "what
 * annotation is the cursor on" for either kind of tier.
 *
 * Half-open, [start, end). A cursor exactly on a boundary belongs to the span
 * that STARTS there, which is what makes stepping forward and reading the
 * label agree - a step lands on a start, and the label it lands on should be
 * the one it just moved to rather than the one it just left.
 */
export function spanAt<T extends { start_sample: number; end_sample: number }>(
	spans: readonly T[],
	sample: number
): T | null {
	for (const s of spans) {
		if (sample >= s.start_sample && sample < s.end_sample) return s;
	}
	return null;
}

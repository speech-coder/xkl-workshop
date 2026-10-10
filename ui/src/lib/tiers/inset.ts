/**
 * How far to push an interval's label to the right so it starts at the visible left edge.
 *
 * An interval is drawn from its start, so zoomed in on the middle of a long one (TIMIT's whole
 * sentence on its text tier) the start is off the left edge and so was its label: the tier looked
 * empty. `left` is where the interval starts, in pixels from the left edge of the track; when it is
 * negative the label is moved in by that much, and the interval's own clipping hides the rest.
 */
export function labelInset(left: number): number {
	return left < 0 ? -left : 0;
}

/**
 * The part of an interval's box that is in the lane.
 *
 * An interval is positioned by where it starts and how wide it is, and zoomed in either can be far
 * outside the lane. Drawn as it is, an interval that starts off the left edge has its label off the
 * left edge too, and the tier looks empty (TIMIT's whole sentence on its text tier). Pushing the label
 * in by how far the start is off screen fixed that, but it also pushed in the label of an interval that
 * is wholly off screen, whose padding is wider than the interval itself: the box grew back into view and
 * its label was drawn over the neighbour's ("il" over "gatto", a dozen phones on top of each other).
 *
 * So the box is cut to the lane instead. One that ends before the lane begins is not drawn at all; one
 * that starts before it begins at its left edge, so its label starts there and is clipped by the box's
 * own end, and boxes never overlap. Pure, so the lane only has to apply it.
 */
export interface VisibleBox {
	/** Pixels from the left edge of the lane, never negative. */
	left: number;
	width: number;
	/** The interval began before the lane did: its own left boundary is not on screen. */
	clippedLeft: boolean;
}

/** `left` is where the interval starts, in pixels from the left edge of the lane (negative when it is off screen). */
export function visibleBox(left: number, width: number): VisibleBox | null {
	const right = left + width;
	if (right <= 0) return null;
	if (left >= 0) return { left, width, clippedLeft: false };
	return { left: 0, width: right, clippedLeft: true };
}

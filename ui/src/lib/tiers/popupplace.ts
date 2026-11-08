/**
 * Where the label popup of an insertion goes (components/LabelPopup.svelte): above the lane being edited, centred on the cursor
 * and kept inside the window, so the lane and the cursor in it stay in view; below the lane when there is no room above. Pure,
 * so the rules are tested without a window. All in window coordinates, in pixels.
 */
export interface PopupAnchor {
	/** The cursor's x. */
	x: number;
	/** The top and bottom of the lane being edited. */
	laneTop: number;
	laneBottom: number;
}

export interface PopupPlace {
	left: number;
	top: number;
	/** It is above the lane (its arrow points down), else below it (up). */
	above: boolean;
	/** Where its arrow is, from its left edge. */
	arrow: number;
}

export const POPUP_GAP = 10; // between the popup and the lane
export const POPUP_MARGIN = 8; // from the window's edge
const ARROW_INSET = 14; // the arrow stays this far from the popup's corners

export function placePopup(anchor: PopupAnchor, size: { width: number; height: number }, viewport: { width: number; height?: number }): PopupPlace {
	const left = Math.min(Math.max(anchor.x - size.width / 2, POPUP_MARGIN), Math.max(POPUP_MARGIN, viewport.width - size.width - POPUP_MARGIN));
	const above = anchor.laneTop - size.height - POPUP_GAP >= POPUP_MARGIN;
	let top = above ? anchor.laneTop - size.height - POPUP_GAP : anchor.laneBottom + POPUP_GAP;
	// Below the lane and not fitting: kept inside the window, which means over the lane, because the field must be reachable.
	if (!above && viewport.height !== undefined) top = Math.max(POPUP_MARGIN, Math.min(top, viewport.height - size.height - POPUP_MARGIN));
	const arrow = Math.min(Math.max(anchor.x - left, ARROW_INSET), Math.max(ARROW_INSET, size.width - ARROW_INSET));
	return { left, top, above, arrow };
}

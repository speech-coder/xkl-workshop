/**
 * Where the hover label for an interval goes.
 *
 * It sits IN the interval's own lane, centred on the part of the interval that is in view and covering
 * that lane's labels only: a label above or below would hide the lane next to it. Horizontally it is
 * kept inside the lane's track (it may spread over neighbours in the same lane, and no further, so the
 * tier's name column stays readable); a label wider than the track starts at the track's left edge.
 * Vertically it is centred on the lane and kept inside the window.
 *
 * `anchor` is the visible part of the interval's box in window coordinates (cut to the lane by the
 * caller), `track` the lane's track, `size` the measured label. Pure, so the lane only has to measure
 * and apply.
 */
export interface Rect {
	left: number;
	top: number;
	right: number;
	bottom: number;
}

export interface Placement {
	left: number;
	top: number;
}

export function placeLabel(
	anchor: Rect,
	track: Rect,
	size: { width: number; height: number },
	viewport: { width: number; height: number }
): Placement {
	const lo = Math.max(track.left, 0);
	const hi = Math.min(track.right, viewport.width);
	const centre = (Math.max(anchor.left, lo) + Math.min(anchor.right, hi)) / 2;
	const room = hi - size.width;
	const left = room < lo ? lo : Math.min(Math.max(centre - size.width / 2, lo), room);

	const middle = (track.top + track.bottom) / 2;
	const lowest = viewport.height - size.height;
	const top = Math.min(Math.max(middle - size.height / 2, 0), Math.max(lowest, 0));
	return { left, top };
}

/** `ui.annotation.hover` of the settings file, as the page uses it (design 19, §3.2). The length's unit is `durationUnit`, beside it. */
export interface HoverSetting {
	overSignal: boolean;
	shadeSpan: boolean;
}

export const HOVER_DEFAULTS: HoverSetting = { overSignal: true, shadeSpan: true };

export function hoverFrom(h: { over_signal?: boolean; shade_span?: boolean } | undefined): HoverSetting {
	return { overSignal: h?.over_signal !== false, shadeSpan: h?.shade_span !== false };
}

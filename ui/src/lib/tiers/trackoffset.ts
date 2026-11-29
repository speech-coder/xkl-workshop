/**
 * Where the tracks begin inside a stack of lanes, in pixels from the stack's left edge, measured from the first signal
 * track. A lane's name column is its flex-basis plus padding and borders, so the offset is not the nominal gutter; the
 * overlays over the stack (boundary lines, the span shade) are placed from this. Null when there is no track yet, or it is not laid out (a hidden card measures all zeros).
 */
export function trackOffset(stack: Element, trackSelector = '[data-signal]'): number | null {
	const track = stack.querySelector(trackSelector);
	if (!track) return null;
	const box = track.getBoundingClientRect();
	if (box.width === 0) return null;
	const left = box.left - stack.getBoundingClientRect().left;
	return Number.isFinite(left) ? left : null;
}

import { clampScroll, clampZoom, type TimelineState } from './timeline';

/**
 * What a double-click on an annotation zooms to.
 *
 * An INTERVAL (a word, a phone) fills the view with itself and half its own length either side, so
 * what comes just before and after it is in sight and the interval is the middle half of the lane: a
 * word of 400 ms shows 800 ms, a phone of 60 ms shows 120 ms. Proportional, because one fixed margin
 * is far too much around a phone and too little around a sentence.
 *
 * A POINT (a landmark: nothing but an instant) has no length to be proportional to, so it shows half
 * a second either side, one second in all.
 *
 * Both are kept inside what the timeline allows: an interval as long as the recording shows the
 * whole recording, one at the very start or end is moved in rather than shown half-empty, and the
 * closest zoom is the one the lanes already stop at. Pure, so the page only has to apply it.
 */
function showing(t: TimelineState, from: number, span: number, widthPx: number): TimelineState {
	const next: TimelineState = {
		...t,
		samplesPerPixel: Math.max(span, 1) / widthPx,
		viewStartSample: Math.round(from)
	};
	return clampScroll(clampZoom(next, widthPx), widthPx);
}

/** The view for an interval: [start - margin * length, end + margin * length], margin 50% by default. */
export function zoomToInterval(
	t: TimelineState,
	startSample: number,
	endSample: number,
	widthPx: number,
	margin = 0.5
): TimelineState {
	const length = Math.max(endSample - startSample, 1);
	return showing(t, startSample - margin * length, length * (1 + 2 * margin), widthPx);
}

/** The view for an instant: half a second either side by default. */
export function zoomAroundPoint(
	t: TimelineState,
	sample: number,
	widthPx: number,
	halfSeconds = 0.5
): TimelineState {
	const half = halfSeconds * t.sampleRate;
	return showing(t, sample - half, 2 * half, widthPx);
}

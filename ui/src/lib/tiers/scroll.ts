/**
 * Whether a scrollable tier stack owns the wheel.
 *
 * W23 binds the wheel once, on the whole stack, so every lane answers it and
 * moves the cursor. A tier region that scrolls is the one exception, and it
 * has to be: a region with a scrollbar that ignored the wheel would be broken
 * by every expectation a reader brings to a web page.
 *
 * It owns the wheel COMPLETELY - not "only while it can still scroll further".
 * That was the first rule here and it was wrong: reaching the bottom of the
 * tier list and carrying on would hand the same gesture to the cursor, so the
 * time line jumped in the middle of a scroll. A surprise mid-gesture is worse
 * than a wheel that does nothing at the end of a list, which is what every
 * other scrollable region on the web does.
 *
 * The one case that falls through is a stack with nothing to scroll. That is a
 * static property of the view rather than something a gesture can cross, so it
 * surprises nobody: with no scrollbar the wheel behaves exactly as it did
 * before any of this existed.
 *
 * Written against measurements rather than an Element so it can be tested
 * without a DOM.
 */
export interface ScrollBox {
	scrollHeight: number;
	clientHeight: number;
}

/** Slack for sub-pixel sizes, which fractional browser zoom produces. */
const EPSILON = 1;

export function ownsWheel(box: ScrollBox): boolean {
	return box.scrollHeight - box.clientHeight > EPSILON;
}

/**
 * Annotating a span dragged on the waveform (design 17), as pure steps: what a press and a release make, and the edits that turn a span
 * into a labelled interval of a lane, or a time into a landmark. The page keeps the state and asks the dialog; nothing here touches it.
 */
import { insertPoint, intervalLabelProblem, joinSteps, labelProblem, liveIntervals, nextInsertIndex, setLabel, splitInterval, splitProblem, type Edits, type FileTier, type Ref } from './edits';

/** A press and a release this close (pixels) are a click: they move the cursor, as before, and open nothing. */
export const SPAN_CLICK_PX = 3;

export type Gesture = 'click' | 'span' | 'point';

export interface Span {
	/** The earlier end, in samples. */
	begin: number;
	/** The later end, in samples. */
	end: number;
}

/**
 * The span between two samples, whichever way it was dragged, kept inside a recording of `total` samples. A sample is a place for a
 * cursor (the last is `total - 1`), but the end of a span is a boundary, and the recording's own end is `total`: a span that runs to
 * the last sample, or past it, ends there, so that no sliver of one sample is left after it. (Both ends on the last sample is a point.)
 */
export function spanOf(a: number, b: number, total: number): Span {
	if (!Number.isFinite(a) || !Number.isFinite(b)) return { begin: 0, end: 0 };
	const last = Math.max(total - 1, 0);
	const lo = Math.round(Math.min(Math.max(Math.min(a, b), 0), last));
	const hi = Math.round(Math.min(Math.max(Math.max(a, b), 0), last));
	return { begin: lo, end: hi >= last && lo < last ? total : hi };
}

/**
 * What a press and a release made. Within the click distance it is a click; further, it is a span, unless both ends fall on one
 * sample (zoomed far in, where a pixel is less than a sample), which is a point: a landmark. `rawSame` says whether the two ends were
 * on one sample before they were kept inside the recording: a drag out past the edge from the edge sample has one sample left after
 * the clamping, but it did not select a point, so it is a click.
 */
export function gestureOf(pressX: number, releaseX: number, span: Span, rawSame = span.begin === span.end): Gesture {
	if (!Number.isFinite(pressX) || !Number.isFinite(releaseX) || Math.abs(releaseX - pressX) < SPAN_CLICK_PX) return 'click';
	if (span.begin !== span.end) return 'span';
	return rawSame ? 'point' : 'click';
}

export type Plan = { ok: true; edits: Edits; ref: Ref } | { ok: false; problem: string };

/** What an annotation's label may be: not empty (an unlabelled stretch is what a cut makes), and one line without a control character. */
export function annotateLabelProblem(text: string): string | null {
	if (text.trim() === '') return 'Give it a label.';
	return intervalLabelProblem(text);
}

const fmt = (t: number) => `${(t * 1000).toFixed(1)} ms`;

/**
 * The edits that make `[begin, end]` seconds an interval labelled `text` in a tier, as ONE step to undo. It is made inside one
 * stretch of the lane that has no label (the silence between annotations, or a lane just made): the stretch is cut at `begin` and at
 * `end`, wherever a cut is needed (an end on a boundary already, or on the tier's edge, needs none), and the middle piece is
 * named. `ref` is that piece. Refused, with the reason, when the span crosses a boundary of the lane (it would have to merge
 * intervals and lose labels), when it lies on a stretch that is labelled (it would cut a name in two), when it is outside the
 * recording, or when the label is not one.
 */
export function planAnnotate(e: Edits, source: string, tier: FileTier, begin: number, end: number, text: string, minSeconds: number): Plan {
	text = text.trim(); // a name with a space at either end would not be found by its own letters
	const bad = annotateLabelProblem(text);
	if (bad) return { ok: false, problem: bad };
	const cut = cutSpan(e, source, tier, begin, end, minSeconds);
	if (!cut.ok) return cut;
	const original = cut.ref.index > 0 ? (tier.intervals[cut.ref.index - 1]?.text ?? '') : '';
	return { ok: true, edits: joinSteps(e, setLabel(cut.edits, cut.ref, original, text)), ref: cut.ref };
}

/**
 * The edits that make an interval of the span `begin`..`end` (seconds) inside one unlabelled stretch of a lane: a cut at each end that is
 * not already a boundary. The interval has no label yet (the Insert tool's drag names it afterwards). As one step to undo; refused, with
 * the reason, if the span crosses a boundary, is already labelled, or a piece would be shorter than a sample.
 */
export function cutSpan(e: Edits, source: string, tier: FileTier, begin: number, end: number, minSeconds: number): Plan {
	const no = (problem: string): Plan => ({ ok: false, problem });
	if (!(Number.isFinite(begin) && Number.isFinite(end)) || !(end > begin)) return no('There is no span: the end must be after the start.');
	const tol = Math.max(minSeconds, 1e-9);
	const live = liveIntervals(e, source, tier);
	const holder = live.find((iv) => begin >= iv.t0 - tol && begin < iv.t1 - tol);
	if (!holder) return no('That is outside the recording.');
	// an end past the recording's end is its end
	if (holder === live[live.length - 1] && end > holder.t1) end = holder.t1;
	if (!(end > begin)) return no('There is no span: the end must be after the start.');
	if (end > holder.t1 + tol) {
		return no(`Not made: it crosses the boundary at ${fmt(holder.t1)}. Make it inside one stretch of the lane.`);
	}
	if (holder.text.trim() !== '') return no(`Not made: that part of the lane is already labelled "${holder.text.trim()}".`);
	const ref = (index: number): Ref => ({ source, item: tier.item, index });
	let cur = e;
	let middle = ref(holder.index);
	if (begin > holder.t0 + tol) {
		const cut = splitInterval(cur, source, tier, begin, minSeconds);
		if (!cut) return no(`Not made: ${splitProblem(cur, source, tier, begin, minSeconds) ?? 'it cannot be cut there.'}`);
		cur = cut.edits;
		middle = cut.ref;
	}
	if (end < holder.t1 - tol) {
		const cut = splitInterval(cur, source, tier, end, minSeconds);
		if (!cut) return no(`Not made: ${splitProblem(cur, source, tier, end, minSeconds) ?? 'it cannot be cut there.'}`);
		cur = cut.edits;
	}
	return { ok: true, edits: joinSteps(e, cur), ref: middle };
}

/** The edits that add a landmark labelled `text` at `t` seconds (inside a recording of `duration` seconds) to a point tier, as one step to undo. */
export function planLandmark(e: Edits, source: string, item: number, t: number, text: string, duration: number): Plan {
	if (!Number.isFinite(t) || t < 0 || t > duration) return { ok: false, problem: 'That is not a time in the recording.' };
	text = text.trim();
	const bad = labelProblem(text);
	if (bad) return { ok: false, problem: bad };
	const ref: Ref = { source, item, index: nextInsertIndex(e, source, item) };
	return { ok: true, edits: insertPoint(e, ref, t, text), ref };
}

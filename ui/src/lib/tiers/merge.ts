/**
 * Merging an interval with the one after it (W81): the boundary between them goes, and the two are one interval that
 * runs from the start of the first to the end of the second.
 *
 * What is left of the labels: if only one of them has a label, it is the merged one's; if they read the same, that
 * is; if both are labelled and differ, the reader chooses (keep the first, keep the second, or join them with a
 * space). So a label is never lost by accident, and a merge cannot leave a landmark outside an interval a label rule
 * asks for: a labelled interval is always what is left when either was one.
 */
import { deleteInterval, inOneStep, labelOf, setLabel, type Edits, type FileTier, type LiveInterval, liveIntervals, type Ref } from './edits';

export type MergeHow = 'first' | 'second' | 'join';

export interface MergePair {
	first: LiveInterval;
	second: LiveInterval;
}

/** The interval and the one after it, as the lane is now; null when it is not there or is the last. */
export function pairAfter(e: Edits, source: string, tier: FileTier, index: number): MergePair | null {
	const live = liveIntervals(e, source, tier);
	const j = live.findIndex((iv) => iv.index === index);
	return j >= 0 && j < live.length - 1 ? { first: live[j], second: live[j + 1] } : null;
}

/** The interval and the one BEFORE it, as a pair to merge (the first of the pair is the one before); null when it is the first, or not there. */
export function pairBefore(e: Edits, source: string, tier: FileTier, index: number): MergePair | null {
	const live = liveIntervals(e, source, tier);
	const j = live.findIndex((iv) => iv.index === index);
	return j > 0 ? { first: live[j - 1], second: live[j] } : null;
}

/** The pair that has a boundary at `sample` between its two intervals, where a boundary is drawn (its time rounded to a sample, as the lane does); null when there is none. */
export function pairAt(e: Edits, source: string, tier: FileTier, sample: number, sampleRate: number): MergePair | null {
	const live = liveIntervals(e, source, tier);
	const j = live.findIndex((iv, k) => k < live.length - 1 && Math.round(iv.t1 * sampleRate) === sample);
	return j >= 0 ? { first: live[j], second: live[j + 1] } : null;
}

const blank = (s: string) => s.trim() === '';

/** Whether the reader has to say which label is kept: both are labelled and they differ. */
export function needsChoice(p: MergePair): boolean {
	return !blank(p.first.text) && !blank(p.second.text) && p.first.text.trim() !== p.second.text.trim();
}

/** The label the merged interval gets. Without a choice to make, `how` is not looked at. */
export function mergedLabel(p: MergePair, how: MergeHow = 'first'): string {
	if (blank(p.first.text)) return p.second.text;
	if (blank(p.second.text) || !needsChoice(p)) return p.first.text;
	return how === 'second' ? p.second.text : how === 'join' ? `${p.first.text.trim()} ${p.second.text.trim()}` : p.first.text;
}

/**
 * Merges interval `index` with the one after it, as ONE step to undo (the label and the boundary together). Returns
 * null when there is nothing after it to merge with. Only this lane changes: a boundary of another lane at the same
 * instant stays, as with a split (W78).
 */
export function mergeIntervals(e: Edits, source: string, tier: FileTier, index: number, how: MergeHow = 'first'): Edits | null {
	const p = pairAfter(e, source, tier, index);
	if (!p) return null;
	const ref = (i: number): Ref => ({ source, item: tier.item, index: i });
	const text = mergedLabel(p, how);
	const original = (i: number) => (i > 0 ? tier.intervals[i - 1].text : '');
	return inOneStep(e, (start) => {
		// The second is taken out and the first runs on to where it ended; the first is then given the label.
		const joined = deleteInterval(start, source, tier, p.second.index);
		return labelOf(joined, ref(p.first.index), original(p.first.index)) === text ? joined : setLabel(joined, ref(p.first.index), original(p.first.index), text);
	});
}

/** Which label a run of intervals keeps when they are labelled differently: the first one that has one, the last, or all of them, with spaces. */
export type RunHow = 'first' | 'last' | 'join';

/** The run of `count` intervals that starts at interval `index`, as the lane is now; null when it is not there or has fewer after it. */
export function runAt(e: Edits, source: string, tier: FileTier, index: number, count: number): LiveInterval[] | null {
	const live = liveIntervals(e, source, tier);
	const j = live.findIndex((iv) => iv.index === index);
	return j >= 0 && count >= 2 && j + count <= live.length ? live.slice(j, j + count) : null;
}

/** The different labels of a run, in order, with the blank ones left out. */
export function runLabels(run: LiveInterval[]): string[] {
	const seen: string[] = [];
	for (const iv of run) {
		const t = iv.text.trim();
		if (t !== '' && !seen.includes(t)) seen.push(t);
	}
	return seen;
}

/** Whether the reader has to say which label is kept: the run has more than one different label. */
export const needsRunChoice = (run: LiveInterval[]): boolean => runLabels(run).length > 1;

/** The label the merged run gets. With at most one label among them it is that one (or none), and `how` is not looked at. */
export function mergedRunLabel(run: LiveInterval[], how: RunHow = 'first'): string {
	const labels = runLabels(run);
	if (labels.length === 0) return '';
	if (labels.length === 1) return run.find((iv) => iv.text.trim() !== '')!.text;
	return how === 'last' ? labels[labels.length - 1] : how === 'join' ? labels.join(' ') : labels[0];
}

/**
 * Merges the run of `count` intervals that starts at `index` into one, as ONE step to undo: the first runs on to where the last
 * ended and takes the label. Null when the run is not there. Only this lane changes.
 */
export function mergeRun(e: Edits, source: string, tier: FileTier, index: number, count: number, how: RunHow = 'first'): Edits | null {
	const run = runAt(e, source, tier, index, count);
	if (!run) return null;
	const ref = (i: number): Ref => ({ source, item: tier.item, index: i });
	const text = mergedRunLabel(run, how);
	const original = (i: number) => (i > 0 ? tier.intervals[i - 1].text : '');
	return inOneStep(e, (start) => {
		let joined = start;
		for (const iv of run.slice(1)) joined = deleteInterval(joined, source, tier, iv.index);
		const first = run[0].index;
		return labelOf(joined, ref(first), original(first)) === text ? joined : setLabel(joined, ref(first), original(first), text);
	});
}

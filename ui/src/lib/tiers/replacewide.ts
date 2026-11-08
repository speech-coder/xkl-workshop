/**
 * "Replace all" over more than the lane being edited (W95): every lane of the annotation on screen, or every lane of every
 * annotation of the recording that is open. Worked out before anything is changed, so the reader is asked first with the numbers
 * by annotation and by lane. The labels are read as they now stand (unsaved edits included), the changes are one step to undo
 * whatever the number of annotations, and an annotation that cannot be written to is left alone and said.
 */
import type { TierSet } from '../api/client';
import { labelProblem, insertedPoints, isDeleted, labelOf, liveIntervals, type Edits, type Ref } from './edits';
import { replaceIn, type Query } from './search';

export type ReplaceScope = 'lane' | 'annotation' | 'recording';

export interface WideChange {
	/** The annotation as the page names it (its variant, or its file when it has none), and the lane's name. */
	name: string;
	lane: string;
	ref: Ref;
	/** What the file has there (an unsaved cut or landmark has nothing in the file: it is what it says now). */
	original: string;
	before: string;
	text: string;
}

export interface WidePlan {
	changes: WideChange[];
	/** Replacements that would leave a label empty or on several lines, and the first reason. */
	invalid: number;
	invalidWhy: string | null;
	/** Annotations with matches that cannot be changed, by variant, with why. */
	readOnly: { name: string; why: string; matches: number }[];
}

/** How the page names an annotation: its variant, or its file when it has none. */
const nameOf = (set: TierSet) => set.variant || set.source;

/** The labels of one annotation, lane by lane, as they now read. */
function labelsOf(set: TierSet, edits: Edits): { lane: string; entries: { ref: Ref; label: string; original: string }[] }[] {
	const out: { lane: string; entries: { ref: Ref; label: string; original: string }[] }[] = [];
	for (const tier of set.tiers) {
		out.push({
			lane: tier.name,
			entries: liveIntervals(edits, set.source, tier).map((iv) => {
				const ref: Ref = { source: set.source, item: tier.item, index: iv.index };
				return { ref, label: iv.text, original: iv.index > 0 ? (tier.intervals[iv.index - 1]?.text ?? '') : '' };
			})
		});
	}
	for (const tier of set.point_tiers ?? []) {
		const entries = tier.points.flatMap((p, k) => {
			const ref: Ref = { source: set.source, item: tier.item, index: k + 1 };
			if (isDeleted(edits, ref)) return [];
			return [{ ref, label: labelOf(edits, ref, p.text), original: p.text }];
		});
		for (const a of insertedPoints(edits, set.source, tier.item)) entries.push({ ref: { source: set.source, item: tier.item, index: a.index }, label: a.text, original: a.text });
		out.push({ lane: tier.name, entries });
	}
	return out;
}

/**
 * What replacing would do in the annotations the scope names. `current` is the annotation on screen, `laneName` the lane being
 * edited, `query.lane` (a lane chosen in the search bar) narrows it by name in every annotation.
 */
export function planWide(sets: readonly TierSet[], current: number, edits: Edits, q: Query, replacement: string, scope: Exclude<ReplaceScope, 'lane'>): WidePlan {
	const plan: WidePlan = { changes: [], invalid: 0, invalidWhy: null, readOnly: [] };
	const chosen = scope === 'annotation' ? sets.filter((_, i) => i === current) : [...sets];
	for (const set of chosen) {
		let blocked = 0;
		for (const { lane, entries } of labelsOf(set, edits)) {
			if (q.lane !== null && q.lane !== lane) continue;
			for (const e of entries) {
				if (e.label.trim() === '') continue;
				const text = replaceIn(e.label, q, replacement);
				if (text === null || text === e.label) continue;
				if (set.read_only) {
					blocked++;
					continue;
				}
				const problem = labelProblem(text);
				if (problem) {
					plan.invalid++;
					plan.invalidWhy ??= problem;
					continue;
				}
				plan.changes.push({ name: nameOf(set), lane, ref: e.ref, original: e.original, before: e.label, text });
			}
		}
		if (blocked > 0) plan.readOnly.push({ name: nameOf(set), why: set.read_only ?? '', matches: blocked });
	}
	return plan;
}

/** The changes by annotation and lane, in the order they are on screen: what the question says. */
export function wideSummary(plan: WidePlan): { source: string; name: string; lanes: { lane: string; n: number }[]; n: number }[] {
	const out: { source: string; name: string; lanes: { lane: string; n: number }[]; n: number }[] = [];
	for (const c of plan.changes) {
		let v = out.find((x) => x.source === c.ref.source);
		if (!v) out.push((v = { source: c.ref.source, name: c.name, lanes: [], n: 0 }));
		let l = v.lanes.find((x) => x.lane === c.lane);
		if (!l) v.lanes.push((l = { lane: c.lane, n: 0 }));
		l.n++;
		v.n++;
	}
	return out;
}

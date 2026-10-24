/**
 * What "replace all" would do, worked out before anything is changed, so the reader is told first.
 *
 * Only the lane being edited can be changed (W60: Edit mode works on one lane at a time); matches in other lanes
 * are counted and left. A replacement that would leave a label empty or on more than one line is not made (a
 * label must be valid, `labelProblem`), and neither is one that leaves the label as it is.
 */
import { labelProblem } from './edits';
import { replaceIn, type Match, type Query } from './search';

export interface ReplaceChange {
	match: Match;
	text: string;
}

export interface ReplacePlan {
	changes: ReplaceChange[];
	/** Matches in lanes other than the one being edited. */
	otherLanes: number;
	/** Matches whose replacement is not a valid label (empty, or more than one line). */
	invalid: number;
	/** The first reason, to show. */
	invalidWhy: string | null;
}

export function planReplace(matches: readonly Match[], q: Query, replacement: string, editItem: number | null): ReplacePlan {
	const plan: ReplacePlan = { changes: [], otherLanes: 0, invalid: 0, invalidWhy: null };
	for (const m of matches) {
		if (m.item !== editItem) {
			plan.otherLanes++;
			continue;
		}
		const text = replaceIn(m.label, q, replacement);
		if (text === null || text === m.label) continue;
		const problem = labelProblem(text);
		if (problem) {
			plan.invalid++;
			plan.invalidWhy ??= problem;
			continue;
		}
		plan.changes.push({ match: m, text });
	}
	return plan;
}

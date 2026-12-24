/**
 * What the editing tools of the toolbar do, and when they cannot (design 13 §8, W86). Each says whether it is on and, in
 * its tooltip, what it will do or why it is dimmed: a tool that cannot act is dimmed with the reason, never hidden, so a
 * person can see what exists and what it needs. Pure, so the sentences and the rules are tested without a window.
 */

export type LaneKind = 'interval' | 'point' | null;

/** The selected label or landmark. `empty` is what the schema calls an unlabeled interval in its lane ("silence"). */
export interface Selection {
	item: number;
	lane: string;
	kind: 'interval' | 'point';
	label: string;
	empty?: string;
	/** How many labels are selected, when it is a run of more than one (design 18, T5). */
	run?: number;
}

export interface ToolbarState {
	editMode: boolean;
	/** The kind of the lane being edited, null when none is. */
	editKind: LaneKind;
	/** Its number, and its name. */
	editLane: number | null;
	editLaneName: string | null;
	selection: Selection | null;
}

export interface Tool {
	enabled: boolean;
	title: string;
}

/** What the selection is, in the words of the delete question: `the label "a" of words`, `the silence stretch of words`. */
export function describeSelection(s: Selection): string {
	if (s.kind === 'point') return `the landmark "${s.label}" of ${s.lane}`;
	if (s.label.trim() === '') return `the ${s.empty ?? 'unlabeled'} stretch of ${s.lane}`;
	return `the label "${s.label}" of ${s.lane}`;
}

/** A run is selected: what acts on one label does not act on it, and says so. */
const runOf = (s: Selection | null): number => (s && s.run && s.run > 1 ? s.run : 0);
const oneLabel = (n: number, verb: string): Tool => ({ enabled: false, title: `${n} labels selected. Click one label to ${verb}.` });

const needsEdit = (verb: string): Tool => ({ enabled: false, title: `Click Edit to ${verb}` });

export function insertTool(s: ToolbarState): Tool {
	if (!s.editMode) return needsEdit('insert');
	if (s.editKind === null) return { enabled: false, title: 'Click a lane name, then place the cursor (Insert)' };
	return {
		enabled: true,
		title: s.editKind === 'point' ? `Insert a landmark at the cursor, in ${s.editLaneName} (Insert)` : `Cut the interval at the cursor, in ${s.editLaneName} (Insert)`
	};
}

export function mergeTool(s: ToolbarState): Tool {
	if (!s.editMode) return needsEdit('merge intervals');
	if (s.editKind !== 'interval') return { enabled: false, title: 'Merge needs an interval lane. Click a lane name.' };
	if (s.selection === null || s.selection.kind !== 'interval') return { enabled: false, title: 'Select an interval to merge it with the next (Ctrl+J)' };
	if (s.selection.item !== s.editLane) return { enabled: false, title: `The selection is in ${s.selection.lane}. Click that lane's name.` };
	if (runOf(s.selection)) return { enabled: true, title: `Merge ${runOf(s.selection)} labels of ${s.selection.lane} into one (Ctrl+J). You confirm first.` };
	return { enabled: true, title: `Merge ${describeSelection(s.selection)} with the next (Ctrl+J)` };
}

/** A tool that acts on the selection, in the lane being edited. */
function onSelection(s: ToolbarState, verb: string, key: string, does: (sel: Selection) => string): Tool {
	if (!s.editMode) return needsEdit(verb);
	if (s.selection === null) return { enabled: false, title: `Select an item to ${verb} it (${key})` };
	if (s.selection.item !== s.editLane) return { enabled: false, title: `The selection is in ${s.selection.lane}. Click that lane's name.` };
	if (runOf(s.selection)) return oneLabel(runOf(s.selection), `${verb} it`);
	return { enabled: true, title: does(s.selection) };
}

export function deleteTool(s: ToolbarState): Tool {
	return onSelection(s, 'delete', 'Delete', (sel) => `Delete ${describeSelection(sel)} (Delete). You confirm first.`);
}

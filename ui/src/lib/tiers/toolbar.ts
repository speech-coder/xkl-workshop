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
	/** The label of what was copied, or null when nothing was. */
	clipLabel: string | null;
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
const oneLabel = (n: number, verb: string): Tool => ({ enabled: false, title: `${n} labels are selected: ${verb} acts on one. Click one label first (Escape gives up the run)` });

const needsEdit = (verb: string): Tool => ({ enabled: false, title: `Switch to Edit mode to ${verb}` });

/** Change the label of the selected interval or landmark, in the Properties dialog (F2); the cursor stays where it is. */
export function labelTool(s: ToolbarState): Tool {
	if (!s.editMode) return needsEdit('change a label');
	if (s.selection === null) return { enabled: false, title: 'Select an interval or a landmark first, then change its label (F2)' };
	if (runOf(s.selection)) return oneLabel(runOf(s.selection), 'changing a label');
	return { enabled: true, title: `Change the label of ${describeSelection(s.selection)} (F2)` };
}

export function insertTool(s: ToolbarState): Tool {
	if (!s.editMode) return needsEdit('insert');
	if (s.editKind === null) return { enabled: false, title: 'Click the name of a lane to edit it first, then put the cursor where the insertion goes (Insert)' };
	return {
		enabled: true,
		title: s.editKind === 'point' ? `Insert a landmark at the cursor, in ${s.editLaneName} (Insert)` : `Insert a boundary: cut the interval under the cursor in two, in ${s.editLaneName} (Insert)`
	};
}

export function mergeTool(s: ToolbarState): Tool {
	if (!s.editMode) return needsEdit('merge intervals');
	if (s.editKind !== 'interval') return { enabled: false, title: 'Merge is for interval lanes: click the name of one to edit it first' };
	if (s.selection === null || s.selection.kind !== 'interval') return { enabled: false, title: 'Select an interval first, then merge it with the one after it (Ctrl+J)' };
	if (s.selection.item !== s.editLane) return { enabled: false, title: `The selection is in ${s.selection.lane}: click that lane's name to edit it first` };
	if (runOf(s.selection)) return { enabled: true, title: `Merge the ${runOf(s.selection)} selected labels of ${s.selection.lane} into one (Ctrl+J): you are asked first` };
	return { enabled: true, title: `Merge ${describeSelection(s.selection)} with the one after it (Ctrl+J)` };
}

/** A tool that acts on the selection, in the lane being edited. */
function onSelection(s: ToolbarState, verb: string, key: string, does: (sel: Selection) => string): Tool {
	if (!s.editMode) return needsEdit(verb);
	if (s.selection === null) return { enabled: false, title: `Select a label or a landmark first, then ${verb} it (${key})` };
	if (s.selection.item !== s.editLane) return { enabled: false, title: `The selection is in ${s.selection.lane}: click that lane's name to edit it first` };
	if (runOf(s.selection)) return oneLabel(runOf(s.selection), verb);
	return { enabled: true, title: does(s.selection) };
}

export function cutTool(s: ToolbarState): Tool {
	return onSelection(s, 'cut', 'Ctrl+X', (sel) => `Cut ${describeSelection(sel)}: ${sel.kind === 'point' ? 'copied and deleted' : 'copied and cleared (the interval stays, with no label)'} (Ctrl+X)`);
}

export function deleteTool(s: ToolbarState): Tool {
	return onSelection(s, 'delete', 'Delete', (sel) => `Delete ${describeSelection(sel)} (Delete): you are asked first`);
}

/** Copy works in View mode too, and from any lane. */
export function copyTool(s: ToolbarState): Tool {
	if (s.selection === null) return { enabled: false, title: 'Select a label or a landmark first, then copy it (Ctrl+C)' };
	if (runOf(s.selection)) return oneLabel(runOf(s.selection), 'copying');
	return { enabled: true, title: `Copy ${describeSelection(s.selection)} (Ctrl+C)` };
}

export function pasteTool(s: ToolbarState): Tool {
	if (!s.editMode) return needsEdit('paste');
	if (s.clipLabel === null) return { enabled: false, title: 'Nothing copied yet' };
	if (runOf(s.selection)) return oneLabel(runOf(s.selection), 'pasting');
	return { enabled: true, title: `Paste "${s.clipLabel}" (Ctrl+V): a landmark at the cursor; an interval into the selected one` };
}

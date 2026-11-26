/**
 * The editing tools as a state machine (design 18, step T1). Pure data and pure functions; no page state, no DOM, no UI.
 *
 * The state of a card is (mode, tool): the mode is View or Edit (design 16); in Edit mode exactly one TOOL is chosen, and the tool
 * says what a gesture means. `gesture()` is that meaning, as a table: a tool, what was hit, and what was done to it, give an
 * INTENT. An intent is plain serializable data (a name and where), not an event and not a call: the page applies it, and so can
 * anything else that can build one (design 18 E7a: a script or an agent goes through the same function a pointer does).
 *
 * Nothing here is wired yet. Step T2 puts the palette in the toolbar, T3 and T4 give Insert, Delete and Select their gestures.
 */
import type { Tool, ToolbarState } from './toolbar';

/** The three tools, in the order the palette shows them (design 18 Q4, amended: Adjust was folded into Select): the safe one first, the destructive one last. */
export const TOOL_IDS = ['select', 'insert', 'delete'] as const;
export type ToolId = (typeof TOOL_IDS)[number];

/** What a new card in Edit mode starts with, and what every reset returns to: it changes nothing by itself. */
export const DEFAULT_TOOL: ToolId = 'select';

/** The tool, or null in View mode, where there are no tools. */
export type ToolOrView = ToolId | null;

/**
 * What a gesture hit.
 *  - `interval`: inside an interval of the edited lane (an interval lane is tiled, so there is no empty space in it).
 *  - `landmark`: on a landmark of the edited lane.
 *  - `boundary`: on the boundary between two intervals of the edited lane.
 *  - `gap`: in a landmark lane, where there is no landmark.
 *  - `waveform`: the signal: the waveform, the spectrogram, the energy and the pitch. That is where a boundary is judged, so in the
 *    Insert tool a click there works on the lane being edited, as a click in that lane does.
 *  - `otherLane`: any lane that is not the one being edited (W60: a tool never edits another lane).
 */
export const TARGETS = ['interval', 'landmark', 'boundary', 'gap', 'waveform', 'otherLane'] as const;
export type Target = (typeof TARGETS)[number];

/** What was done. `enter` is the keyboard's click: apply the tool at the cursor. */
export const GESTURES = ['click', 'drag', 'doubleClick', 'enter', 'escape'] as const;
export type GestureKind = (typeof GESTURES)[number];

/** Where it happened: plain data, so an intent can be kept, sent and replayed. Every field but the target is optional. */
export interface Hit {
	target: Target;
	/** The lane's name, its number on the page, and the file's number of the item hit (the interval, or the one after a boundary). */
	lane?: string;
	item?: number;
	index?: number;
	/** The sample under the pointer (or the cursor, for `enter`). */
	sample?: number;
	/** The sample a drag began at, when `sample` is where it ended. */
	from?: number;
}

export const INTENT_NAMES = [
	'none',
	/** The cursor goes there; nothing is changed. */
	'moveCursor',
	'select',
	/** A contiguous run of items in the edited lane (design 18 Q7). */
	'selectRun',
	'clearSelection',
	/** The region (`w` and `e`) is set to the span; nothing is changed. */
	'setRegion',
	/** Cut the interval at the sample, or add a landmark there. */
	'insertAt',
	/** Make an interval of the dragged span in this lane. */
	'insertSpan',
	/** The Annotate dialog on the dragged span (W117). */
	'annotateSpan',
	/** The Annotate dialog for a landmark (W117 Q5). */
	'annotateLandmark',
	/** Move the boundary or landmark that was pressed. */
	'moveItem',
	'editLabel',
	/** The dialog of an item's name, type and time. */
	'openProperties',
	/** The delete question, naming both neighbours of a boundary. */
	'askDelete',
	/** Choose a tool (`tool`). */
	'setTool'
] as const;
export type IntentName = (typeof INTENT_NAMES)[number];

export interface Intent {
	do: IntentName;
	hit: Hit | null;
	/** For `setTool`. */
	tool?: ToolId;
}

const NONE: Intent = { do: 'none', hit: null };

/** The intents that can change the annotation, or open the dialog that does. All the others only move the cursor or the selection. */
const CHANGES = new Set<IntentName>(['insertAt', 'insertSpan', 'annotateSpan', 'annotateLandmark', 'moveItem', 'editLabel', 'openProperties', 'askDelete']);
export const changesAnnotation = (i: Intent): boolean => CHANGES.has(i.do);

type Row = Partial<Record<Target, IntentName>>;
type Table = Record<GestureKind, Row>;

const ITEMS: Target[] = ['interval', 'landmark', 'boundary'];
const LANE: Target[] = ['interval', 'landmark', 'boundary', 'gap'];
const row = (targets: Target[], name: IntentName, rest: Row = {}): Row => {
	const r: Row = {};
	for (const t of targets) r[t] = name;
	return { ...r, ...rest };
};

/**
 * What each gesture means, per tool (design 18 E4). A cell that is not here means `none`. The one rule that holds in every tool is
 * checked by a test: a click on another lane only moves the cursor, and so does one on the signal, except in Insert, which cuts or adds
 * in the lane being edited there (the cursor goes there too), so the spectrum can always be looked at.
 */
const TABLE: Record<ToolId | 'view', Table> = {
	// View mode: what a reader can do. Nothing here changes the annotation (a test holds that).
	view: {
		click: { ...row(ITEMS, 'select'), gap: 'moveCursor', waveform: 'moveCursor', otherLane: 'moveCursor' },
		drag: { waveform: 'setRegion' },
		doubleClick: {},
		enter: row(ITEMS, 'select', { gap: 'moveCursor' }),
		escape: {}
	},
	select: {
		click: { ...row(ITEMS, 'select'), gap: 'moveCursor', waveform: 'moveCursor', otherLane: 'moveCursor' },
		// Handles are on every boundary and landmark of the lane: pressing on one and dragging moves it. A drag over an interval or empty
		// lane space is the range (T5).
		drag: { ...row(LANE, 'selectRun'), boundary: 'moveItem', landmark: 'moveItem', waveform: 'setRegion' },
		// a boundary has no label of its own: the properties are an interval's or a landmark's
		doubleClick: { interval: 'openProperties', landmark: 'openProperties' },
		enter: { interval: 'openProperties', landmark: 'openProperties', boundary: 'select', gap: 'moveCursor' },
		escape: {} // clearSelection, set below
	},
	insert: {
		// On a boundary or a landmark there is already something: the cursor goes there, nothing is made.
		click: { interval: 'insertAt', gap: 'insertAt', boundary: 'moveCursor', landmark: 'moveCursor', waveform: 'insertAt', otherLane: 'moveCursor' },
		drag: { interval: 'insertSpan', gap: 'insertSpan', waveform: 'annotateSpan' },
		// The first click of a double-click has already inserted (on the lane or on the signal), so a double-click means nothing more.
		doubleClick: {},
		enter: { interval: 'insertAt', gap: 'insertAt', boundary: 'moveCursor', landmark: 'moveCursor' },
		escape: {}
	},
	delete: {
		click: { ...row(ITEMS, 'askDelete'), gap: 'moveCursor', waveform: 'moveCursor', otherLane: 'moveCursor' },
		drag: { waveform: 'setRegion' },
		// The click already asked; a double-click would only ask twice.
		doubleClick: {},
		enter: row(ITEMS, 'askDelete'),
		escape: {}
	}
};

/**
 * What a gesture means under a tool (null: View mode). The hit is carried into the intent as it is, so the page has where it was.
 * Escape needs no target: in Select it clears the selection, in every other tool it goes back to Select, and in View mode it does nothing.
 */
export function gesture(tool: ToolOrView, kind: GestureKind, hit: Hit | null): Intent {
	if (kind === 'escape') {
		if (tool === null) return NONE;
		return tool === 'select' ? { do: 'clearSelection', hit: null } : { do: 'setTool', hit: null, tool: DEFAULT_TOOL };
	}
	if (hit === null) return NONE;
	const name = TABLE[tool ?? 'view'][kind][hit.target];
	return name === undefined || name === 'none' ? NONE : { do: name, hit };
}

/**
 * What an intent needs to be applied, or null when it has it. Every intent is applied or refused with a reason, so one that was built
 * by hand (a script, an agent) and lacks its place is refused here, before the page sees it, and is never half done.
 */
export function intentProblem(i: Intent): string | null {
	const need = (...fields: (keyof Hit)[]): string | null => {
		const missing = fields.filter((f) => i.hit === null || i.hit[f] === undefined);
		return missing.length === 0 ? null : `${i.do} needs ${missing.join(', ')}`;
	};
	switch (i.do) {
		case 'none':
		case 'clearSelection':
			return null;
		case 'setTool':
			return i.tool === undefined || !TOOL_IDS.includes(i.tool) ? 'setTool needs a tool' : null;
		case 'moveCursor':
		case 'annotateLandmark':
			return need('sample');
		case 'setRegion':
		case 'annotateSpan':
			return need('from', 'sample');
		case 'insertAt':
			return need('lane', 'sample');
		case 'insertSpan':
		case 'selectRun':
			return need('lane', 'from', 'sample');
		case 'moveItem':
			return need('lane', 'item', 'index', 'sample');
		case 'select':
		case 'editLabel':
		case 'openProperties':
		case 'askDelete':
			return need('lane', 'item', 'index');
	}
}

/** Why a tool cannot be chosen now, or null when it can. Tools are dimmed only for reasons that hold for every tool, never because of another tool. */
export function toolProblem(s: ToolbarState, tool: ToolId): string | null {
	if (!s.editMode) return 'Switch to Edit mode to use the editing tools';
	if (tool === 'select') return null;
	if (s.editKind === null) return 'Click the name of a lane to edit it first';
	return null;
}

const WHAT: Record<ToolId, string> = {
	select: 'Select: click a label or landmark; drag a boundary or landmark to move it; double-click or right-click a label, a boundary or a landmark, or press Enter on the selected one, to change its label and times',
	insert: 'Insert: click in the lane or on the signal to cut an interval or add a landmark; drag across an unlabelled stretch of the lane to make an interval',
	delete: 'Delete: click a label, a boundary or a landmark in the lane being edited; you are asked first, and Undo puts it back'
};

/** The tool's button: on or dimmed, and its tooltip, which says what it does or why it cannot be chosen. */
export function toolButton(s: ToolbarState, tool: ToolId): Tool {
	const why = toolProblem(s, tool);
	if (why !== null) return { enabled: false, title: why };
	// Insert says what a click will do in the lane being edited, which is the one thing a newcomer cannot guess
	if (tool === 'insert' && s.editLaneName !== null)
		return { enabled: true, title: `Insert: click in ${s.editLaneName}, or on the waveform or spectrogram, to ${s.editKind === 'point' ? 'add a landmark there' : 'cut the interval there in two'}; the Insert key does it at the cursor` };
	return { enabled: true, title: WHAT[tool] };
}

/**
 * The tools whose gestures are built. The palette shows all of them, so that the order and the keys are settled, but a tool that has no
 * gestures yet is dimmed with the step that gives it some (design 18 E7), rather than offered and doing nothing. Each of T3, T4 and T5
 * adds its tool here.
 */
export const BUILT_TOOLS: readonly ToolId[] = ['select', 'insert', 'delete'];
const ARRIVES: Record<ToolId, string> = { select: '', insert: '', delete: '' };

/** The button of the palette: `toolButton`, and for a tool not built yet, dimmed with the reason. */
export function paletteButton(s: ToolbarState, tool: ToolId): Tool {
	if (!BUILT_TOOLS.includes(tool)) return { enabled: false, title: `${tool[0].toUpperCase()}${tool.slice(1)}: not built yet (design 18, step ${ARRIVES[tool]})` };
	return toolButton(s, tool);
}

/** Why the tool of a card goes back to the default. */
export type ToolReset = 'leaveEdit' | 'laneChanged';

/** Every reset is to Select, which changes nothing by a click on its own. A tool is not remembered between sessions. */
export const resetTool = (_why: ToolReset): ToolId => DEFAULT_TOOL;

/**
 * Choosing a tool: the new tool, or the reason it cannot be chosen (the tool stays as it was). Changing tool is not an edit: it is not
 * undone and it does not make anything unsaved.
 */
export function chooseTool(s: ToolbarState, wanted: ToolId): { tool: ToolId } | { problem: string } {
	const problem = toolProblem(s, wanted);
	return problem === null ? { tool: wanted } : { problem };
}

/**
 * The tool a card has after the page changed under it: the same, unless it can no longer be chosen (the lane was left, or Edit mode),
 * then Select. This is only for a lane that VANISHED. Choosing another lane is a reset (`resetTool('laneChanged')`, design 18 E3), and
 * the page must use that, or a tool would follow the person into a lane they had not chosen it for.
 */
export function settleTool(s: ToolbarState, current: ToolId): ToolId {
	return toolProblem(s, current) === null ? current : DEFAULT_TOOL;
}

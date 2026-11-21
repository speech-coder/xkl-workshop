import { describe, expect, it } from 'vitest';
import type { ToolbarState } from './toolbar';
import { BUILT_TOOLS, paletteButton, changesAnnotation, chooseTool, DEFAULT_TOOL, gesture, GESTURES, INTENT_NAMES, intentProblem, resetTool, settleTool, TARGETS, TOOL_IDS, toolButton, type GestureKind, type Hit, type Intent, type Target, type ToolId, type ToolOrView } from './tools';

const hit = (target: Target): Hit => ({ target, lane: 'words', item: 1, index: 4, sample: 1000 });
const state = (over: Partial<ToolbarState> = {}): ToolbarState => ({ editMode: true, editKind: 'interval', editLane: 1, editLaneName: 'words', selection: null, clipLabel: null, ...over });
const names = (tool: ToolOrView, kind: GestureKind) => Object.fromEntries(TARGETS.map((t) => [t, gesture(tool, kind, hit(t)).do]));
const ALL: ToolOrView[] = [null, ...TOOL_IDS];

describe('the table is complete and written down once', () => {
	it('answers every tool (and View mode) for every gesture on every target, with a named intent', () => {
		for (const tool of ALL)
			for (const kind of GESTURES)
				for (const target of TARGETS) {
					const i = gesture(tool, kind, hit(target));
					expect(i.do, `${tool} ${kind} ${target}`).toBeTypeOf('string');
					// an intent is plain data: it survives a round trip through JSON unchanged
					expect(JSON.parse(JSON.stringify(i))).toEqual(i);
				}
	});
	it('carries where it happened into the intent, as it was', () => {
		expect(gesture('insert', 'click', hit('interval'))).toEqual({ do: 'insertAt', hit: hit('interval') });
	});
	it('has the four tools in the order of design 18, Select first and the default', () => {
		expect([...TOOL_IDS]).toEqual(['select', 'insert', 'adjust', 'delete']);
		expect(DEFAULT_TOOL).toBe('select');
	});
});

// The whole table, cell by cell, in the order of TARGETS: interval, landmark, boundary, gap, waveform, otherLane. A cell that is
// changed, dropped or forgotten in tools.ts fails here, because a missing cell reads as `none` and `none` is written out below.
const ab: Record<string, string> = { n: 'none', m: 'moveCursor', s: 'select', r: 'selectRun', c: 'clearSelection', g: 'setRegion', i: 'insertAt', I: 'insertSpan', a: 'annotateSpan', l: 'annotateLandmark', v: 'moveItem', e: 'editLabel', p: 'openProperties', d: 'askDelete' };
const MATRIX: Record<string, Record<Exclude<GestureKind, 'escape'>, string>> = {
	view: { click: 'sssmmm', drag: 'nnnngn', doubleClick: 'nnnnnn', enter: 'sssmnn' },
	select: { click: 'sssmmm', drag: 'rrrrgn', doubleClick: 'eennnn', enter: 'sssmnn' },
	insert: { click: 'immimm', drag: 'InnIan', doubleClick: 'nnnnln', enter: 'imminn' },
	adjust: { click: 'sssmmm', drag: 'nvvngn', doubleClick: 'ppnnnn', enter: 'ppnnnn' },
	delete: { click: 'dddmmm', drag: 'nnnngn', doubleClick: 'nnnnnn', enter: 'dddnnn' }
};
describe('the whole table, cell by cell', () => {
	it('is exactly this, for View mode and for each tool (escape has no target: it is tested below)', () => {
		for (const [tool, rows] of Object.entries(MATRIX))
			for (const kind of GESTURES.filter((k) => k !== 'escape'))
				expect(TARGETS.map((t) => gesture(tool === 'view' ? null : (tool as ToolId), kind, hit(t)).do), `${tool} ${kind}`).toEqual([...rows[kind as Exclude<GestureKind, 'escape'>]].map((c) => ab[c]));
	});
});

describe('the gestures of each tool (design 18 E4)', () => {
	it('Select: a click selects an item and moves the cursor elsewhere; a drag selects a run in the lane, or sets the region on the waveform', () => {
		expect(names('select', 'click')).toEqual({ interval: 'select', landmark: 'select', boundary: 'select', gap: 'moveCursor', waveform: 'moveCursor', otherLane: 'moveCursor' });
		expect(names('select', 'drag')).toEqual({ interval: 'selectRun', landmark: 'selectRun', boundary: 'selectRun', gap: 'selectRun', waveform: 'setRegion', otherLane: 'none' });
		expect(names('select', 'doubleClick')).toMatchObject({ interval: 'editLabel', landmark: 'editLabel', boundary: 'none', waveform: 'none' });
	});
	it('Insert: a click in the lane inserts, on the waveform it only moves the cursor; a drag on the waveform is the Annotate dialog (W117)', () => {
		expect(names('insert', 'click')).toEqual({ interval: 'insertAt', landmark: 'moveCursor', boundary: 'moveCursor', gap: 'insertAt', waveform: 'moveCursor', otherLane: 'moveCursor' });
		expect(names('insert', 'drag')).toMatchObject({ interval: 'insertSpan', gap: 'insertSpan', waveform: 'annotateSpan', boundary: 'none' });
		expect(names('insert', 'doubleClick')).toMatchObject({ waveform: 'annotateLandmark', interval: 'none', gap: 'none' });
	});
	it('Insert: a double-click in the lane means nothing more, because its first click already inserted', () => {
		for (const t of TARGETS.filter((t) => t !== 'waveform')) expect(gesture('insert', 'doubleClick', hit(t)).do).toBe('none');
	});
	it('Adjust: drag moves a boundary or a landmark, and only those; double-click opens the properties', () => {
		expect(names('adjust', 'drag')).toEqual({ interval: 'none', landmark: 'moveItem', boundary: 'moveItem', gap: 'none', waveform: 'setRegion', otherLane: 'none' });
		expect(names('adjust', 'doubleClick')).toMatchObject({ interval: 'openProperties', landmark: 'openProperties', boundary: 'none' }); // a boundary has no label of its own
	});
	it('Delete: a click asks, a double-click does not ask a second time, and nothing is dragged', () => {
		expect(names('delete', 'click')).toMatchObject({ interval: 'askDelete', landmark: 'askDelete', boundary: 'askDelete', waveform: 'moveCursor' });
		for (const t of TARGETS) expect(gesture('delete', 'doubleClick', hit(t)).do).toBe('none');
		expect(names('delete', 'drag')).toMatchObject({ interval: 'none', boundary: 'none', waveform: 'setRegion' });
	});
	it('Enter is the click of the keyboard: the tool applied at the cursor', () => {
		expect(gesture('select', 'enter', hit('interval')).do).toBe('select');
		expect(gesture('insert', 'enter', hit('interval')).do).toBe('insertAt');
		expect(gesture('adjust', 'enter', hit('interval')).do).toBe('openProperties');
		expect(gesture('delete', 'enter', hit('landmark')).do).toBe('askDelete');
	});
	it('Escape clears the selection in Select, goes back to Select from any other tool, and does nothing in View mode', () => {
		expect(gesture('select', 'escape', null)).toEqual({ do: 'clearSelection', hit: null });
		for (const t of ['insert', 'adjust', 'delete'] as ToolId[]) expect(gesture(t, 'escape', null)).toEqual({ do: 'setTool', hit: null, tool: 'select' });
		expect(gesture(null, 'escape', null).do).toBe('none');
	});
	it('does nothing for a gesture with no place to apply to', () => {
		for (const t of ALL) for (const k of ['click', 'drag', 'doubleClick', 'enter'] as GestureKind[]) expect(gesture(t, k, null).do).toBe('none');
	});
});

describe('the rules that hold in every tool', () => {
	it('a click on the waveform, or on a lane that is not being edited, never changes anything and always moves the cursor (so the spectrum can be looked at)', () => {
		for (const tool of ALL)
			for (const target of ['waveform', 'otherLane'] as Target[]) {
				const i = gesture(tool, 'click', hit(target));
				expect(i.do, `${tool} ${target}`).toBe('moveCursor');
				expect(changesAnnotation(i)).toBe(false);
			}
	});
	it('nothing in View mode can change the annotation', () => {
		for (const kind of GESTURES) for (const target of TARGETS) expect(changesAnnotation(gesture(null, kind, hit(target))), `${kind} ${target}`).toBe(false);
	});
	it('only the tools that edit make an intent that changes something, and Select makes only the label dialog', () => {
		const changing = (tool: ToolId): Set<string> => {
			const out = new Set<string>();
			for (const kind of GESTURES) for (const target of TARGETS) { const i: Intent = gesture(tool, kind, hit(target)); if (changesAnnotation(i)) out.add(i.do); }
			return out;
		};
		expect([...changing('select')]).toEqual(['editLabel']);
		expect([...changing('delete')]).toEqual(['askDelete']);
		expect([...changing('adjust')].sort()).toEqual(['moveItem', 'openProperties']);
		expect([...changing('insert')].sort()).toEqual(['annotateLandmark', 'annotateSpan', 'insertAt', 'insertSpan']);
	});
	it('a drag in a lane other than the edited one does nothing', () => {
		for (const tool of ALL) expect(gesture(tool, 'drag', hit('otherLane')).do).toBe('none');
	});
});

describe('an intent that lacks its place is refused with the reason', () => {
	it('accepts what the table makes, from a hit that has its place', () => {
		const full: Hit = { target: 'boundary', lane: 'words', item: 1, index: 4, sample: 1000, from: 900 };
		for (const tool of ALL) for (const kind of GESTURES) for (const target of TARGETS) expect(intentProblem(gesture(tool, kind, { ...full, target })), `${tool} ${kind} ${target}`).toBeNull();
		expect(intentProblem(gesture('select', 'escape', null))).toBeNull();
		expect(intentProblem(gesture('insert', 'escape', null))).toBeNull();
	});
	it('refuses one built by hand without what it needs, and never accepts one with no place', () => {
		expect(intentProblem({ do: 'moveItem', hit: { target: 'boundary' } })).toBe('moveItem needs lane, item, index, sample');
		expect(intentProblem({ do: 'insertAt', hit: null })).toBe('insertAt needs lane, sample');
		expect(intentProblem({ do: 'insertSpan', hit: { target: 'interval', lane: 'words', sample: 5 } })).toBe('insertSpan needs from');
		expect(intentProblem({ do: 'setTool', hit: null })).toBe('setTool needs a tool');
		expect(intentProblem({ do: 'setTool', hit: null, tool: 'delete' })).toBeNull();
	});
	it('has a rule for every intent name (so a new one cannot be left unchecked)', () => {
		for (const name of INTENT_NAMES) expect(() => intentProblem({ do: name, hit: null, tool: 'select' }), name).not.toThrow();
	});
});

describe('choosing a tool', () => {
	it('is allowed in Edit mode, and Insert, Adjust and Delete need a lane being edited', () => {
		expect(TOOL_IDS.every((t) => toolButton(state(), t).enabled)).toBe(true);
		const none = state({ editKind: null, editLane: null, editLaneName: null });
		expect(toolButton(none, 'select').enabled).toBe(true);
		for (const t of ['insert', 'adjust', 'delete'] as ToolId[]) expect(toolButton(none, t)).toEqual({ enabled: false, title: 'Click the name of a lane to edit it first' });
	});
	it('is refused in View mode with the reason, for every tool', () => {
		for (const t of TOOL_IDS) {
			expect(toolButton(state({ editMode: false }), t)).toEqual({ enabled: false, title: 'Switch to Edit mode to use the editing tools' });
			expect(chooseTool(state({ editMode: false }), t)).toEqual({ problem: 'Switch to Edit mode to use the editing tools' });
		}
	});
	it('is never refused because of the tool already chosen: from any tool to any other', () => {
		for (const from of TOOL_IDS) for (const to of TOOL_IDS) expect(chooseTool(state(), to), `${from} to ${to}`).toEqual({ tool: to });
	});
	it('says what each tool does in its tooltip', () => {
		for (const t of TOOL_IDS) expect(toolButton(state(), t).title.toLowerCase().startsWith(t)).toBe(true);
	});
});

describe('resets', () => {
	it('leaving Edit mode, or changing lane, goes back to Select', () => {
		expect(resetTool('leaveEdit')).toBe('select');
		expect(resetTool('laneChanged')).toBe('select');
	});
	it('a tool that can no longer be chosen settles on Select, and one that can stays', () => {
		const none = state({ editKind: null, editLane: null, editLaneName: null });
		expect(settleTool(none, 'delete')).toBe('select');
		expect(settleTool(state({ editMode: false }), 'insert')).toBe('select');
		expect(settleTool(state(), 'adjust')).toBe('adjust');
		expect(settleTool(none, 'select')).toBe('select');
	});
});

describe('the palette before every tool is built', () => {
	const s = state();
	it('offers only the built tools, and says for the others which step builds them', () => {
		expect(BUILT_TOOLS).toContain('select');
		for (const t of TOOL_IDS) {
			const b = paletteButton(s, t);
			if (BUILT_TOOLS.includes(t)) expect(b).toEqual(toolButton(s, t));
			else expect(b).toEqual({ enabled: false, title: expect.stringMatching(/^[A-Z][a-z]+: not built yet \(design 18, step T\d[ab]?\)$/) });
		}
	});
	it('still gives a built tool the reason it cannot be chosen', () => {
		expect(paletteButton(state({ editMode: false }), 'select')).toEqual({ enabled: false, title: 'Switch to Edit mode to use the editing tools' });
	});
});

// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import { insertedPoints, liveIntervals } from '$lib/tiers/edits';
import { createTimeline } from '$lib/timeline/timeline';
import type { Track } from '$lib/tracks/tracks';
import { BUILT_TOOLS, TOOL_IDS, type ToolId } from '$lib/tiers/tools';
import { TOOL_KEYS } from '$lib/tiers/toolkeys';
import { BINDINGS } from '$lib/timeline/keys';

const RATE = 16000;
const word = { item: 1, name: 'word', intervals: [{ t0_s: 0, t1_s: 1, text: '' }, { t0_s: 1, t1_s: 10, text: 'she' }] };
const burst = { item: 2, name: 'burst', points: [] };
const SET = { source: 'r.annot.json', variant: 'v', revision: 1, sample_rate: RATE, schema_id: 's', xmax_s: 10, tiers: [word], point_tiers: [burst] };
vi.mock('$lib/api/client', async (orig) => ({
	...(await orig<typeof import('$lib/api/client')>()),
	listCorpus: async () => [],
	userSettings: async () => null,
	annotationSchemas: async () => ({ schemas: [], canCreate: true, problems: [] }),
	tiersFor: async () => ({ sets: [SET], skipped: [] })
}));

import { AppContext } from './app.svelte';
import { ViewController } from './controller.svelte';

let stop: () => void;
let view: ViewController;
const built = BUILT_TOOLS as ToolId[];
let was: ToolId[];

beforeEach(async () => {
	was = [...built];
	vi.stubGlobal('fetch', () => new Promise(() => {}));
	stop = $effect.root(() => {
		view = new ViewController(new AppContext());
	});
	flushSync();
	view.shown = new Set<Track>(['annotations']);
	view.selected = 'r.wav';
	await view.loadTiers('r.wav');
	view.laneWidth = 1000;
	view.timeline = createTimeline(RATE, 160000, 1000);
	flushSync();
});
afterEach(() => {
	built.splice(0, built.length, ...was);
	stop();
	vi.unstubAllGlobals();
});
const key = (code: string, extra: KeyboardEventInit = {}) => {
	const e = new KeyboardEvent('keydown', { code, key: code, cancelable: true, ...extra });
	view.onKeydown(e);
	flushSync();
	return e;
};
/** Make a tool that has no gestures yet choosable, to test the machinery that the later steps will use. */
const build = (...ids: ToolId[]) => {
	built.push(...ids);
	flushSync();
};

describe('the keys of the tools are the ones the list and the tooltips name', () => {
	const KEYS: Record<ToolId, keyof typeof TOOL_KEYS> = { select: 'toolSelect', insert: 'toolInsert', adjust: 'toolAdjust', delete: 'toolDelete' };
	it('is each key in TOOL_KEYS and in the `?` list, doing what it says in the dispatcher (the list of keys has no dispatch of its own for these)', () => {
		build('insert', 'adjust', 'delete');
		view.setEditMode(true);
		const shown = BINDINGS.map((b) => b.display).join(' | ');
		for (const id of [...TOOL_IDS].reverse()) {
			const k = TOOL_KEYS[KEYS[id]];
			expect(k).toMatch(/^Alt\+[A-Z]$/);
			expect(shown, k).toContain(k);
			view.activeTool = id === 'select' ? 'insert' : 'select';
			key(`Key${k.slice(-1)}`, { altKey: true });
			expect(view.currentTool, k).toBe(id);
		}
	});
});

describe('the tool of a card', () => {
	it('is Select, and the palette has the four tools, only the built ones choosable', () => {
		view.setEditMode(true);
		flushSync();
		expect(view.currentTool).toBe('select');
		expect(Object.keys(view.palette)).toEqual(['select', 'insert', 'adjust', 'delete']);
		expect(view.palette.select.enabled).toBe(true);
		expect(view.palette.insert.enabled).toBe(true);
		for (const id of ['adjust', 'delete'] as ToolId[]) expect(view.palette[id].enabled).toBe(true);
	});

	it('refuses a tool that is not built, says why in the status line, and stays where it was', () => {
		view.setEditMode(true);
		built.splice(built.indexOf('adjust'), 1); // every tool is built now: take one away to see what a tool that is not does
		flushSync();
		view.selectTool('adjust');
		expect(view.currentTool).toBe('select');
		expect(view.saveNote?.text).toMatch(/Adjust: not built yet/);
	});

	it('changes with a click or the Alt keys, by the key and not the character it types', () => {
		build('insert', 'adjust', 'delete');
		view.setEditMode(true);
		view.selectTool('adjust');
		expect(view.currentTool).toBe('adjust');
		expect(key('KeyI', { altKey: true, key: 'ˆ' }).defaultPrevented).toBe(true);
		expect(view.currentTool).toBe('insert');
		key('KeyD', { altKey: true });
		expect(view.currentTool).toBe('delete');
		key('KeyS', { altKey: true });
		expect(view.currentTool).toBe('select');
		key('KeyA', { altKey: true });
		expect(view.currentTool).toBe('adjust');
	});

	it('is changed by no Alt key when viewing, and not by Alt with Shift or Ctrl', () => {
		build('insert');
		key('KeyI', { altKey: true });
		expect(view.activeTool).toBe('select');
		view.setEditMode(true);
		key('KeyI', { altKey: true, shiftKey: true });
		key('KeyI', { altKey: true, ctrlKey: true });
		expect(view.currentTool).toBe('select');
	});

	it('goes back to Select with Escape, and Escape in Select does nothing to the tool', () => {
		build('insert');
		view.setEditMode(true);
		view.selectTool('insert');
		expect(key('Escape').defaultPrevented).toBe(true);
		expect(view.currentTool).toBe('select');
		expect(key('Escape').defaultPrevented).toBe(false);
	});

	it('goes back to Select when Edit mode is left, and a new Edit mode starts on Select', () => {
		build('insert');
		view.setEditMode(true);
		view.selectTool('insert');
		view.setEditMode(false);
		expect(view.activeTool).toBe('select');
		view.setEditMode(true);
		expect(view.currentTool).toBe('select');
	});

	it('goes back to Select when another lane is chosen, whichever way, and stays when the same one is', () => {
		build('insert', 'adjust');
		view.setEditMode(true);
		flushSync();
		const here = view.editLane!;
		const other = here === 1 ? 2 : 1;
		view.selectTool('adjust');
		view.chooseEditLane(here);
		expect(view.currentTool).toBe('adjust');
		view.chooseEditLane(other);
		expect(view.currentTool).toBe('select');
		view.selectTool('insert');
		view.editLaneRaw = here; // the other ways in (a selected landmark, a lane just added) set it directly
		expect(view.currentTool).toBe('select');
	});

	it('is not changed by a save', async () => {
		build('adjust');
		view.setEditMode(true);
		view.selectTool('adjust');
		await view.loadTiers('r.wav');
		flushSync();
		expect(view.currentTool).toBe('adjust');
	});

	it('does not replace a failure that is being shown, with the reason a tool is dimmed', () => {
		view.setEditMode(true);
		view.saveNote = { text: 'Not saved: the disk is full', failed: true };
		key('KeyI', { altKey: true });
		expect(view.saveNote).toEqual({ text: 'Not saved: the disk is full', failed: true });
	});

	it('stays when the lane being edited is chosen again, even before any was chosen (the first is then the one)', () => {
		build('insert');
		view.setEditMode(true);
		view.editLaneRaw = null; // no lane chosen explicitly: the first is the one being edited
		flushSync();
		view.selectTool('insert');
		view.editLaneRaw = view.editLane;
		expect(view.currentTool).toBe('insert');
	});

	it('is not an edit: it is not undone, and it makes nothing unsaved', () => {
		build('insert');
		view.setEditMode(true);
		view.selectTool('insert');
		expect(view.dirty).toBe(false);
		expect(view.edits.undone.length).toBe(0);
	});
});

describe('the Insert tool (design 18)', () => {
	const rate = RATE;
	const intervals = () => liveIntervals(view.edits, 'r.annot.json', SET_FILE).length;
	const SET_FILE = { item: 1, name: 'word', intervals: [{ t0_s: 0, t1_s: 1, text: '' }, { t0_s: 1, t1_s: 10, text: 'she' }] } as never;
	/** A click on a lane's track: the stack's own handler, with a track that is 1000 px wide at 160 samples a pixel. */
	const laneClick = (tier: string | null, x: number, detail = 1) => {
		const root = document.createElement('div');
		if (tier) root.setAttribute('data-tier', tier);
		const track = document.createElement('div');
		track.setAttribute('data-timeline', '');
		track.getBoundingClientRect = () => ({ left: 0, width: 1000 }) as DOMRect;
		root.append(track);
		document.body.append(root);
		const e = new MouseEvent('click', { clientX: x, detail, bubbles: true });
		Object.defineProperty(e, 'target', { value: track });
		view.onLaneClick(e);
		root.remove();
		flushSync();
	};
	const toLane = (item: number) => {
		view.setEditMode(true);
		view.chooseEditLane(item);
		flushSync();
	};

	it('cuts the interval under the pointer in an interval lane, at the pointer', () => {
		toLane(1);
		view.selectTool('insert');
		expect(view.insertClicks).toBe(true);
		view.insertAtClick(2 * rate);
		expect(view.cursorSample).toBe(2 * rate);
		expect(intervals()).toBe(3);
		expect(view.dirty).toBe(true);
		expect(view.editingId).not.toBeNull(); // the new piece is named at once
	});

	it('does nothing when the tool is not Insert', () => {
		toLane(1);
		view.insertAtClick(2 * rate);
		expect(intervals()).toBe(2);
		expect(view.dirty).toBe(false);
	});

	it('adds a landmark where a click in the empty space of the edited landmark lane is', () => {
		toLane(2);
		view.selectTool('insert');
		laneClick('burst', 200); // 200 px = 32000 samples = 2 s
		expect(view.cursorSample).toBe(2 * rate);
		expect(insertedPoints(view.edits, 'r.annot.json', 2).map((p) => p.t)).toEqual([2]);
	});

	it('does not insert in an interval lane away from its intervals (the buttons take those clicks), only moves the cursor', () => {
		toLane(1);
		view.selectTool('insert');
		laneClick('word', 200);
		expect(view.cursorSample).toBe(2 * rate);
		expect(view.dirty).toBe(false);
	});

	it('leaves the cursor and the edits alone while a name is being typed, and a save is under way', () => {
		toLane(1);
		view.selectTool('insert');
		view.insertAtClick(2 * rate);
		const at = view.cursorSample;
		const n = view.edits.undone.length;
		view.insertAtClick(5 * rate); // the name of the first cut is open
		expect(view.cursorSample).toBe(at);
		expect(view.edits.undone.length).toBe(n);
		view.editingId = null;
		view.saving = true;
		view.insertAtClick(6 * rate);
		expect(view.cursorSample).toBe(at);
		expect(view.edits.undone.length).toBe(n);
	});

	it('does not repeat while Enter is held', () => {
		toLane(2);
		view.selectTool('insert');
		view.seek(3 * rate);
		key('Enter');
		const e = new KeyboardEvent('keydown', { key: 'Enter', code: 'Enter', cancelable: true, repeat: true });
		view.onKeydown(e);
		expect(e.defaultPrevented).toBe(false);
	});

	it('does not insert on the second click of a double-click', () => {
		toLane(2);
		view.selectTool('insert');
		laneClick('burst', 200, 2);
		expect(insertedPoints(view.edits, 'r.annot.json', 2)).toEqual([]);
		expect(view.dirty).toBe(false);
	});

	it('only moves the cursor on the waveform and on a lane that is not the one being edited, whatever the tool', () => {
		toLane(2);
		view.selectTool('insert');
		laneClick(null, 300);
		expect(view.cursorSample).toBe(300 * 160);
		expect(view.dirty).toBe(false);
		laneClick('word', 400);
		expect(view.cursorSample).toBe(400 * 160);
		expect(view.dirty).toBe(false);
		expect(insertedPoints(view.edits, 'r.annot.json', 2)).toEqual([]);
	});

	it('only moves the cursor when the tool is Select, in the landmark lane too', () => {
		toLane(2);
		laneClick('burst', 200);
		expect(view.cursorSample).toBe(2 * rate);
		expect(view.dirty).toBe(false);
	});

	it('inserts at the cursor with Enter in the Insert tool, and Enter is left alone in Select and on a control', () => {
		toLane(2);
		view.seek(3 * rate);
		expect(key('Enter').defaultPrevented).toBe(false);
		expect(view.dirty).toBe(false);
		view.selectTool('insert');
		const btn = document.createElement('button');
		const onButton = new KeyboardEvent('keydown', { key: 'Enter', code: 'Enter', cancelable: true });
		Object.defineProperty(onButton, 'target', { value: btn });
		view.onKeydown(onButton);
		expect(onButton.defaultPrevented).toBe(false);
		expect(view.dirty).toBe(false);
		expect(key('Enter').defaultPrevented).toBe(true);
		expect(insertedPoints(view.edits, 'r.annot.json', 2).map((p) => p.t)).toEqual([3]);
	});

	it('goes on working as one step to undo, like the Insert key', () => {
		toLane(1);
		view.selectTool('insert');
		view.insertAtClick(2 * rate);
		const before = view.edits.undone.length;
		expect(before).toBeGreaterThan(0);
		view.undoLabel(false);
		expect(intervals()).toBe(2);
	});
});

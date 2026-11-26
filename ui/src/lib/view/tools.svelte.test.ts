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
	const KEYS: Record<ToolId, keyof typeof TOOL_KEYS> = { select: 'toolSelect', insert: 'toolInsert', delete: 'toolDelete' };
	it('is each key in TOOL_KEYS and in the `?` list, doing what it says in the dispatcher (the list of keys has no dispatch of its own for these)', () => {
		build('insert', 'delete');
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
	it('is Select, and the palette has the three tools, only the built ones choosable', () => {
		view.setEditMode(true);
		flushSync();
		expect(view.currentTool).toBe('select');
		expect(Object.keys(view.palette)).toEqual(['select', 'insert', 'delete']);
		expect(view.palette.select.enabled).toBe(true);
		expect(view.palette.insert.enabled).toBe(true);
		expect(view.palette.delete.enabled).toBe(true);
	});

	it('refuses a tool that is not built, says why in the status line, and stays where it was', () => {
		view.setEditMode(true);
		built.splice(built.indexOf('delete'), 1); // every tool is built now: take one away to see what a tool that is not does
		flushSync();
		view.selectTool('delete');
		expect(view.currentTool).toBe('select');
		expect(view.saveNote?.text).toMatch(/Delete: not built yet/);
	});

	it('changes with a click or the Alt keys, by the key and not the character it types', () => {
		build('insert', 'delete');
		view.setEditMode(true);
		view.selectTool('delete');
		expect(view.currentTool).toBe('delete');
		expect(key('KeyI', { altKey: true, key: 'ˆ' }).defaultPrevented).toBe(true);
		expect(view.currentTool).toBe('insert');
		key('KeyD', { altKey: true });
		expect(view.currentTool).toBe('delete');
		key('KeyS', { altKey: true });
		expect(view.currentTool).toBe('select');
		key('KeyA', { altKey: true }); // Adjust is gone: its key does nothing
		expect(view.currentTool).toBe('select');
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
		build('insert');
		view.setEditMode(true);
		flushSync();
		const here = view.editLane!;
		const other = here === 1 ? 2 : 1;
		view.selectTool('insert');
		view.chooseEditLane(here);
		expect(view.currentTool).toBe('insert');
		view.chooseEditLane(other);
		expect(view.currentTool).toBe('select');
		view.selectTool('insert');
		view.editLaneRaw = here; // the other ways in (a selected landmark, a lane just added) set it directly
		expect(view.currentTool).toBe('select');
	});

	it('is not changed by a save', async () => {
		build('insert');
		view.setEditMode(true);
		view.selectTool('insert');
		await view.loadTiers('r.wav');
		flushSync();
		expect(view.currentTool).toBe('insert');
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
	const laneClick = (tier: string | null, x: number, detail = 1, signal = false) => {
		const root = document.createElement('div');
		if (tier) root.setAttribute('data-tier', tier);
		const track = document.createElement('div');
		track.setAttribute('data-timeline', '');
		if (signal) track.setAttribute('data-signal', '');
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

	it('makes an interval of a span dragged in an unlabelled stretch: two cuts, one step, named at once', () => {
		toLane(1);
		view.selectTool('insert');
		view.insertSpan(0.7 * rate, 0.2 * rate); // dragged right to left: the same span
		const mid = liveIntervals(view.edits, 'r.annot.json', word).find((x) => Math.abs(x.t0 - 0.2) < 1e-6);
		expect(mid && Math.abs(mid.t1 - 0.7) < 1e-6).toBe(true);
		expect(liveIntervals(view.edits, 'r.annot.json', word)).toHaveLength(4);
		expect(view.editingId).not.toBeNull();
		expect(view.edits.undone).toHaveLength(1);
	});

	it('gives the whole span up, both cuts, when its name is not typed (Escape)', () => {
		toLane(1);
		view.selectTool('insert');
		view.insertSpan(0.2 * rate, 0.7 * rate);
		view.cancelIntervalName();
		expect(liveIntervals(view.edits, 'r.annot.json', word)).toHaveLength(2);
		expect(view.dirty).toBe(false);
	});

	it('gives up a span that starts at the start of its stretch, whose first piece is not a new one', () => {
		toLane(1);
		view.selectTool('insert');
		view.insertSpan(0, 0.5 * rate);
		expect(liveIntervals(view.edits, 'r.annot.json', word)).toHaveLength(3);
		view.cancelIntervalName();
		expect(liveIntervals(view.edits, 'r.annot.json', word)).toHaveLength(2);
		expect(view.dirty).toBe(false);
	});

	it('refuses a span over a label or across a boundary, and says why, changing nothing', () => {
		toLane(1);
		view.selectTool('insert');
		view.insertSpan(2 * rate, 3 * rate);
		expect(view.saveNote?.text).toMatch(/^Not cut: .*already labelled "she"/);
		view.insertSpan(0.5 * rate, 3 * rate);
		expect(view.saveNote?.text).toMatch(/^Not cut: .*crosses the boundary/);
		expect(view.dirty).toBe(false);
	});

	it('makes no span unless the tool is Insert', () => {
		toLane(1);
		view.insertSpan(0.2 * rate, 0.7 * rate);
		expect(view.dirty).toBe(false);
	});

	it('changes what is already there in the Properties dialog (F2, the toolbar Label), not in a popup', () => {
		toLane(1);
		view.selectedRef = { item: 1, id: 'r.annot.json:1:2' };
		view.editSelected();
		expect(view.properties?.subject.lane).toBe('word');
		expect(view.editingId).toBeNull();
		view.closeProperties();
		view.requestEdit(1, 'r.annot.json:1:2');
		expect(view.properties?.id).toBe('r.annot.json:1:2');
		expect(view.editingId).toBeNull();
	});

	it('More… in the popup keeps the label typed and opens the Properties dialog on what was just made', () => {
		toLane(1);
		view.selectTool('insert');
		view.insertAtClick(2 * rate);
		const id = view.editingId!;
		const index = Number(id.split(':').pop());
		view.popupMore('mid', { kind: 'interval', item: 1, id, index: 0, bound: null, fresh: true });
		expect(view.editingId).toBeNull();
		expect(view.properties?.id).toBe(id);
		expect(liveIntervals(view.edits, 'r.annot.json', word).some((x) => x.text === 'mid')).toBe(true);
		expect(view.edits.undone).toHaveLength(1); // the cut and its name are one step
		expect(index).toBeLessThan(0);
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

	it('works on the signal (waveform, spectrogram, energy, pitch) as a click in the interval lane being edited does: it cuts there', () => {
		toLane(1);
		view.selectTool('insert');
		laneClick(null, 200, 1, true);
		expect(view.cursorSample).toBe(2 * rate);
		expect(intervals()).toBe(3);
		expect(view.selectedRef).toEqual({ item: 1, id: 'r.annot.json:1:-1' }); // the new piece is the one selected (its name box needs a page)
	});

	it('works on the signal as a click in the landmark lane being edited does: it adds a landmark there', () => {
		toLane(2);
		view.selectTool('insert');
		laneClick(null, 200, 1, true);
		expect(insertedPoints(view.edits, 'r.annot.json', 2).map((p) => p.t)).toEqual([2]);
	});

	it('does not insert on the second click of a double-click on the signal, and the double-click opens no landmark dialog in an interval lane', () => {
		toLane(1);
		view.selectTool('insert');
		laneClick(null, 200, 1, true);
		laneClick(null, 200, 2, true);
		expect(intervals()).toBe(3);
		view.editingId = null;
		const track = document.createElement('div');
		view.doubleClickWave({ clientX: 250, target: document.createElement('canvas') } as unknown as MouseEvent, track);
		expect(view.annotate).toBeNull();
	});

	it('does not insert on the click that ends a drag across the signal', () => {
		toLane(1);
		view.selectTool('insert');
		view.notePress({ clientX: 100 } as PointerEvent);
		laneClick(null, 200, 1, true);
		expect(view.cursorSample).toBe(2 * rate);
		expect(intervals()).toBe(2);
		view.notePress({ clientX: 198 } as PointerEvent); // a press and release within a few pixels is a click
		laneClick(null, 200, 1, true);
		expect(intervals()).toBe(3);
		view.editingId = null;
		view.notePress({ clientX: 10 } as PointerEvent);
		laneClick(null, 5, 1, true); // that press has been used: a click with none of its own is a click
		laneClick(null, 700, 1, true);
		expect(intervals()).toBe(4);
	});

	it('only moves the cursor on the signal in the other tools', () => {
		toLane(1);
		for (const t of ['select', 'delete'] as const) {
			view.selectTool(t);
			laneClick(null, 200, 1, true);
			expect(view.cursorSample).toBe(2 * rate);
			expect(intervals()).toBe(2);
			expect(view.dirty).toBe(false);
		}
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

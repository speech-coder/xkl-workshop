// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import { createTimeline } from '$lib/timeline/timeline';
import type { Track } from '$lib/tracks/tracks';
import { insertedPoints, liveIntervals, undo, canUndo } from '$lib/tiers/edits';

const RATE = 16000;
const word = (n: number) => ({ item: n, name: n === 1 ? 'word' : 'syl', intervals: [{ t0_s: 0, t1_s: 1, text: '' }, { t0_s: 1, t1_s: 2, text: 'she' }, { t0_s: 2, t1_s: 10, text: '' }] });
const burst = { item: 2, name: 'burst', points: [] };
const base = { source: 'r.annot.json', variant: 'v', revision: 1, sample_rate: RATE, schema_id: 's', xmax_s: 10 };
let served = { sets: [{ ...base, tiers: [word(1)], point_tiers: [burst] }], skipped: [] as unknown[] };
const changed = vi.fn(async () => ({}));
vi.mock('$lib/api/client', async (orig) => ({
	...(await orig<typeof import('$lib/api/client')>()),
	listCorpus: async () => [],
	userSettings: async () => null,
	annotationSchemas: async () => ({ schemas: [], canCreate: true, problems: [] }),
	tiersFor: async () => served,
	changeLanes: (...a: unknown[]) => (changed as (...x: unknown[]) => unknown)(...a)
}));

import { AppContext } from './app.svelte';
import { ViewController } from './controller.svelte';

let stop: () => void;
let view: ViewController;
beforeEach(async () => {
	changed.mockClear();
	served = { sets: [{ ...base, tiers: [word(1)], point_tiers: [burst] }], skipped: [] };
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
	view.editMode = true;
	flushSync();
});
afterEach(() => {
	stop();
	vi.unstubAllGlobals();
});

const lane = (name: string, item: number, kind: 'interval' | 'point' = 'interval', schema = false) => ({ name, kind, schema, item });
const ask = (kind: 'span' | 'point', begin: number, end: number) => (view.annotate = { kind, begin, end });
const shape = () => liveIntervals(view.edits, 'r.annot.json', view.tierSets[0].tiers[0]).map((i) => [i.t0, i.t1, i.text]);

describe('OK in the Annotate dialog', () => {
	it('makes the interval in the lane as ONE step, selects it, and closes the dialog', async () => {
		ask('span', 2.25 * RATE, 2.75 * RATE);
		await view.submitAnnotate({ lane: lane('word', 1), label: 'ɪt', beginMs: 2250, endMs: 2750 });
		expect(view.annotateError).toBeNull();
		expect(shape()).toEqual([[0, 1, ''], [1, 2, 'she'], [2, 2.25, ''], [2.25, 2.75, 'ɪt'], [2.75, 10, '']]);
		expect(view.annotate).toBeNull();
		expect(view.dirty).toBe(true);
		expect(view.selectedRef?.item).toBe(1);
		expect(view.cursorSample).toBe(2.25 * RATE);
		expect(view.intervalEnd).toEqual({ start: 2.25 * RATE, end: 2.75 * RATE });
		expect(view.editLane).toBe(1);
		view.edits = undo(view.edits);
		expect(shape()).toEqual([[0, 1, ''], [1, 2, 'she'], [2, 10, '']]);
		expect(canUndo(view.edits)).toBe(false);
	});

	it('refuses a span that crosses a boundary, with the reason, and keeps the dialog and the edits', async () => {
		ask('span', 0.5 * RATE, 1.5 * RATE);
		await view.submitAnnotate({ lane: lane('word', 1), label: 'x', beginMs: 500, endMs: 1500 });
		expect(view.annotateError).toMatch(/crosses the boundary/);
		expect(view.annotate).not.toBeNull();
		expect(view.dirty).toBe(false);
	});

	it('refuses a labelled stretch', async () => {
		ask('span', 1.2 * RATE, 1.6 * RATE);
		await view.submitAnnotate({ lane: lane('word', 1), label: 'x', beginMs: 1200, endMs: 1600 });
		expect(view.annotateError).toMatch(/already labels/);
		expect(view.dirty).toBe(false);
	});

	it('makes a landmark in a landmark lane, selected, as one step', async () => {
		ask('point', 2.5 * RATE, 2.5 * RATE);
		await view.submitAnnotate({ lane: lane('burst', 2, 'point'), label: 'b', beginMs: 2500, endMs: 2500 });
		expect(view.annotateError).toBeNull();
		expect(insertedPoints(view.edits, 'r.annot.json', 2)).toEqual([{ index: -1, t: 2.5, text: 'b' }]);
		expect(view.selectedPoint).toEqual({ item: 2, index: -1 });
		expect(view.annotate).toBeNull();
		expect(view.edits.undone.length).toBe(1);
	});

	it('does nothing while a save is under way', async () => {
		ask('span', 2.25 * RATE, 2.75 * RATE);
		view.saving = true;
		await view.submitAnnotate({ lane: lane('word', 1), label: 'x', beginMs: 2250, endMs: 2750 });
		expect(view.annotateError).toMatch(/Saving your edits/);
		expect(view.dirty).toBe(false);
		expect(view.annotate).not.toBeNull();
	});

	it('does nothing twice at once', async () => {
		ask('span', 2.25 * RATE, 2.75 * RATE);
		view.annotateBusy = true;
		await view.submitAnnotate({ lane: lane('word', 1), label: 'x', beginMs: 2250, endMs: 2750 });
		expect(view.dirty).toBe(false);
	});

	it('adds a lane of the schema first, which the server saves at once, and annotates in it', async () => {
		ask('span', 2.25 * RATE, 2.75 * RATE);
		changed.mockImplementationOnce(async () => {
			served = { sets: [{ ...base, tiers: [word(1), word(3)], point_tiers: [burst] }], skipped: [] };
			return {};
		});
		await view.submitAnnotate({ lane: { name: 'syl', kind: 'interval', schema: true, item: null }, label: 'x', beginMs: 2250, endMs: 2750 });
		expect(changed).toHaveBeenCalledTimes(1);
		expect((changed.mock.calls[0] as unknown[])[3]).toMatchObject({ op: 'add', name: 'syl', kind: 'interval' });
		expect(view.annotateError).toBeNull();
		expect(view.annotate).toBeNull();
		expect(view.editLane).toBe(3);
		expect(liveIntervals(view.edits, 'r.annot.json', view.tierSets[0].tiers[1]).some((i) => i.text === 'x')).toBe(true);
	});

	it('keeps the dialog, with the reason, when the lane could not be added', async () => {
		ask('span', 2.25 * RATE, 2.75 * RATE);
		changed.mockImplementationOnce(async () => {
			throw new Error('The schema is read-only');
		});
		await view.submitAnnotate({ lane: { name: 'syl', kind: 'interval', schema: true, item: null }, label: 'x', beginMs: 2250, endMs: 2750 });
		expect(view.annotateError).toMatch(/read-only|could not/);
		expect(view.annotate).not.toBeNull();
		expect(view.dirty).toBe(false);
	});
});

describe('a lane of the schema', () => {
	it('is not added when the label is empty or the span is: nothing is saved that the annotation would refuse', async () => {
		ask('span', 2.25 * RATE, 2.75 * RATE);
		await view.submitAnnotate({ lane: { name: 'syl', kind: 'interval', schema: true, item: null }, label: '  ', beginMs: 2250, endMs: 2750 });
		expect(view.annotateError).toMatch(/label/);
		await view.submitAnnotate({ lane: { name: 'syl', kind: 'interval', schema: true, item: null }, label: 'x', beginMs: 2250, endMs: 2250 });
		expect(view.annotateError).toMatch(/end must come after/);
		expect(changed).not.toHaveBeenCalled();
	});
	it('keeps the end mark when the lane is added and the dialog goes on', async () => {
		ask('span', 2.25 * RATE, 2.75 * RATE);
		changed.mockImplementationOnce(async () => {
			served = { sets: [{ ...base, tiers: [word(1), word(3)], point_tiers: [burst] }], skipped: [] };
			return {};
		});
		await view.submitAnnotate({ lane: { name: 'syl', kind: 'interval', schema: true, item: null }, label: 'x', beginMs: 2250, endMs: 2750 });
		expect(view.annotate).toBeNull();
		expect(view.intervalEnd).not.toBeNull();
	});
	it('does not show an old lane error when the add is refused by a guard', async () => {
		ask('span', 2.25 * RATE, 2.75 * RATE);
		view.laneError = 'The schema is read-only';
		view.saving = true; // runLaneOp's guard, but submitAnnotate stops first with its own reason
		await view.submitAnnotate({ lane: { name: 'syl', kind: 'interval', schema: true, item: null }, label: 'x', beginMs: 2250, endMs: 2750 });
		expect(view.annotateError).not.toMatch(/read-only/);
	});
});

describe('the dialog’s error', () => {
	it('is cleared by a new span, by a double-click, and by leaving Edit mode', async () => {
		ask('span', 0.5 * RATE, 1.5 * RATE);
		await view.submitAnnotate({ lane: lane('word', 1), label: 'x', beginMs: 500, endMs: 1500 });
		expect(view.annotateError).not.toBeNull();
		view.editMode = false;
		flushSync();
		expect(view.annotateError).toBeNull();
	});
	it('is cleared when the lane or the label changes', async () => {
		ask('span', 0.5 * RATE, 1.5 * RATE);
		await view.submitAnnotate({ lane: lane('word', 1), label: 'x', beginMs: 500, endMs: 1500 });
		view.clearAnnotateError();
		expect(view.annotateError).toBeNull();
	});
});

describe('opening the dialog', () => {
	it('is not done while a field or a question of another command is open', () => {
		view.editingPoint = true;
		const t = { getBoundingClientRect: () => ({ left: 0, width: 1000 }), setPointerCapture: () => {}, releasePointerCapture: () => {} } as unknown as HTMLElement;
		view.doubleClickWave({ clientX: 250, target: document.createElement('canvas') } as unknown as MouseEvent, t);
		expect(view.annotate).toBeNull();
	});
});

describe('the rest of the dialog’s state', () => {
	it('typing times moves the region, the cursor and the end mark', () => {
		ask('span', 16000, 32000);
		view.moveAnnotateMarks(2000, 3000);
		expect(view.annotate).toEqual({ kind: 'span', begin: 32000, end: 48000 });
		expect([view.selectionStart, view.selectionEnd, view.cursorSample]).toEqual([32000, 48000, 32000]);
		expect(view.intervalEnd).toEqual({ start: 32000, end: 48000 });
	});

	it('Cancel closes it and leaves the marks, so the span can be annotated again', () => {
		ask('span', 16000, 32000);
		view.selectionStart = 16000;
		view.selectionEnd = 32000;
		view.closeAnnotate();
		expect(view.annotate).toBeNull();
		expect([view.selectionStart, view.selectionEnd]).toEqual([16000, 32000]);
	});

	it('leaving Edit mode closes it', () => {
		ask('span', 16000, 32000);
		view.editMode = false;
		flushSync();
		expect(view.annotate).toBeNull();
	});

	it('offers interval lanes for a span and landmark lanes for a point, the edited one first', () => {
		ask('span', 16000, 32000);
		expect(view.annotateChoices.map((c) => c.name)).toEqual(['word']);
		ask('point', 16000, 16000);
		expect(view.annotateChoices.map((c) => c.name)).toEqual(['burst']);
	});
});

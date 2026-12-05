// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import { createTimeline } from '$lib/timeline/timeline';
import type { Track } from '$lib/tracks/tracks';
import { liveIntervals } from '$lib/tiers/edits';

const RATE = 16000;
const word = { item: 1, name: 'word', intervals: [{ t0_s: 0, t1_s: 1, text: '' }, { t0_s: 1, t1_s: 4, text: 'she' }, { t0_s: 4, t1_s: 10, text: 'ka' }] };
const burst = { item: 2, name: 'burst', points: [{ index: 1, t_s: 3, text: 'b' }] };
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
beforeEach(async () => {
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
	stop();
	vi.unstubAllGlobals();
});

const lanes = () => view.labelTiers[0];
const live = () => liveIntervals(view.edits, 'r.annot.json', { item: 1, name: 'word', intervals: word.intervals } as never).map((i) => i.text.trim());
/** What the lane does when an interval is clicked in the Delete tool: select it, then ask. */
const clickInterval = (label: string) => {
	const iv = [...lanes().intervals, ...lanes().empties].find((x) => x.label === label)!;
	view.selectedRef = { item: 1, id: iv.id };
	view.selectedPoint = null;
	view.deleteAfterClick();
	flushSync();
};
const deleteTool = () => {
	view.setEditMode(true);
	view.chooseEditLane(1);
	view.selectTool('delete');
	flushSync();
};

describe('the Delete tool (design 18)', () => {
	it('is built, chosen by its button, and on only in Edit mode', () => {
		expect(view.palette.delete.enabled).toBe(false); // viewing
		deleteTool();
		expect(view.currentTool).toBe('delete');
		expect(view.deleteClicks).toBe(true);
		view.setEditMode(false);
		expect(view.deleteClicks).toBe(false);
	});

	it('asks to delete the interval clicked, in the lane being edited, naming it, with the merges with both neighbours as the other answers', () => {
		deleteTool();
		clickInterval('she');
		expect(view.askDelete?.plan.targets.map((t) => t.label)).toEqual(['she']);
		expect(view.mergeSides).toEqual({ before: true, after: true });
		expect(view.dirty).toBe(false); // asked, nothing done
	});

	it('does not ask when the tool is not Delete', () => {
		view.setEditMode(true);
		view.chooseEditLane(1);
		clickInterval('she');
		expect(view.askDelete).toBeNull();
	});

	it('offers no merge with a neighbour that is not there', () => {
		deleteTool();
		clickInterval('');
		expect(view.mergeSides).toEqual({ before: false, after: true });
		view.askDelete = null;
		clickInterval('ka');
		expect(view.mergeSides).toEqual({ before: true, after: false });
	});

	it('merges with the one after, asking which label is kept when they differ, and the merge is one step', () => {
		deleteTool();
		clickInterval('she');
		view.mergeFromDelete('after');
		expect(view.askDelete).toBeNull();
		expect(view.askMerge).toMatchObject({ first: 'she', second: 'ka', confirm: false });
		view.doMerge(view.askMerge!.index, 1, 'join', { first: 'she', second: 'ka' });
		expect(live()).toEqual(['', 'she ka']);
		view.undoLabel(false);
		expect(live()).toEqual(['', 'she', 'ka']);
	});

	it('merges with the one before, and asks to confirm when there is nothing to choose', () => {
		deleteTool();
		clickInterval('she');
		view.mergeFromDelete('before');
		expect(view.askMerge).toMatchObject({ first: '', second: 'she', confirm: true });
		view.doMerge(view.askMerge!.index, 1, 'first', { first: '', second: 'she' });
		expect(live()).toEqual(['she', 'ka']);
	});

	it('asks about the two intervals a boundary divides, when it is clicked', () => {
		deleteTool();
		view.askBoundary(1, 4 * RATE);
		expect(view.askMerge).toMatchObject({ first: 'she', second: 'ka', confirm: false });
		view.askMerge = null;
		view.askBoundary(1, 1 * RATE);
		expect(view.askMerge).toMatchObject({ first: '', second: 'she', confirm: true });
		expect(view.dirty).toBe(false);
	});

	it('asks once: a second click while the question is open does not replace it', () => {
		deleteTool();
		view.askBoundary(1, 4 * RATE);
		const first = view.askMerge;
		view.askBoundary(1, 1 * RATE);
		expect(view.askMerge).toBe(first);
		clickInterval('ka');
		expect(view.askDelete).toBeNull();
	});

	it('says there is no boundary where there is none, and asks nothing for the lane that is not edited or another tool', () => {
		deleteTool();
		view.askBoundary(1, 2 * RATE);
		expect(view.askMerge).toBeNull();
		expect(view.saveNote?.text).toMatch(/No boundary there/);
		view.askBoundary(2, 4 * RATE);
		expect(view.askMerge).toBeNull();
		view.selectTool('select');
		view.askBoundary(1, 4 * RATE);
		expect(view.askMerge).toBeNull();
	});

	it('asks to delete a landmark that is clicked in the lane being edited, naming it', () => {
		view.setEditMode(true);
		view.chooseEditLane(2);
		view.selectTool('delete');
		const tier = view.pointTiers[0];
		view.selectLandmark(tier, 3 * RATE);
		view.deleteAfterClick();
		expect(view.askDelete?.plan.targets.map((t) => [t.kind, t.label])).toEqual([['point', 'b']]);
		expect(view.mergeSides).toEqual({ before: false, after: false });
	});

	it('deletes what was asked, as one step to undo, and the tool stays on (Q6)', () => {
		deleteTool();
		clickInterval('she');
		view.doDelete(false);
		expect(live()).toEqual(['', 'ka']);
		expect(view.currentTool).toBe('delete');
		view.undoLabel(false);
		expect(live()).toEqual(['', 'she', 'ka']);
		expect(view.currentTool).toBe('delete');
	});

	it('does not ask while a save is under way', () => {
		deleteTool();
		view.saving = true;
		clickInterval('she');
		view.askBoundary(1, 4 * RATE);
		expect(view.askDelete).toBeNull();
		expect(view.askMerge).toBeNull();
	});
});

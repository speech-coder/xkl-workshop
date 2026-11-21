// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import { createTimeline } from '$lib/timeline/timeline';
import type { Track } from '$lib/tracks/tracks';
import { liveIntervals } from '$lib/tiers/edits';

const RATE = 16000;
const word = { item: 1, name: 'word', intervals: [{ t0_s: 0, t1_s: 1, text: '' }, { t0_s: 1, t1_s: 4, text: 'she' }, { t0_s: 4, t1_s: 10, text: 'ka' }] };
const syl = { item: 3, name: 'syl', intervals: [{ t0_s: 0, t1_s: 1, text: '' }, { t0_s: 1, t1_s: 4, text: 'sh' }, { t0_s: 4, t1_s: 10, text: 'a' }] };
const burst = { item: 2, name: 'burst', points: [{ index: 1, t_s: 3, text: 'b' }, { index: 2, t_s: 6, text: 'c' }] };
const SET = { source: 'r.annot.json', variant: 'v', revision: 1, sample_rate: RATE, schema_id: 's', xmax_s: 10, tiers: [word, syl], point_tiers: [burst] };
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


import { insertedPoints } from '$lib/tiers/edits';

const lane = () => view.labelTiers[0];
const live = () => liveIntervals(view.edits, 'r.annot.json', { item: 1, name: 'word', intervals: word.intervals } as never).map((i) => [Math.round(i.t0 * 1000) / 1000, Math.round(i.t1 * 1000) / 1000, i.text.trim()]);
const points = () => view.pointTiers[0].points.map((p) => [p.index, p.t_s, p.text]);
const key = (k: string, extra: KeyboardEventInit = {}) => {
	const e = new KeyboardEvent('keydown', { key: k, code: k, cancelable: true, ...extra });
	view.onKeydown(e);
	flushSync();
	return e;
};
const adjust = (item = 1) => {
	view.setEditMode(true);
	view.chooseEditLane(item);
	view.selectTool('adjust');
	flushSync();
};
/** What a click on a label does: select it. */
const pick = (label: string) => {
	const iv = [...lane().intervals, ...lane().empties].find((x) => x.label === label)!;
	view.selectedRef = { item: 1, id: iv.id };
	view.selectedPoint = null;
	flushSync();
};
const values = (over: Partial<{ label: string; beginMs: number; endMs: number }> = {}) => ({ label: 'she', beginMs: 1000, endMs: 4000, ...over });

describe('the Adjust tool (design 18): the properties of a label', () => {
	it('is built, and on only in Edit mode', () => {
		expect(view.palette.adjust.enabled).toBe(false);
		adjust();
		expect(view.adjustClicks).toBe(true);
		view.setEditMode(false);
		expect(view.adjustClicks).toBe(false);
	});

	it('opens for the selected label with its label, its edges and the room each has', () => {
		adjust();
		pick('she');
		view.openProperties();
		const s = view.properties!.subject;
		expect([s.kind, s.lane, s.label, s.begin, s.end]).toEqual(['interval', 'word', 'she', 1 * RATE, 4 * RATE]);
		expect(s.beginRoom).toEqual({ lo: 1, hi: 4 * RATE - 1 });
		expect(s.endRoom).toEqual({ lo: 1 * RATE + 1, hi: 10 * RATE - 1 });
	});

	it('has no room for the start of the lane or the end of the recording', () => {
		adjust();
		pick('');
		view.openProperties();
		expect(view.properties!.subject.beginRoom).toBeNull();
		view.closeProperties();
		pick('ka');
		view.openProperties();
		expect(view.properties!.subject.endRoom).toBeNull();
	});

	it('changes the label, as one step', () => {
		adjust();
		pick('she');
		view.openProperties();
		view.commitProperties(values({ label: 'sha' }));
		expect(view.properties).toBeNull();
		expect(live()).toEqual([[0, 1, ''], [1, 4, 'sha'], [4, 10, 'ka']]);
		view.undoLabel(false);
		expect(live()).toEqual([[0, 1, ''], [1, 4, 'she'], [4, 10, 'ka']]);
	});

	it('moves an edge, in this lane only, and the label with it, as one step', () => {
		adjust();
		pick('she');
		view.openProperties();
		view.commitProperties(values({ label: 'sha', beginMs: 1500, endMs: 3000 }));
		expect(live()).toEqual([[0, 1.5, ''], [1.5, 3, 'sha'], [3, 10, 'ka']]);
		expect(view.edits.undone.length).toBe(1);
		view.undoLabel(false);
		expect(live()).toEqual([[0, 1, ''], [1, 4, 'she'], [4, 10, 'ka']]);
	});

	it('moves an edge in the lane being edited only, even where another lane has a boundary at the same instant', () => {
		adjust();
		view.linksFor = (item: number, bound: number) => (item === 1 && bound === 1 ? [{ item: 3, bound: 1 }] : []);
		pick('she');
		view.openProperties();
		view.commitProperties(values({ beginMs: 1500 }));
		const other = liveIntervals(view.edits, 'r.annot.json', { item: 3, name: 'syl', intervals: syl.intervals } as never).map((i) => i.t0);
		expect(other).toEqual([0, 1, 4]); // the other lane's boundary is where it was
		expect(live()[1][0]).toBe(1.5);
	});

	it('asks the page again for the room when OK is pressed: what it was opened on may have changed under it', () => {
		adjust();
		pick('she');
		view.openProperties();
		expect(view.properties!.subject.beginRoom!.hi).toBe(4 * RATE - 1); // so a begin of 3 s was fine when it opened
		view.moveTierBoundary(1, 2, 2 * RATE, true, false); // the end of the label is now at 2 s
		flushSync();
		view.commitProperties(values({ beginMs: 3000, endMs: 2000 }));
		expect(view.propertiesError).toMatch(/Begin must be between/);
		expect(view.properties).not.toBeNull();
		expect(live()).toEqual([[0, 1, ''], [1, 2, 'she'], [2, 10, 'ka']]);
	});

	it('says so, and applies nothing, when the label is gone by the time OK is pressed', () => {
		adjust();
		pick('she');
		view.openProperties();
		view.properties = { ...view.properties!, id: 'nope' };
		view.commitProperties(values({ label: 'sha', beginMs: 1500 }));
		expect(view.propertiesError).toMatch(/no longer there/);
		expect(view.dirty).toBe(false);
	});

	it('moves the end mark of the selected label with its edges', () => {
		adjust();
		pick('she');
		view.openProperties();
		view.commitProperties(values({ beginMs: 1500, endMs: 3000 }));
		expect(view.intervalEnd).toEqual({ start: 1.5 * RATE, end: 3 * RATE });
	});

	it('opens for the label that was double-clicked, not for another that was selected before', () => {
		adjust();
		pick('ka');
		const iv = lane().intervals.find((x) => x.label === 'she')!;
		view.selectedRef = { item: 1, id: iv.id };
		view.selectedPoint = null;
		view.openProperties();
		expect(view.properties!.subject.label).toBe('she');
	});

	it('refuses a time outside the room, with the reason, keeps the dialog and changes nothing', () => {
		adjust();
		pick('she');
		view.openProperties();
		view.commitProperties(values({ endMs: 11000 }));
		expect(view.propertiesError).toMatch(/End must be between/);
		expect(view.properties).not.toBeNull();
		expect(view.dirty).toBe(false);
		view.commitProperties(values({ beginMs: 5000 }));
		expect(view.propertiesError).toMatch(/Begin must be between|must end after/);
		expect(view.dirty).toBe(false);
	});

	it('closes with no step when nothing was changed', () => {
		adjust();
		pick('she');
		view.openProperties();
		view.commitProperties(values());
		expect(view.properties).toBeNull();
		expect(view.dirty).toBe(false);
		expect(view.edits.undone.length).toBe(0);
	});

	it('waits while a save is under way', () => {
		adjust();
		pick('she');
		view.openProperties();
		view.saving = true;
		view.commitProperties(values({ label: 'sha' }));
		expect(view.propertiesError).toMatch(/being saved/);
		expect(view.dirty).toBe(false);
	});

	it('opens for nothing that is not selected in the lane being edited, and says so', () => {
		adjust();
		view.selectedRef = null;
		view.selectedPoint = null;
		view.openProperties();
		expect(view.properties).toBeNull();
		expect(view.saveNote?.text).toMatch(/Click a label or a landmark/);
	});

	it('opens with Enter in the Adjust tool, and Enter in Insert still inserts', () => {
		adjust();
		pick('she');
		expect(key('Enter').defaultPrevented).toBe(true);
		expect(view.properties).not.toBeNull();
		view.closeProperties();
		view.selectTool('insert');
		view.seek(2 * RATE);
		key('Enter');
		expect(view.properties).toBeNull();
		expect(view.dirty).toBe(true);
	});
});

describe('the Adjust tool: a landmark', () => {
	const select = (sample: number) => {
		view.selectLandmark(view.pointTiers[0], sample);
		flushSync();
	};

	it('has a handle for every landmark, each with the room it has', () => {
		adjust(2);
		const hs = view.landmarkHandles(view.pointTiers[0]);
		expect(hs.map((h) => [h.index, h.sample])).toEqual([[1, 3 * RATE], [2, 6 * RATE]]);
		expect(hs[0].lo).toBeLessThan(3 * RATE);
		expect(hs[0].hi).toBeGreaterThanOrEqual(3 * RATE);
		expect(hs[0].hi).toBeLessThan(hs[1].sample);
	});

	it('moves the landmark that is held, whichever it is, as one step', () => {
		adjust(2);
		view.moveLandmark(2, 2, 7 * RATE);
		expect(points()).toEqual([[1, 3, 'b'], [2, 7, 'c']]); // the other is where it was
		expect(view.edits.undone.length).toBe(1);
		view.undoLabel(false);
		expect(points()).toEqual([[1, 3, 'b'], [2, 6, 'c']]);
	});

	it('opens its properties: the label and the time, with its room', () => {
		adjust(2);
		select(6 * RATE);
		view.openProperties();
		const s = view.properties!.subject;
		expect([s.kind, s.lane, s.label, s.begin, s.end]).toEqual(['point', 'burst', 'c', 6 * RATE, null]);
		expect(s.beginRoom!.lo).toBeGreaterThan(3 * RATE);
	});

	it('changes the label and the time as one step, and refuses a time past its neighbour', () => {
		adjust(2);
		select(6 * RATE);
		view.openProperties();
		view.commitProperties({ label: 'c', beginMs: 2000, endMs: 0 });
		expect(view.propertiesError).toMatch(/Time must be between/);
		expect(view.dirty).toBe(false);
		view.commitProperties({ label: 'd', beginMs: 7000, endMs: 0 });
		expect(view.properties).toBeNull();
		expect(view.edits.undone.length).toBe(1);
		expect(view.dirty).toBe(true);
		view.undoLabel(false);
		expect(view.dirty).toBe(false);
	});

	it('an inserted landmark can be given properties too', () => {
		adjust(2);
		view.seek(8 * RATE);
		view.insertLandmark();
		flushSync();
		expect(insertedPoints(view.edits, 'r.annot.json', 2).length).toBe(1);
		view.editingPoint = false;
		view.justAdded = null;
		view.openProperties();
		expect(view.properties?.subject.kind).toBe('point');
		view.commitProperties({ label: 'x', beginMs: 8500, endMs: 0 });
		expect(insertedPoints(view.edits, 'r.annot.json', 2).map((p) => [p.t, p.text])).toEqual([[8.5, 'x']]);
	});
});

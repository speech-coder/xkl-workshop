// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import { createTimeline } from '$lib/timeline/timeline';
import type { Track } from '$lib/tracks/tracks';
import { liveIntervals } from '$lib/tiers/edits';

const RATE = 16000;
const word = { item: 1, name: 'word', intervals: [{ t0_s: 0, t1_s: 1, text: '' }, { t0_s: 1, t1_s: 4, text: 'she' }, { t0_s: 4, t1_s: 10, text: 'ka' }] };
const syl = { item: 3, name: 'syl', intervals: [{ t0_s: 0, t1_s: 1, text: '' }, { t0_s: 1, t1_s: 4, text: 'sh' }, { t0_s: 4, t1_s: 10, text: 'a' }] };
const whole = { item: 4, name: 'whole', intervals: [{ t0_s: 0, t1_s: 10, text: '' }] };
const long = { item: 5, name: 'long', intervals: [{ t0_s: 0, t1_s: 1, text: '' }, { t0_s: 1, t1_s: 2, text: 'a' }, { t0_s: 2, t1_s: 3, text: 'b' }, { t0_s: 3, t1_s: 4, text: 'c' }, { t0_s: 4, t1_s: 5, text: 'd' }, { t0_s: 5, t1_s: 10, text: '' }] };
const burst = { item: 2, name: 'burst', points: [{ index: 1, t_s: 3, text: 'b' }, { index: 2, t_s: 6, text: 'c' }] };
const SET = { source: 'r.annot.json', variant: 'v', revision: 1, sample_rate: RATE, schema_id: 's', xmax_s: 10, tiers: [word, syl, whole, long], point_tiers: [burst] };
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
	view.selectTool('select');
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

describe('the Select tool (design 18): the properties of a label', () => {
	it('is on in the Select tool, and only in Edit mode', () => {
		expect(view.selectEdits).toBe(false);
		adjust();
		expect(view.selectEdits).toBe(true);
		view.selectTool('insert');
		expect(view.selectEdits).toBe(false);
		view.selectTool('select');
		view.setEditMode(false);
		expect(view.selectEdits).toBe(false);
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

	it('a boundary opens the two intervals either side of it in the two-card popup (W150), not Properties; the lane\'s edge and a place that is no boundary are not taken', () => {
		adjust();
		expect(view.openBoundary(lane(), 4 * RATE)).toBe(true);
		expect(view.properties).toBeNull();
		expect(view.labelPopup).toMatchObject({ fresh: false, readOnly: false, text: 'ka', left: { text: 'she', start: 1 * RATE }, sample: 4 * RATE });
		expect(view.labelPopup?.target.pair).toBe(true);
		view.cancelPopup(view.labelPopup!.target);
		expect(view.labelPopup).toBeNull();
		expect(view.openBoundary(lane(), 10 * RATE)).toBe(false); // the end of the recording divides nothing: the label opens instead
		expect(view.openBoundary(lane(), 5 * RATE + 3)).toBe(false);
		expect(view.pairPopup).toBeNull();
	});

	it('has no boundary to move at the start of the lane or the end of the recording: the edge cuts instead, inside the interval', () => {
		adjust();
		pick('');
		view.openProperties();
		expect(view.properties!.subject).toMatchObject({ beginCuts: true, beginRoom: { lo: 1, hi: 15999 }, endCuts: false });
		view.closeProperties();
		pick('ka');
		view.openProperties();
		expect(view.properties!.subject).toMatchObject({ endCuts: true, endRoom: { lo: 64001, hi: 159999 } });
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
		expect(view.propertiesError).toMatch(/Saving your edits/);
		expect(view.dirty).toBe(false);
	});

	it('opens for nothing that is not selected in the lane being edited, and says so', () => {
		adjust();
		view.selectedRef = null;
		view.selectedPoint = null;
		view.openProperties();
		expect(view.properties).toBeNull();
		expect(view.saveNote?.text).toMatch(/Click an item in the lane being edited/);
	});

	it('leaves Enter alone in the Select tool when nothing is selected', () => {
		adjust();
		view.selectedRef = null;
		view.selectedPoint = null;
		flushSync();
		expect(key('Enter').defaultPrevented).toBe(false);
		expect(view.properties).toBeNull();
		expect(view.saveNote).toBeNull();
	});

	it('opens with Enter in the Select tool, with something selected, and Enter in Insert still inserts', () => {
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

describe('the Select tool: a landmark', () => {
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

describe('an edge at the edge of the lane: typing a time there cuts the interval', () => {
	const liveOf = (item: number, tier: unknown) => liveIntervals(view.edits, 'r.annot.json', tier as never).map((i) => [Math.round(i.t0 * 1000) / 1000, Math.round(i.t1 * 1000) / 1000, i.text.trim()]);
	const openOn = (item: number, id: string) => {
		adjust(item);
		view.selectedRef = { item, id };
		view.selectedPoint = null;
		flushSync();
		view.openProperties();
	};

	it('offers the end of the last label the whole inside of it, and says that it cuts', () => {
		openOn(1, 'r.annot.json:1:3');
		expect(view.properties?.subject).toMatchObject({ begin: 64000, end: 160000, endCuts: true, endRoom: { lo: 64001, hi: 159999 } });
		expect(view.properties?.subject.beginCuts).toBe(false); // its begin is a boundary that moves as it always did
	});

	it('cuts the last label at the end typed: it keeps its label and its begin, and what is after it is a new interval with no label; one Undo', () => {
		openOn(1, 'r.annot.json:1:3');
		view.commitProperties(values({ label: 'ka', beginMs: 4000, endMs: 5000 }));
		expect(view.properties).toBeNull();
		expect(liveOf(1, word)).toEqual([[0, 1, ''], [1, 4, 'she'], [4, 5, 'ka'], [5, 10, '']]);
		expect(view.edits.undone.length).toBe(1);
		view.undoLabel(false);
		expect(liveOf(1, word)).toEqual([[0, 1, ''], [1, 4, 'she'], [4, 10, 'ka']]);
	});

	it('cuts at the start of the lane: the part before stays with no label, and the label is on the piece after the cut', () => {
		openOn(1, 'r.annot.json:1:1');
		view.commitProperties(values({ label: 'x', beginMs: 200, endMs: 1000 }));
		expect(liveOf(1, word)).toEqual([[0, 0.2, ''], [0.2, 1, 'x'], [1, 4, 'she'], [4, 10, 'ka']]);
		expect(view.selectedRef?.id).toBe('r.annot.json:1:-1'); // the label is what is selected now
		expect(view.edits.undone.length).toBe(1);
		view.undoLabel(false);
		expect(liveOf(1, word)).toEqual([[0, 1, ''], [1, 4, 'she'], [4, 10, 'ka']]);
	});

	it('makes an interval of a lane that is all one stretch: both edges typed, the label where the two cuts leave it, one step', () => {
		openOn(4, 'r.annot.json:4:1');
		expect(view.properties?.subject).toMatchObject({ beginCuts: true, endCuts: true });
		view.commitProperties(values({ label: 'she', beginMs: 1000, endMs: 4000 }));
		expect(liveOf(4, whole)).toEqual([[0, 1, ''], [1, 4, 'she'], [4, 10, '']]);
		expect(view.edits.undone.length).toBe(1);
		view.undoLabel(false);
		expect(liveOf(4, whole)).toEqual([[0, 10, '']]);
	});

	it('moves the label it has to the piece after the cut at the start of the lane, and leaves the part before with none', () => {
		openOn(1, 'r.annot.json:1:1');
		view.commitProperties(values({ label: 'q', beginMs: 0, endMs: 1000 })); // the first interval is labelled
		view.openProperties();
		view.commitProperties(values({ label: 'q', beginMs: 200, endMs: 1000 })); // and its begin is typed
		expect(liveOf(1, word)).toEqual([[0, 0.2, ''], [0.2, 1, 'q'], [1, 4, 'she'], [4, 10, 'ka']]);
	});

	it('leaves the end mark of another selected label alone when a cut is made in this one', () => {
		openOn(1, 'r.annot.json:1:1');
		view.selectedRef = { item: 1, id: 'r.annot.json:1:2' }; // another label is selected by the time OK is pressed
		view.intervalEnd = { start: 16000, end: 64000 };
		view.commitProperties(values({ label: '', beginMs: 200, endMs: 1000 }));
		expect(view.selectedRef?.id).toBe('r.annot.json:1:2');
		expect(view.intervalEnd).toEqual({ start: 16000, end: 64000 });
	});

	it('keeps the label it has when only an edge at the start of the lane is typed', () => {
		openOn(4, 'r.annot.json:4:1');
		view.commitProperties(values({ label: '', beginMs: 2000, endMs: 10000 }));
		expect(liveOf(4, whole)).toEqual([[0, 2, ''], [2, 10, '']]);
	});

	it('refuses an end that is not inside the interval, and leaves the dialog and the edits as they were', () => {
		openOn(1, 'r.annot.json:1:3');
		view.commitProperties(values({ label: 'ka', beginMs: 4000, endMs: 3500 }));
		expect(view.propertiesError).toMatch(/End must be between/);
		expect(view.properties).not.toBeNull();
		expect(view.dirty).toBe(false);
	});
});

describe('a run of labels (design 18, T5)', () => {
	const lbls = () => view.selectedRun?.intervals.map((x) => x.label) ?? null;
	const played = vi.fn();
	beforeEach(() => {
		adjust();
		played.mockClear();
		view.waveform = { playRegion: played } as unknown as typeof view.waveform;
	});
	const by = (label: string) => [...lane().intervals, ...lane().empties].find((x) => x.label === label)!;

	it('Shift+click takes the run from the selected label to the one clicked, either way round, and sets the region to it', () => {
		view.selectLabel(lane(), by('she'));
		expect(view.selectedRun).toBeNull(); // one label is not a run
		view.extendRun(lane(), by('ka'));
		expect(lbls()).toEqual(['she', 'ka']);
		expect([view.selectionStart, view.selectionEnd]).toEqual([1 * RATE, 10 * RATE]);
		view.playSelected();
		expect(played).toHaveBeenCalledWith(1 * RATE, 10 * RATE);
		view.selectLabel(lane(), by('ka'));
		view.extendRun(lane(), by(''));
		expect(lbls()).toEqual(['', 'she', 'ka']);
	});
	it('Shift+click with nothing selected in the lane only selects', () => {
		view.extendRun(lane(), by('she'));
		expect(view.selectedRun).toBeNull();
		expect(view.selectedRef?.id).toBe(by('she').id);
	});
	it('a click on a label gives the run up, even on a label that was in it', () => {
		view.selectLabel(lane(), by('she'));
		view.extendRun(lane(), by('ka'));
		view.selectLabel(lane(), by('ka'));
		expect(view.selectedRun).toBeNull();
		expect(view.selectedRef?.id).toBe(by('ka').id);
	});
	it('a drag takes the labels it crosses: one is a selection, several a run, none changes nothing', () => {
		view.rangeSelect(lane(), 2 * RATE, 3 * RATE);
		expect(view.selectedRun).toBeNull();
		expect(view.selectedRef?.id).toBe(by('she').id);
		view.rangeSelect(lane(), 9 * RATE, 3 * RATE); // right to left
		expect(lbls()).toEqual(['she', 'ka']);
		view.rangeSelect(lane(), 20 * RATE, 30 * RATE); // past the end
		expect(lbls()).toEqual(['she', 'ka']);
		view.rangeSelect(lane(), 1 * RATE, 4 * RATE); // exactly she: a label that only touches is not crossed
		expect(view.selectedRun).toBeNull();
	});
	it('Shift+arrows make the run longer and shorter at the far end, and stop at the ends of the lane', () => {
		view.selectLabel(lane(), by(''));
		key('ArrowRight', { shiftKey: true });
		expect(lbls()).toEqual(['', 'she']);
		key('ArrowRight', { shiftKey: true });
		expect(lbls()).toEqual(['', 'she', 'ka']);
		const e = key('ArrowRight', { shiftKey: true });
		expect(lbls()).toEqual(['', 'she', 'ka']);
		expect(e.defaultPrevented).toBe(true);
		key('ArrowLeft', { shiftKey: true });
		expect(lbls()).toEqual(['', 'she']);
		key('ArrowLeft', { shiftKey: true });
		expect(view.selectedRun).toBeNull();
	});
	it('Shift+arrows do nothing outside the Select tool, or with nothing selected', () => {
		key('ArrowRight', { shiftKey: true }); // nothing selected: it is the page's arrow, and takes no run
		expect(view.selectedRef).toBeNull();
		expect(view.selectedRun).toBeNull();
		view.selectLabel(lane(), by('she'));
		view.selectTool('insert');
		flushSync();
		key('ArrowRight', { shiftKey: true });
		expect(view.selectedRun).toBeNull();
	});
	it('Escape gives the run up and keeps the label that was selected', () => {
		view.selectLabel(lane(), by('she'));
		view.extendRun(lane(), by('ka'));
		key('Escape');
		expect(view.selectedRun).toBeNull();
		expect(view.selectedRef?.id).toBe(by('she').id);
	});
	it('p plays the run, and after the run is given up (Escape, or a click) only the label that is left', () => {
		view.selectLabel(lane(), by('she'));
		view.extendRun(lane(), by('ka'));
		view.playSelected();
		expect(played).toHaveBeenLastCalledWith(1 * RATE, 10 * RATE);
		key('Escape');
		view.playSelected();
		expect(played).toHaveBeenLastCalledWith(1 * RATE, 4 * RATE);
		expect(view.selectionStart).toBeNull(); // the region the run made went with it
		view.extendRun(lane(), by('ka'));
		view.selectLabel(lane(), by('she'));
		view.playSelected();
		expect(played).toHaveBeenLastCalledWith(1 * RATE, 4 * RATE);
	});
	it('a run is only a run in Select: with another tool its keys are that tool\'s, and Escape goes back to Select first', () => {
		view.selectLabel(lane(), by('she'));
		view.extendRun(lane(), by('ka'));
		view.selectTool('insert');
		flushSync();
		expect(view.selectedRun).toBeNull();
		key('Escape');
		expect(view.currentTool).toBe('select');
	});
	it('paste is refused too, and the clipboard is left', () => {
		view.selectLabel(lane(), by('she'));
		view.copySelected();
		expect(view.clip).not.toBeNull();
		view.extendRun(lane(), by('ka'));
		view.saveNote = null;
		view.pasteHere();
		expect((view.saveNote as { text: string } | null)?.text).toMatch(/^2 labels selected\. Click one label to paste over it/);
		expect(view.dirty).toBe(false);
	});
	it('Ctrl+V with nothing copied says so (no button is left to say it)', () => {
		view.selectLabel(lane(), by('she'));
		view.clip = null;
		view.saveNote = null;
		const event = new KeyboardEvent('keydown', { key: 'v', ctrlKey: true, cancelable: true });
		view.onKeydown(event);
		expect((view.saveNote as { text: string } | null)?.text).toMatch(/^Nothing copied yet/);
		expect(event.defaultPrevented).toBe(true);
	});
	it('an edit gives the run up: the labels are numbered again', () => {
		view.selectLabel(lane(), by('she'));
		view.extendRun(lane(), by('ka'));
		view.commitLabel(by('ka').id, 'kha');
		flushSync();
		expect(view.selectedRun).toBeNull();
	});
	it('after an edit the region the run made goes too, and p does not play it', () => {
		view.selectLabel(lane(), by('she'));
		view.extendRun(lane(), by('ka'));
		view.commitLabel(by('ka').id, 'kha');
		view.dropStaleRun(); // the card's effect calls this when the run goes void
		expect([view.selectionStart, view.selectionEnd]).toEqual([null, null]);
		view.playSelected();
		expect(played).not.toHaveBeenCalledWith(1 * RATE, 10 * RATE);
	});
	it('shortening the run back to its anchor takes its region away', () => {
		view.selectLabel(lane(), by('she'));
		view.stepRun(1);
		expect(view.selectedRun).not.toBeNull();
		view.stepRun(-1);
		expect(view.selectedRun).toBeNull();
		expect([view.selectionStart, view.selectionEnd]).toEqual([null, null]);
	});
	it('Enter or F2 on a member of a run is refused like the other single-label actions', () => {
		view.selectLabel(lane(), by('she'));
		view.extendRun(lane(), by('ka'));
		view.editLabelByKey(lane(), by('ka'));
		expect((view.saveNote as { text: string } | null)?.text).toMatch(/^2 labels selected\. Click one label to change its label/);
		expect(view.selectedRef?.id).toBe(by('she').id);
	});
	it('what acts on one label is refused, with the reason, and changes nothing', () => {
		view.selectLabel(lane(), by('she'));
		view.extendRun(lane(), by('ka'));
		for (const act of [view.copySelected, view.cutSelected, view.deleteSelected, view.editSelected, view.openProperties]) {
			view.saveNote = null;
			act();
			expect((view.saveNote as { text: string } | null)?.text).toMatch(/^2 labels selected\. Click one label to /);
		}
		expect(view.clip).toBeNull();
		expect(view.properties).toBeNull();
		expect(view.dirty).toBe(false);
	});
});

describe('batch actions on a run (design 18, T6)', () => {
	const L = 5;
	const longLane = () => view.labelTiers.find((t) => t.item === L)!;
	const byL = (label: string) => longLane().intervals.find((x) => x.label === label)!;
	const takeRun = (from: string, to: string) => {
		view.setEditMode(true);
		view.chooseEditLane(L);
		view.selectTool('select');
		flushSync();
		view.selectLabel(longLane(), byL(from));
		view.extendRun(longLane(), byL(to));
		flushSync();
	};
	const spans = () => [...longLane().intervals, ...longLane().empties].sort((a, b) => a.start_sample - b.start_sample).map((x) => [x.label, x.start_sample / RATE, x.end_sample / RATE]);

	it('Ctrl+arrow moves every boundary of the run, the two ends too, as one step, and the run is still the run', () => {
		takeRun('a', 'c');
		key('ArrowRight', { ctrlKey: true, shiftKey: true });
		expect(spans()).toEqual([['', 0, 1.01], ['a', 1.01, 2.01], ['b', 2.01, 3.01], ['c', 3.01, 4.01], ['d', 4.01, 5], ['', 5, 10]]);
		expect(view.edits.undone.length).toBe(1);
		expect(view.selectedRun?.intervals.map((x) => x.label)).toEqual(['a', 'b', 'c']);
		expect(view.intervalEnd).toEqual({ start: 16160, end: 32160 });
		key('ArrowLeft', { ctrlKey: true });
		expect(spans()[1]).toEqual(['a', 1.009, 2.009]);
		view.undoLabel(false);
		view.undoLabel(false);
		expect(spans()[1]).toEqual(['a', 1, 2]);
	});
	it('is refused whole, with the reason, when one boundary cannot go: none moves', () => {
		takeRun('a', 'c');
		view.nudgeRun(1500); // the end of c would pass the end of d
		expect(view.edits.undone.length).toBe(0);
		expect(spans()[1]).toEqual(['a', 1, 2]);
		expect((view.saveNote as { text: string; failed: boolean } | null)).toMatchObject({ failed: true });
		expect((view.saveNote as { text: string } | null)?.text).toMatch(/^Not moved: the boundary at 4000 ms may go from .* to .* ms, and would be put at 5500 ms\. Nothing was moved\./);
		view.nudgeRun(-1500); // the start of a would pass the start of the lane's first label
		expect(view.edits.undone.length).toBe(0);
		expect(view.dirty).toBe(false);
	});
	it('a refusal part-way puts everything back: the boundaries, the dirty mark and the undo stack', () => {
		takeRun('a', 'c');
		const before = view.edits;
		const priv = view as unknown as { boundaryMoves: (...a: unknown[]) => unknown[] };
		const real = priv.boundaryMoves;
		let calls = 0;
		priv.boundaryMoves = (...a) => (++calls === 2 ? [] : real(...a)); // the first boundary moves, the second is refused
		view.nudgeRun(10);
		expect(calls).toBe(2);
		expect(view.edits).toBe(before);
		expect(view.edits.undone.length).toBe(0);
		expect(view.dirty).toBe(false);
		expect(spans()[1]).toEqual(['a', 1, 2]);
		expect((view.saveNote as { text: string } | null)?.text).toMatch(/^Not moved: .* Nothing was moved\./);
	});
	it('a question about a merge keeps autosave and the other edits out until it is answered', () => {
		takeRun('a', 'c');
		view.mergeSelected();
		expect(view.askMergeRun).not.toBeNull();
		expect(view.canChangeNow()).toBe(false);
	});
	it('does not move a run that reaches the start of the lane or the end of the recording', () => {
		takeRun('d', 'd');
		view.extendRun(longLane(), longLane().empties[longLane().empties.length - 1]);
		flushSync();
		expect(view.selectedRun?.intervals.length).toBe(2);
		view.nudgeRun(10);
		expect((view.saveNote as { text: string } | null)?.text).toMatch(/touches the lane start or the recording end/);
		expect(view.dirty).toBe(false);
	});
	it('Ctrl+arrow does nothing with no run, and the page\'s own handling is not taken', () => {
		adjust(L);
		view.selectLabel(longLane(), byL('a'));
		key('ArrowRight', { ctrlKey: true });
		expect(view.dirty).toBe(false);
	});
	it('merges the run into one interval after a question, which label is kept being the answer, in one step', () => {
		takeRun('a', 'c');
		view.mergeSelected();
		expect(view.askMergeRun).toMatchObject({ count: 3, labels: ['a', 'b', 'c'], join: true });
		const ask = view.askMergeRun!;
		view.askMergeRun = null;
		view.doMergeRun('join', ask);
		flushSync();
		expect(spans()).toEqual([['', 0, 1], ['a b c', 1, 4], ['d', 4, 5], ['', 5, 10]]);
		expect(view.edits.undone.length).toBe(1);
		expect(view.selectedRun).toBeNull();
		view.undoLabel(false);
		expect(spans().length).toBe(6);
	});
	it('a run taken leftwards, merged: what is selected afterwards is the merged interval, not a label that is gone', () => {
		takeRun('c', 'a'); // the anchor is the last label
		view.mergeSelected();
		const ask = view.askMergeRun!;
		view.askMergeRun = null;
		view.doMergeRun('first', ask);
		flushSync();
		const sel = view.selectedRef!;
		const there = [...longLane().intervals, ...longLane().empties].find((x) => x.id === sel.id);
		expect([there?.label, there?.start_sample, there?.end_sample]).toEqual(['a', 1 * RATE, 4 * RATE]);
		view.copySelected();
		expect(view.clip).not.toBeNull();
	});
	it('Ctrl+arrow on a boundary handle is the boundary\'s, not the run\'s', () => {
		takeRun('a', 'c');
		const handle = document.createElement('div');
		handle.setAttribute('role', 'slider');
		document.body.append(handle);
		handle.addEventListener('keydown', (ev) => view.onKeydown(ev));
		handle.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', ctrlKey: true, bubbles: true, cancelable: true }));
		handle.remove();
		expect(view.dirty).toBe(false);
	});
	it('says so, and merges nothing, when the labels changed between the question and the answer', () => {
		takeRun('a', 'c');
		view.mergeSelected();
		const ask = view.askMergeRun!;
		view.askMergeRun = null;
		view.commitLabel(byL('b').id, 'bb');
		flushSync();
		view.doMergeRun('first', ask);
		expect((view.saveNote as { text: string } | null)?.text).toMatch(/Not merged: the labels changed/);
		expect(spans().length).toBe(6);
	});
	it('a run of labels with one label among them merges without choosing: the question is only to confirm', () => {
		takeRun('d', 'd');
		view.extendRun(longLane(), longLane().empties[longLane().empties.length - 1]);
		flushSync();
		view.mergeSelected();
		expect(view.askMergeRun).toMatchObject({ count: 2, labels: ['d'], join: false });
	});
});

describe('z zooms to what is selected (design 18, T7)', () => {
	const span = () => [view.timeline.viewStartSample, view.timeline.viewStartSample + view.timeline.samplesPerPixel * view.laneWidth];
	it('a label: half its length either side; a run: the whole run; a landmark: half a second either side', () => {
		view.setEditMode(true);
		view.chooseEditLane(5);
		flushSync();
		const ll = () => view.labelTiers.find((t) => t.item === 5)!;
		const by = (l: string) => ll().intervals.find((x) => x.label === l)!;
		view.selectLabel(ll(), by('b')); // 2 s to 3 s
		const e = key('z');
		expect(e.defaultPrevented).toBe(true);
		expect(span()).toEqual([1.5 * RATE, 3.5 * RATE]);
		view.extendRun(ll(), by('c')); // 2 s to 4 s
		key('z');
		expect(span()).toEqual([1 * RATE, 5 * RATE]);
		view.selectLandmark(view.pointTiers[0], 3 * RATE);
		key('z');
		expect(span()).toEqual([2.5 * RATE, 3.5 * RATE]);
	});
	it('with nothing selected it says what to select and leaves the view', () => {
		const before = view.timeline;
		const e = key('z');
		expect(e.defaultPrevented).toBe(true);
		expect(view.timeline).toBe(before);
		expect(view.keyMessage).toMatch(/^Nothing to zoom to\. Select an item, or set a region with w and e/);
	});
	it('with only a region set (w and e), the view is the region', () => {
		view.selectionStart = 2 * RATE;
		view.selectionEnd = 4 * RATE;
		key('z');
		expect(span()).toEqual([1 * RATE, 5 * RATE]);
		expect(view.keyMessage).toBeNull();
	});
	it('is not Ctrl+Z (undo)', () => {
		const before = view.timeline;
		key('z', { ctrlKey: true });
		expect(view.timeline).toBe(before);
	});
});

describe('a boundary that was there, in the two-card popup (W150, design 22 Q1)', () => {
	const syl = () => view.labelTiers.find((t) => t.name === 'syl')!;
	const sylAt4 = () => syl().boundaries.some((b) => b.sample === 4 * RATE);
	const open = () => {
		view.openBoundary(lane(), 4 * RATE); // no flush: with no lane on the page to point at, the page would close it as out of view
		return view.labelPopup!.target;
	};

	it('changes both labels and the place as ONE step, and the boundaries at the same instant go with it, as a drag takes them', () => {
		adjust();
		// the fixture has no rules, so no lanes are linked: the link of a schema's rules, as linksOf would give it
		view.linksFor = (item: number, bound: number) => (item === 1 && bound === 2 ? [{ item: 3, bound: 2, sample: 4 * RATE, lo: 1 * RATE + 1, hi: 10 * RATE - 1 }] : []);
		const t = open();
		expect(view.popupBoundary).toMatchObject({ sample: 4 * RATE, earlier: true, later: true });
		view.movePopupBoundary(t, 10);
		view.movePopupBoundary(t, 10);
		expect(view.labelPopup?.sample).toBe(4 * RATE + 320);
		expect(sylAt4()).toBe(false);
		expect(syl().boundaries.some((b) => b.sample === 4 * RATE + 320)).toBe(true);
		const steps = view.edits.undone.length;
		view.commitPopup('ko', t, 'sha');
		expect(view.labelPopup).toBeNull();
		expect(live()).toEqual([[0, 1, ''], [1, 4.02, 'sha'], [4.02, 10, 'ko']]);
		expect(view.edits.undone).toHaveLength(steps - 2 + 1); // the two moves and both labels are one step
		view.undoLabel(false);
		expect(live()).toEqual([[0, 1, ''], [1, 4, 'she'], [4, 10, 'ka']]);
		expect(sylAt4()).toBe(true);
		expect(view.dirty).toBe(false);
	});

	it('is as it was after Escape, whatever was moved', () => {
		adjust();
		const t = open();
		view.movePopupBoundary(t, -10);
		view.cancelPopup(t);
		expect(live()).toEqual([[0, 1, ''], [1, 4, 'she'], [4, 10, 'ka']]);
		expect(view.edits.undone).toHaveLength(0);
		expect(view.dirty).toBe(false);
	});

	it('keeps a move when left with no label changed, as one step; moved there and back is no step', () => {
		adjust();
		let t = open();
		view.movePopupBoundary(t, 1);
		view.movePopupBoundary(t, -1);
		view.keepPopup(t);
		expect(view.edits.undone).toHaveLength(0);
		t = open();
		view.movePopupBoundary(t, 1);
		view.movePopupBoundary(t, 1);
		view.keepPopup(t);
		expect(view.edits.undone).toHaveLength(1);
		expect(live()[1][1]).toBe(4.002);
	});

	it('changes nothing for a label left as it was, and nothing when a late blur of a popup that has gone hands back its target', () => {
		adjust();
		const t = open();
		view.commitPopup('ka', t, undefined);
		expect(view.edits.undone).toHaveLength(0);
		view.commitPopup('zz', t, 'yy');
		view.movePopupBoundary(t, 1);
		expect(view.dirty).toBe(false);
	});

	it('holds the page while it is open in Edit: nothing else changes, and the page\'s keys from inside it are not the page\'s', () => {
		adjust();
		const t = open();
		expect(view.canChangeNow()).toBe(false);
		view.movePopupBoundary(t, 10);
		const inside = document.createElement('div');
		inside.className = 'label-popup';
		const button = document.createElement('button');
		inside.append(button);
		document.body.append(inside);
		const e = new KeyboardEvent('keydown', { key: 'z', code: 'KeyZ', ctrlKey: true, bubbles: true, cancelable: true });
		button.dispatchEvent(e);
		view.onKeydown(Object.defineProperty(e, 'target', { value: button }) as KeyboardEvent);
		expect(view.labelPopup).not.toBeNull();
		expect(live()[1][1]).toBe(4.01); // Ctrl+Z from the popup did not undo the move under it
		inside.remove();
		view.keepPopup(t);
		expect(view.canChangeNow()).toBe(true);
	});

	it('in View, only plays: the labels as they are, no move, nothing changed, and View stays View', () => {
		view.setEditMode(false);
		flushSync();
		const t = open();
		expect(view.editMode).toBe(false);
		expect(view.labelPopup).toMatchObject({ readOnly: true, text: 'ka', left: { text: 'she' } });
		expect(view.popupBoundary).toBeNull();
		expect(view.popupStretch(t, 'across')).toEqual([1 * RATE, 10 * RATE]);
		view.movePopupBoundary(t, 10);
		view.commitPopup('zz', t, 'yy');
		expect(view.labelPopup).toBeNull();
		expect(view.dirty).toBe(false);
		expect(live()).toEqual([[0, 1, ''], [1, 4, 'she'], [4, 10, 'ka']]);
	});

	it('closes when the mode changes under it, keeping what it moved as one step', () => {
		adjust();
		const t = open();
		view.movePopupBoundary(t, 10);
		view.pairPopup = { ...view.pairPopup!, readOnly: true }; // as if the mode had changed under it (the page's own switch asks first)
		expect(view.labelPopup).toBeNull(); // read before a flush: with no lane on the page, the flush would close it for that reason too
		view.pairPopup = { ...view.pairPopup!, readOnly: false };
		view.setEditMode(false);
		expect(view.labelPopup).toBeNull();
		flushSync();
		expect(view.pairPopup).toBeNull();
	});

	it('is not closed by a late blur or Escape of a popup on the same boundary that has gone (review)', () => {
		adjust();
		const old = open();
		view.keepPopup(old);
		const now = open();
		view.movePopupBoundary(now, 1);
		view.cancelPopup(old);
		view.keepPopup(old);
		view.commitPopup('zz', old, 'yy');
		expect(view.pairPopup?.serial).toBe(now.serial);
		view.movePopupBoundary(old, 1); // nor moved by it
		expect(view.labelPopup?.sample).toBe(4 * RATE + 16);
		view.cancelPopup(now);
		expect(view.dirty).toBe(false);
	});

	it('changes no label for one only told again with its ends trimmed (a label read with a space at an end)', () => {
		adjust();
		const t = open();
		view.commitPopup(' ka ', t, undefined);
		expect(view.edits.undone).toHaveLength(0);
		expect(view.dirty).toBe(false);
	});

	it('says why it does not open while something else is open, and opens nothing', () => {
		adjust();
		open();
		view.saveNote = null;
		const first = view.pairPopup;
		expect(view.openBoundary(lane(), 1 * RATE)).toBe(true);
		expect(view.pairPopup).toBe(first);
		expect((view.saveNote as { text: string } | null)?.text).toMatch(/^Not opened: finish what is open first/); // (set to null above, so narrowed)
	});

	it('leaves edits that were replaced under it as they are: it neither folds them nor puts its own back (review)', () => {
		adjust();
		const t = open();
		view.movePopupBoundary(t, 10);
		view.edits = { current: {}, undone: [], redone: [] }; // as another recording's would be
		view.keepPopup(t);
		expect(view.edits.undone).toHaveLength(0); // the old history is not grafted on
		expect(view.dirty).toBe(false);
		// opened on edits that have a step, and those replaced: Escape does not bring the old ones back
		const u = open();
		view.movePopupBoundary(u, 10);
		view.keepPopup(u);
		expect(view.edits.undone).toHaveLength(1);
		view.openBoundary(lane(), 1 * RATE); // the one at 4 s has moved
		const w = view.labelPopup!.target;
		view.edits = { current: {}, undone: [], redone: [] };
		view.cancelPopup(w);
		expect(view.dirty).toBe(false);
		expect(view.edits.undone).toHaveLength(0);
	});

	it('is kept, as one step, when a save starts while it is open', () => {
		adjust();
		const t = open();
		view.movePopupBoundary(t, 10);
		view.movePopupBoundary(t, 10);
		void view.saveEdits();
		expect(view.pairPopup).toBeNull();
		expect(view.edits.undone.length).toBeLessThanOrEqual(1);
		expect(live()[1][1]).toBe(4.02);
	});

	it('counts each opening, so that a boundary opened again is a new popup', () => {
		adjust();
		const n = view.popupSerial;
		view.cancelPopup(open());
		open();
		expect(view.popupSerial).toBe(n + 2);
	});
});

describe('the sides of the popup\'s boundary, for the lane and the signal (design 22 step 4)', () => {
	const open = () => view.openBoundary(lane(), 4 * RATE); // no flush, as above

	it('lights the side being named and hatches the other, and follows a move', () => {
		adjust();
		open();
		expect(view.popupSides).toBeNull(); // until the popup says which card has the focus
		view.setPopupSide('right');
		expect(view.popupSides).toEqual({ item: 1, lit: [4 * RATE, 10 * RATE], dim: [1 * RATE, 4 * RATE] });
		view.setPopupSide('left');
		expect(view.popupSides).toEqual({ item: 1, lit: [1 * RATE, 4 * RATE], dim: [4 * RATE, 10 * RATE] });
		view.movePopupBoundary(view.labelPopup!.target, 10);
		expect(view.popupSides?.lit).toEqual([1 * RATE, 4 * RATE + 160]);
		expect(view.popupSides?.dim).toEqual([4 * RATE + 160, 10 * RATE]);
	});

	it('goes with the popup', () => {
		adjust();
		open();
		view.setPopupSide('left');
		view.cancelPopup(view.labelPopup!.target);
		expect(view.popupSides).toBeNull();
		open();
		view.popupClosed();
		expect(view.popupSide).toBeNull();
		expect(view.popupSides).toBeNull();
	});
});

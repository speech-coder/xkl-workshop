// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import { createTimeline } from '$lib/timeline/timeline';
import type { Track } from '$lib/tracks/tracks';

const RATE = 16000;
const words = { item: 1, name: 'word', intervals: [{ t0_s: 0, t1_s: 1, text: 'a' }, { t0_s: 1, t1_s: 3, text: 'b' }, { t0_s: 3, t1_s: 10, text: 'c' }] };
const phones = { item: 2, name: 'phone', intervals: [{ t0_s: 0, t1_s: 2, text: 'x' }, { t0_s: 2, t1_s: 10, text: 'y' }] };
const burst = { item: 3, name: 'burst', points: [{ t_s: 0.5, text: 'p' }, { t_s: 4, text: 'q' }] };
const SET = { source: 'r.annot.json', variant: 'v', revision: 1, sample_rate: RATE, schema_id: 's', xmax_s: 10, tiers: [words, phones], point_tiers: [burst] };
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
const press = (k: string) => {
	view.onKeydown(new KeyboardEvent('keydown', { key: k, code: 'Key' + k.toUpperCase(), cancelable: true }));
	flushSync();
};

describe('the lane chosen to look at (design 19, §1.2)', () => {
	it('is none at first, and has no boundary lines', () => {
		expect(view.chosenLane).toBeNull();
		expect(view.chosenSamples).toEqual([]);
	});

	it('a click on a lane name in View chooses it, and the same click again chooses none', () => {
		view.toggleViewLane(1);
		expect(view.chosenLane).toBe(1);
		view.toggleViewLane(2);
		expect(view.chosenLane).toBe(2);
		view.toggleViewLane(2);
		expect(view.chosenLane).toBeNull();
	});

	it('the lines are the lane\'s boundaries, once each (the end of one interval is the start of the next)', () => {
		view.toggleViewLane(1);
		expect(view.chosenSamples).toEqual([1 * RATE, 3 * RATE]);
	});

	it('the lines are the edges of what the lane draws: an unlabelled interval is not drawn in View, so its edges are not lines', () => {
		view.toggleViewLane(1);
		const drawn = view.chosenSamples;
		view.setEditMode(true);
		flushSync();
		// Edit draws the unlabelled intervals as well, and the lane has none here, so the same lines
		expect(view.chosenSamples).toEqual(drawn);
	});

	it('a choice made in one annotation is not a choice in another, whose lane of the same number is another lane', () => {
		view.toggleViewLane(2);
		expect(view.chosenLane).toBe(2);
		const was = view.tierSets[0];
		view.tierSets = [{ ...was, source: 'other.annot.json' }];
		flushSync();
		expect(view.chosenLane).toBeNull();
		view.tierSets = [was];
		flushSync();
		expect(view.chosenLane).toBe(2);
	});

	it('coming out of Edit leaves no lane chosen if none was chosen going in', () => {
		view.setEditMode(true);
		flushSync();
		view.chooseEditLane(2);
		view.setEditMode(false);
		flushSync();
		expect(view.chosenLane).toBeNull();
	});

	it('the lines of a landmark lane are its points, in order', () => {
		view.toggleViewLane(3);
		expect(view.chosenSamples).toEqual([0.5 * RATE, 4 * RATE]);
	});

	it('y steps to the next lane in the order they are drawn and wraps to the first; Y chooses none', () => {
		press('y');
		expect(view.chosenLane).toBe(1);
		press('y');
		expect(view.chosenLane).toBe(2);
		press('y');
		expect(view.chosenLane).toBe(3);
		press('y');
		expect(view.chosenLane).toBe(1); // wraps: the next after the last point lane is the first lane
		press('Y');
		expect(view.chosenLane).toBeNull();
	});

	it('is the lane being edited in Edit mode, and keeps what was chosen going in and coming out', () => {
		view.toggleViewLane(2);
		view.setEditMode(true);
		flushSync();
		expect(view.editLane).toBe(2);
		expect(view.chosenLane).toBe(2);
		view.chooseEditLane(1);
		flushSync();
		expect(view.chosenLane).toBe(1);
		view.setEditMode(false);
		flushSync();
		expect(view.chosenLane).toBe(1);
	});

	it('in Edit a click on the name does nothing (an edit always has a lane) and Y says so', () => {
		view.setEditMode(true);
		flushSync();
		const was = view.chosenLane;
		view.toggleViewLane(was as number);
		expect(view.chosenLane).toBe(was);
		press('Y');
		expect(view.chosenLane).toBe(was);
		expect(view.saveNote?.text).toMatch(/Pick a lane to edit/);
	});

	it('choosing a lane by the lane the reader is looking at does not move the stepping lane', () => {
		const stepping = view.steppingTier;
		view.toggleViewLane(2);
		expect(view.steppingTier).toBe(stepping);
	});
});

describe('what the chosen lane has under the pointer over the signal (design 19, §3.2)', () => {
	// the timeline is 160 samples per pixel (1000 px over 10 s): x is the time in pixels
	const at = (seconds: number) => (view.signalPointer = { x: (seconds * RATE) / view.timeline.samplesPerPixel, clientX: 10, clientY: 10 });

	it('is nothing with no lane chosen, however the pointer sits', () => {
		at(1.5);
		expect(view.tipItem).toBeNull();
	});

	it('is the interval of the chosen lane at the time, and the one that starts there on a shared boundary', () => {
		view.toggleViewLane(1);
		at(2);
		expect(view.tipItem).toMatchObject({ kind: 'interval', label: 'b', start: 1 * RATE, end: 3 * RATE });
		at(3);
		expect(view.tipItem).toMatchObject({ label: 'c' });
	});

	it('follows the chosen lane, not the lane the pointer is over', () => {
		view.toggleViewLane(2);
		at(2.5);
		expect(view.tipItem).toMatchObject({ label: 'y' });
	});

	it('is a landmark within the hit area of a landmark lane, and nothing outside it', () => {
		view.toggleViewLane(3);
		at(0.5);
		expect(view.tipItem).toMatchObject({ kind: 'landmark', label: 'p' });
		at(2);
		expect(view.tipItem).toBeNull();
	});

	it('is nothing once the pointer has left the signal', () => {
		view.toggleViewLane(1);
		at(2);
		expect(view.tipItem).not.toBeNull();
		view.onSignalLeave();
		expect(view.tipItem).toBeNull();
	});

	it('follows the timeline: a zoom under a still pointer puts another time under it', () => {
		view.toggleViewLane(1);
		at(2); // x = 125 px: 2 s at 160 samples per pixel
		expect(view.tipItem).toMatchObject({ label: 'b' });
		// the same 125 px, but the view now starts at 5 s
		view.timeline = { ...view.timeline, viewStartSample: 5 * RATE };
		flushSync();
		expect(view.tipItem).toMatchObject({ label: 'c' });
	});
});

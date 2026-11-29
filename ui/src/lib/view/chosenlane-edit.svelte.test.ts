// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import { createTimeline } from '$lib/timeline/timeline';
import type { Track } from '$lib/tracks/tracks';

const RATE = 16000;
// an unlabelled interval between two words: in Edit mode the lane draws it after the labelled ones, out of time order
const words = { item: 1, name: 'word', intervals: [{ t0_s: 0, t1_s: 1, text: 'a' }, { t0_s: 1, t1_s: 2, text: '' }, { t0_s: 2, t1_s: 10, text: 'b' }] };
const SET = { source: 'r.annot.json', variant: 'v', revision: 1, sample_rate: RATE, schema_id: 's', xmax_s: 10, tiers: [words], point_tiers: [] };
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
const at = (seconds: number) => (view.signalPointer = { x: (seconds * RATE) / view.timeline.samplesPerPixel, clientX: 10, clientY: 10 });

describe('the tip in the lane being edited, which draws its unlabelled intervals after the labelled', () => {
	it('finds the interval under the pointer wherever it is in the list', () => {
		view.setEditMode(true);
		flushSync();
		const tier = view.labelTiers.find((t) => t.item === 1)!;
		expect(view.shownIntervals(tier).map((iv) => iv.start_sample)).toEqual([0, 2 * RATE, 1 * RATE]); // not in time order
		at(0.5);
		expect(view.tipItem).toMatchObject({ label: 'a' });
		at(1.5);
		expect(view.tipItem).toMatchObject({ empty: expect.any(String), start: 1 * RATE, end: 2 * RATE });
		at(5);
		expect(view.tipItem).toMatchObject({ label: 'b' });
	});
});

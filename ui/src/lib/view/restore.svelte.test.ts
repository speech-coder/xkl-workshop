// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import type { CardState } from '$lib/workspace/snapshot';
import type { CorpusItem } from '$lib/api/client';

const sets = [
	{ source: 'r.a.annot.json', variant: 'a', revision: 1, sample_rate: 16000, tiers: [], point_tiers: [] },
	{ source: 'r.b.annot.json', variant: 'b', revision: 1, sample_rate: 16000, tiers: [], point_tiers: [] }
];
vi.mock('$lib/api/client', async (orig) => ({
	...(await orig<typeof import('$lib/api/client')>()),
	listCorpus: async () => [],
	userSettings: async () => null,
	annotationSchemas: async () => ({ schemas: [], canCreate: false, problems: [] }),
	tiersFor: async () => ({ sets, skipped: [] })
}));

import { AppContext } from './app.svelte';
import { ViewController } from './controller.svelte';

let stop: () => void;
let app: AppContext;
let view: ViewController;
const state = (over: Partial<CardState> = {}): CardState => ({ recording: 'r.wav', level: null, cursor: null, viewStart: 0, samplesPerPixel: 0, tracks: [], ...over });
const manifest = { pcm_sample_rate: 16000, pcm_duration_samples: 160000 };

beforeEach(() => {
	vi.stubGlobal('fetch', () => new Promise(() => {}));
	stop = $effect.root(() => {
		app = new AppContext();
		view = new ViewController(app);
	});
	flushSync();
	view.laneWidth = 1000;
});
afterEach(() => {
	stop();
	vi.unstubAllGlobals();
});

describe('a view put back from the workspace', () => {
	it('takes its place and zoom when the recording says how long it is, and the cursor with them', () => {
		view.putBack(state({ cursor: 50000, viewStart: 20000, samplesPerPixel: 40 }));
		view.applyManifest(manifest);
		expect(view.timeline.viewStartSample).toBe(20000);
		expect(view.timeline.samplesPerPixel).toBe(40);
		expect(view.cursorSample).toBe(50000);
		expect(view.restore).toBeNull();
	});
	it('is not put back again by a later manifest: that is the view moving on', () => {
		view.putBack(state({ viewStart: 20000, samplesPerPixel: 40 }));
		view.applyManifest(manifest);
		view.timeline = { ...view.timeline, viewStartSample: 100 };
		view.applyManifest(manifest);
		expect(view.timeline.viewStartSample).toBe(0);
	});
	it('keeps what it was given inside the recording: a place past the end, a cursor past the end, a zoom too fine', () => {
		view.putBack(state({ cursor: 9_999_999, viewStart: 9_999_999, samplesPerPixel: 1e-9 }));
		view.applyManifest(manifest);
		expect(view.cursorSample).toBe(159999);
		expect(view.timeline.viewStartSample).toBeLessThanOrEqual(160000);
		expect(view.timeline.samplesPerPixel).toBeGreaterThan(1e-9);
	});
	it('with no zoom kept shows the whole recording, whatever the width is now', () => {
		view.putBack(state({ samplesPerPixel: 0 }));
		view.applyManifest(manifest);
		expect(view.timeline.viewStartSample).toBe(0);
		expect(view.timeline.samplesPerPixel * 1000).toBeCloseTo(160000, 0);
		expect(view.cursorSample).toBeNull();
	});
	it('opens on the annotation it was looking at, not the one the page would choose', async () => {
		// the page's choice is the last of them (tiers/default.ts), so the first is the one that shows it was put back
		view.putBack(state({ level: 'r.a.annot.json' }));
		flushSync();
		await vi.waitFor(() => expect(view.tiersLoaded).toBe(true));
		expect(view.annotation).toBe('r.a.annot.json');
	});
	it('opens on the default annotation when the one it was looking at is gone', async () => {
		view.putBack(state({ level: 'r.gone.annot.json' }));
		flushSync();
		await vi.waitFor(() => expect(view.tiersLoaded).toBe(true));
		expect(view.annotation).toBe('r.b.annot.json');
	});
});

describe('what is pending is not lost to what shows meanwhile', () => {
	it('a view not yet put back is still what the workspace had: the cursor, place, zoom and level, not the defaults it shows till then', () => {
		view.putBack(state({ cursor: 50000, viewStart: 20000, samplesPerPixel: 40, level: 'r.a.annot.json', tracks: ['f0'] }));
		const s = view.cardState();
		expect(s).toMatchObject({ recording: 'r.wav', cursor: 50000, viewStart: 20000, samplesPerPixel: 40, level: 'r.a.annot.json' });
	});
	it('after the recording says how long it is the view is what it shows, and the level once the annotations are read', async () => {
		view.putBack(state({ cursor: 50000, viewStart: 20000, samplesPerPixel: 40, level: 'r.a.annot.json' }));
		view.applyManifest(manifest);
		expect(view.cardState()).toMatchObject({ cursor: 50000, viewStart: 20000, samplesPerPixel: 40, level: 'r.a.annot.json' });
		await vi.waitFor(() => expect(view.tiersLoaded).toBe(true));
		expect(view.cardState().level).toBe('r.a.annot.json');
		expect(view.restoredLevel).toBeNull();
	});
	it('a place kept for one recording is not given to another chosen before it was taken up', async () => {
		view.putBack(state({ recording: 'r.wav', cursor: 50000, viewStart: 20000, samplesPerPixel: 40, level: 'r.a.annot.json' }));
		view.selected = 'other.wav';
		flushSync();
		expect(view.restore).toBeNull();
		view.applyManifest(manifest);
		expect(view.timeline.viewStartSample).toBe(0);
		expect(view.cursorSample).toBeNull();
		await vi.waitFor(() => expect(view.tiersLoaded).toBe(true));
		expect(view.annotation).toBe('r.b.annot.json');
	});
});

describe('what the workspace keeps of a view', () => {
	it('is its recording, annotation, place, zoom and tracks', async () => {
		view.selected = 'r.wav';
		flushSync();
		view.applyManifest(manifest);
		view.timeline = { ...view.timeline, viewStartSample: 8000, samplesPerPixel: 10 };
		view.cursorSample = 9000;
		view.shown = new Set(['f0', 'spectrogram']);
		await vi.waitFor(() => expect(view.tiersLoaded).toBe(true));
		const s = view.cardState();
		expect(s).toEqual({ recording: 'r.wav', level: 'r.b.annot.json', cursor: 9000, viewStart: 8000, samplesPerPixel: 10, tracks: ['f0', 'spectrogram'] });
	});
	it('keeps the whole recording as the whole, not as the zoom of this width', () => {
		view.selected = 'r.wav';
		view.applyManifest(manifest);
		expect(view.cardState().samplesPerPixel).toBe(0);
		expect(view.cardState().viewStart).toBe(0);
	});
});

describe('a recording that is not in the folder any more', () => {
	it('leaves the view empty with the name kept, and does not pick another recording for it', () => {
		app.items = [{ id: 'other.wav' } as CorpusItem];
		view.missing = 'gone.wav';
		flushSync();
		expect(view.selected).toBeNull();
		expect(view.missing).toBe('gone.wav');
		expect(view.cardState().recording).toBe('gone.wav');
	});
	it('is the view\'s again when a recording is chosen', () => {
		app.items = [{ id: 'other.wav' } as CorpusItem];
		view.missing = 'gone.wav';
		flushSync();
		view.selected = 'other.wav';
		flushSync();
		expect(view.missing).toBeNull();
	});
});

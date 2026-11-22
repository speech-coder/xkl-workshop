// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import { createTimeline } from '$lib/timeline/timeline';
import type { Track } from '$lib/tracks/tracks';

const SET = { source: 'r.annot.json', variant: 'v', revision: 1, sample_rate: 16000, tiers: [{ item: 1, name: 'word', intervals: [{ t0_s: 0, t1_s: 10, text: '' }] }], point_tiers: [] };
vi.mock('$lib/api/client', async (orig) => ({
	...(await orig<typeof import('$lib/api/client')>()),
	tiersFor: async () => ({ sets: [SET], skipped: [] }),
	listCorpus: async () => [],
	userSettings: async () => null,
	annotationSchemas: async () => ({ schemas: [], canCreate: true, problems: [] })
}));

import { AppContext } from './app.svelte';
import { ViewController } from './controller.svelte';

const RATE = 16000;
let stop: () => void;
let view: ViewController;

/** A recording of 10 s on a lane 1000 px wide: 160 samples (10 ms) to a pixel. */
beforeEach(async () => {
	vi.stubGlobal('fetch', () => new Promise(() => {}));
	stop = $effect.root(() => {
		view = new ViewController(new AppContext());
	});
	flushSync();
	view.shown = new Set<Track>(['annotations']); // no analysis to ask the service for at every cursor move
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

const track = () =>
	({ getBoundingClientRect: () => ({ left: 0, width: 1000 }), setPointerCapture: () => {}, releasePointerCapture: () => {} }) as unknown as HTMLElement;
const ev = (x: number, button = 0) => ({ clientX: x, button, pointerId: 1, target: document.createElement('canvas'), preventDefault() {}, stopPropagation() {} }) as unknown as PointerEvent;
const drag = (from: number, to: number) => {
	const t = track();
	view.pressSpan(ev(from), t);
	view.dragSpan(ev((from + to) / 2), t);
	view.dragSpan(ev(to), t);
	view.releaseSpan(ev(to), t);
};

describe('a span dragged on the waveform', () => {
	it('in Edit mode sets the region, puts the cursor at its start with the end mark, and asks for the dialog', () => {
		view.editMode = true;
		drag(100, 400);
		expect(view.selectionStart).toBe(16000);
		expect(view.selectionEnd).toBe(64000);
		expect(view.cursorSample).toBe(16000);
		expect(view.intervalEnd).toEqual({ start: 16000, end: 64000 });
		expect(view.annotate).toEqual({ kind: 'span', begin: 16000, end: 64000 });
		expect(view.spanDrag).toBeNull();
	});

	it('leftwards is the same span', () => {
		view.editMode = true;
		drag(400, 100);
		expect(view.annotate).toEqual({ kind: 'span', begin: 16000, end: 64000 });
		expect(view.cursorSample).toBe(16000);
	});

	it('shows its growth as the region and its length while it is dragged', () => {
		view.editMode = true;
		const t = track();
		view.pressSpan(ev(100), t);
		view.dragSpan(ev(300), t);
		expect(view.selectionStart).toBe(16000);
		expect(view.selectionEnd).toBe(48000);
		expect(view.spanReadout).toBe('2000.0 ms');
		expect(view.annotate).toBeNull();
	});

	it('in View mode only sets the region, so it can be played, with a word about Edit', () => {
		drag(100, 400);
		expect(view.selectionStart).toBe(16000);
		expect(view.selectionEnd).toBe(64000);
		expect(view.annotate).toBeNull();
		expect(view.saveNote?.text).toMatch(/Edit/);
	});

	it('within the click distance is a click: the region is as it was and nothing is asked', () => {
		view.editMode = true;
		view.selectionStart = 5;
		view.selectionEnd = 9;
		drag(100, 101);
		expect(view.selectionStart).toBe(5);
		expect(view.selectionEnd).toBe(9);
		expect(view.annotate).toBeNull();
		expect(view.spanClickGuard).toBe(false);
	});

	it('swallows the click that follows it, once, and then clicks move the cursor again', () => {
		view.editMode = true;
		drag(100, 400);
		const target = { closest: (sel: string) => (sel.includes('button') ? null : { getBoundingClientRect: () => ({ left: 0 }) }) };
		const click2 = (x: number) => view.onLaneClick({ clientX: x, target } as unknown as MouseEvent);
		click2(700);
		expect(view.cursorSample).toBe(16000);
		click2(700);
		expect(view.cursorSample).toBe(112000);
	});

	it('Escape gives it up: the region is as it was and nothing is asked', () => {
		view.editMode = true;
		view.selectionStart = 5;
		view.selectionEnd = 9;
		const t = track();
		view.pressSpan(ev(100), t);
		view.dragSpan(ev(500), t);
		window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }));
		expect(view.spanDrag).toBeNull();
		expect(view.selectionStart).toBe(5);
		expect(view.selectionEnd).toBe(9);
		view.releaseSpan(ev(500), t); // the release that follows does nothing
		expect(view.annotate).toBeNull();
	});

	it('a pointer taken away (cancel) gives it up too', () => {
		view.editMode = true;
		const t = track();
		view.pressSpan(ev(100), t);
		view.dragSpan(ev(500), t);
		view.abortSpan();
		expect(view.spanDrag).toBeNull();
		expect(view.annotate).toBeNull();
	});

	it('is not started with the right button, nor on a recording with no annotation, nor in an annotation with no lane', () => {
		view.editMode = true;
		view.pressSpan(ev(100, 2), track());
		expect(view.spanDrag).toBeNull();
		const kept = view.tierSets;
		view.tierSets = [];
		flushSync();
		view.pressSpan(ev(100), track());
		expect(view.spanDrag).toBeNull();
		view.tierSets = [{ ...kept[0], tiers: [] }];
		flushSync();
		view.pressSpan(ev(100), track());
		expect(view.spanDrag).toBeNull();
	});

	it('is not started on a control', () => {
		view.editMode = true;
		const e = { ...ev(100), target: Object.assign(document.createElement('div'), { closest: () => document.createElement('button') }) } as unknown as PointerEvent;
		view.pressSpan(e, track());
		expect(view.spanDrag).toBeNull();
	});

	it('past the end of the recording ends at its end', () => {
		view.editMode = true;
		drag(900, 1500);
		expect(view.annotate).toEqual({ kind: 'span', begin: 144000, end: 160000 });
	});

	it('scrolls on while the pointer is held outside the lane, and stops when it comes back', () => {
		vi.useFakeTimers();
		try {
			view.editMode = true;
			view.timeline = { ...createTimeline(RATE, 160000, 1000), samplesPerPixel: 40, viewStartSample: 40000 };
			const t = track();
			view.pressSpan(ev(500), t);
			view.dragSpan(ev(1100), t);
			const start = view.timeline.viewStartSample;
			vi.advanceTimersByTime(400);
			expect(view.timeline.viewStartSample).toBeGreaterThan(start);
			expect(view.spanDrag!.to).toBeGreaterThan(view.spanDrag!.from);
			view.dragSpan(ev(900), t);
			const stopped = view.timeline.viewStartSample;
			vi.advanceTimersByTime(400);
			expect(view.timeline.viewStartSample).toBe(stopped);
			view.releaseSpan(ev(900), t);
		} finally {
			vi.useRealTimers();
		}
	});
});

describe('a double-click on the waveform', () => {
	const dbl = (x: number) => ({ clientX: x, target: document.createElement('canvas') }) as unknown as MouseEvent;
	// a landmark lane to put it in (the fixture's annotation has words only)
	const withLandmarkLane = () => {
		view.tierSets = [{ ...SET, point_tiers: [{ item: 2, name: 'burst', points: [] }] }] as never;
		flushSync();
	};
	it('in Edit mode asks for a landmark there, with the cursor on it', () => {
		view.editMode = true;
		withLandmarkLane();
		view.doubleClickWave(dbl(250), track());
		expect(view.annotate).toEqual({ kind: 'point', begin: 40000, end: 40000 });
		expect(view.cursorSample).toBe(40000);
	});
	it('with no landmark lane, and none the schema could add, does nothing (there is nowhere to put it)', () => {
		view.editMode = true;
		view.doubleClickWave(dbl(250), track());
		expect(view.annotate).toBeNull();
		expect(view.cursorSample).toBeNull();
	});
	it('in View mode, or with no annotation, does nothing', () => {
		view.doubleClickWave(dbl(250), track());
		expect(view.annotate).toBeNull();
		view.editMode = true;
		view.tierSets = [];
		flushSync();
		view.doubleClickWave(dbl(250), track());
		expect(view.annotate).toBeNull();
	});
});

describe('a drag out past the edge from the edge sample', () => {
	it('is a click, not a landmark', () => {
		view.editMode = true;
		drag(1000, 1100);
		expect(view.annotate).toBeNull();
	});
});

describe('a drag zoomed in so far that a pixel is less than a sample', () => {
	it('with both ends on one sample is a landmark', () => {
		view.editMode = true;
		view.tierSets = [{ ...SET, point_tiers: [{ item: 2, name: 'burst', points: [] }] }] as never;
		flushSync();
		view.timeline = { ...createTimeline(RATE, 160000, 1000), samplesPerPixel: 1 / 32, viewStartSample: 5000 };
		drag(100, 104);
		expect(view.annotate?.kind).toBe('point');
	});
	it('is only a click when there is no landmark lane to put it in', () => {
		view.editMode = true;
		view.timeline = { ...createTimeline(RATE, 160000, 1000), samplesPerPixel: 1 / 32, viewStartSample: 5000 };
		drag(100, 104);
		expect(view.annotate).toBeNull();
	});
});

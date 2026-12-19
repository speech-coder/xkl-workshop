// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import { createTimeline } from '$lib/timeline/timeline';
import type { Track } from '$lib/tracks/tracks';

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
import { forgetAudioHint } from '$lib/audio/hint';
import { BLOCKED_MESSAGE, UNSUPPORTED_MESSAGE, describeLoadError, describePlayError } from '$lib/audio/playerror';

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

const played = vi.fn();
const she = () => view.labelTiers[0].intervals.find((i) => i.start_sample === 1 * RATE)!;
const pick = (iv: { id: string }) => {
	view.selectedRef = { item: 1, id: iv.id };
	view.intervalEnd = null;
};
const nav = (k: 'w' | 'e', at: number) => {
	view.cursorSample = at;
	view.applyNav({ timeline: view.timeline, cursorSample: at, selectionStart: k === 'w' ? at : view.selectionStart, selectionEnd: k === 'e' ? at : view.selectionEnd }, at);
};

describe('p plays the selected label', () => {
	beforeEach(() => {
		played.mockClear();
		view.waveform = { playRegion: played } as unknown as typeof view.waveform;
		view.error = '';
	});

	it('plays the selected label, with no region set', () => {
		pick(she());
		view.playSelected();
		expect(played).toHaveBeenCalledWith(1 * RATE, 2 * RATE);
	});

	it('plays the region w to e when no label is selected', () => {
		nav('w', 3 * RATE);
		nav('e', 4 * RATE);
		view.playSelected();
		expect(played).toHaveBeenCalledWith(3 * RATE, 4 * RATE);
	});

	it('plays a label selected after the region was set, not the region', () => {
		nav('w', 3 * RATE);
		nav('e', 4 * RATE);
		pick(she());
		view.playSelected();
		expect(played).toHaveBeenCalledWith(1 * RATE, 2 * RATE);
	});

	it('plays the region set while the label stayed selected', () => {
		pick(she());
		nav('w', 3 * RATE);
		nav('e', 4 * RATE);
		view.playSelected();
		expect(played).toHaveBeenCalledWith(3 * RATE, 4 * RATE);
	});

	it('says what to do when there is neither', () => {
		view.selectedRef = null;
		view.intervalEnd = null;
		view.playSelected();
		expect(played).not.toHaveBeenCalled();
		expect(view.keyMessage).toMatch(/Select a label/); // a hint (polite status), not an error (an alert)
		expect(view.error).toBeFalsy();
	});
});

describe('a annotates the region w to e', () => {
	const key = (k: string) => {
		const ev = new KeyboardEvent('keydown', { key: k, cancelable: true });
		view.onKeydown(ev);
		return ev;
	};

	it('opens the dialog on the region, and Cancel leaves it so that a opens it again', () => {
		nav('w', 3 * RATE);
		nav('e', 4 * RATE);
		const ev = key('a');
		expect(ev.defaultPrevented).toBe(true);
		expect(view.annotate).toEqual({ kind: 'span', begin: 3 * RATE, end: 4 * RATE });
		view.closeAnnotate();
		expect(view.annotate).toBeNull();
		key('a');
		expect(view.annotate).toEqual({ kind: 'span', begin: 3 * RATE, end: 4 * RATE });
	});

	it('takes the region whichever end was set first, and the last sample as the recording end', () => {
		nav('e', 159999);
		nav('w', 3 * RATE);
		key('a');
		expect(view.annotate).toEqual({ kind: 'span', begin: 3 * RATE, end: 160000 });
	});

	it('both ends on one sample is a landmark', () => {
		nav('w', 5000);
		nav('e', 5000);
		key('a');
		expect(view.annotate).toEqual({ kind: 'point', begin: 5000, end: 5000 });
	});

	it('says which end is missing and opens nothing', () => {
		key('a');
		expect(view.annotate).toBeNull();
		expect(view.keyMessage).toMatch(/Set a region first/);
		nav('w', 3 * RATE);
		key('a');
		expect(view.keyMessage).toMatch(/No region end\. Press e/);
		view.applyNav({ timeline: view.timeline, cursorSample: 0, selectionStart: null, selectionEnd: 4 * RATE }, 0);
		key('a');
		expect(view.keyMessage).toMatch(/No region start\. Press w/);
		expect(view.annotate).toBeNull();
	});

	it('asks for Edit mode in View mode', () => {
		nav('w', 3 * RATE);
		nav('e', 4 * RATE);
		view.editMode = false;
		flushSync();
		key('a');
		expect(view.annotate).toBeNull();
		expect(view.keyMessage).toMatch(/Click Edit/);
	});

	it('leaves a key typed in a text box to the box', () => {
		nav('w', 3 * RATE);
		nav('e', 4 * RATE);
		const box = document.createElement('input');
		document.body.append(box);
		const ev = new KeyboardEvent('keydown', { key: 'a', cancelable: true, bubbles: true });
		Object.defineProperty(ev, 'target', { value: box });
		view.onKeydown(ev);
		expect(view.annotate).toBeNull();
		box.remove();
	});

	it('does nothing while the dialog is open or the key list is', () => {
		nav('w', 3 * RATE);
		nav('e', 4 * RATE);
		view.annotate = { kind: 'span', begin: 100, end: 200 };
		key('a');
		expect(view.annotate).toEqual({ kind: 'span', begin: 100, end: 200 });
		view.annotate = null;
		view.helpOpen = true;
		key('a');
		expect(view.annotate).toBeNull();
	});
});

describe('p says what it plays, and w again sets the region again', () => {
	beforeEach(() => {
		played.mockClear();
		view.waveform = { playRegion: played } as unknown as typeof view.waveform;
	});

	it('names the label or the region on the status line', () => {
		pick(she());
		view.playSelected();
		expect(view.keyMessage).toMatch(/Playing the selected label \(1000\u20132000 ms\)/);
		view.selectedRef = null;
		view.intervalEnd = null;
		nav('w', 3 * RATE);
		nav('e', 4 * RATE);
		view.playSelected();
		expect(view.keyMessage).toMatch(/Playing the region/);
	});

	it('pressing w at the same sample after a label was selected makes p play the region', () => {
		const key = (k: string) => view.onKeydown(new KeyboardEvent('keydown', { key: k, cancelable: true }));
		nav('w', 3 * RATE);
		nav('e', 4 * RATE);
		pick(she());
		view.cursorSample = 3 * RATE;
		key('w');
		view.playSelected();
		expect(played).toHaveBeenLastCalledWith(3 * RATE, 4 * RATE);
	});
});

describe('a sound that will not play (W140)', () => {
	const HINT = 'Under WSL this is usually WSLg’s sound server: run desktop/wslg-audio-reset.sh.';
	const shellSays = (status: number, body = '') =>
		vi.stubGlobal('fetch', async (url: string) =>
			url === '/__shell/audio-hint' ? new Response(status === 204 ? null : body, { status, headers: status === 204 ? {} : { 'Content-Type': 'text/plain; charset=utf-8' } }) : new Promise(() => {})
		);
	beforeEach(() => forgetAudioHint());
	const settle = () => new Promise((r) => setTimeout(r, 0));

	it('is said with the shell’s hint after it, when the shell has one', async () => {
		shellSays(200, HINT);
		view.playError('No audio output was found.');
		expect(view.error).toBe('No audio output was found.');
		await settle();
		expect(view.error).toBe(`No audio output was found. ${HINT}`);
	});
	it('is said alone when the shell has nothing to add, or there is no shell', async () => {
		shellSays(204);
		view.playError('The sound did not start.');
		await settle();
		expect(view.error).toBe('The sound did not start.');
		forgetAudioHint();
		shellSays(404, 'not found');
		view.playError('The sound could not be played.');
		await settle();
		expect(view.error).toBe('The sound could not be played.');
	});
	it('gets no hint when the sound server cannot be the cause: a missing decoder, a recording that did not load', async () => {
		shellSays(200, HINT);
		for (const m of [UNSUPPORTED_MESSAGE, describeLoadError(new TypeError('Failed to fetch'))]) {
			view.playError(m);
			await settle();
			expect(view.error).toBe(m);
		}
	});
	it('gets the hint for a play that failed or stalled for a cause the system named', async () => {
		shellSays(200, HINT);
		const m = describePlayError({ name: 'AbortError', message: 'pipeline error' });
		view.playError(m);
		await settle();
		expect(view.error).toBe(`${m} ${HINT}`);
	});
	it('gets no hint when it was the autoplay rule: pressing again is the cure, not the sound server', async () => {
		shellSays(200, HINT);
		view.playError(BLOCKED_MESSAGE);
		await settle();
		expect(view.error).toBe(BLOCKED_MESSAGE);
	});
});

// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import { createTimeline } from '$lib/timeline/timeline';
import type { Track } from '$lib/tracks/tracks';
import { AppContext } from './app.svelte';
import { ViewController } from './controller.svelte';

let stop: () => void;
let view: ViewController;
beforeEach(() => {
	vi.stubGlobal('fetch', () => new Promise(() => {}));
	stop = $effect.root(() => {
		view = new ViewController(new AppContext());
	});
	flushSync();
});
afterEach(() => {
	stop();
	vi.unstubAllGlobals();
});
const slice = (f0: number, hz: number[]) => ({ f0_hz: f0, peaks: hz.map((freq_hz) => ({ freq_hz, amp: 40, hidden: false })) }) as unknown as typeof view.slice;

describe('pins on the view', () => {
	it('toggles a label, and clears them all', () => {
		view.togglePin('F2');
		view.togglePin('F0');
		expect([...view.pinned].sort()).toEqual(['F0', 'F2']);
		view.togglePin('F2');
		expect([...view.pinned]).toEqual(['F0']);
		view.togglePin('F3');
		view.clearPins();
		expect(view.pinned.size).toBe(0);
	});
	it('a pin follows the cursor: it is the same label in the next frame, and is not cleared by a move', () => {
		view.slice = slice(120, [500, 1500]);
		view.togglePin('F2');
		expect(view.pins.map((p) => p.freq_hz)).toEqual([1500]);
		view.cursorSample = 4000;
		view.slice = slice(125, [520, 1800]);
		flushSync();
		expect(view.pins.map((p) => p.freq_hz)).toEqual([1800]);
		expect(view.pinned.has('F2')).toBe(true);
	});
	it('a pin stays pinned through a frame with no such peak, and is drawn again when there is one', () => {
		view.slice = slice(120, [500, 1500, 2500]);
		view.togglePin('F3');
		view.slice = slice(120, [500]);
		expect(view.pins).toEqual([]);
		expect(view.pinned.has('F3')).toBe(true);
		view.slice = slice(120, [500, 1500, 2600]);
		expect(view.pins.map((p) => p.freq_hz)).toEqual([2600]);
	});
	it('a pin survives a new recording (a label means the same on any)', () => {
		view.togglePin('F1');
		view.selected = 'other.wav';
		flushSync();
		expect(view.pinned.has('F1')).toBe(true);
	});
});

describe('a pin keeps the slice analysed while only the detail waveform shows it', () => {
	beforeEach(() => {
		view.selected = 'r.wav';
		view.timeline = createTimeline(16000, 160000, 1000);
		view.shown = new Set<Track>(['detail']);
		flushSync();
	});
	it('asks for the slice at a seek when a value is pinned, and not when none is', () => {
		view.seek(80000);
		expect(view.sliceTimer).toBeNull();
		view.togglePin('F1');
		flushSync();
		view.seek(81000);
		expect(view.sliceTimer).not.toBeNull();
	});
	it('does not drop the slice when the formants and the spectrum are hidden, while a value is pinned', () => {
		view.shown = new Set<Track>(['formants', 'slice', 'detail']);
		view.togglePin('F1');
		flushSync();
		view.slice = slice(120, [500, 1500]);
		view.shown = new Set<Track>(['detail']);
		flushSync();
		expect(view.slice).not.toBeNull();
		expect(view.pins.map((p) => p.freq_hz)).toEqual([500]);
	});
	it('drops it again when the last pin is cleared', () => {
		view.shown = new Set<Track>(['formants', 'detail']);
		view.togglePin('F1');
		flushSync();
		view.slice = slice(120, [500]);
		view.shown = new Set<Track>(['detail']);
		flushSync();
		view.clearPins();
		flushSync();
		expect(view.slice).toBeNull();
	});
});

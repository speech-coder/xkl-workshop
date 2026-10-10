// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import TierLane from './TierLane.svelte';
import type { TimelineState } from '../timeline/timeline';

/**
 * A long interval keeps its label in view when the view is inside it. TIMIT's whole sentence is
 * one interval on the text tier; zoomed in on a word, its start is far off the left edge and the
 * tier looked empty.
 */

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

function lane(timeline: TimelineState, intervals: { id: string; start_sample: number; end_sample: number; label: string }[]) {
	mounted.push(mount(TierLane, { target: document.body, props: { name: 'text', intervals, timeline } }));
	flushSync();
	return [...document.querySelectorAll<HTMLButtonElement>('button.interval')];
}

// 16 kHz, a 46,797-sample sentence, 10 samples per pixel, scrolled 20,000 samples in.
const zoomed: TimelineState = { sampleRate: 16000, totalSamples: 46797, viewStartSample: 20000, samplesPerPixel: 10 };

describe('TierLane label', () => {
	it('moves in to the visible left edge when the interval starts off screen', () => {
		const [b] = lane(zoomed, [{ id: 'a', start_sample: 0, end_sample: 46797, label: 'She had your dark suit.' }]);
		// The interval starts 2,000 px to the left of the track.
		expect(b.style.left).toBe('-2000px');
		expect(b.style.paddingLeft).toBe('calc(0.4rem + 2000px)');
		expect(b.textContent?.trim()).toBe('She had your dark suit.');
	});

	it('leaves the padding alone for an interval that starts on screen', () => {
		const [b] = lane(zoomed, [{ id: 'w', start_sample: 21000, end_sample: 22000, label: 'dark' }]);
		expect(b.style.paddingLeft).toBe('calc(0.4rem + 0px)');
	});

	it('does it per interval, so a visible word beside a long one is unaffected', () => {
		const bs = lane(zoomed, [
			{ id: 'long', start_sample: 0, end_sample: 21000, label: 'long' },
			{ id: 'next', start_sample: 21000, end_sample: 22000, label: 'next' }
		]);
		expect(bs.map((b) => b.style.paddingLeft)).toEqual(['calc(0.4rem + 2000px)', 'calc(0.4rem + 0px)']);
	});
});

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

function lane(
	timeline: TimelineState,
	intervals: { id: string; start_sample: number; end_sample: number; label: string }[],
	extra: Record<string, unknown> = {}
) {
	mounted.push(mount(TierLane, { target: document.body, props: { name: 'text', intervals, timeline, ...extra } }));
	flushSync();
	return [...document.querySelectorAll<HTMLButtonElement>('button.interval')];
}

// 16 kHz, a 46,797-sample sentence, 10 samples per pixel, scrolled 20,000 samples in.
const zoomed: TimelineState = { sampleRate: 16000, totalSamples: 46797, viewStartSample: 20000, samplesPerPixel: 10 };

describe('TierLane label', () => {
	it('keeps a long interval in the lane, starting at its left edge, when it began off screen', () => {
		const [b] = lane(zoomed, [{ id: 'a', start_sample: 0, end_sample: 46797, label: 'She had your dark suit.' }]);
		// It started 2,000 px to the left of the lane and ends 2,679.7 px into it: the box is cut to the lane,
		// so its label is where the reader looks.
		expect(b.style.left).toBe('0px');
		expect(parseFloat(b.style.width)).toBeCloseTo(2679.7, 1);
		expect(b.classList.contains('clipped')).toBe(true);
		expect(b.textContent?.trim()).toBe('She had your dark suit.');
	});

	it('leaves an interval that starts in the lane exactly as it is', () => {
		const [b] = lane(zoomed, [{ id: 'w', start_sample: 21000, end_sample: 22000, label: 'dark' }]);
		expect(b.style.left).toBe('100px');
		expect(b.style.width).toBe('100px');
		expect(b.classList.contains('clipped')).toBe(false);
	});

	it('draws nothing for an interval that ended before the lane began', () => {
		const bs = lane(zoomed, [
			{ id: 'gone', start_sample: 18000, end_sample: 19500, label: 'il' },
			{ id: 'edge', start_sample: 19500, end_sample: 20000, label: 'ends at the edge' },
			{ id: 'in', start_sample: 20000, end_sample: 21000, label: 'dark' }
		]);
		expect(bs.map((b) => b.textContent?.trim())).toEqual(['dark']);
	});

	it('never lets two labels share a spot at the left edge: il and gatto (the regression)', () => {
		// "il" ended before the lane began; its padding used to push its box back in, over "gatto" and "della".
		const bs = lane(zoomed, [
			{ id: 'il', start_sample: 18200, end_sample: 19900, label: 'il' },
			{ id: 'gatto', start_sample: 19900, end_sample: 20600, label: 'gatto' },
			{ id: 'della', start_sample: 20600, end_sample: 21700, label: 'della' }
		]);
		expect(bs.map((b) => b.textContent?.trim())).toEqual(['gatto', 'della']);
		const boxes = bs.map((b) => ({ left: parseFloat(b.style.left), right: parseFloat(b.style.left) + parseFloat(b.style.width) }));
		for (let i = 1; i < boxes.length; i++) expect(boxes[i].left).toBeGreaterThanOrEqual(boxes[i - 1].right - 0.01);
	});

	it('draws no left rule on a box whose own boundary is off screen', () => {
		const [cut, whole] = lane(zoomed, [
			{ id: 'cut', start_sample: 19000, end_sample: 20500, label: 'cut' },
			{ id: 'whole', start_sample: 20500, end_sample: 21000, label: 'whole' }
		]);
		expect(cut.classList.contains('clipped')).toBe(true);
		expect(whole.classList.contains('clipped')).toBe(false);
	});
});

describe('TierLane double-click', () => {
	const ivs = [
		{ id: 'a', start_sample: 21000, end_sample: 22000, label: 'dark' },
		{ id: 'b', start_sample: 22000, end_sample: 23000, label: 'suit' }
	];

	it('asks to zoom to the interval that was double-clicked, and only that one', () => {
		const zoomed: string[] = [];
		const [a, b] = lane(zoomed_view(), ivs, { onZoom: (iv: { id: string }) => zoomed.push(iv.id) });
		b.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
		expect(zoomed).toEqual(['b']);
		a.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
		expect(zoomed).toEqual(['b', 'a']);
	});

	it('leaves a single click to select, not to zoom', () => {
		const zoomed: string[] = [];
		const selected: string[] = [];
		const [a] = lane(zoomed_view(), ivs, {
			onZoom: (iv: { id: string }) => zoomed.push(iv.id),
			onSelect: (iv: { id: string }) => selected.push(iv.id)
		});
		a.click();
		expect(selected).toEqual(['a']);
		expect(zoomed).toEqual([]);
	});
});

function zoomed_view(): TimelineState {
	return { sampleRate: 16000, totalSamples: 46797, viewStartSample: 20000, samplesPerPixel: 10 };
}

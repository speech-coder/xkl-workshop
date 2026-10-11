// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import PointLane from './PointLane.svelte';
import type { TimelineState } from '../timeline/timeline';

/** A double-click on a landmark asks to zoom to it; one on empty space asks for nothing. */

let mounted: ReturnType<typeof mount>[] = [];
beforeEach(() => {
	// happy-dom has no canvas: a stand-in context that accepts the drawing calls.
	const ctx = new Proxy({}, { get: (_t, prop) => (prop === 'measureText' ? () => ({ width: 0 }) : () => {}), set: () => true });
	vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation(() => ctx as never);
});
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
	vi.restoreAllMocks();
});

// 16 kHz, one second in 800 px: 20 samples per pixel. Landmarks at 0.25 s (x=200) and 0.75 s (x=600).
const view: TimelineState = { sampleRate: 16000, totalSamples: 16000, viewStartSample: 0, samplesPerPixel: 20 };
const points = [
	{ t_s: 0.25, text: 'V' },
	{ t_s: 0.75, text: 'Sc' }
];

function lane() {
	const calls = { zoom: [] as number[], select: [] as number[] };
	mounted.push(
		mount(PointLane, {
			target: document.body,
			props: {
				name: 'LM',
				points,
				timeline: view,
				width: 800,
				onZoom: (s: number) => calls.zoom.push(s),
				onSelect: (s: number) => calls.select.push(s)
			}
		})
	);
	flushSync();
	const canvas = document.querySelector('canvas') as HTMLCanvasElement;
	// the canvas sits at the left edge of the page: clientX is x
	vi.spyOn(canvas, 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, right: 800, bottom: 40, width: 800, height: 40, x: 0, y: 0, toJSON() {} });
	const dbl = (x: number) => canvas.dispatchEvent(new MouseEvent('dblclick', { bubbles: true, clientX: x }));
	const click = (x: number) => canvas.dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: x }));
	return { calls, dbl, click, canvas };
}

describe('PointLane double-click', () => {
	it('zooms to the landmark under the pointer, as the sample the annotator put it at', () => {
		const { calls, dbl } = lane();
		dbl(201); // a pixel from the first landmark
		expect(calls.zoom).toEqual([4000]);
		dbl(598);
		expect(calls.zoom).toEqual([4000, 12000]);
	});

	it('asks for nothing on empty space', () => {
		const { calls, dbl } = lane();
		dbl(400);
		expect(calls.zoom).toEqual([]);
	});

	it('a click on a landmark stops there, so the page does not overwrite the snap with the pixel', () => {
		const { canvas } = lane();
		const hit = new MouseEvent('click', { bubbles: true, cancelable: true, clientX: 203 }); // 3 px off the landmark
		canvas.dispatchEvent(hit);
		expect(hit.cancelBubble).toBe(true);
	});

	it('a click on empty space bubbles, so the page seeks to the pixel', () => {
		const { canvas } = lane();
		const miss = new MouseEvent('click', { bubbles: true, cancelable: true, clientX: 400 });
		canvas.dispatchEvent(miss);
		expect(miss.cancelBubble).toBe(false);
	});

	it('leaves a single click to select the landmark, not to zoom', () => {
		const { calls, click } = lane();
		click(200);
		expect(calls.select).toEqual([4000]);
		expect(calls.zoom).toEqual([]);
	});
});

// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import SideShade from './SideShade.svelte';
import TierLane from './TierLane.svelte';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

// 10 samples to a pixel, scrolled 1000 samples in
const timeline = { sampleRate: 16000, totalSamples: 40000, viewStartSample: 1000, samplesPerPixel: 10 };
const at = (s: string) => {
	const e = document.querySelector<HTMLElement>(s)!;
	return [parseFloat(e.style.left), parseFloat(e.style.width)];
};

describe('the two sides of the popup\'s boundary (design 22 step 4)', () => {
	it('lights one side and hatches the other, placed by the timeline, over a track that begins after the gutter', () => {
		mounted.push(mount(SideShade, { target: document.body, props: { lit: [2000, 3000], dim: [3000, 6000], timeline, width: 800, gutter: '90px' } }));
		flushSync();
		expect(at('.side-lit')).toEqual([100, 100]);
		expect(at('.side-dim')).toEqual([200, 300]);
		const layer = document.querySelector<HTMLElement>('.sides-layer')!;
		expect([layer.style.left, layer.style.width, layer.getAttribute('aria-hidden')]).toEqual(['90px', '800px', 'true']);
	});

	it('is drawn in a lane that is handed sides, and not in one that is not', () => {
		const props = { name: 'text', intervals: [], timeline };
		mounted.push(mount(TierLane, { target: document.body, props }));
		flushSync();
		expect(document.querySelector('.sides-layer')).toBeNull();
		mounted.push(mount(TierLane, { target: document.body, props: { ...props, sides: { lit: [1000, 1500], dim: [1500, 2000] } } }));
		flushSync();
		expect(document.querySelectorAll('.track.sided .sides-layer')).toHaveLength(1); // the selected label's fill is off then
		expect(document.querySelectorAll('.track.sided')).toHaveLength(1);
		expect(at('.side-dim')).toEqual([50, 50]);
	});
});

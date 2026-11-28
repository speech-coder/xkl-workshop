// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import TraceLane from './TraceLane.svelte';
import type { TimelineState } from '../timeline/timeline';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

const timeline = { sampleRate: 16000, totalSamples: 16000, samplesPerPixel: 16, scrollSample: 0 } as unknown as TimelineState;
const layer = { t0: [0, 160, 320], hop_samples: 160, values: [0, 120, 180] } as never;

function lane(extra: Record<string, unknown>) {
	mounted.push(mount(TraceLane, { target: document.body, props: { name: 'f0', layer, timeline, width: 400, unit: 'Hz', gapBelow: 0, ...extra } }));
	flushSync();
	return document.querySelector<HTMLElement>('.trace')!;
}

describe('the F0 lane (design 19, §2)', () => {
	it('is as tall as it is told to be', () => {
		expect(lane({ height: 76 }).style.height).toBe('76px');
	});
	it('says the span of a fixed axis in its legend, not the range of the data', () => {
		lane({ height: 76, axis: { min: 50, max: 500 } });
		expect(document.querySelector('.range')!.textContent).toBe('50 … 500 Hz');
	});
	it('without an axis the legend is the range of the voiced values', () => {
		lane({});
		expect(document.querySelector('.range')!.textContent).toBe('120 … 180 Hz');
	});
});

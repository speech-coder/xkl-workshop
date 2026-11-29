// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import SignalTip from './SignalTip.svelte';
import type { TimelineState } from '../timeline/timeline';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});
const timeline: TimelineState = { sampleRate: 16000, totalSamples: 160000, viewStartSample: 0, samplesPerPixel: 10 };
const interval = { kind: 'interval' as const, start: 1600, end: 3200, label: 'dark' };
const show = (props: Record<string, unknown>) => {
	mounted.push(mount(SignalTip, { target: document.body, props: { item: interval, pointer: { clientX: 50, clientY: 60 }, timeline, width: 400, ...props } }));
	flushSync();
};

describe('the tip over the signal', () => {
	it('says the label and the length, and shades the span at the x the timeline gives', () => {
		show({});
		expect(document.querySelector('[data-signal-tip]')!.textContent).toBe('dark 100 ms');
		const shade = document.querySelector<HTMLElement>('.shade')!;
		expect(shade.style.left).toBe('160px');
		expect(shade.style.width).toBe('160px');
	});
	it('says a landmark\'s time', () => {
		show({ item: { kind: 'landmark', sample: 8000, label: 'p' } });
		expect(document.querySelector('[data-signal-tip]')!.textContent).toBe('p 0.500 s');
		expect(document.querySelector('.shade')).toBeNull();
	});
	it('is nothing with no item or no pointer', () => {
		show({ item: null });
		expect(document.querySelector('[data-signal-tip]')).toBeNull();
		document.body.innerHTML = '';
		show({ pointer: null });
		expect(document.querySelector('[data-signal-tip]')).toBeNull();
	});
	it('can have the tip or the shade turned off, each alone', () => {
		show({ tip: false });
		expect(document.querySelector('[data-signal-tip]')).toBeNull();
		expect(document.querySelector('.shade')).not.toBeNull();
		document.body.innerHTML = '';
		show({ shade: false });
		expect(document.querySelector('[data-signal-tip]')).not.toBeNull();
		expect(document.querySelector('.shade')).toBeNull();
	});
	it('writes the length in the unit it is told to', () => {
		show({ durationUnit: 's' });
		expect(document.querySelector('[data-signal-tip]')!.textContent).toBe('dark 0.10 s');
	});
});

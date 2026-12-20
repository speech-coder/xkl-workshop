// @vitest-environment happy-dom
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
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

const itemLine = () => document.querySelector('[data-tip-item]')?.textContent ?? null;
const readoutLine = () => document.querySelector('[data-tip-readout]')?.textContent ?? null;

describe('the tip over the signal', () => {
	it('says the label and the length, and shades the span at the x the timeline gives', () => {
		show({});
		expect(itemLine()).toBe('dark,\u00a0length: 100 ms');
		const shade = document.querySelector<HTMLElement>('.shade')!;
		expect(shade.style.left).toBe('160px');
		expect(shade.style.width).toBe('160px');
	});
	it('says a landmark\'s time, in milliseconds', () => {
		show({ item: { kind: 'landmark', sample: 8000, label: 'p' } });
		expect(itemLine()).toBe('p,\u00a0at: 500 ms');
		expect(document.querySelector('.shade')).toBeNull();
	});
	it('says the time under the pointer and the track\'s reading on a line below the item (W137)', () => {
		show({ sample: 13856, reading: 'F0: 120 Hz' });
		expect(itemLine()).toBe('dark,\u00a0length: 100 ms');
		expect(readoutLine()).toBe('time: 866 ms · F0: 120 Hz');
	});
	it('shows the time with no item: the tip no longer needs a chosen lane (W137)', () => {
		show({ item: null, sample: 8000 });
		expect(itemLine()).toBeNull();
		expect(readoutLine()).toBe('time: 500 ms');
		document.body.innerHTML = '';
		show({ item: null, sample: null, reading: 'energy: -29 dB' });
		expect(readoutLine()).toBe('energy: -29 dB');
	});
	it('is not shown with the time when the tip is turned off', () => {
		show({ item: null, sample: 8000, tip: false });
		expect(document.querySelector('[data-signal-tip]')).toBeNull();
	});
	it('is nothing with no item and no time, or no pointer', () => {
		show({ item: null });
		expect(document.querySelector('[data-signal-tip]')).toBeNull();
		document.body.innerHTML = '';
		show({ pointer: null, sample: 8000, reading: 'F0: 120 Hz' });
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
		expect(itemLine()).toBe('dark,\u00a0length: 0.10 s');
	});
});

describe('SignalTip width (W145)', () => {
	const css = readFileSync(join(dirname(fileURLToPath(import.meta.url)), 'SignalTip.svelte'), 'utf8');
	const rule = (sel: string) => {
		const at = css.indexOf(`${sel} {`);
		return at < 0 ? '' : css.slice(at, css.indexOf('}', at));
	};
	it('is narrow, and its lines wrap rather than run on, end in an ellipsis or lose their end', () => {
		expect(rule('.tip')).toContain('max-width: min(18rem, 100vw)');
		for (const r of [rule('.tip'), rule('.tip-line')]) {
			expect(r).not.toContain('nowrap');
			expect(r).not.toContain('ellipsis');
			expect(r).not.toContain('line-clamp');
		}
	});

	it('takes its own width wherever it stands, so that near the right edge it is measured whole and goes left of the pointer (review finding)', () => {
		expect(rule('.tip')).toContain('width: max-content');
	});
});

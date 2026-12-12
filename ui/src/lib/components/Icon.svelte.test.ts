// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import Icon, { ICONS } from './Icon.svelte';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

describe('Icon', () => {
	it('has the icons recording needs, each with a shape', () => {
		for (const n of ['mic', 'record', 'play', 'stop'] as const) expect(ICONS[n].length, n).toBeGreaterThan(0);
	});
	it('is stroked and empty inside, as every icon of the page is', () => {
		mounted.push(mount(Icon, { target: document.body, props: { name: 'mic' } }));
		flushSync();
		const svg = document.querySelector('svg.icon')!;
		expect(svg.getAttribute('viewBox')).toBe('0 0 24 24');
		expect(svg.getAttribute('fill')).toBe('none');
		expect(svg.getAttribute('stroke')).toBe('currentColor');
		expect(svg.getAttribute('aria-hidden')).toBe('true');
	});
	it('can be filled with the colour of the text (the dot of a recording)', () => {
		mounted.push(mount(Icon, { target: document.body, props: { name: 'record', filled: true } }));
		flushSync();
		expect(document.querySelector('svg.icon')!.getAttribute('fill')).toBe('currentColor');
	});
});

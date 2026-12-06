// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import CompactText from './CompactText.svelte';

let mounted: ReturnType<typeof mount>[] = [];
let width = 0;
beforeEach(() => {
	// no layout in this environment: 10 px a character, and the width the test says
	vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({ font: '', measureText: (s: string) => ({ width: s.length * 10 }) } as unknown as CanvasRenderingContext2D);
	vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => width);
});
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
	vi.restoreAllMocks();
});

const NAME = 'SPEAKER_MGDB/Audio_and_labels/001/MGDB_001_v1';
function show(text = NAME, w = 0) {
	width = w;
	mounted.push(mount(CompactText, { target: document.body, props: { text } }));
	flushSync();
	return document.querySelector('.compact') as HTMLElement;
}

describe('CompactText', () => {
	it('shows the whole text where there is room', () => {
		expect(show(NAME, 1000).textContent).toBe(NAME);
	});
	it('shows the whole text where nothing is measured (no layout yet)', () => {
		expect(show(NAME, 0).textContent).toBe(NAME);
	});
	it('cuts it in the middle where there is not: the start, an ellipsis, the end, and no wider than the room', () => {
		const el = show(NAME, 240);
		const t = el.textContent!;
		expect(t.length).toBeLessThanOrEqual(24);
		expect(t.startsWith('SPEAKER')).toBe(true);
		expect(t.endsWith('MGDB_001_v1')).toBe(true);
		expect(t).toContain('…');
	});
	it('keeps the whole text in data-full, for the tooltip and for tests', () => {
		expect(show(NAME, 240).getAttribute('data-full')).toBe(NAME);
	});
});

// @vitest-environment happy-dom
import { afterEach, describe, expect, it } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import FormantLane from './FormantLane.svelte';

const mounted: object[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted.length = 0;
	document.body.innerHTML = '';
});
const peaks = [{ freq_hz: 713, amp: 54, hidden: false }, { freq_hz: 1969, amp: 39, hidden: true }];
function lane(props: Record<string, unknown> = {}) {
	const pinned: string[] = [];
	let cleared = 0;
	mounted.push(mount(FormantLane, { target: document.body, props: { f0Hz: 239, peaks, rmsDb: 52, atMs: 1250.43, pinned: new Set<string>(), onPin: (l: string) => pinned.push(l), onClear: () => cleared++, ...props } }));
	flushSync();
	return { pinned, cleared: () => cleared };
}
const chip = (label: string) => [...document.querySelectorAll<HTMLButtonElement>('button.cell')].find((b) => b.textContent?.trim().startsWith(label))!;

describe('the chips are buttons that pin', () => {
	it('has a button for F0 and for each peak, none pressed, and none for RMS', () => {
		lane();
		expect([...document.querySelectorAll('button.cell')].map((b) => b.textContent?.trim().split(/\s/)[0])).toEqual(['F0', 'F1', 'F2']);
		for (const b of document.querySelectorAll('button.cell')) expect(b.getAttribute('aria-pressed')).toBe('false');
	});
	it('says value, unit, level and the time instant, as its name and as its hover text', () => {
		lane();
		expect(chip('F1').getAttribute('aria-label')).toBe('F1 713 Hz, 54 dB, at 1250.4 ms');
		expect(chip('F1').title).toBe('F1 713 Hz, 54 dB, at 1250.4 ms');
		// F2 is an inferred peak (the `*`): the star has no title of its own, so the name says it
		expect(chip('F2').getAttribute('aria-label')).toBe('F2 1969 Hz, 39 dB, inferred, at 1250.4 ms');
		expect(chip('F2').title).toBe('F2 1969 Hz, 39 dB, inferred, at 1250.4 ms');
		expect(chip('F0').getAttribute('aria-label')).toBe('F0 239 Hz, at 1250.4 ms');
	});
	it('a click asks for the pin of its label', () => {
		const l = lane();
		chip('F1').click();
		chip('F0').click();
		expect(l.pinned).toEqual(['F1', 'F0']);
	});
	it('a pinned chip is pressed', () => {
		lane({ pinned: new Set(['F2']) });
		expect(chip('F2').getAttribute('aria-pressed')).toBe('true');
		expect(chip('F1').getAttribute('aria-pressed')).toBe('false');
	});
	it('a pin with no peak in this frame stays as a pressed, dimmed chip that unpins', () => {
		const l = lane({ pinned: new Set(['F5']) });
		const b = chip('F5');
		expect(b.getAttribute('aria-pressed')).toBe('true');
		expect(b.className).toContain('absent');
		expect(b.getAttribute('aria-label')).toBe('F5 is not in this frame');
		b.click();
		expect(l.pinned).toEqual(['F5']);
	});
	it('F0 pinned while unvoiced is the same: pressed and absent', () => {
		lane({ f0Hz: 0, pinned: new Set(['F0']) });
		expect(chip('F0').getAttribute('aria-pressed')).toBe('true');
		expect(chip('F0').className).toContain('absent');
	});
	it('shows Clear pins only while something is pinned, and it asks to clear', () => {
		lane();
		expect(document.body.textContent).not.toContain('Clear pins');
		unmount(mounted.pop()!);
		document.body.innerHTML = '';
		const l = lane({ pinned: new Set(['F1']) });
		const clear = [...document.querySelectorAll('button')].find((b) => b.textContent?.includes('Clear pins'))!;
		clear.click();
		expect(l.cleared()).toBe(1);
	});
	it('the F0 chip no longer wears the accent, which would read as pinned', () => {
		const css = readFileSync(join(dirname(fileURLToPath(import.meta.url)), 'FormantLane.svelte'), 'utf8');
		expect(css).not.toMatch(/\.cell\.f0\s*\{[^}]*var\(--accent\)/);
	});
	it('hovering a pinned chip does not repaint its border (the hover rule is for chips that are not pinned)', () => {
		const css = readFileSync(join(dirname(fileURLToPath(import.meta.url)), 'FormantLane.svelte'), 'utf8');
		expect(css).toMatch(/button\.cell:not\(\.pinned\):hover\s*\{/);
		expect(css).not.toMatch(/button\.cell:hover\s*\{/);
	});
	it('on a coarse pointer a chip is 44 px tall', () => {
		const css = readFileSync(join(dirname(fileURLToPath(import.meta.url)), 'FormantLane.svelte'), 'utf8');
		expect(css).toMatch(/@media \(pointer: coarse\)\s*\{[^}]*button\.cell[^}]*min-block-size:\s*44px/);
	});
});

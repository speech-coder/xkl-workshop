// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import { BINDINGS } from '../timeline/keys';
import KeyHelp from './KeyHelp.svelte';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

function show(open = true) {
	let closed = 0;
	mounted.push(mount(KeyHelp, { target: document.body, props: { open, onClose: () => closed++ } }));
	flushSync();
	const dialog = () => document.querySelector('dialog') as HTMLDialogElement;
	return { dialog, closed: () => closed };
}

describe('KeyHelp', () => {
	it('is a modal dialog of the page, titled, with every binding in it, open only when asked', () => {
		const shut = show(false);
		expect(shut.dialog().open).toBe(false);
		document.body.innerHTML = '';
		const v = show();
		expect(v.dialog().open).toBe(true);
		expect(v.dialog().getAttribute('aria-labelledby')).toBe(v.dialog().querySelector('h2')!.id);
		expect(v.dialog().querySelector('h2')!.textContent).toBe('Keyboard commands');
		expect(v.dialog().querySelectorAll('dt kbd')).toHaveLength(BINDINGS.length);
	});
	it('has one Close button, named, at the foot, which has the focus and closes it', async () => {
		const v = show();
		const all = Array.from(v.dialog().querySelectorAll<HTMLButtonElement>('button')).filter((b) => b.textContent!.trim() === 'Close' || b.getAttribute('aria-label') === 'Close');
		expect(all).toHaveLength(1);
		const x = v.dialog().querySelector<HTMLButtonElement>('button.close')!;
		expect(x).toBe(all[0]);
		expect(x.closest('.actions')).not.toBeNull();
		expect(document.activeElement).toBe(x);
		x.click();
		expect(v.closed()).toBe(1);
	});
	it('closes on Escape through its owner, so that the page and the element do not disagree', () => {
		const v = show();
		const e = new Event('cancel', { cancelable: true });
		v.dialog().dispatchEvent(e);
		expect(e.defaultPrevented).toBe(true);
		expect(v.closed()).toBe(1);
	});
	it('closes on ?, which the page cannot hear while a modal dialog is open', () => {
		const v = show();
		v.dialog().dispatchEvent(new KeyboardEvent('keydown', { key: '?', bubbles: true, cancelable: true }));
		expect(v.closed()).toBe(1);
	});
	it('closes on a click on its backdrop, and not on one inside it', () => {
		const v = show();
		v.dialog().querySelector('.groups')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
		expect(v.closed()).toBe(0);
		v.dialog().dispatchEvent(new Event('pointerdown', { bubbles: true }));
		v.dialog().dispatchEvent(new Event('pointerup', { bubbles: true }));
		v.dialog().dispatchEvent(new MouseEvent('click', { bubbles: true }));
		expect(v.closed()).toBe(1);
	});
	it('scrolls its list and keeps its header and footer, so it is never taller than the window', () => {
		const v = show();
		const kids = Array.from(v.dialog().querySelector('.content')!.children);
		expect(kids.map((c) => c.tagName)).toEqual(['HEADER', 'DIV', 'FOOTER']);
		expect(kids[1].classList.contains('scroll')).toBe(true);
		expect(kids[1].querySelectorAll('dt')).toHaveLength(BINDINGS.length);
	});
});

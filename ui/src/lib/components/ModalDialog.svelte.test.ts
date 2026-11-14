// @vitest-environment happy-dom
import { createRawSnippet, flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import source from './ModalDialog.svelte?raw';
import ModalDialog from './ModalDialog.svelte';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

const inner = createRawSnippet(() => ({ render: () => '<h2 id="t">Title</h2>' }));
function show(props: Record<string, unknown> = {}) {
	const calls: string[] = [];
	const target = document.body;
	const state = $state({ open: true, busy: false, ...props });
	const m = mount(ModalDialog, { target, props: Object.assign(state, { labelledBy: 't', children: inner, onClose: () => calls.push('close'), onOpen: () => calls.push('open') }) });
	mounted.push(m);
	flushSync();
	const dialog = () => document.querySelector('dialog')!;
	const outside = () => {
		dialog().dispatchEvent(new Event('pointerdown', { bubbles: true }));
		dialog().dispatchEvent(new Event('pointerup', { bubbles: true }));
		dialog().dispatchEvent(new MouseEvent('click', { bubbles: true }));
	};
	return { calls, dialog, state, m, outside };
}

describe('ModalDialog', () => {
	it('is a modal dialog titled by the element it is given, and open to begin with', () => {
		const v = show();
		expect(v.dialog().open).toBe(true);
		expect(v.dialog().getAttribute('aria-labelledby')).toBe('t');
		expect(v.dialog().querySelector('#t')!.textContent).toBe('Title');
		expect(v.calls).toEqual(['open']);
	});
	it('follows `open`, and says so once each time it opens', () => {
		const v = show({ open: false });
		expect(v.dialog().open).toBe(false);
		expect(v.calls).toEqual([]);
		v.state.open = true;
		flushSync();
		expect(v.dialog().open).toBe(true);
		expect(v.calls).toEqual(['open']);
		v.state.open = false;
		flushSync();
		expect(v.dialog().open).toBe(false);
		expect(v.calls).toEqual(['open']);
	});
	it('Escape (the cancel event) asks the owner and does not close it itself', () => {
		const v = show();
		const e = new Event('cancel', { cancelable: true });
		v.dialog().dispatchEvent(e);
		expect(e.defaultPrevented).toBe(true);
		expect(v.calls).toEqual(['open', 'close']);
		expect(v.dialog().open).toBe(true);
	});
	it('a click outside asks the owner; a click inside, or a press that began inside, does not', () => {
		const v = show();
		v.dialog().querySelector('#t')!.dispatchEvent(new Event('pointerdown', { bubbles: true }));
		v.dialog().querySelector('#t')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
		v.dialog().dispatchEvent(new MouseEvent('click', { bubbles: true }));
		expect(v.calls).toEqual(['open']);
		v.outside();
		expect(v.calls).toEqual(['open', 'close']);
	});
	it('a press that began on the backdrop and ended over the content is not a click outside either', () => {
		const v = show();
		v.dialog().dispatchEvent(new Event('pointerdown', { bubbles: true }));
		v.dialog().querySelector('#t')!.dispatchEvent(new Event('pointerup', { bubbles: true }));
		v.dialog().dispatchEvent(new MouseEvent('click', { bubbles: true }));
		expect(v.calls).toEqual(['open']);
	});
	it('a dialog the browser closed (a second Escape while the owner refuses) is opened again; one the owner closed is not', () => {
		const v = show({ busy: true });
		const d = v.dialog();
		d.close();
		d.dispatchEvent(new Event('close'));
		flushSync();
		expect(d.open).toBe(true);
		v.state.open = false;
		flushSync();
		d.dispatchEvent(new Event('close'));
		expect(d.open).toBe(false);
	});
	it('a click with no press before it is not a click outside, even after a gesture that was ignored while busy', () => {
		const v = show({ busy: true });
		v.outside();
		v.state.busy = false;
		flushSync();
		v.dialog().dispatchEvent(new MouseEvent('click', { bubbles: true }));
		expect(v.calls).toEqual(['open']);
	});
	it('a click in its padding is a click inside', () => {
		const v = show();
		const pad = v.dialog().querySelector('.content')!;
		pad.dispatchEvent(new Event('pointerdown', { bubbles: true }));
		pad.dispatchEvent(new MouseEvent('click', { bubbles: true }));
		expect(v.calls).toEqual(['open']);
	});
	it('while busy, neither Escape nor a click outside does anything', () => {
		const v = show({ busy: true });
		v.dialog().dispatchEvent(new Event('cancel', { cancelable: true }));
		v.outside();
		expect(v.calls).toEqual(['open']);
	});
	it('is closed, not only taken out of the page, when it goes', () => {
		const v = show();
		const d = v.dialog();
		unmount(v.m);
		mounted = [];
		flushSync();
		expect(d.open).toBe(false);
	});
	it('takes its width from the size, and has no padding of its own when it says so', () => {
		const v = show({ size: 'xl', padded: false });
		expect(v.dialog().classList.contains('xl')).toBe(true);
		expect(v.dialog().querySelector('.content')!.classList.contains('padded')).toBe(false);
	});
	it('passes a key pressed in it to the caller', () => {
		const keys: string[] = [];
		const v = show({ onKey: (e: KeyboardEvent) => keys.push(e.key) });
		v.dialog().dispatchEvent(new KeyboardEvent('keydown', { key: '?', bubbles: true }));
		expect(keys).toEqual(['?']);
	});
});

describe('the frame is the only place a dialog is made', () => {
	it('is used by every dialog of the page, and no other component has a <dialog> of its own', async () => {
		const files = import.meta.glob('./*.svelte', { query: '?raw', import: 'default', eager: true }) as Record<string, string>;
		const own = Object.entries(files).filter(([f, text]) => /^\s*<dialog[\s>]/m.test(text) && !f.endsWith('/ModalDialog.svelte')).map(([f]) => f);
		expect(own).toEqual([]);
		for (const f of ['ChoiceDialog', 'GoToTime', 'KeyHelp', 'LaneDialog', 'NewAnnotation']) expect(files[`./${f}.svelte`]).toContain('<ModalDialog');
		expect(source).toContain('showModal');
	});
});

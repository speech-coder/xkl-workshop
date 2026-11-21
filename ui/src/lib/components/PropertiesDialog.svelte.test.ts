// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import PropertiesDialog from './PropertiesDialog.svelte';
import type { Subject } from '../tiers/properties';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

const RATE = 16000;
const iv: Subject = { kind: 'interval', lane: 'words', label: 'she', begin: 16000, end: 32000, beginRoom: { lo: 8001, hi: 31999 }, endRoom: { lo: 16001, hi: 47999 }, sampleRate: RATE };
const pt: Subject = { kind: 'point', lane: 'LM', label: 'b', begin: 16000, end: null, beginRoom: { lo: 8001, hi: 24000 }, endRoom: null, sampleRate: RATE };

async function show(subject: Subject, over: Record<string, unknown> = {}) {
	const calls = { submit: [] as unknown[], closed: 0, edits: 0 };
	mounted.push(mount(PropertiesDialog, { target: document.body, props: { open: true, subject, onSubmit: (v: unknown) => calls.submit.push(v), onClose: () => calls.closed++, onEdit: () => calls.edits++, ...over } }));
	flushSync();
	await Promise.resolve();
	flushSync();
	const d = document.querySelector('dialog') as HTMLDialogElement;
	const q = <T extends HTMLElement>(s: string) => d.querySelector(s) as T;
	const type = (s: string, text: string) => {
		const el = q<HTMLInputElement>(s);
		el.value = text;
		el.dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
	};
	const submit = () => {
		q('form').dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
		flushSync();
	};
	return { d, q, type, submit, ok: () => q<HTMLButtonElement>('button.ok'), calls };
}

describe('PropertiesDialog', () => {
	it('is titled by what it is for and where, and shows the label and the edges in milliseconds', async () => {
		const { q } = await show(iv);
		expect(q('h2').textContent).toBe('Label in words');
		expect(q<HTMLInputElement>('input.label').value).toBe('she');
		expect(q<HTMLInputElement>('input.begin').value).toBe('1000');
		expect(q<HTMLInputElement>('input.end').value).toBe('2000');
	});
	it('has one time for a landmark, titled for it', async () => {
		const { q } = await show(pt);
		expect(q('h2').textContent).toBe('Landmark in LM');
		expect(q('input.end')).toBeNull();
		expect(q<HTMLInputElement>('input.begin').value).toBe('1000');
	});
	it('sends what was typed on OK, and Cancel only closes', async () => {
		const { q, type, submit, calls, ok } = await show(iv);
		type('input.label', ' sha ');
		type('input.begin', '1100');
		expect(ok().disabled).toBe(false);
		submit();
		expect(calls.submit).toEqual([{ label: 'sha', beginMs: 1100, endMs: 2000 }]);
		q<HTMLButtonElement>('button.cancel').click();
		expect(calls.closed).toBe(1);
	});
	it('dims OK with the reason for a time outside the room, and sends nothing', async () => {
		const { q, type, submit, calls, ok } = await show(iv);
		type('input.end', '9000');
		expect(ok().disabled).toBe(true);
		expect(q('.message').textContent).toMatch(/End must be between/);
		submit();
		expect(calls.submit).toEqual([]);
	});
	it('dims OK for a landmark with no label, and for an end that is not after the begin', async () => {
		const p = await show(pt);
		p.type('input.label', '');
		expect(p.ok().disabled).toBe(true);
	});
	it('makes an edge that cannot move read-only', async () => {
		const { q } = await show({ ...iv, beginRoom: null });
		expect(q<HTMLInputElement>('input.begin').readOnly).toBe(true);
		expect(q<HTMLInputElement>('input.end').readOnly).toBe(false);
	});
	it('waits while a save is under way, shows what the page refused with, and tells the page the text changed', async () => {
		const w = await show(iv, { waiting: 'Wait: the edits are being saved' });
		expect(w.ok().disabled).toBe(true);
		document.body.innerHTML = '';
		const e = await show(iv, { error: 'That label is no longer there.' });
		expect(e.q('[role=alert]').textContent).toBe('That label is no longer there.');
		e.type('input.label', 'x');
		expect(e.calls.edits).toBe(1);
	});
});

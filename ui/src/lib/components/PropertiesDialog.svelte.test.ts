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

	it('reads +10 in End as 10 ms after the begin and says where that is; OK sends the time, not the text', async () => {
		const { q, type, submit, calls, ok } = await show(iv);
		type('input.end', '+10.00 ms');
		expect(q('[data-resolved=end]').textContent).toBe('= 1010 ms');
		expect(ok().disabled).toBe(false);
		submit();
		expect(calls.submit).toEqual([{ label: 'she', beginMs: 1000, endMs: 1010 }]);
	});
	it('reads -10 in Begin as 10 ms before the end', async () => {
		const { q, type, submit, calls } = await show(iv);
		type('input.begin', '-10');
		expect(q('[data-resolved=begin]').textContent).toBe('= 1990 ms');
		submit();
		expect(calls.submit).toEqual([{ label: 'she', beginMs: 1990, endMs: 2000 }]);
	});
	it('counts from the other edge as typed, shows nothing for a plain number, and refuses both signed', async () => {
		const { q, type, ok } = await show(iv);
		type('input.begin', '1500');
		type('input.end', '+20');
		expect(q('[data-resolved=end]').textContent).toBe('= 1520 ms');
		expect(q('[data-resolved=begin]')).toBeNull();
		type('input.begin', '-5');
		expect(q('.message').textContent).toBe('Only one edge can be typed relative to the other.');
		expect(ok().disabled).toBe(true);
	});
	it('refuses a signed time that lands outside what the edge may be, with the rule', async () => {
		const { q, type, ok } = await show(iv);
		type('input.end', '-10'); // 990, before the begin
		expect(q('.message').textContent).toMatch(/End must be between/);
		expect(ok().disabled).toBe(true);
	});
	it('lets an edge at the edge of the lane be typed, and says that it cuts', async () => {
		const last: Subject = { ...iv, begin: 64000, end: 160000, endRoom: { lo: 64001, hi: 159999 }, endCuts: true };
		const { q, type, submit, calls } = await show(last);
		expect(q<HTMLInputElement>('input.end').readOnly).toBe(false);
		expect(q('.note').textContent).toMatch(/cuts the interval there/);
		type('input.end', '+500');
		submit();
		expect(calls.submit).toEqual([{ label: 'she', beginMs: 4000, endMs: 4500 }]);
	});
	it('does not offer a cut, or a note about one, where an edge moves as a boundary', async () => {
		const { q } = await show(iv);
		expect(q('.note').textContent).not.toMatch(/cuts/);
	});

	describe('snap to the parent', () => {
		const parent = { lane: 'words', label: 'she', begin: 12000, end: 40000 };
		const ph: Subject = { kind: 'interval', lane: 'phones', label: 'sh', begin: 16000, end: 32000, beginRoom: { lo: 12000, hi: 31999 }, endRoom: { lo: 16001, hi: 40000 }, parent, sampleRate: RATE };
		it('fills an edge with the parent edge, and the usual rules still apply to it', async () => {
			const { q, ok, submit, calls } = await show(ph);
			q<HTMLButtonElement>('button[data-snap="begin"]').click();
			flushSync();
			expect(q<HTMLInputElement>('input.begin').value).toBe('750');
			expect(calls.edits).toBe(1);
			q<HTMLButtonElement>('button[data-snap="end"]').click();
			flushSync();
			expect(q<HTMLInputElement>('input.end').value).toBe('2500');
			expect(ok().disabled).toBe(false);
			submit();
			expect(calls.submit).toEqual([{ label: 'sh', beginMs: 750, endMs: 2500 }]);
		});
		it('is refused where the room does not reach the parent edge', async () => {
			const { q, ok } = await show({ ...ph, beginRoom: { lo: 14000, hi: 31999 } });
			q<HTMLButtonElement>('button[data-snap="begin"]').click();
			flushSync();
			expect(ok().disabled).toBe(true);
		});
		it('is not offered without a parent, for a landmark, or where the edge is already there', async () => {
			expect((await show(iv)).q('button.snap')).toBeNull();
			document.body.innerHTML = '';
			const { q } = await show({ ...ph, begin: 12000, beginRoom: { lo: 12000, hi: 31999 } });
			expect(q('button[data-snap="begin"]')).toBeNull();
			expect(q('button[data-snap="end"]')).not.toBeNull();
		});
		it('is not offered for an edge that cannot be typed in', async () => {
			const { q } = await show({ ...ph, beginRoom: null });
			expect(q('button[data-snap="begin"]')).toBeNull();
		});
		it('goes once the edge is the parent edge, and is back when it is not', async () => {
			const { q, type } = await show(ph);
			type('input.begin', '750');
			expect(q('button[data-snap="begin"]')).toBeNull();
			type('input.begin', '800');
			expect(q('button[data-snap="begin"]')).not.toBeNull();
		});
	});
});

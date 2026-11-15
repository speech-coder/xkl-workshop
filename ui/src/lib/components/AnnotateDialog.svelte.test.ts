// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import AnnotateDialog from './AnnotateDialog.svelte';
import type { LaneChoice } from '../tiers/annotatechoices';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

const own: LaneChoice[] = [
	{ name: 'word', kind: 'interval', schema: false, item: 1 },
	{ name: 'phone', kind: 'interval', schema: false, item: 2 }
];
const more: LaneChoice = { name: 'syllable', kind: 'interval', schema: true, item: null };

function show(over: Record<string, unknown> = {}) {
	const calls = { submit: [] as unknown[], closed: 0, played: [] as number[][], marks: [] as number[][] };
	mounted.push(
		mount(AnnotateDialog, {
			target: document.body,
			props: {
				open: true,
				gesture: 'span',
				beginMs: 1234.5,
				endMs: 1567,
				totalMs: 4000,
				choices: own,
				onSubmit: (r: unknown) => calls.submit.push(r),
				onClose: () => calls.closed++,
				onPlay: (b: number, e: number) => calls.played.push([b, e]),
				onMarks: (b: number, e: number) => calls.marks.push([b, e]),
				...over
			}
		})
	);
	flushSync();
	const d = document.querySelector('dialog') as HTMLDialogElement;
	const q = <T extends HTMLElement>(s: string) => d.querySelector(s) as T;
	const type = async (el: HTMLInputElement, text: string) => {
		el.value = text;
		el.dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
	};
	const ok = () => q<HTMLButtonElement>('button.ok');
	const submit = () => {
		q('form').dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
		flushSync();
	};
	return { d, q, type, ok, submit, calls };
}

describe('AnnotateDialog', () => {
	it('says what it does in its title, with the two times, and is labelled by it', async () => {
		const { d } = show();
		await Promise.resolve();
		flushSync();
		const h = d.querySelector('h2')!;
		expect(h.textContent).toBe('Annotate 1234.5–1567 ms');
		expect(d.getAttribute('aria-labelledby')).toBe(h.id);
	});

	it('starts with the first lane chosen, the times filled in, and OK dimmed until there is a label', async () => {
		const { q, ok } = show();
		await Promise.resolve();
		flushSync();
		expect(q<HTMLSelectElement>('select').value).toBe('word');
		expect(q<HTMLInputElement>('input.begin').value).toBe('1234.5');
		expect(q<HTMLInputElement>('input.end').value).toBe('1567');
		expect(ok().disabled).toBe(true);
	});

	it('OK makes what was chosen, with the label without its outer spaces, and Enter in the label is OK', async () => {
		const { q, type, ok, submit, calls } = show();
		await Promise.resolve();
		flushSync();
		await type(q('input.label'), '  ɪt ');
		expect(ok().disabled).toBe(false);
		submit();
		expect(calls.submit).toEqual([{ lane: own[0], label: 'ɪt', beginMs: 1234.5, endMs: 1567 }]);
	});

	it('the lane chosen is the one given', async () => {
		const { q, type, submit, calls } = show();
		await Promise.resolve();
		flushSync();
		const sel = q<HTMLSelectElement>('select');
		sel.selectedIndex = 1;
		sel.dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
		await type(q('input.label'), 'x');
		submit();
		expect((calls.submit[0] as { lane: LaneChoice }).lane.name).toBe('phone');
	});

	it('is dimmed for a bad time, with the reason, and the marks on the page follow good times only', async () => {
		const { q, type, ok, calls } = show();
		await Promise.resolve();
		flushSync();
		await type(q('input.label'), 'x');
		await type(q('input.end'), '1000');
		expect(ok().disabled).toBe(true);
		expect(document.body.textContent).toMatch(/end must be after/);
		expect(calls.marks).toEqual([]);
		await type(q('input.end'), '1800');
		expect(ok().disabled).toBe(false);
		expect(calls.marks.at(-1)).toEqual([1234.5, 1800]);
	});

	it('offers the schema’s lanes after the others, as new, and says why one cannot be added now', async () => {
		const { d, q, type, ok } = show({ choices: [...own, more], blocked: 'Save or undo your edits first' });
		await Promise.resolve();
		flushSync();
		expect(Array.from(d.querySelectorAll('option')).map((o) => o.textContent)).toEqual(['word', 'phone', 'syllable (new lane, from the schema)']);
		const sel = q<HTMLSelectElement>('select');
		await type(q('input.label'), 'x');
		expect(ok().disabled).toBe(false);
		sel.selectedIndex = 2;
		sel.dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
		expect(ok().disabled).toBe(true);
		expect(document.body.textContent).toMatch(/Save or undo/);
	});

	it('has no lane to offer: it says so and OK is dimmed', async () => {
		const { d, ok } = show({ choices: [] });
		await Promise.resolve();
		flushSync();
		expect(d.textContent).toMatch(/no interval lane/);
		expect(ok().disabled).toBe(true);
	});

	it('waits while a save is under way, with the reason', async () => {
		const { q, type, ok } = show({ waiting: 'Wait: the edits are being saved' });
		await Promise.resolve();
		flushSync();
		await type(q('input.label'), 'x');
		expect(ok().disabled).toBe(true);
		expect(document.body.textContent).toMatch(/Wait: the edits are being saved/);
	});

	it('Play plays the times shown, and keeps the dialog open', async () => {
		const { q, calls } = show();
		await Promise.resolve();
		flushSync();
		q<HTMLButtonElement>('button.play').click();
		expect(calls.played).toEqual([[1234.5, 1567]]);
		expect(calls.closed).toBe(0);
	});

	it('Cancel closes and makes nothing', async () => {
		const { q, calls } = show();
		await Promise.resolve();
		flushSync();
		q<HTMLButtonElement>('button.cancel').click();
		expect(calls.closed).toBe(1);
		expect(calls.submit).toEqual([]);
	});

	it('shows what the page refused with, and the buttons are at the bottom right: Play, Cancel, OK', async () => {
		const { d } = show({ error: 'Not made: it crosses the boundary' });
		await Promise.resolve();
		flushSync();
		expect(d.querySelector('[role=alert]')!.textContent).toMatch(/crosses/);
		expect([...d.querySelectorAll('.actions button')].map((b) => b.textContent!.trim())).toEqual(['▶ Play', 'Cancel', 'OK']);
	});

	it('for a landmark has one time and no Play', async () => {
		const { d, q, type, submit, calls } = show({ gesture: 'point', beginMs: 2000, endMs: 2000, choices: [{ name: 'burst', kind: 'point', schema: false, item: 3 }] });
		await Promise.resolve();
		flushSync();
		expect(d.querySelector('input.end')).toBeNull();
		expect(d.querySelector('button.play')).toBeNull();
		expect(d.querySelector('h2')!.textContent).toBe('Annotate at 2000 ms');
		await type(q('input.label'), 'b');
		submit();
		expect(calls.submit).toEqual([{ lane: { name: 'burst', kind: 'point', schema: false, item: 3 }, label: 'b', beginMs: 2000, endMs: 2000 }]);
	});

	it('does not submit while busy, or while a save is under way, or into a lane that cannot be added, even if the form is sent', async () => {
		for (const over of [{ busy: true }, { waiting: 'Wait: the edits are being saved' }, { choices: [more], blocked: 'Save or undo your edits first' }]) {
			const { q, type, submit, calls } = show(over);
			await Promise.resolve();
			flushSync();
			await type(q('input.label'), 'x');
			submit();
			expect(calls.submit).toEqual([]);
			mounted.forEach((m) => unmount(m));
			mounted = [];
			document.body.innerHTML = '';
		}
	});

	it('locks the lane, label and time boxes while busy', async () => {
		const { q } = show({ busy: true });
		await Promise.resolve();
		flushSync();
		for (const sel of ['select', 'input.label', 'input.begin', 'input.end']) expect((q(sel) as HTMLInputElement).disabled).toBe(true);
	});

	it('takes the end of a recording whose length shows rounded up', async () => {
		const { q, type, ok } = show({ endMs: 4000.125, totalMs: 4000.125 });
		await Promise.resolve();
		flushSync();
		await type(q('input.label'), 'x');
		expect(q<HTMLInputElement>('input.end').value).toBe('4000.13');
		expect(ok().disabled).toBe(false);
	});

	it('never says NaN in its title while a time is being retyped, and tells the page when the label or lane changes', async () => {
		let edits = 0;
		const { d, q, type } = show({ onEdit: () => edits++ });
		await Promise.resolve();
		flushSync();
		await type(q('input.begin'), '');
		expect(d.querySelector('h2')!.textContent).not.toMatch(/NaN/);
		await type(q('input.label'), 'x');
		expect(edits).toBeGreaterThan(0);
	});
});

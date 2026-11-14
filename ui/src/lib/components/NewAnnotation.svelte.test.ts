// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import type { AnnotationSchema, NewAnnotation as Req } from '../api/client';
import NewAnnotation from './NewAnnotation.svelte';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

const lamit: AnnotationSchema = {
	id: '0190a1c2-5b3e-7000-8000-0000000000d2',
	revision: 1,
	name: 'LaMIT',
	description: 'Ten lanes.',
	short_name: 'lamit',
	lanes: [
		{ name: 'words', kind: 'interval', description: 'The words.' },
		{ name: 'LM', kind: 'point' },
		{ name: 'LmMods', kind: 'point', role: 'modification', modifies: 'LM' }
	]
};
const timit: AnnotationSchema = { id: '0190a1c2-5b3e-7000-8000-0000000000d3', revision: 1, name: 'TIMIT', short_name: 'timit', lanes: [{ name: 'words', kind: 'interval' }, { name: 'phones', kind: 'interval' }] };

function show(props: Partial<{ taken: string[]; busy: boolean; error: string | null; hasAnnotation: boolean; schemas: AnnotationSchema[] }> = {}) {
	const made: Req[] = [];
	let cancelled = 0;
	mounted.push(
		mount(NewAnnotation, {
			target: document.body,
			props: { schemas: [lamit, timit], recording: 'MGDB_003_v1', onCreate: (r: Req) => made.push(r), onCancel: props.hasAnnotation ? () => cancelled++ : null, ...props }
		})
	);
	flushSync();
	const q = <T extends Element>(s: string) => document.querySelector(s) as T;
	const box = (lane: string) => q<HTMLInputElement>(`input[data-lane="${lane}"]`);
	const tick = (lane: string) => {
		box(lane).click();
		flushSync();
	};
	const type = (v: string) => {
		const f = q<HTMLInputElement>('input[type=text]');
		f.value = v;
		f.dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
	};
	const choose = (i: number) => {
		const s = q<HTMLSelectElement>('select');
		s.value = String(i);
		s.dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
	};
	const submit = () => {
		q<HTMLFormElement>('form').dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
		flushSync();
	};
	const button = () => q<HTMLButtonElement>('button[type=submit]');
	return { q, box, tick, type, choose, submit, button, made, cancelled: () => cancelled };
}

describe('NewAnnotation', () => {
	it('says there is no annotation, offers the schema with every lane ticked, and says the file it will write', () => {
		const { q, box, button } = show();
		expect(q('h2').textContent).toBe('This recording has no annotation yet');
		expect(q('code').textContent).toBe('MGDB_003_v1.lamit.annot.json');
		for (const l of ['words', 'LM', 'LmMods']) expect(box(l).checked).toBe(true);
		expect(q('.lane .kind').textContent).toBe('intervals');
		expect(button().disabled).toBe(false);
		expect(document.body.textContent).toContain('Ten lanes.');
	});

	it('creating with every lane ticked names the schema and the name and no lanes (all of them)', () => {
		const { submit, made } = show();
		submit();
		expect(made).toEqual([{ schema: 'lamit', lanes: undefined, variant: 'lamit' }]);
	});

	it('a subset is named lane by lane, and a name of the person’s own is what the file is called', () => {
		const { tick, type, q, submit, made } = show();
		tick('LmMods');
		type('lamit-anna');
		expect(q('code').textContent).toBe('MGDB_003_v1.lamit-anna.annot.json');
		submit();
		expect(made).toEqual([{ schema: 'lamit', lanes: ['words', 'LM'], variant: 'lamit-anna' }]);
	});

	it('is off, with the reason, for an illegal or used name, no lanes, and a modification lane without its lane', () => {
		const { tick, type, button, q } = show({ taken: ['lamit'] });
		expect(button().disabled).toBe(true);
		expect(q('.problem').textContent).toMatch(/already/);
		type('has space');
		expect(button().disabled).toBe(true);
		expect(q('.problem').textContent).toMatch(/letters, digits/);
		type('mine');
		expect(button().disabled).toBe(false);
		tick('LM'); // LmMods modifies LM and is still ticked
		expect(button().disabled).toBe(true);
		expect(q('.problem').textContent).toMatch(/LmMods modifies LM/);
		tick('LmMods');
		tick('words');
		expect(q('.problem').textContent).toMatch(/at least one/);
	});

	it('does not create what its button refuses', () => {
		const { type, submit, made } = show();
		type('bad name');
		submit();
		expect(made).toEqual([]);
	});

	it('choosing another schema starts again from all its lanes and its own name', () => {
		const { tick, type, choose, q, box } = show();
		tick('words');
		type('x');
		choose(1);
		expect(q('code').textContent).toBe('MGDB_003_v1.timit.annot.json');
		expect(box('words').checked && box('phones').checked).toBe(true);
	});

	it('for a recording that has an annotation it says another, and can be put away', () => {
		const { q, cancelled } = show({ hasAnnotation: true });
		expect(q('h2').textContent).toBe('Another annotation of this recording');
		q<HTMLButtonElement>('button.cancel').click();
		expect(cancelled()).toBe(1);
	});

	it('shows what the server said, and is busy while it is asked', () => {
		const { q, button } = show({ error: '409: that variant exists', busy: true });
		expect(q('[role=alert]').textContent).toBe('409: that variant exists');
		expect(button().disabled).toBe(true);
		expect(button().textContent).toContain('Making');
	});

	it('with no schemas says so', () => {
		show({ schemas: [] });
		expect(document.body.textContent).toContain('No annotation schema is available');
	});
});

describe('NewAnnotation when the page reads the schemas again', () => {
	// The page re-reads the schema files every few seconds and hands over new objects for the same schemas.
	const again = (s: AnnotationSchema): AnnotationSchema => ({ ...s, lanes: s.lanes.map((l) => ({ ...l })) });

	function open() {
		const props = $state({ schemas: [lamit, timit], recording: 'MGDB_003_v1' });
		mounted.push(mount(NewAnnotation, { target: document.body, props }));
		flushSync();
		return props;
	}

	it('keeps the lanes the person unticked and the name they typed', () => {
		const props = open();
		const box = (lane: string) => document.querySelector<HTMLInputElement>(`input[data-lane="${lane}"]`)!;
		box('LM').click();
		const name = document.querySelector<HTMLInputElement>('input[type=text]')!;
		name.value = 'mine';
		name.dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
		props.schemas = [again(lamit), again(timit)];
		flushSync();
		expect(box('LM').checked).toBe(false);
		expect(box('words').checked).toBe(true);
		expect(document.querySelector<HTMLInputElement>('input[type=text]')!.value).toBe('mine');
	});

	it('still starts again from every lane when the schema itself changed', () => {
		const props = open();
		const box = (lane: string) => document.querySelector<HTMLInputElement>(`input[data-lane="${lane}"]`)!;
		box('LM').click();
		flushSync();
		props.schemas = [{ ...again(lamit), revision: 2, lanes: [...lamit.lanes, { name: 'extra', kind: 'point' }] }, timit];
		flushSync();
		expect(box('LM').checked).toBe(true);
		expect(box('extra').checked).toBe(true);
	});
});

describe('NewAnnotation as a dialog over the page', () => {
	const open = () => document.querySelector<HTMLDialogElement>('dialog');
	it('is a modal dialog holding the form when it can be put away, and a plain card in the page when it cannot', () => {
		show({ hasAnnotation: true });
		expect(open()!.open).toBe(true);
		expect(open()!.querySelector('form.new-annotation')).not.toBeNull();
		expect(open()!.getAttribute('aria-labelledby')).toBe(open()!.querySelector('h2')!.id);
		document.body.innerHTML = '';
		show({ hasAnnotation: false });
		expect(open()).toBeNull();
		expect(document.querySelector('form.new-annotation.inline')).not.toBeNull();
	});
	it('Escape and a click outside the form cancel it; Cancel does too', () => {
		const v = show({ hasAnnotation: true });
		open()!.dispatchEvent(new Event('cancel', { cancelable: true }));
		open()!.dispatchEvent(new Event('pointerdown', { bubbles: true }));
		open()!.dispatchEvent(new Event('pointerup', { bubbles: true }));
		open()!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
		expect(v.cancelled()).toBe(2);
		v.q<HTMLButtonElement>('button.cancel').click();
		expect(v.cancelled()).toBe(3);
	});
	it('a press that began inside the form and ended over the backdrop does not cancel it', () => {
		const v = show({ hasAnnotation: true });
		v.q('h2').dispatchEvent(new Event('pointerdown', { bubbles: true }));
		open()!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
		expect(v.cancelled()).toBe(0);
		open()!.dispatchEvent(new Event('pointerdown', { bubbles: true }));
		open()!.dispatchEvent(new Event('pointerup', { bubbles: true }));
		open()!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
		expect(v.cancelled()).toBe(1);
	});
	it('Cancel waits while the annotation is being made', () => {
		const v = show({ hasAnnotation: true, busy: true });
		expect(v.q<HTMLButtonElement>('button.cancel').disabled).toBe(true);
	});
	it('is closed, not only taken out of the page, when it goes (that gives the keyboard back to what opened it)', () => {
		const m = mount(NewAnnotation, { target: document.body, props: { schemas: [lamit], recording: 'r', hasAnnotation: true, onCancel: () => {} } });
		flushSync();
		const d = open()!;
		expect(d.open).toBe(true);
		unmount(m);
		flushSync();
		expect(d.open).toBe(false);
	});
	it('a click inside the form does not cancel it', () => {
		const v = show({ hasAnnotation: true });
		v.q('h2').dispatchEvent(new MouseEvent('click', { bubbles: true }));
		expect(v.cancelled()).toBe(0);
	});
	it('Escape and a click outside do nothing while the annotation is being made', () => {
		const v = show({ hasAnnotation: true, busy: true });
		open()!.dispatchEvent(new Event('cancel', { cancelable: true }));
		open()!.dispatchEvent(new Event('pointerdown', { bubbles: true }));
		open()!.dispatchEvent(new Event('pointerup', { bubbles: true }));
		open()!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
		expect(v.cancelled()).toBe(0);
	});
});

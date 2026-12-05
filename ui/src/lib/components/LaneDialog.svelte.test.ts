// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import type { SchemaLane } from '../api/client';
import LaneDialog from './LaneDialog.svelte';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

type Sub = { name: string; kind: string; before: string; role?: string; modifies?: string };
function show(props: Record<string, unknown> = {}) {
	const made: Sub[] = [];
	let closed = 0;
	mounted.push(
		mount(LaneDialog, {
			target: document.body,
			props: { open: true, mode: 'add', lanes: ['words', 'LM'], onSubmit: (r: Sub) => made.push(r), onClose: () => closed++, ...props }
		})
	);
	flushSync();
	const q = <T extends Element>(s: string) => document.querySelector(s) as T;
	const type = (v: string) => {
		const f = q<HTMLInputElement>('input[type=text]');
		f.value = v;
		f.dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
	};
	const submit = () => {
		q<HTMLFormElement>('form').dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
		flushSync();
	};
	return { q, type, submit, made, closed: () => closed, ok: () => q<HTMLButtonElement>('button[type=submit]') };
}

describe('LaneDialog adding a lane', () => {
	it('has a title of its own, is modal, and offers a name, a kind and a place', () => {
		const { q } = show();
		expect(q('h2').textContent).toBe('Add a lane');
		expect(q<HTMLDialogElement>('dialog').open).toBe(true);
		expect(Array.from(document.querySelectorAll('select option')).map((o) => o.textContent)).toEqual(['At the end', 'Before words', 'Before LM']);
	});

	it('asks for a name that is there and not taken, and says why it will not do', () => {
		const { q, type, ok } = show();
		expect(ok().disabled).toBe(true);
		type('words');
		expect(ok().disabled).toBe(true);
		expect(q('.problem').textContent).toMatch(/exists/);
		type('notes');
		expect(ok().disabled).toBe(false);
	});

	it('says what was chosen: the name, the kind and the place', () => {
		const { q, type, submit, made } = show();
		type('notes');
		q<HTMLInputElement>('input[value=point]').click();
		const sel = q<HTMLSelectElement>('select');
		sel.value = 'LM';
		sel.dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
		submit();
		expect(made).toEqual([{ name: 'notes', kind: 'point', before: 'LM' }]);
	});

	it('does not say it for a name that will not do', () => {
		const { type, submit, made } = show();
		type('words');
		submit();
		expect(made).toEqual([]);
	});

	it('offers the lanes of the schema the annotation lacks, and one click fills the name, the kind and what it modifies', () => {
		const lacks: SchemaLane[] = [
			{ name: 'LmMods', kind: 'point', role: 'modification', modifies: 'LM', description: 'Corrections' },
			{ name: 'phones', kind: 'interval' }
		];
		const { q, submit, made } = show({ suggestions: lacks });
		q<HTMLButtonElement>('[data-suggest=LmMods]').click();
		flushSync();
		expect(q<HTMLInputElement>('input[type=text]').value).toBe('LmMods');
		expect(q<HTMLInputElement>('input[value=point]').checked).toBe(true);
		submit();
		expect(made).toEqual([{ name: 'LmMods', kind: 'point', before: '', role: 'modification', modifies: 'LM' }]);
	});

	it('what a suggestion modifies goes only with the lane taken: changing the name or the kind first drops it', () => {
		const lacks: SchemaLane[] = [{ name: 'LmMods', kind: 'point', role: 'modification', modifies: 'LM' }];
		const a = show({ suggestions: lacks });
		a.q<HTMLButtonElement>('[data-suggest=LmMods]').click();
		flushSync();
		a.type('notes');
		a.submit();
		expect(a.made).toEqual([{ name: 'notes', kind: 'point', before: '' }]);
		document.body.innerHTML = '';
		const b = show({ suggestions: lacks });
		b.q<HTMLButtonElement>('[data-suggest=LmMods]').click();
		flushSync();
		b.q<HTMLInputElement>('input[value=interval]').click();
		flushSync();
		b.submit();
		expect(b.made).toEqual([{ name: 'LmMods', kind: 'interval', before: '' }]);
	});

	it('shows what the server said, and is busy while it is asked', () => {
		const { q, ok } = show({ error: '422: lane modifies nothing', busy: true });
		expect(q('[role=alert]').textContent).toBe('422: lane modifies nothing');
		expect(ok().disabled).toBe(true);
	});
});

describe('LaneDialog nesting', () => {
	const nesting = {
		relations: { parent: 'words', siblings: ['canonical'], inside: [] as string[] },
		schemaName: 'Buckeye',
		where: 'A change is written to your copy of this schema.',
		intervalLanes: ['words', 'phones'],
		otherLanes: ['words', 'canonical', 'phones']
	};
	it('shows the lane’s relations as the schema’s file gives them, and where a change is written', () => {
		const { q } = show({ mode: 'properties', own: 'pos', ownKind: 'interval', nesting });
		expect(q('fieldset.nesting legend').textContent).toBe('Nesting, in Buckeye');
		expect(q<HTMLSelectElement>('fieldset.nesting select').value).toBe('words');
		expect(q<HTMLInputElement>('input[data-sibling=canonical]').checked).toBe(true);
		expect(q<HTMLInputElement>('input[data-sibling=words]').checked).toBe(false);
		expect(q<HTMLInputElement>('input[data-inside=words]').checked).toBe(false);
		expect(q('fieldset.nesting .hint').textContent).toBe('A change is written to your copy of this schema.');
	});

	it('has nothing to apply until a relation is changed, and then says the relations the lane is to have', () => {
		const { q, submit, made, ok } = show({ mode: 'properties', own: 'pos', ownKind: 'interval', nesting });
		expect(ok().disabled).toBe(true);
		q<HTMLInputElement>('input[data-inside=phones]').click();
		flushSync();
		expect(ok().disabled).toBe(false);
		q<HTMLInputElement>('input[data-sibling=canonical]').click();
		flushSync();
		submit();
		expect(made).toEqual([{ name: 'pos', kind: 'interval', before: '', relations: { parent: 'words', siblings: [], inside: ['phones'] } }]);
	});

	it('a name change alone says no relations, and an unchanged form says nothing', () => {
		const a = show({ mode: 'properties', own: 'pos', ownKind: 'interval', nesting });
		a.type('pos2');
		a.submit();
		expect(a.made).toEqual([{ name: 'pos2', kind: 'interval', before: '' }]);
	});

	it('has a button that asks the page to open the schema file, which changes nothing in the form and does not submit', () => {
		let opened = 0;
		const { q, made } = show({ mode: 'properties', own: 'pos', ownKind: 'interval', nesting, onOpenFile: () => opened++ });
		q<HTMLButtonElement>('button[data-open-schema]').click();
		flushSync();
		expect(opened).toBe(1);
		expect(made).toEqual([]);
		expect(q<HTMLButtonElement>('button[data-open-schema]').disabled).toBe(false);
	});

	it('has no nesting for an annotation with no schema', () => {
		show({ mode: 'properties', own: 'pos', ownKind: 'interval', nesting: null });
		expect(document.querySelector('fieldset.nesting')).toBeNull();
		expect(document.querySelector('button[data-open-schema]')).toBeNull();
	});
});

describe('LaneDialog properties', () => {
	it('says which rules of the schema name the lane, which a new name would no longer meet', () => {
		const { q } = show({ mode: 'properties', own: 'words', ownKind: 'interval', ruleNotice: ['nesting of words and phones'] });
		expect(q('.warn').textContent).toContain('nesting of words and phones');
		document.body.innerHTML = '';
		show({ mode: 'properties', own: 'words', ownKind: 'interval' });
		expect(document.querySelector('.warn')).toBeNull();
	});


	it('shows the lane’s name, its kind that cannot change, and renames only to another name', () => {
		const { q, type, submit, made, ok } = show({ mode: 'properties', own: 'LM', ownKind: 'point' });
		expect(q('h2').textContent).toBe('Properties of the lane LM');
		expect(q<HTMLInputElement>('input[type=text]').value).toBe('LM');
		expect(q<HTMLFieldSetElement>('fieldset.kinds').disabled).toBe(true);
		expect(q<HTMLInputElement>('input[value=point]').checked).toBe(true);
		expect(document.querySelector('select')).toBeNull(); // no place to choose
		expect(ok().disabled).toBe(true); // unchanged
		type('words'); // another lane's
		expect(ok().disabled).toBe(true);
		type('landmarks');
		expect(ok().disabled).toBe(false);
		submit();
		expect(made[0].name).toBe('landmarks');
	});
});

describe('LaneDialog and the schema', () => {
	const schemaLane = { schemaName: 'TIMIT', lanes: ['words', 'phones'], mentioned: ['words', 'phones', 'text'] };
	const box = () => document.querySelector<HTMLInputElement>('input[data-in-schema]');
	it('offers to add a new lane to the schema only for a name the schema lacks, and says nothing unless ticked', () => {
		const a = show({ mode: 'add', schemaLane });
		expect(box()).toBeNull();
		a.type('words');
		expect(box()).toBeNull();
		a.type('tones');
		expect(box()).not.toBeNull();
		expect(document.querySelector('.schema-offer')?.textContent).toContain('add it to the schema TIMIT');
		a.submit();
		expect(a.made).toEqual([{ name: 'tones', kind: 'interval', before: '' }]);
		box()!.click();
		flushSync();
		a.submit();
		expect(a.made[1]).toEqual({ name: 'tones', kind: 'interval', before: '', inSchema: true });
	});
	it('offers to rename in the schema only for a changed name of a lane its file names', () => {
		const a = show({ mode: 'properties', own: 'words', ownKind: 'interval', schemaLane });
		expect(box()).toBeNull();
		a.type('tokens');
		expect(document.querySelector('.schema-offer')?.textContent).toContain('rename words in the schema TIMIT');
		box()!.click();
		flushSync();
		a.submit();
		expect(a.made).toEqual([{ name: 'tokens', kind: 'interval', before: '', inSchema: true }]);
	});
	it('does not offer the schema rename to a name the schema already has for another lane', () => {
		const a = show({ mode: 'properties', own: 'words', ownKind: 'interval', schemaLane });
		a.type('phones');
		expect(box()).toBeNull();
	});
	it('offers nothing for a lane the schema does not name, and nothing without a schema', () => {
		const a = show({ mode: 'properties', own: 'mine', ownKind: 'interval', schemaLane });
		a.type('yours');
		expect(box()).toBeNull();
		const b = show({ mode: 'add', schemaLane: null });
		b.type('tones');
		expect(box()).toBeNull();
	});
});

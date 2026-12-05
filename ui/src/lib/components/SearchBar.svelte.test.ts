// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import SearchBar from './SearchBar.svelte';
import { noQuery, type Query } from '../tiers/search';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

function show(over: { summary?: string; problem?: string | null; query?: Partial<Query>; editing?: boolean; annotations?: number } = {}) {
	const calls = { steps: [] as number[], closed: 0, replace: 0, all: 0, del: 0, delAll: 0 };
	const query: Query = $state({ ...noQuery(), ...over.query });
	const props = {
		query,
		lanes: ['ipa', 'word', 'LM'],
		summary: over.summary ?? '3 of 14',
		problem: over.problem ?? null,
		zoom: false,
		editing: over.editing ?? false,
		replacement: '',
		annotations: over.annotations ?? 1,
		onReplace: () => calls.replace++,
		onReplaceAll: () => calls.all++,
		onDelete: () => calls.del++,
		onDeleteAll: () => calls.delAll++,
		onStep: (d: number) => calls.steps.push(d),
		onClose: () => calls.closed++
	};
	const instance = mount(SearchBar, { target: document.body, props });
	mounted.push(instance);
	flushSync();
	const q = (sel: string) => document.querySelector(sel) as HTMLElement;
	const field = q('input.text') as HTMLInputElement;
	const key = (k: string, shiftKey = false) => {
		field.dispatchEvent(new KeyboardEvent('keydown', { key: k, shiftKey, bubbles: true, cancelable: true }));
		flushSync();
	};
	return { calls, query, q, field, key, instance };
}
const buttons = () => Array.from(document.querySelectorAll('button'));
const byTitle = (re: RegExp) => buttons().find((b) => re.test(b.title))!;

describe('SearchBar', () => {
	it('is a search landmark with a labelled field', () => {
		show();
		expect(document.querySelector('[role=search]')?.getAttribute('aria-label')).toBe('Find in labels');
		expect(document.querySelector('input.text')?.getAttribute('aria-label')).toBe('Text to find');
	});

	it('typing sets the query text', () => {
		const { field, query } = show();
		field.value = 'b̥ɐ̃';
		field.dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
		expect(query.text).toBe('b̥ɐ̃');
	});

	it('Enter steps forward, Shift+Enter back, Escape closes', () => {
		const { key, calls } = show();
		key('Enter');
		key('Enter', true);
		key('Escape');
		expect(calls.steps).toEqual([1, -1]);
		expect(calls.closed).toBe(1);
	});

	it('the arrows step too', () => {
		const { calls } = show();
		byTitle(/Next match/).click();
		byTitle(/Previous match/).click();
		expect(calls.steps).toEqual([1, -1]);
	});

	it('each toggle flips its own option and shows it pressed', () => {
		const { query } = show();
		const toggles = Array.from(document.querySelectorAll('button.toggle')) as HTMLButtonElement[];
		expect(toggles.map((b) => b.getAttribute('aria-pressed'))).toEqual(['false', 'false', 'false']);
		toggles[0].click();
		flushSync();
		expect([query.caseSensitive, query.wholeLabel, query.regex]).toEqual([true, false, false]);
		toggles[1].click();
		toggles[2].click();
		flushSync();
		expect([query.caseSensitive, query.wholeLabel, query.regex]).toEqual([true, true, true]);
		expect(toggles.map((b) => b.getAttribute('aria-pressed'))).toEqual(['true', 'true', 'true']);
		toggles[0].click();
		flushSync();
		expect(query.caseSensitive).toBe(false);
	});

	it('offers all text tiers and each lane, and chooses one', () => {
		const { query, q } = show();
		const sel = q('select') as HTMLSelectElement;
		expect(Array.from(sel.options).map((o) => o.textContent)).toEqual(['All text tiers', 'ipa only', 'word only', 'LM only']);
		sel.value = 'word';
		sel.dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
		expect(query.lane).toBe('word');
		sel.value = '';
		sel.dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
		expect(query.lane).toBeNull();
	});

	it('says how many, or why the query is not one (in place of the count)', () => {
		show({ summary: '3 of 14' });
		expect(document.querySelector('.summary')?.textContent).toBe('3 of 14');
		unmount(mounted.pop()!);
		document.body.innerHTML = '';
		show({ summary: '3 of 14', problem: 'Unterminated group' });
		expect(document.querySelector('.summary')?.textContent).toBe('Unterminated group');
		expect(document.querySelector('.summary')?.classList.contains('problem')).toBe(true);
	});

	it('closes from its button, and focus() takes the keyboard to the field', () => {
		const { calls, field, instance } = show({ query: { text: 'abc' } });
		byTitle(/Close/).click();
		expect(calls.closed).toBe(1);
		(instance as unknown as { focus: () => void }).focus();
		expect(document.activeElement).toBe(field);
	});

	it('a mouse press on a button gives the keyboard back; a key press does not', () => {
		show();
		const next = byTitle(/Next match/);
		next.focus();
		next.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 1 }));
		expect(document.activeElement).not.toBe(next);
		next.focus();
		next.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 0 }));
		expect(document.activeElement).toBe(next);
	});
});

describe('SearchBar replace', () => {
	const withField = () => document.querySelector('[role=group][aria-label="Replace and delete"] input') as HTMLInputElement;
	const rbuttons = () => Array.from(document.querySelectorAll('[role=group][aria-label="Replace and delete"] button')) as HTMLButtonElement[];

	it('is unavailable, and says why, while viewing', () => {
		show({ editing: false });
		expect(withField().disabled).toBe(true);
		expect(rbuttons().map((b) => b.disabled)).toEqual([true, true, true, true]);
		expect(rbuttons().every((b) => /Click Edit/.test(b.title))).toBe(true);
		expect(document.querySelector('.hint')?.textContent).toMatch(/replace or delete.*Edit/);
	});

	it('is available while editing: the field, and a button for one and for all', () => {
		const { calls } = show({ editing: true });
		expect(withField().disabled).toBe(false);
		expect(rbuttons().map((b) => b.textContent)).toEqual(['Replace', 'Replace all', 'Delete', 'Delete all']);
		expect(rbuttons().map((b) => b.disabled)).toEqual([false, false, false, false]);
		expect(document.querySelector('.hint')).toBeNull();
		rbuttons()[0].click();
		rbuttons()[1].click();
		rbuttons()[2].click();
		rbuttons()[3].click();
		expect(calls.replace).toBe(1);
		expect(calls.all).toBe(1);
		expect(calls.del).toBe(1);
		expect(calls.delAll).toBe(1);
	});

	it('Enter in the replacement field replaces; Escape closes the bar', () => {
		const { calls } = show({ editing: true });
		const f = withField();
		f.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
		flushSync();
		expect(calls.replace).toBe(1);
		f.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
		flushSync();
		expect(calls.closed).toBe(1);
	});

	it('Enter in the find field still only steps', () => {
		const { calls, key } = show({ editing: true });
		key('Enter');
		expect(calls.steps).toEqual([1]);
		expect(calls.replace).toBe(0);
	});

	describe('where Replace all works', () => {
		const scope = () => document.querySelector<HTMLSelectElement>('select.scope')!;
		const options = () => Array.from(scope().options).map((o) => o.value);

		it('is the lane being edited unless chosen, and offers every lane of the annotation', () => {
			show({ editing: true });
			expect(scope().value).toBe('lane');
			expect(options()).toEqual(['lane', 'annotation']);
		});

		it('offers all the annotations of the recording only when there are more than one, saying how many', () => {
			show({ editing: true, annotations: 3 });
			expect(options()).toEqual(['lane', 'annotation', 'recording']);
			expect(Array.from(scope().options).at(-1)!.textContent).toContain('all 3 annotations');
		});

		it('the choice is on the button, and Replace all is still one button that asks the page', () => {
			const { calls } = show({ editing: true, annotations: 2 });
			scope().value = 'recording';
			scope().dispatchEvent(new Event('change', { bubbles: true }));
			flushSync();
			expect(byTitle(/Replace in every match/).title).toContain('every annotation of this recording');
			byTitle(/Replace in every match/).click();
			expect(calls.all).toBe(1);
		});

		it('is unavailable while viewing, as replacing is', () => {
			show({ editing: false });
			expect(scope().disabled).toBe(true);
		});
	});
});

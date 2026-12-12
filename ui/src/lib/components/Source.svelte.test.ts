// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import Source from './Source.svelte';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

const ITEMS = ['lamit/peloso', 'timit/FROM_SCRATCH', 'timit/sa1', 'timit/sa2'].map((id) => ({ id }));

function show(selected: string | null = 'timit/sa1', items = ITEMS) {
	const chosen: string[] = [];
	mounted.push(mount(Source, { target: document.body, props: { items, selected, onChoose: (id: string) => chosen.push(id) } }));
	flushSync();
	const bar = document.querySelector('button.source-open') as HTMLButtonElement;
	const dialog = () => document.querySelector('dialog') as HTMLDialogElement;
	const open = () => (bar.click(), flushSync());
	const type = (text: string) => {
		const input = dialog().querySelector('input.pattern') as HTMLInputElement;
		input.value = text;
		input.dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
	};
	const mode = (value: string) => {
		const select = dialog().querySelector('select.mode') as HTMLSelectElement;
		select.value = value;
		select.dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
	};
	const rows = () => Array.from(dialog().querySelectorAll('ul.files button')).map((b) => b.textContent!.trim());
	return { bar, dialog, open, type, mode, rows, chosen };
}

const SOURCES = [
	{ name: '', path: '/data/timit', missing: false },
	{ name: 'drive', path: '/mnt/drive/speech', missing: false },
	{ name: 'gone', path: '/mnt/gone', missing: true }
];

function withSources(props: Record<string, unknown>) {
	const calls = { source: [] as string[], add: 0, chosen: [] as string[] };
	mounted.push(
		mount(Source, {
			target: document.body,
			props: { items: ITEMS, selected: 'timit/sa1', sources: SOURCES, source: '', onSource: (n: string) => calls.source.push(n), onChoose: (i: string) => calls.chosen.push(i), ...props }
		})
	);
	flushSync();
	(document.querySelector('button.source-open') as HTMLButtonElement).click();
	flushSync();
	const menu = () => document.querySelector('dialog select.source-menu') as HTMLSelectElement | null;
	const pick = (value: string) => {
		menu()!.value = value;
		menu()!.dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
	};
	return { calls, menu, pick };
}

describe('Source, the folder to look in', () => {
	it('is the first row, a menu of the base folders; a folder that is not there is dimmed and says so', () => {
		const { menu } = withSources({});
		const m = menu()!;
		expect(Array.from(m.options).map((o) => o.textContent)).toEqual(['/data/timit', '/mnt/drive/speech', '/mnt/gone (not there now)']);
		expect(m.options[2].disabled).toBe(true);
		expect(m.value).toBe('');
		expect(m.closest('label')!.textContent).toContain('Folder');
		expect(document.querySelector('dialog form')!.firstElementChild!.tagName).toBe('H2');
		expect(m.compareDocumentPosition(document.querySelector('dialog select.mode')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
	});
	it('names the one the list is of', () => {
		const { menu } = withSources({ source: 'drive' });
		expect(menu()!.value).toBe('drive');
	});
	it('choosing another folder says which, and chooses no recording', () => {
		const { calls, pick } = withSources({});
		pick('drive');
		expect(calls.source).toEqual(['drive']);
		expect(calls.chosen).toEqual([]);
	});
	it('is not shown with one folder and no way to add another', () => {
		const { menu } = withSources({ sources: [SOURCES[0]] });
		expect(menu()).toBeNull();
	});
	it('with a way to add one ends with Add folder…, which asks for it and leaves the menu where it was', () => {
		let added = 0;
		const { calls, menu, pick } = withSources({ source: 'drive', onAdd: () => added++ });
		const m = menu()!;
		expect(m.options[m.options.length - 1].textContent).toBe('Add folder…');
		pick(m.options[m.options.length - 1].value);
		expect(added).toBe(1);
		expect(calls.source).toEqual([]);
		expect(m.value).toBe('drive');
	});
	it('is shown with one folder when another can be added', () => {
		const { menu } = withSources({ sources: [SOURCES[0]], onAdd: () => {} });
		expect(menu()!.options).toHaveLength(2);
	});
});

describe('Source, leaving it with nothing opened', () => {
	function cancels(props: Record<string, unknown> = {}) {
		let n = 0;
		const r = withSources({ onCancel: () => n++, ...props });
		return { ...r, count: () => n };
	}
	it('Cancel says so, so that the folder looked in goes back to the open recording\'s', () => {
		const { count } = cancels();
		(document.querySelector('dialog button.cancel') as HTMLButtonElement).click();
		flushSync();
		expect(count()).toBe(1);
	});
	it('Open on the recording that is already open says so too, and asks the page for nothing', () => {
		const { count, calls } = cancels();
		(document.querySelector('dialog button.open') as HTMLButtonElement).click();
		flushSync();
		expect(count()).toBe(1);
		expect(calls.chosen).toEqual([]);
	});
	it('opening another recording does not say it', () => {
		const { count, calls } = cancels();
		(document.querySelectorAll('dialog ul.files button')[0] as HTMLButtonElement).click();
		flushSync();
		(document.querySelector('dialog button.open') as HTMLButtonElement).click();
		flushSync();
		expect(count()).toBe(0);
		expect(calls.chosen).toEqual(['lamit/peloso']);
	});
	it('shows the folder the list is of in the menu even when the sources have not been read yet', () => {
		const { menu } = withSources({ sources: [SOURCES[0]], source: 'drive', onAdd: null });
		// one source listed, and the list is of another: both are in the menu, the right one chosen
		expect(menu()!.value).toBe('drive');
	});
});

describe('Source, a folder that cannot be listed', () => {
	it('says so and why, rather than "No recordings here"', () => {
		withSources({ items: [], source: 'gone', error: '404: no such source' });
		const note = document.querySelector('dialog .none') as HTMLElement;
		expect(note.textContent).toBe('This folder cannot be listed. 404: no such source');
		expect(note.getAttribute('role')).toBe('alert');
	});
	it('says nothing of the kind when there are recordings', () => {
		withSources({ error: 'old' });
		expect(document.querySelector('dialog .problem')).toBeNull();
	});
});

describe('Source', () => {
	it('shows the recording that is open, and what the button does', () => {
		const { bar } = show();
		expect(bar.textContent).toContain('timit/sa1');
		expect(bar.getAttribute('aria-label')).toBe('Recording timit/sa1. Change it.');
		expect(bar.getAttribute('title')).toBe('timit/sa1'); // the whole name on hover, whatever is shown
		expect(bar.closest('.source')).not.toBeNull();
	});
	it('with no recording says to choose one', () => {
		const { bar } = show(null);
		expect(bar.textContent).toContain('Choose a recording');
	});
	it('opens a dialog that lists every recording and the three ways to match', () => {
		const { open, dialog, rows } = show();
		open();
		expect(dialog().open).toBe(true);
		expect(dialog().querySelector('h2')!.textContent).toBe('Choose a recording');
		expect(rows()).toEqual(['lamit/peloso', 'timit/FROM_SCRATCH', 'timit/sa1', 'timit/sa2']);
		expect(Array.from(dialog().querySelectorAll('select.mode option')).map((o) => o.textContent)).toEqual(['Contains', 'Starts with', 'Ends with']);
	});
	it('puts the way to match before the pattern, so that it reads "Contains 001"', () => {
		const { open, dialog } = show();
		open();
		const mode = dialog().querySelector('select.mode')!;
		const pattern = dialog().querySelector('input.pattern')!;
		expect(mode.compareDocumentPosition(pattern) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
	});
	it('filters as the user types, in the chosen mode, and counts what is left', () => {
		const { open, dialog, type, mode, rows } = show();
		open();
		type('sa');
		expect(rows()).toEqual(['timit/sa1', 'timit/sa2']);
		expect(dialog().querySelector('.count')!.textContent).toBe('2 of 4 recordings');
		mode('ends');
		type('2');
		expect(rows()).toEqual(['timit/sa2']);
		mode('starts');
		type('timit/from');
		expect(rows()).toEqual(['timit/FROM_SCRATCH']);
	});
	it('says what to do when nothing matches', () => {
		const { open, dialog, type, rows } = show();
		open();
		type('qqq');
		expect(rows()).toEqual([]);
		expect(dialog().querySelector('.none')!.textContent).toBe('No match. Change the pattern.');
	});
	it('marks the open recording in the list', () => {
		const { open, dialog } = show();
		open();
		expect(dialog().querySelector('ul.files button[aria-current="true"]')!.textContent!.trim()).toBe('timit/sa1');
	});
	it('clicking a row only chooses it: nothing is opened, the row is marked, and Open waits for it', () => {
		const { open, dialog, chosen } = show('lamit/peloso');
		open();
		const open0 = dialog().querySelector('button.open') as HTMLButtonElement;
		expect(open0.disabled).toBe(false); // it starts on the recording that is open
		(dialog().querySelectorAll('ul.files button')[3] as HTMLButtonElement).click();
		flushSync();
		expect(chosen).toEqual([]);
		expect(dialog().open).toBe(true);
		expect(dialog().querySelector('ul.files button[aria-pressed="true"]')!.textContent!.trim()).toBe('timit/sa2');
		expect(dialog().querySelectorAll('ul.files button[aria-pressed="true"]')).toHaveLength(1);
	});
	it('Open opens what was chosen and closes the dialog', () => {
		const { open, dialog, chosen } = show('lamit/peloso');
		open();
		(dialog().querySelectorAll('ul.files button')[3] as HTMLButtonElement).click();
		flushSync();
		(dialog().querySelector('button.open') as HTMLButtonElement).click();
		flushSync();
		expect(chosen).toEqual(['timit/sa2']);
		expect(dialog().open).toBe(false);
	});
	it('a double click opens that recording at once', () => {
		const { open, dialog, chosen } = show('lamit/peloso');
		open();
		(dialog().querySelectorAll('ul.files button')[2] as HTMLButtonElement).dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
		flushSync();
		expect(chosen).toEqual(['timit/sa1']);
		expect(dialog().open).toBe(false);
	});
	it('Open is dimmed, with its reason, when nothing is chosen or the pattern hides what was', () => {
		const { open, dialog, type } = show(null);
		open();
		const b = dialog().querySelector('button.open') as HTMLButtonElement;
		expect(b.disabled).toBe(true);
		expect(b.title).toBe('Choose a recording in the list.');
		(dialog().querySelectorAll('ul.files button')[1] as HTMLButtonElement).click();
		flushSync();
		expect(b.disabled).toBe(false);
		type('peloso');
		expect(b.disabled).toBe(true);
	});
	it('the buttons are Cancel, then Open last', () => {
		const { open, dialog } = show();
		open();
		expect(Array.from(dialog().querySelectorAll('.actions button')).map((b) => b.textContent!.trim())).toEqual(['Cancel', 'Open']);
	});
	it('Enter in the pattern box opens the first match when nothing chosen is left in the list', () => {
		const { open, dialog, type, chosen } = show('lamit/peloso');
		open();
		type('sa');
		dialog().querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
		flushSync();
		expect(chosen).toEqual(['timit/sa1']);
	});
	it('Enter with nothing typed opens what is chosen, and with nothing chosen does nothing', () => {
		const a = show(null);
		a.open();
		a.dialog().querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
		flushSync();
		expect(a.chosen).toEqual([]);
		expect(a.dialog().open).toBe(true);
		(a.dialog().querySelectorAll('ul.files button')[0] as HTMLButtonElement).click();
		flushSync();
		a.dialog().querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
		flushSync();
		expect(a.chosen).toEqual(['lamit/peloso']);
	});
	it('choosing the recording that is open closes the dialog and asks nothing of the page', () => {
		const { open, dialog, chosen } = show();
		open();
		(dialog().querySelectorAll('ul.files button')[2] as HTMLButtonElement).dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
		flushSync();
		expect(chosen).toEqual([]);
		expect(dialog().open).toBe(false);
	});
	it('Enter with no match chooses nothing and leaves the dialog open', () => {
		const { open, dialog, type, chosen } = show();
		open();
		type('qqq');
		dialog().querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
		flushSync();
		expect(chosen).toEqual([]);
		expect(dialog().open).toBe(true);
	});
	it('Cancel closes it and chooses nothing; opened again it is as it was left: the pattern, the way to match and the row', () => {
		const { open, dialog, type, mode, chosen, rows } = show('lamit/peloso');
		open();
		mode('starts');
		type('timit/sa');
		(dialog().querySelectorAll('ul.files button')[1] as HTMLButtonElement).click();
		flushSync();
		(dialog().querySelector('button.cancel') as HTMLButtonElement).click();
		flushSync();
		expect(dialog().open).toBe(false);
		expect(chosen).toEqual([]);
		open();
		expect((dialog().querySelector('input.pattern') as HTMLInputElement).value).toBe('timit/sa');
		expect((dialog().querySelector('select.mode') as HTMLSelectElement).value).toBe('starts');
		expect(rows()).toEqual(['timit/sa1', 'timit/sa2']);
		expect(dialog().querySelector('ul.files button[aria-pressed="true"]')!.textContent!.trim()).toBe('timit/sa2');
	});
	it('a folder with no recordings says so', () => {
		const { open, dialog } = show(null, []);
		open();
		expect(dialog().querySelector('.none')!.textContent).toBe('No recordings here.');
	});
});

describe('Source, a folder that could not be added', () => {
	it('says so above the list, whatever the list is, and not as a listing problem', () => {
		withSources({ source: '', addError: 'Adding a folder needs the desktop app.' });
		const note = document.querySelector('dialog .add-error') as HTMLElement;
		expect(note.getAttribute('role')).toBe('alert');
		expect(note.textContent).toBe('Adding a folder needs the desktop app.');
		expect(document.querySelectorAll('dialog ul.files button').length).toBeGreaterThan(0);
		expect(document.querySelector('dialog .none.problem')).toBeNull();
	});
	it('says nothing when there is nothing to say', () => {
		withSources({ source: '' });
		expect(document.querySelector('dialog .add-error')).toBeNull();
	});
});

describe('Source, recording', () => {
	function withRecord(props: Record<string, unknown> = {}) {
		mounted.push(mount(Source, { target: document.body, props: { items: ITEMS, selected: 'timit/sa1', ...props } }));
		flushSync();
		(document.querySelector('button.source-open') as HTMLButtonElement).click();
		flushSync();
		return Array.from(document.querySelectorAll('dialog button')).find((b) => b.textContent?.trim() === 'Record…') as HTMLButtonElement | undefined;
	}
	it('has no Record… where the page cannot record', () => {
		expect(withRecord({ recordable: false })).toBeUndefined();
	});
	it('has Record… where it can, which leaves the list for the Record dialog', () => {
		const rec = withRecord({ recordable: true, maxRecordMinutes: 7 });
		expect(rec).toBeDefined();
		expect(rec!.querySelector('svg.icon')).not.toBeNull();
		rec!.click();
		flushSync();
		const dialogs = Array.from(document.querySelectorAll('dialog')).filter((d) => d.open || d.hasAttribute('open'));
		expect(dialogs).toHaveLength(1);
		expect(dialogs[0].querySelector('h2')!.textContent).toBe('Record');
	});
});

// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import source from './EditToolbar.svelte?raw';
import EditToolbar from './EditToolbar.svelte';
import { TOOL_KEYS } from '../tiers/toolkeys';
import { BINDINGS } from '../timeline/keys';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

const ok = (title: string) => ({ enabled: true, title });
const no = (title: string) => ({ enabled: false, title });
const base = () => ({
	editMode: true,
	canUndo: true,
	canRedo: false,
	tools: { label: no('Select an interval or a landmark first'), merge: no('Select an interval first'), cut: no('Select something first'), copy: ok('Copy it (Ctrl+C)'), paste: no('Nothing copied yet') },
	dirty: false,
	editCount: 0,
	autosave: { enabled: false, seconds: 5 }
});

function show(over: Record<string, unknown> = {}) {
	const calls: string[] = [];
	const rec = (n: string) => () => void calls.push(n);
	mounted.push(
		mount(EditToolbar, {
			target: document.body,
			props: {
				...base(),
				onMode: (e: boolean) => calls.push(e ? 'edit' : 'view'),
				onUndo: rec('undo'), onRedo: rec('redo'), onLabel: rec('label'), onMerge: rec('merge'), onCut: rec('cut'), onCopy: rec('copy'), onPaste: rec('paste'), onDelete: rec('delete'),
				onFind: rec('find'), onNesting: rec('nesting'), onSave: rec('save'), onGoTo: (i: number) => calls.push('goto' + i),
				...over
			}
		})
	);
	flushSync();
	const q = <T extends Element>(s: string) => document.querySelector(s) as T;
	const qa = (s: string) => Array.from(document.querySelectorAll<HTMLElement>(s));
	// the clipboard and the selection's commands are rows of the Actions menu: open it when the row is not there
	const tool = (id: string) => {
		if (!document.querySelector(`[data-tool=${id}]`) && ['merge', 'label', 'cut', 'copy', 'paste'].includes(id)) {
			document.querySelector<HTMLElement>('[data-popup=actions]')?.click();
			flushSync();
		}
		return q<HTMLButtonElement>(`[data-tool=${id}]`);
	};
	const click = (el: Element) => (el.dispatchEvent(new MouseEvent('click', { bubbles: true })), flushSync());
	const status = () => q('.status').textContent!.replace(/\s+/g, ' ').trim();
	return { calls, q, qa, tool, click, status };
}

describe('the mode switch', () => {
	it('is two segments, the current one pressed, and says what clicking does', () => {
		const v = show({ editMode: false });
		const [view, edit] = v.qa('button.mode');
		expect(view.getAttribute('aria-pressed')).toBe('true');
		expect(edit.getAttribute('aria-pressed')).toBe('false');
		v.click(edit);
		expect(v.calls).toEqual(['edit']);
	});
	it('goes back to viewing from the View segment, and does not report a click on the one already chosen', () => {
		const v = show();
		v.click(v.q('button.mode[data-mode=edit]'));
		expect(v.calls).toEqual([]);
		v.click(v.q('button.mode[data-mode=view]'));
		expect(v.calls).toEqual(['view']);
	});
	it('refuses Edit on an annotation that cannot be edited, with the reason, and stays focusable', () => {
		const v = show({ editMode: false, readOnly: 'the folder cannot be written to' });
		const edit = v.q<HTMLButtonElement>('button.mode[data-mode=edit]');
		expect(edit.getAttribute('aria-disabled')).toBe('true');
		expect(edit.disabled).toBe(false);
		expect(edit.title).toMatch(/cannot be written to/);
		expect(v.q('.hint').textContent).toMatch(/Read-only: the folder cannot be written to/);
	});
});

describe('view mode and edit mode', () => {
	it('shows no tools in View mode, only a hint, and keeps Find', () => {
		const v = show({ editMode: false });
		expect(v.qa('[data-tool]').map((b) => b.dataset.tool)).toEqual(['find'].filter(() => false));
		expect(v.q('.hint').textContent).toMatch(/Click Edit to change labels/);
		expect(v.q('button.find')).not.toBeNull();
		expect(v.q('.bar').getAttribute('role')).toBe('toolbar');
	});
	it('shows history, the tool palette and one Actions menu in Edit mode, each icon with a name of its own', () => {
		const v = show();
		expect(v.qa('.bar [role=group]').map((g) => g.getAttribute('aria-label') + ':' + Array.from(g.querySelectorAll('button')).map((b) => b.getAttribute('aria-label') || b.textContent!.trim()).join('+')).filter((s) => !s.startsWith('Mode') && !s.startsWith('Editing tool'))).toEqual([
			'History:Undo+Redo',
			'Actions:Actions'
		]);
		for (const b of v.qa('.tbtn')) expect(b.getAttribute('aria-label') || b.textContent!.trim()).not.toBe('');
		expect(v.q('.bar').classList.contains('edit') || v.q('.toolbar').classList.contains('edit')).toBe(true);
	});
	it('says the lane being edited as a chip, in Edit mode only', () => {
		expect(show({ laneName: 'IPA' }).q('.lane').textContent).toMatch(/Lane\s+IPA/);
		document.body.innerHTML = '';
		expect(show({ editMode: false, laneName: 'IPA' }).q('.lane')).toBeNull();
	});
});

describe('a command that cannot act', () => {
	it('is dimmed, keeps the keyboard and the reason, and reports no click', () => {
		const v = show();
		const merge = v.tool('merge');
		expect(merge.getAttribute('aria-disabled')).toBe('true');
		expect(merge.disabled).toBe(false);
		expect(merge.title).toBe('Select an interval first');
		v.click(merge);
		v.click(v.tool('cut'));
		expect(v.calls).toEqual([]);
		v.click(v.tool('copy'));
		expect(v.calls).toEqual(['copy']);
	});
	it('says Nothing to undo, and undoes when there is something', () => {
		const v = show();
		expect(v.tool('redo').title).toBe('Nothing to redo');
		expect(v.tool('undo').title).toBe('Undo (Ctrl+Z)');
		v.click(v.tool('redo'));
		v.click(v.tool('undo'));
		expect(v.calls).toEqual(['undo']);
	});
	it('waits for a save under way: nothing that changes the annotations acts, Copy still does', () => {
		const v = show({ saving: true, dirty: true, editCount: 2, tools: { ...base().tools, cut: ok('Cut it') } });
		for (const id of ['undo', 'cut']) {
			expect(v.tool(id).getAttribute('aria-disabled'), id).toBe('true');
			v.click(v.tool(id));
		}
		expect(v.tool('cut').title).toMatch(/Saving your edits/);
		v.click(v.tool('copy'));
		expect(v.calls).toEqual(['copy']);
	});
});

describe('the Label tool', () => {
	it('is dimmed with its reason until something is selected, and then opens the label popup', () => {
		const off = show();
		expect(off.tool('label').getAttribute('aria-disabled')).toBe('true');
		expect(off.tool('label').title).toBe('Select an interval or a landmark first');
		off.click(off.tool('label'));
		expect(off.calls).toEqual([]);
		document.body.innerHTML = '';
		const on = show({ tools: { ...base().tools, label: ok('Change the label of the label "a" of words (F2)') } });
		expect(on.tool('label').textContent).toMatch(/Label/);
		on.click(on.tool('label'));
		expect(on.calls).toEqual(['label']);
	});
	it('waits for a save under way', () => {
		const v = show({ saving: true, dirty: true, editCount: 1, tools: { ...base().tools, label: ok('Change it (F2)') } });
		expect(v.tool('label').getAttribute('aria-disabled')).toBe('true');
		v.click(v.tool('label'));
		expect(v.calls).toEqual([]);
	});
});

describe('Find and Nesting', () => {
	it('has Find in both modes, as a toggle', () => {
		const v = show({ editMode: false, findOpen: true });
		expect(v.q('button.find').getAttribute('aria-pressed')).toBe('true');
		v.click(v.q('button.find'));
		expect(v.calls).toEqual(['find']);
	});
	it('has Checks only where there is something to say or nested lanes, with a count only when there are problems', () => {
		expect(show().q('button.checksbtn')).toBeNull();
		document.body.innerHTML = '';
		const v = show({ nestingPairs: 2, nestingCount: 0 });
		expect(v.q('button.checksbtn').textContent!.trim()).toBe('Checks');
		expect(v.q('.badge')).toBeNull();
		document.body.innerHTML = '';
		const w = show({ nestingPairs: 2, nestingCount: 3 });
		expect(w.q('button.checksbtn').textContent!.replace(/\s+/g, '')).toBe('Checks3');
		expect(w.q<HTMLElement>('button.checksbtn').dataset.nesting).toBe('3');
		// the stepper is a row of the panel, and its key is F8
		w.click(w.q('button.checksbtn'));
		w.click(w.q('[data-step=nesting]'));
		expect(w.calls).toEqual(['nesting']);
		expect(w.q('[role=dialog]')).toBeNull();
	});
	it('counts everything in one badge: outside, nesting and setup notices', () => {
		const v = show({ nestingPairs: 1, nestingCount: 2, outside: [{ lane: 'a', label: 'x', ms: 1, reason: 'r' }], settingsError: 'bad', unreadable: [1, 2] });
		expect(v.q('.badge').textContent).toBe('5');
		expect([v.q<HTMLElement>('button.checksbtn').dataset.outside, v.q<HTMLElement>('button.checksbtn').dataset.nesting, v.q<HTMLElement>('button.checksbtn').dataset.setup]).toEqual(['1', '2', '2']);
		v.click(v.q('button.checksbtn'));
		expect(v.qa('[role=dialog] [data-section]').map((h) => h.dataset.section)).toEqual(['outside', 'nesting', 'setup']);
	});
});

describe('Save and the status', () => {
	const save = (v: ReturnType<typeof show>) => v.q<HTMLButtonElement>('button.save');
	it('is Saved and dimmed when nothing is unsaved, and says No changes', () => {
		const v = show();
		expect(save(v).textContent!.trim()).toBe('Saved');
		expect(save(v).getAttribute('aria-disabled')).toBe('true');
		expect(v.status()).toMatch(/No changes/);
		v.click(save(v));
		expect(v.calls).toEqual([]);
	});
	it('is Save, with its key, when there are unsaved edits, and saves', () => {
		const v = show({ dirty: true, editCount: 2 });
		expect(save(v).textContent!.replace(/\s+/g, ' ').trim()).toBe('Save Ctrl S');
		expect(save(v).getAttribute('aria-disabled')).toBeNull();
		expect(v.status()).toMatch(/2 unsaved edits/);
		v.click(save(v));
		expect(v.calls).toEqual(['save']);
	});
	it('counts one edit in the singular', () => {
		expect(show({ dirty: true, editCount: 1 }).status()).toMatch(/1 unsaved edit(?!s)/);
	});
	it('is Saving… and does not save again while a save is under way', () => {
		const v = show({ dirty: true, editCount: 2, saving: true });
		expect(save(v).textContent!.trim()).toBe('Saving…');
		expect(v.status()).toMatch(/Saving 2 edits…/);
		v.click(save(v));
		expect(v.calls).toEqual([]);
	});
	it('is Retry save in the danger state after a failure, keeps the count, and says why', () => {
		const v = show({ dirty: true, editCount: 1, saveNote: { text: 'Not saved: revision 8 exists on the server', failed: true } });
		expect(save(v).textContent!.trim()).toBe('Retry save');
		expect(save(v).classList.contains('failed')).toBe(true);
		expect(v.status()).toMatch(/1 unsaved edit/);
		expect(v.q('.note').textContent).toMatch(/Not saved: revision 8/);
		v.click(save(v));
		expect(v.calls).toEqual(['save']);
	});
	it('is there in View mode while something is unsaved, and not when nothing is', () => {
		expect(show({ editMode: false }).q('button.save')).toBeNull();
		document.body.innerHTML = '';
		expect(show({ editMode: false, dirty: true, editCount: 1 }).q('button.save')).not.toBeNull();
	});
	it('says autosave is on, and the last thing that happened in full', () => {
		const v = show({ autosave: { enabled: true, seconds: 5 }, saveNote: { text: 'Pasted "ɛ#": the label and its length (30 ms), the rest left unlabeled.', failed: false } });
		expect(v.q('.autosave').textContent).toBe('Autosave on');
		expect(v.q('.autosave').getAttribute('title')).toMatch(/5 s/);
		expect(v.q('.note').getAttribute('title')).toMatch(/the rest left unlabeled/);
		expect(v.q('.status').getAttribute('role')).toBe('status');
	});
});

describe('the checks that have something to say', () => {
	const items = Array.from({ length: 11 }, (_, i) => ({ lane: 'XSAMPA', label: 'E' + i, ms: 1250 + i, reason: 'sticks out of its phone' }));
	it('shows one Checks button with the count, and no popup until it is pressed', () => {
		const v = show({ outside: items });
		expect(v.q('button.checksbtn').textContent!.replace(/\s+/g, ' ').trim()).toBe('Checks11');
		expect(v.q('[role=dialog]')).toBeNull();
		expect(v.q('button.checksbtn').getAttribute('aria-expanded')).toBe('false');
	});
	it('lists eight in a popup with "and n more", and goes to the one chosen', () => {
		const v = show({ outside: items });
		v.click(v.q('button.checksbtn'));
		expect(v.q('[role=dialog]')).not.toBeNull();
		expect(v.qa('[role=dialog] button.row')).toHaveLength(8);
		expect(v.q('[role=dialog]').textContent).toMatch(/and 3 more/);
		expect(v.qa('[role=dialog] button.row')[2].textContent).toMatch(/E2/);
		v.click(v.qa('[role=dialog] button.row')[2]);
		expect(v.calls).toEqual(['goto2']);
		expect(v.q('[role=dialog]')).toBeNull();
	});
	it('says "its" for one item, and is absent when there are none', () => {
		const v = show({ outside: items.slice(0, 1) });
		v.click(v.q('button.checksbtn'));
		expect(v.q('[data-section=outside]').textContent).toBe('Outside its parent lane (1)');
		document.body.innerHTML = '';
		expect(show().q('button.checksbtn')).toBeNull();
	});
	it('closes on Escape without letting the key out, and on a press elsewhere', () => {
		const v = show({ outside: items });
		v.click(v.q('button.checksbtn'));
		let reached = false;
		const seen = () => (reached = true);
		window.addEventListener('keydown', seen);
		v.q('[role=dialog]').dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
		flushSync();
		window.removeEventListener('keydown', seen);
		expect(v.q('[role=dialog]')).toBeNull();
		expect(reached).toBe(false);
		v.click(v.q('button.checksbtn'));
		document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }));
		flushSync();
		expect(v.q('[role=dialog]')).toBeNull();
	});
	it('says the setup problems as rows of the panel, only when there are some', () => {
		const v = show({ unreadable: [2, 5], settingsError: 'config.yaml: line 3' });
		v.click(v.q('button.checksbtn'));
		expect(v.qa('.setup-row').map((c) => c.textContent!.replace(/\s+/g, ' ').trim())).toEqual(['settings file not used', '2 containment rules could not be read']);
		expect(v.q('.setup-row').getAttribute('title')).toBe('config.yaml: line 3');
		expect(v.qa('.setup-row')[1].getAttribute('title')).toMatch(/Contain rules 2, 5 are unreadable/);
		document.body.innerHTML = '';
		expect(show().q('.setup-row')).toBeNull();
	});
});

describe('the Actions menu', () => {
	it('opens a menu of Merge, Label, Cut, Copy and Paste with their keys, and the rows do what the buttons did', () => {
		const v = show({ tools: { ...base().tools, cut: ok('Cut it') } });
		v.click(v.q('[data-popup=actions]'));
		const rows = v.qa('[role=menu] [role=menuitem]');
		expect(rows.map((r) => r.textContent!.replace(/\s+/g, ' ').trim())).toEqual(['Merge Ctrl+J', 'Label F2', 'Cut Ctrl+X', 'Copy Ctrl+C', 'Paste Ctrl+V']);
		expect(rows[4].getAttribute('aria-disabled')).toBe('true');
		expect(rows[4].title).toBe('Nothing copied yet');
		v.click(rows[4]);
		expect(v.calls).toEqual([]);
		v.click(rows[2]);
		expect(v.calls).toEqual(['cut']);
		expect(v.q('[role=menu]')).toBeNull();
	});
	it('tells the page a popup is open, so its keys wait', () => {
		let open = false;
		const props = { ...base(), outside: [{ lane: 'a', label: 'x', ms: 1, reason: 'r' }] };
		Object.defineProperty(props, 'popupOpen', { get: () => open, set: (b: boolean) => (open = b), enumerable: true });
		mounted.push(mount(EditToolbar, { target: document.body, props }));
		flushSync();
		expect(open).toBe(false);
		document.querySelector<HTMLElement>('button.checksbtn')!.click();
		flushSync();
		expect(open).toBe(true);
	});
});

const palette = (over: Record<string, { enabled: boolean; title: string }> = {}) => ({
	select: ok('Select: click a label'),
	insert: no('Insert: Switch to Edit mode first'),
	delete: no('Delete: not built yet (design 18, step T4)'),
	...over
});

describe('the tool palette (design 18)', () => {
	it('is a radio group of the three tools in the order Select, Insert, Delete, the chosen one checked, after the history and before the commands', () => {
		const v = show({ palette: palette(), activeTool: 'select' });
		const group = v.q('[role=radiogroup]');
		expect(group.getAttribute('aria-label')).toBe('Editing tool');
		const radios = Array.from(group.querySelectorAll<HTMLElement>('[role=radio]'));
		expect(radios.map((r) => r.getAttribute('aria-label'))).toEqual(['Select tool', 'Insert tool', 'Delete tool']);
		expect(radios.map((r) => r.getAttribute('aria-checked'))).toEqual(['true', 'false', 'false']);
		const order = v.qa('.bar [role=group], .bar [role=radiogroup]').map((g) => g.getAttribute('aria-label'));
		expect(order.slice(0, 3)).toEqual(['Mode', 'History', 'Editing tool']);
		expect(order.indexOf('Editing tool')).toBeLessThan(order.indexOf('Actions'));
	});
	it('says the key in each tooltip, from the table, and why a tool is dimmed', () => {
		const v = show({ palette: palette(), activeTool: 'select' });
		expect(v.q('[data-palette=select]').getAttribute('title')).toBe('Select: click a label (Alt+S)');
		expect(v.q('[data-palette=delete]').getAttribute('title')).toBe('Delete: not built yet (design 18, step T4) (Alt+D)');
		expect(v.q('[data-palette=insert]').getAttribute('aria-disabled')).toBe('true');
		expect(v.q('[data-palette=select]').getAttribute('aria-disabled')).toBeNull();
	});
	it('reports a click on a tool that can be chosen, not on one that is dimmed, and not on the one already chosen', () => {
		const v = show({ palette: palette({ delete: ok('Delete: click') }), activeTool: 'select', onTool: (id: string) => v0.push(id) });
		const v0: string[] = [];
		v.click(v.q('[data-palette=delete]'));
		v.click(v.q('[data-palette=insert]'));
		v.click(v.q('[data-palette=select]'));
		expect(v0).toEqual(['delete']);
	});
	it('shows the chosen tool beside the lane in the status line, and each tool when it is chosen', () => {
		const v = show({ palette: palette({ delete: ok('Delete') }), activeTool: 'delete', laneName: 'words' });
		expect(v.status()).toContain('Lane words · Delete');
		expect(v.q('[data-palette=delete]').getAttribute('aria-checked')).toBe('true');
		expect(v.q('[data-palette=select]').getAttribute('aria-checked')).toBe('false');
	});
	it('is not there while viewing, and not there when the page offers no palette', () => {
		expect(show({ editMode: false, palette: palette() }).qa('[role=radiogroup]')).toHaveLength(0);
		document.body.innerHTML = '';
		expect(show({ palette: null }).qa('[role=radiogroup]')).toHaveLength(0);
	});
	it('is reached by the arrow keys of the bar like the other controls, with one stop for Tab in all', async () => {
		const v = show({ palette: palette(), activeTool: 'select' });
		await Promise.resolve();
		expect(v.qa('.bar button').filter((b) => b.tabIndex === 0)).toHaveLength(1);
		const sel = v.q<HTMLElement>('[data-palette=select]');
		sel.focus();
		sel.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }));
		expect((document.activeElement as HTMLElement).getAttribute('data-palette')).toBe('insert');
	});
});

describe('the arrow keys in the bar', () => {
	it('leave one control in the Tab order, and move between the others', async () => {
		const v = show();
		await Promise.resolve();
		const buttons = v.qa('.bar button');
		expect(buttons.filter((b) => b.tabIndex === 0)).toHaveLength(1);
		const first = buttons.filter((b) => b.tabIndex === 0)[0];
		first.focus();
		first.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }));
		const now = document.activeElement as HTMLElement;
		expect(now).not.toBe(first);
		expect(now.tabIndex).toBe(0);
		expect(first.tabIndex).toBe(-1);
	});
});

describe('the keys in the tooltips are the dispatcher\'s', () => {
	it('is every key named in the toolbar, as the list `?` shows it', () => {
		const shown = BINDINGS.map((k) => k.display).join(' | ');
		for (const [tool, key] of Object.entries(TOOL_KEYS)) expect(shown, `${tool}: ${key}`).toContain(key);
	});
	it('is the same key in the toolbar\'s own source as in the table', () => {
		// the component takes its keys from the table, and names none of its own
		expect(source).not.toMatch(/\(Ctrl\+[A-Z]\)/);
	});
});

describe('what the review found', () => {
	it('keeps an arrow key that moves along the bar from also reaching the page behind it', async () => {
		const v = show();
		await Promise.resolve();
		const first = v.qa('.bar button').filter((b) => b.tabIndex === 0)[0];
		first.focus();
		let reached = false;
		const seen = () => (reached = true);
		window.addEventListener('keydown', seen);
		first.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }));
		window.removeEventListener('keydown', seen);
		expect(reached).toBe(false);
		// and one it does not use goes on
		window.addEventListener('keydown', seen);
		first.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true }));
		window.removeEventListener('keydown', seen);
		expect(reached).toBe(true);
	});
	it('does not report a click on the Edit segment when it is off', () => {
		const v = show({ editMode: false, readOnly: 'the folder cannot be written to' });
		v.click(v.q('button.mode[data-mode=edit]'));
		expect(v.calls).toEqual([]);
	});
	it('closes the menu when Edit is left, and the list when nothing is outside any more, so the page gets its keys back', () => {
		const props = $state({ ...base(), outside: [{ lane: 'a', label: 'x', ms: 1, reason: 'r' }], popupOpen: false });
		mounted.push(mount(EditToolbar, { target: document.body, props }));
		flushSync();
		document.querySelector<HTMLElement>('button.checksbtn')!.click();
		flushSync();
		expect(props.popupOpen).toBe(true);
		props.outside = [];
		flushSync();
		expect(document.querySelector('[role=dialog]')).toBeNull();
		expect(props.popupOpen).toBe(false);
		props.outside = [{ lane: 'a', label: 'x', ms: 1, reason: 'r' }];
		flushSync();
		document.querySelector<HTMLElement>('[data-popup=actions]')!.click();
		flushSync();
		expect(props.popupOpen).toBe(true);
		props.editMode = false;
		flushSync();
		expect(document.querySelector('[role=menu]')).toBeNull();
		expect(props.popupOpen).toBe(false);
	});
	it('closes a popup on a press inside the toolbar but outside the popup', () => {
		const v = show({ outside: [{ lane: 'a', label: 'x', ms: 1, reason: 'r' }] });
		v.click(v.q('button.checksbtn'));
		expect(v.q('[role=dialog]')).not.toBeNull();
		v.q('.strip').dispatchEvent(new Event('pointerdown', { bubbles: true }));
		flushSync();
		expect(v.q('[role=dialog]')).toBeNull();
		// a press in the popup itself does not
		v.click(v.q('button.checksbtn'));
		v.q('[role=dialog]').dispatchEvent(new Event('pointerdown', { bubbles: true }));
		flushSync();
		expect(v.q('[role=dialog]')).not.toBeNull();
	});
	it('leaves the menu rows out of the arrow keys of the bar', async () => {
		const v = show();
		v.click(v.q('[data-popup=actions]'));
		await Promise.resolve();
		const own = v.qa('.bar button').filter((b) => !b.closest('[data-popup-body]'));
		expect(own.filter((b) => b.tabIndex === 0)).toHaveLength(1);
		// the rows are not part of the bar's one Tab stop, and are not given or taken one by it
		const rows = v.qa('[role=menuitem]');
		expect(rows.length).toBeGreaterThan(0);
		expect(own.some((b) => rows.includes(b))).toBe(false);
	});
});

describe('a bar over nothing to edit', () => {
	const bare = () => show({ editMode: false, bare: 'No annotation yet' });
	it('says why there is nothing to edit and where New annotation is (the card header), and has no such button of its own', () => {
		const v = bare();
		expect(v.q('.hint').textContent).toBe('No annotation yet.');
		expect(v.q<HTMLButtonElement>('button[data-mode=edit]').title).toMatch(/Click New annotation/);
		expect(v.q('button.new')).toBeNull();
	});
	it('has Edit off with the reason, and no Find, no tools and no Save', () => {
		const v = bare();
		const edit = v.q<HTMLButtonElement>('button[data-mode=edit]');
		expect(edit.getAttribute('aria-disabled')).toBe('true');
		expect(edit.title).toContain('No annotation yet');
		v.click(edit);
		expect(v.calls).toEqual([]);
		expect(v.q('button.find')).toBeNull();
		expect(v.qa('[data-tool]')).toHaveLength(0);
		expect(v.q('.save')).toBeNull();
	});
});

describe('the keyboard after a button of the bar is pressed', () => {
	const press = async (v: ReturnType<typeof show>, id: string, detail: number) => {
		const b = v.tool(id);
		b.focus();
		b.dispatchEvent(new MouseEvent('click', { bubbles: true, detail }));
		flushSync();
		await Promise.resolve();
	};
	it('is not kept by a button pressed with the mouse, so the arrows move the page and not along the bar', async () => {
		const v = show({ editMode: true });
		await press(v, 'undo', 1);
		expect(document.activeElement).not.toBe(v.tool('undo'));
	});
	it('is kept by a button pressed with the keyboard, whose arrows move along the bar', async () => {
		const v = show({ editMode: true });
		await press(v, 'undo', 0);
		expect(document.activeElement).toBe(v.tool('undo'));
	});
});

describe('what the cold review found', () => {
	it('lets the page have its keys back when the toolbar goes away with a popup open', () => {
		const props = $state({ ...base(), popupOpen: false });
		const m = mount(EditToolbar, { target: document.body, props });
		flushSync();
		document.querySelector<HTMLElement>('[data-popup=actions]')!.click();
		flushSync();
		expect(props.popupOpen).toBe(true);
		unmount(m);
		flushSync();
		expect(props.popupOpen).toBe(false);
	});
	it('keeps the keyboard in a Checks panel that has no button to take it, so Escape closes it', async () => {
		const v = show({ settingsError: 'config.yaml: line 3' });
		const b = v.q<HTMLButtonElement>('button.checksbtn');
		b.focus();
		b.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 1 }));
		flushSync();
		await Promise.resolve();
		await Promise.resolve();
		expect(v.q('[role=dialog]').contains(document.activeElement)).toBe(true);
		document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
		flushSync();
		expect(v.q('[role=dialog]')).toBeNull();
	});
	it('closes the Actions menu when the window is resized, and says it is a menu', () => {
		const v = show();
		expect(v.q('[data-popup=actions]').getAttribute('aria-haspopup')).toBe('menu');
		v.click(v.q('[data-popup=actions]'));
		expect(v.q('[role=menu]')).not.toBeNull();
		window.dispatchEvent(new Event('resize'));
		flushSync();
		expect(v.q('[role=menu]')).toBeNull();
	});
	it('separates the clipboard from Merge and Label in the menu, and names the menu apart from its group', () => {
		const v = show();
		v.click(v.q('[data-popup=actions]'));
		const kids = Array.from(v.q('[role=menu]').children).map((c) => c.getAttribute('role'));
		expect(kids).toEqual(['menuitem', 'menuitem', 'separator', 'menuitem', 'menuitem', 'menuitem']);
		expect(v.q('[role=menu]').getAttribute('aria-label')).not.toBe(v.q('[role=group][aria-label=Actions]').getAttribute('aria-label'));
	});
});

describe('arrow keys in the Checks panel', () => {
	const items = Array.from({ length: 3 }, (_, i) => ({ lane: 'XSAMPA', label: 'E' + i, ms: 1250 + i, reason: 'r' }));
	const arrow = (key: string) => {
		document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
		flushSync();
	};
	const open = async (extra = {}) => {
		const v = show({ outside: items, nestingPairs: 1, nestingCount: 2, ...extra });
		v.click(v.q('button.checksbtn'));
		await Promise.resolve();
		await Promise.resolve();
		return v;
	};
	it('moves down and up through the rows and the stepper, round the ends', async () => {
		const v = await open();
		const rows = v.qa('[role=dialog] button');
		expect(rows).toHaveLength(4);
		expect(document.activeElement).toBe(rows[0]);
		arrow('ArrowDown');
		expect(document.activeElement).toBe(rows[1]);
		arrow('ArrowUp');
		arrow('ArrowUp');
		expect(document.activeElement).toBe(rows[3]);
		arrow('ArrowDown');
		expect(document.activeElement).toBe(rows[0]);
	});
	it('goes to the first and last with Home and End', async () => {
		const v = await open();
		const rows = v.qa('[role=dialog] button');
		arrow('End');
		expect(document.activeElement).toBe(rows[3]);
		arrow('Home');
		expect(document.activeElement).toBe(rows[0]);
	});
	it('starts at the first row on Down and the last on Up when the panel itself has the focus', async () => {
		const v = await open();
		const rows = v.qa('[role=dialog] button');
		const panel = v.q<HTMLElement>('[role=dialog]');
		panel.focus();
		arrow('ArrowUp');
		expect(document.activeElement).toBe(rows[3]);
		panel.focus();
		arrow('ArrowDown');
		expect(document.activeElement).toBe(rows[0]);
	});
	it('keeps its keys from the page behind it, and goes to the ends of the Actions menu too', async () => {
		const v = show();
		let reached = false;
		const seen = () => (reached = true);
		window.addEventListener('keydown', seen);
		v.click(v.q('[data-popup=actions]'));
		await Promise.resolve();
		await Promise.resolve();
		const rows = v.qa('[role=menu] button');
		arrow('End');
		expect(document.activeElement).toBe(rows[rows.length - 1]);
		arrow('Home');
		expect(document.activeElement).toBe(rows[0]);
		arrow('ArrowDown');
		window.removeEventListener('keydown', seen);
		expect(reached).toBe(false);
	});
	it('does nothing, and does not fail, in a panel with no button to move to', async () => {
		const v = show({ settingsError: 'config.yaml: line 3' });
		v.click(v.q('button.checksbtn'));
		await Promise.resolve();
		await Promise.resolve();
		const before = document.activeElement;
		arrow('ArrowDown');
		expect(document.activeElement).toBe(before);
		expect(v.q('[role=dialog]')).not.toBeNull();
	});
});

describe('the Lines menu: the lane looked at, in View (W139)', () => {
	const lanes = [
		{ item: 1, name: 'word' },
		{ item: 2, name: 'phone' }
	];
	const menu = () => document.querySelector<HTMLSelectElement>('select[data-lines]');

	it('lists none and every lane in the order given, and shows the lane chosen', () => {
		show({ editMode: false, lanes, chosenLane: 2 });
		expect([...menu()!.options].map((o) => o.textContent)).toEqual(['none', 'word', 'phone']);
		expect(menu()!.value).toBe('2');
		document.body.innerHTML = '';
		show({ editMode: false, lanes, chosenLane: null });
		expect(menu()!.value).toBe('');
	});

	it('names a lane with no name by its number', () => {
		show({ editMode: false, lanes: [{ item: 4, name: '' }], chosenLane: null });
		expect(menu()!.options[1].textContent).toBe('lane 4 (no name)');
	});

	it('chooses a lane, or none', () => {
		const picked: (number | null)[] = [];
		show({ editMode: false, lanes, chosenLane: null, onChooseLane: (i: number | null) => picked.push(i) });
		const m = menu()!;
		m.value = '1';
		m.dispatchEvent(new Event('change', { bubbles: true }));
		m.value = '';
		m.dispatchEvent(new Event('change', { bubbles: true }));
		expect(picked).toEqual([1, null]);
	});

	it('is not there in Edit (the lane being edited is the lane), nor with no lanes', () => {
		show({ editMode: true, lanes, chosenLane: 1 });
		expect(menu()).toBeNull();
		document.body.innerHTML = '';
		show({ editMode: false, lanes: [], chosenLane: null });
		expect(menu()).toBeNull();
	});

	it('is outside the live status region and the roving toolbar', () => {
		show({ editMode: false, lanes, chosenLane: null });
		expect(menu()!.closest('[role="status"]')).toBeNull();
		expect(menu()!.closest('[role="toolbar"]')).toBeNull();
	});
});

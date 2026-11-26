// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import LabelPopup from './LabelPopup.svelte';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

function show(over: Record<string, unknown> = {}) {
	const calls: string[] = [];
	mounted.push(
		mount(LabelPopup, {
			target: document.body,
			props: {
				title: 'New landmark in LM',
				at: '1250 ms',
				what: 'the landmark',
				text: '?',
				anchor: { x: 400, laneTop: 300, laneBottom: 340 },
				problemOf: (t: string) => (t.includes('|') ? 'A label cannot have a | in it' : null),
				onCommit: (t: string, target: unknown) => calls.push('commit:' + t + (target ? '>' + target : '')),
				onMore: (t: string, target: unknown) => calls.push('more:' + t + (target ? '>' + target : '')),
				onCancel: (target: unknown) => calls.push('cancel' + (target ? '>' + target : '')),
				onKeep: (target: unknown) => calls.push('keep' + (target ? '>' + target : '')),
				...over
			}
		})
	);
	flushSync();
	const q = <T extends Element>(s: string) => document.querySelector(s) as T;
	const field = () => q<HTMLInputElement>('input.label-field');
	const type = (v: string) => {
		field().value = v;
		field().dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
	};
	const press = (key: string) => {
		const e = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
		field().dispatchEvent(e);
		flushSync();
		return e;
	};
	return { calls, q, field, type, press };
}

describe('LabelPopup buttons', () => {
	const click = (el: Element) => {
		el.dispatchEvent(new MouseEvent('click', { bubbles: true }));
		flushSync();
	};
	it('has Cancel, OK and a close mark, with a press on them not taking the focus from the field', () => {
		const v = show();
		expect(v.q('button.cancel').textContent).toBe('Cancel');
		expect(v.q('button.ok').textContent).toBe('OK');
		expect(v.q('button.x').getAttribute('aria-label')).toBe('Close');
		const press = new Event('pointerdown', { bubbles: true, cancelable: true });
		v.q('button.ok').dispatchEvent(press);
		expect(press.defaultPrevented).toBe(true);
	});
	it('OK keeps what was typed, as Enter does', () => {
		const v = show();
		v.type('Sc');
		click(v.q('button.ok'));
		expect(v.calls).toEqual(['commit:Sc']);
	});
	it('OK on a bad label stays open and says why', () => {
		const v = show();
		v.type('a|b');
		click(v.q('button.ok'));
		expect(v.calls).toEqual([]);
		expect(v.q('.problem').textContent).toMatch(/cannot have a \|/);
	});
	it('Cancel and the close mark drop what was inserted, as Escape does, once', () => {
		const v = show();
		click(v.q('button.cancel'));
		click(v.q('button.x'));
		expect(v.calls).toEqual(['cancel']);
	});
	it('Cancel on a label that was there is the page\'s cancel, which leaves it as it was', () => {
		const v = show({ fresh: false });
		v.type('changed');
		click(v.q('button.cancel'));
		expect(v.calls).toEqual(['cancel']);
	});
	it('Escape cancels with the focus on a button, and the page behind does not see it', () => {
		const v = show();
		const e = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true });
		v.q<HTMLButtonElement>('button.ok').dispatchEvent(e);
		flushSync();
		expect(v.calls).toEqual(['cancel']);
		expect(e.defaultPrevented).toBe(true);
	});
	it('Escape in the field cancels once, not twice', () => {
		const v = show();
		v.press('Escape');
		expect(v.calls).toEqual(['cancel']);
	});
	it('the close mark is not in the tab order (Cancel and Escape do the same)', () => {
		expect(show().q('button.x').getAttribute('tabindex')).toBe('-1');
	});
});

describe('LabelPopup', () => {
	it('says what was inserted and where, and has one field called Label, with the keyboard in it and the label selected', async () => {
		const v = show();
		expect(v.q('[role=dialog]').getAttribute('aria-label')).toBe('New landmark in LM');
		expect(v.q('.head').textContent).toMatch(/New landmark in LM\s*1250 ms/);
		expect(v.q('.name').textContent).toBe('Label');
		expect(v.field().value).toBe('?');
		expect(v.field().getAttribute('aria-label')).toBe('Label of the landmark');
		await Promise.resolve();
		expect(document.activeElement).toBe(v.field());
		expect(v.field().selectionStart).toBe(0);
		expect(v.field().selectionEnd).toBe(1);
	});
	it('keeps what was typed on Enter', () => {
		const v = show();
		v.type('  Sc ');
		v.press('Enter');
		expect(v.calls).toEqual(['commit:Sc']);
	});
	it('leaves the label as it was on Enter when nothing was changed', () => {
		const v = show();
		v.press('Enter');
		expect(v.calls).toEqual(['keep']);
	});
	it('says what is wrong with a label and keeps the popup open, then takes a good one', () => {
		const v = show();
		v.type('a|b');
		v.press('Enter');
		expect(v.calls).toEqual([]);
		expect(v.q('[role=alert]').textContent).toMatch(/cannot have a \|/);
		expect(v.field().getAttribute('aria-invalid')).toBe('true');
		v.type('ab');
		expect(v.q('[role=alert]')).toBeNull();
		v.press('Enter');
		expect(v.calls).toEqual(['commit:ab']);
	});
	it('drops what was inserted on Escape, once, and keeps the key from the page behind', () => {
		const v = show();
		let reached = false;
		const seen = () => (reached = true);
		window.addEventListener('keydown', seen);
		const e = v.press('Escape');
		window.removeEventListener('keydown', seen);
		expect(e.defaultPrevented).toBe(true);
		expect(reached).toBe(false);
		expect(v.calls).toEqual(['cancel']);
		v.field().dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
		expect(v.calls).toEqual(['cancel']);
	});
	it('keeps a good label when the field is left, and leaves the label as it was when it is bad or empty', () => {
		const good = show();
		good.type('Sc');
		good.field().dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
		expect(good.calls).toEqual(['commit:Sc']);
		document.body.innerHTML = '';
		const bad = show();
		bad.type('a|b');
		bad.field().dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
		expect(bad.calls).toEqual(['keep']);
		document.body.innerHTML = '';
		const empty = show();
		empty.type('   ');
		empty.field().dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
		expect(empty.calls).toEqual(['keep']);
	});
	it('says what Escape does: drops what was inserted, or leaves a label that was there as it was', () => {
		expect(show().q('.hint').textContent).toMatch(/drops what was inserted/);
		document.body.innerHTML = '';
		const old = show({ fresh: false, title: 'Label of the landmark in LM' });
		expect(old.q('.hint').textContent).toMatch(/leaves it as it was/);
		expect(old.q('.hint').textContent).not.toMatch(/inserted/);
	});
	it('opens a new interval empty, and leaves it as it is on Enter', () => {
		const v = show({ title: 'New boundary in ipa', what: 'the interval that starts here', text: '' });
		expect(v.field().value).toBe('');
		v.press('Enter');
		expect(v.calls).toEqual(['keep']);
	});
	it('is transparent until it has a size, so it is never seen in the wrong place, and can still be typed in', async () => {
		const v = show();
		// no layout in a test window: it has not been measured, and is not shown, but it is not display:none or hidden either,
		// which would stop the keyboard going into it
		expect(v.q<HTMLElement>('[role=dialog]').style.opacity).toBe('0');
		expect(v.q<HTMLElement>('[role=dialog]').style.visibility).toBe('');
		await Promise.resolve();
		expect(document.activeElement).toBe(v.field());
	});

	it('hands back what it was opened for, as it was, whatever the page has since become', () => {
		const calls: string[] = [];
		const props = $state({ title: 'New landmark in LM', at: '1250 ms', what: 'the landmark', text: '?', anchor: { x: 400, laneTop: 300, laneBottom: 340 }, target: 'item-1' as unknown, onCommit: (t: string, target: unknown) => calls.push('commit:' + t + '>' + target), onKeep: (target: unknown) => calls.push('keep>' + target) });
		mounted.push(mount(LabelPopup, { target: document.body, props: props as never }));
		flushSync();
		props.target = 'item-2'; // the page has moved on
		flushSync();
		const f = document.querySelector<HTMLInputElement>('input.label-field')!;
		f.value = 'Sc';
		f.dispatchEvent(new Event('input', { bubbles: true }));
		f.dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: null }));
		expect(calls).toEqual(['commit:Sc>item-1']);
	});
	it('does not read the page for what it needs when it ends: the page clears its popup state before a blur reaches it', () => {
		const calls: string[] = [];
		let gone = false;
		const alive = <T,>(v: T) => () => {
			if (gone) throw new Error('the page has moved on');
			return v;
		};
		const props: Record<string, unknown> = { title: 'Label of the landmark in LM', at: '1250 ms', what: 'the landmark', anchor: { x: 400, laneTop: 300, laneBottom: 340 }, fresh: false, onCommit: (t: string, target: unknown) => calls.push('commit:' + t + '>' + target), onKeep: (target: unknown) => calls.push('keep>' + target) };
		Object.defineProperty(props, 'text', { get: alive('V'), enumerable: true });
		Object.defineProperty(props, 'target', { get: alive('item-1'), enumerable: true });
		mounted.push(mount(LabelPopup, { target: document.body, props: props as never }));
		flushSync();
		gone = true;
		const f = document.querySelector<HTMLInputElement>('input.label-field')!;
		f.value = 'Sc';
		f.dispatchEvent(new Event('input', { bubbles: true }));
		expect(() => f.dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: null }))).not.toThrow();
		expect(calls).toEqual(['commit:Sc>item-1']);
	});
});

describe('LabelPopup, More…', () => {
	const click = (el: Element) => {
		el.dispatchEvent(new MouseEvent('click', { bubbles: true }));
		flushSync();
	};
	it('has no Time field and no tick: the place is the Properties dialog\'s', () => {
		const v = show();
		expect(v.q('input.time-field')).toBeNull();
		expect(v.q('input[type=checkbox]')).toBeNull();
	});
	it('keeps the label typed and asks for the Properties dialog, once', () => {
		const v = show({ target: 'item-1' });
		v.type('Sc');
		click(v.q('button.more'));
		click(v.q('button.more'));
		expect(v.calls).toEqual(['more:Sc>item-1']);
	});
	it('hands back the label as it was when nothing was typed', () => {
		const v = show();
		click(v.q('button.more'));
		expect(v.calls).toEqual(['more:?']);
	});
	it('stays open and says why when the label typed is bad', () => {
		const v = show();
		v.type('a|b');
		click(v.q('button.more'));
		expect(v.calls).toEqual([]);
		expect(v.q('.problem').textContent).toMatch(/cannot have a \|/);
	});
	it('is not left by a press on its caption or its frame, which are not fields: the popup itself takes the focus', () => {
		const v = show();
		const dialog = v.q<HTMLElement>('[role=dialog]');
		expect(dialog.tabIndex).toBe(-1);
		v.field().dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: dialog }));
		expect(v.calls).toEqual([]);
	});
});

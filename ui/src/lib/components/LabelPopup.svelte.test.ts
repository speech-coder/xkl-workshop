// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { audioHint, forgetAudioHint } from '../audio/hint';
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

describe('LabelPopup with two cards: both sides of a new boundary (design 22)', () => {
	function two(over: Record<string, unknown> = {}) {
		const v = show({
			title: 'New boundary in words',
			at: '312 ms',
			what: 'the interval that starts here',
			text: '',
			target: 'T',
			left: { text: '', span: '0–312 ms · 312 ms' },
			span: '312–2252 ms · 1.94 s',
			onCommit: (t: string, target: unknown, l?: string) => v.calls.push(`commit:${t}>${target}|${l === undefined ? '-' : l}`),
			onMore: (t: string, target: unknown, l?: string) => v.calls.push(`more:${t}>${target}|${l === undefined ? '-' : l}`),
			...over
		});
		const leftField = () => v.q<HTMLInputElement>('input.left-field');
		const rightField = () => v.q<HTMLInputElement>('input.right-field');
		const typeIn = (f: HTMLInputElement, text: string) => {
			f.value = text;
			f.dispatchEvent(new Event('input', { bubbles: true }));
			flushSync();
		};
		const key = (f: HTMLInputElement, k: string, init: KeyboardEventInit = {}) => {
			const e = new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true, ...init });
			f.dispatchEvent(e);
			flushSync();
			return e;
		};
		const card = (which: 'left' | 'right') => v.q<HTMLElement>(`.${which}-card`);
		return { ...v, leftField, rightField, typeIn, key, card };
	}

	it('shows the two sides as they are in the lane, with the boundary\'s time between them and where each runs', () => {
		const v = two();
		const cards = [...document.querySelectorAll('.card')];
		expect(cards.map((c) => c.classList.contains('left-card'))).toEqual([true, false]);
		expect(v.card('left').querySelector('.side-name')?.textContent).toMatch(/Ends here/);
		expect(v.card('right').querySelector('.side-name')?.textContent).toMatch(/Starts here/);
		expect(v.q('.spine .time').textContent).toBe('312 ms');
		expect(v.q('.head .at')).toBeNull(); // the time is on the boundary, not twice
		expect(v.card('left').querySelector('.span')?.textContent).toBe('0–312 ms · 312 ms');
		expect(v.card('right').querySelector('.span')?.textContent).toBe('312–2252 ms · 1.94 s');
		expect(v.leftField().getAttribute('aria-label')).toBe('Label of the interval that ends here');
		expect(v.rightField().getAttribute('aria-label')).toBe('Label of the interval that starts here');
		expect(v.q('.popup').classList.contains('two')).toBe(true);
	});

	it('starts on the first empty card, left first: the silence of an empty lane, then the word', () => {
		const v = two();
		expect(document.activeElement).toBe(v.leftField());
		expect(v.card('left').classList.contains('focus')).toBe(true);
		expect(v.card('right').classList.contains('focus')).toBe(false);
	});

	it('starts on the right card when the left one already has a label, and shows that label', () => {
		const v = two({ left: { text: 'she', span: '' } });
		expect(v.leftField().value).toBe('she');
		expect(document.activeElement).toBe(v.rightField());
		expect(v.card('right').classList.contains('focus')).toBe(true);
	});

	it('goes to the other side with Tab and back with Shift+Tab, and the focused card follows; past them Tab is the browser\'s', () => {
		const v = two();
		expect(v.key(v.leftField(), 'Tab').defaultPrevented).toBe(true);
		expect(document.activeElement).toBe(v.rightField());
		expect(v.card('right').classList.contains('focus')).toBe(true);
		expect(v.card('left').classList.contains('focus')).toBe(false);
		expect(v.key(v.rightField(), 'Tab', { shiftKey: true }).defaultPrevented).toBe(true);
		expect(document.activeElement).toBe(v.leftField());
		expect(v.key(v.rightField(), 'Tab').defaultPrevented).toBe(false); // on to the buttons
		expect(v.key(v.leftField(), 'Tab', { shiftKey: true }).defaultPrevented).toBe(false);
		expect(v.key(v.leftField(), 'Tab', { ctrlKey: true }).defaultPrevented).toBe(false);
	});

	it('gives a side the focus on a press on its card, away from the field', () => {
		const v = two();
		const press = new MouseEvent('mousedown', { bubbles: true, cancelable: true });
		v.card('right').dispatchEvent(press);
		flushSync();
		expect(press.defaultPrevented).toBe(true);
		expect(document.activeElement).toBe(v.rightField());
		expect(v.card('right').classList.contains('focus')).toBe(true);
	});

	it('keeps both labels with Enter, from either field', () => {
		const v = two();
		v.typeIn(v.leftField(), ' <sil> ');
		v.typeIn(v.rightField(), 'simple');
		v.key(v.leftField(), 'Enter');
		expect(v.calls).toEqual(['commit:simple>T|<sil>']);
	});

	it('hands no left label when the left side was not changed, and keeps nothing when neither was', () => {
		const a = two({ left: { text: 'she', span: '' } });
		a.typeIn(a.rightField(), 'mid');
		a.key(a.rightField(), 'Enter');
		expect(a.calls).toEqual(['commit:mid>T|-']);
		unmount(mounted.pop()!);
		document.body.innerHTML = '';
		const b = two({ left: { text: 'she', span: '' } });
		b.key(b.rightField(), 'Enter');
		expect(b.calls).toEqual(['keep>T']);
	});

	it('does not rewrite a left label that has a space at an end and was not touched', () => {
		const v = two({ left: { text: 'a ', span: '' } });
		v.typeIn(v.rightField(), 'b');
		v.key(v.rightField(), 'Enter');
		expect(v.calls).toEqual(['commit:b>T|-']);
		v.calls.length = 0;
		unmount(mounted.pop()!);
		document.body.innerHTML = '';
		const w = two({ left: { text: ' a', span: '' } });
		w.typeIn(w.rightField(), 'b');
		w.rightField().dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: null }));
		flushSync();
		expect(w.calls).toEqual(['commit:b>T|-']);
	});

	it('keeps a left label alone, the right one staying as it was', () => {
		const v = two();
		v.typeIn(v.leftField(), 'sil');
		v.key(v.leftField(), 'Enter');
		expect(v.calls).toEqual(['commit:>T|sil']);
	});

	it('refuses a bad label on either side, says so on that card and puts the focus there, and keeps nothing', () => {
		const v = two();
		v.typeIn(v.leftField(), 'a|b');
		v.rightField().focus();
		v.typeIn(v.rightField(), 'simple');
		v.key(v.rightField(), 'Enter');
		expect(v.calls).toEqual([]);
		expect(v.card('left').querySelector('.problem')?.textContent).toBe('A label cannot have a | in it');
		expect(v.leftField().getAttribute('aria-invalid')).toBe('true');
		expect(v.card('right').querySelector('.problem')).toBeNull();
		expect(document.activeElement).toBe(v.leftField());
		v.typeIn(v.leftField(), 'ab');
		expect(v.card('left').querySelector('.problem')).toBeNull();
		v.typeIn(v.rightField(), 'x|y');
		v.key(v.leftField(), 'Enter');
		expect(v.card('right').querySelector('.problem')?.textContent).toBe('A label cannot have a | in it');
		expect(document.activeElement).toBe(v.rightField());
		expect(v.calls).toEqual([]);
	});

	it('drops the insertion with Escape from either field, whatever was typed', () => {
		const v = two();
		v.typeIn(v.leftField(), 'sil');
		v.key(v.leftField(), 'Escape');
		expect(v.calls).toEqual(['cancel>T']);
	});

	it('keeps each good side when the popup is left, and not a bad or empty one', () => {
		const v = two({ left: { text: 'she', span: '' } });
		v.typeIn(v.leftField(), 'he');
		v.typeIn(v.rightField(), 'a|b');
		v.rightField().dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: null }));
		flushSync();
		expect(v.calls).toEqual(['commit:>T|he']);
	});

	it('keeps the left label as it was when it was emptied and the popup left (making a stretch unlabeled takes Enter)', () => {
		const v = two({ left: { text: 'she', span: '' } });
		v.typeIn(v.leftField(), '  ');
		v.typeIn(v.rightField(), 'mid');
		v.rightField().dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: null }));
		flushSync();
		expect(v.calls).toEqual(['commit:mid>T|-']);
	});

	it('is not left by a move between its two fields', () => {
		const v = two();
		v.typeIn(v.leftField(), 'sil');
		v.leftField().dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: v.rightField() }));
		flushSync();
		expect(v.calls).toEqual([]);
	});

	it('has no More… (W149): it plays and moves the boundary itself; the answers are Cancel and OK', () => {
		const v = two();
		expect(v.q('button.more')).toBeNull();
		expect(v.q('button.cancel')).not.toBeNull();
		expect(v.q('button.ok')).not.toBeNull();
	});

	it('has one card, as before, with no left side', () => {
		const v = show();
		expect(document.querySelector('.card')).toBeNull();
		expect(v.q('.head .at').textContent).toBe('1250 ms');
		expect(v.q('.popup').classList.contains('two')).toBe(false);
	});
});

describe('LabelPopup with two cards: playing (design 22 step 2, W147)', () => {
	function two(over: Record<string, unknown> = {}) {
		const plays: string[] = [];
		const v = show({
			title: 'New boundary in words',
			at: '312 ms',
			what: 'the interval that starts here',
			text: '',
			left: { text: '', span: '0–312 ms · 312 ms' },
			span: '312–2252 ms · 1.94 s',
			onPlay: (which: string) => plays.push(which),
			...over
		});
		const left = () => v.q<HTMLInputElement>('input.left-field');
		const right = () => v.q<HTMLInputElement>('input.right-field');
		const key = (f: HTMLInputElement, init: KeyboardEventInit) => {
			const e = new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init });
			f.dispatchEvent(e);
			flushSync();
			return e;
		};
		const button = (which: string) => v.q<HTMLButtonElement>(`button.play-${which}`);
		return { ...v, plays, left, right, key, button };
	}

	it('has a Play on each card and Play across at the foot, and a press on one does not take the focus from the field', () => {
		const v = two();
		expect(v.q('.left-card button.play-left')).not.toBeNull();
		expect(v.q('.right-card button.play-right')).not.toBeNull();
		expect(v.q('.actions button.play-across')?.textContent).toMatch(/Play across/);
		for (const which of ['left', 'right', 'across']) {
			const press = new Event('pointerdown', { bubbles: true, cancelable: true });
			v.button(which).dispatchEvent(press);
			expect(press.defaultPrevented).toBe(true);
			v.button(which).dispatchEvent(new MouseEvent('click', { bubbles: true }));
			flushSync();
		}
		expect(v.plays).toEqual(['left', 'right', 'across']);
		expect(document.activeElement).toBe(v.left());
		expect(v.calls).toEqual([]); // playing ends nothing
	});

	it('shows the one playing as Stop, pressed, and the others as Play', () => {
		const v = two({ playing: 'right' });
		expect(v.button('right').textContent).toMatch(/Stop/);
		expect(v.button('right').getAttribute('aria-pressed')).toBe('true');
		expect(v.button('left').textContent).toMatch(/^.Play$/);
		expect(v.button('left').getAttribute('aria-pressed')).toBe('false');
		expect(v.button('across').textContent).toMatch(/Play across/);
	});

	it('plays the focused side with Alt+P and both with Alt+A, by the key and not the character', () => {
		const v = two();
		expect(v.key(v.left(), { key: 'π', code: 'KeyP', altKey: true }).defaultPrevented).toBe(true);
		expect(v.key(v.right(), { key: 'p', code: 'KeyP', altKey: true }).defaultPrevented).toBe(true);
		expect(v.key(v.right(), { key: 'a', code: 'KeyA', altKey: true }).defaultPrevented).toBe(true);
		expect(v.plays).toEqual(['left', 'right', 'across']);
	});

	it('leaves plain P and A to the field, and Alt with Shift or Ctrl alone', () => {
		const v = two();
		expect(v.key(v.left(), { key: 'p', code: 'KeyP' }).defaultPrevented).toBe(false);
		expect(v.key(v.left(), { key: 'P', code: 'KeyP', altKey: true, shiftKey: true }).defaultPrevented).toBe(false);
		expect(v.key(v.left(), { key: 'a', code: 'KeyA', altKey: true, ctrlKey: true }).defaultPrevented).toBe(false);
		expect(v.plays).toEqual([]);
	});

	it('says what went wrong with the sound, as an alert, and a note as a status', () => {
		const v = two({ sound: { text: 'The sound did not start.', failed: true } });
		const s = v.q<HTMLElement>('.sound');
		expect(s.textContent).toMatch('The sound did not start.');
		expect(s.getAttribute('role')).toBe('alert');
		expect(s.classList.contains('problem')).toBe(true);
		expect(v.q('.sound button.sound-reset')).toBeNull(); // no shell hint: no Reset sound
		unmount(mounted.pop()!);
		document.body.innerHTML = '';
		const w = two({ sound: { text: 'It is working.', failed: false } });
		expect(w.q('.sound').getAttribute('role')).toBe('status');
		expect(w.q('.sound').classList.contains('problem')).toBe(false);
	});

	it('offers Reset sound beside a failure that carries the shell\'s WSLg hint, and hands on what it said', async () => {
		const hint = 'Under WSL, the sound server may have hung.';
		await audioHint(async () => new Response(hint, { headers: { 'Content-Type': 'text/plain' } }));
		const said: string[] = [];
		const v = two({ sound: { text: `The sound did not start. ${hint}`, failed: true }, onSoundReset: (t: string, ok: boolean) => said.push(`${ok}:${t}`) });
		const b = v.q<HTMLButtonElement>('.sound button.sound-reset');
		expect(b).not.toBeNull();
		vi.stubGlobal('fetch', async () => new Response('It is working.', { status: 200, headers: { 'Content-Type': 'text/plain' } }));
		b.click();
		await vi.waitFor(() => expect(said).toEqual(['true:It is working.']));
		vi.unstubAllGlobals();
		forgetAudioHint();
	});

	it('stops what it played when it goes', () => {
		let stopped = 0;
		two({ onStop: () => stopped++ });
		expect(stopped).toBe(0);
		unmount(mounted.pop()!);
		expect(stopped).toBe(1);
	});

	it('has no Play with one card, and leaves Alt+P alone there', () => {
		const v = show();
		expect(document.querySelector('button.play')).toBeNull();
		const e = new KeyboardEvent('keydown', { key: 'p', code: 'KeyP', altKey: true, bubbles: true, cancelable: true });
		v.field().dispatchEvent(e);
		expect(e.defaultPrevented).toBe(false);
	});
});

describe('LabelPopup with two cards: moving the boundary (design 22 step 3)', () => {
	function two(over: Record<string, unknown> = {}) {
		const moves: number[] = [];
		const v = show({
			title: 'New boundary in words',
			at: '312 ms',
			what: 'the interval that starts here',
			text: '',
			left: { text: '', span: '0–312 ms · 312 ms' },
			span: '312–2252 ms · 1.94 s',
			boundary: { earlier: true, later: true },
			onMove: (ms: number) => moves.push(ms),
			...over
		});
		const left = () => v.q<HTMLInputElement>('input.left-field');
		const key = (f: HTMLInputElement, init: KeyboardEventInit) => {
			const e = new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init });
			f.dispatchEvent(e);
			flushSync();
			return e;
		};
		const press = (cls: string, init: MouseEventInit = {}) => {
			const b = v.q<HTMLButtonElement>(`.spine .nudge button.${cls}`);
			const down = new Event('pointerdown', { bubbles: true, cancelable: true });
			b.dispatchEvent(down);
			b.dispatchEvent(new MouseEvent('click', { bubbles: true, ...init }));
			flushSync();
			return down;
		};
		return { ...v, moves, left, key, press };
	}

	it('has ‹ and › on the spine, which move it 1 ms, 10 with Shift, and leave the focus in the field', () => {
		const v = two();
		expect(v.q('.spine .time')?.textContent).toBe('312 ms');
		expect(v.press('earlier').defaultPrevented).toBe(true);
		v.press('later');
		v.press('earlier', { shiftKey: true });
		v.press('later', { shiftKey: true });
		expect(v.moves).toEqual([-1, 1, -10, 10]);
		expect(document.activeElement).toBe(v.left());
		expect(v.calls).toEqual([]); // moving ends nothing
	});

	it('moves it with Alt+, and Alt+. from either field, by the key, 10 ms with Shift', () => {
		const v = two();
		expect(v.key(v.left(), { key: '≤', code: 'Comma', altKey: true }).defaultPrevented).toBe(true);
		expect(v.key(v.q<HTMLInputElement>('input.right-field'), { key: '.', code: 'Period', altKey: true }).defaultPrevented).toBe(true);
		v.key(v.left(), { key: '<', code: 'Comma', altKey: true, shiftKey: true });
		v.key(v.left(), { key: '>', code: 'Period', altKey: true, shiftKey: true });
		expect(v.moves).toEqual([-1, 1, -10, 10]);
		expect(v.key(v.left(), { key: ',', code: 'Comma' }).defaultPrevented).toBe(false); // a plain comma is typed
		expect(v.key(v.left(), { key: ',', code: 'Comma', altKey: true, ctrlKey: true }).defaultPrevented).toBe(false);
		expect(v.moves).toHaveLength(4);
	});

	it('dims the way it cannot go, and asks for no move that way, by button or key', () => {
		const v = two({ boundary: { earlier: false, later: true } });
		expect(v.q('button.earlier').getAttribute('aria-disabled')).toBe('true');
		expect(v.q('button.later').getAttribute('aria-disabled')).toBe('false');
		expect(v.press('earlier').defaultPrevented).toBe(true); // dimmed, not disabled: the press still keeps the focus in the field
		v.key(v.left(), { key: ',', code: 'Comma', altKey: true });
		v.press('later');
		expect(v.moves).toEqual([1]);
		expect(document.activeElement).toBe(v.left());
	});

	it('names the keys in its hint only when it can move', () => {
		const v = two();
		expect(v.q('.hint')?.textContent).toMatch(/move 1 ms/);
		unmount(mounted.pop()!);
		document.body.innerHTML = '';
		const w = two({ boundary: null });
		expect(w.q('.spine .nudge')).toBeNull();
		expect(w.q('.hint')?.textContent).not.toMatch(/move/);
		w.key(w.left(), { key: '.', code: 'Period', altKey: true });
		expect(w.moves).toEqual([]);
	});

	it('has nothing to move with one card, and leaves Alt+. alone there', () => {
		const v = show();
		expect(document.querySelector('.nudge')).toBeNull();
		const e = new KeyboardEvent('keydown', { key: '.', code: 'Period', altKey: true, bubbles: true, cancelable: true });
		v.field().dispatchEvent(e);
		expect(e.defaultPrevented).toBe(false);
	});
});

describe('LabelPopup with two cards, in View: only plays (W150)', () => {
	function view(over: Record<string, unknown> = {}) {
		const plays: string[] = [];
		const v = show({
			title: 'Boundary in words',
			at: '312 ms',
			what: 'the interval that starts here',
			text: 'simple',
			fresh: false,
			readOnly: true,
			left: { text: '<sil>', span: '0–312 ms · 312 ms' },
			span: '312–2252 ms · 1.94 s',
			onPlay: (which: string) => plays.push(which),
			...over
		});
		const popup = () => v.q<HTMLElement>('.popup');
		const key = (init: KeyboardEventInit, on: Element = popup()) => {
			const e = new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init });
			on.dispatchEvent(e);
			flushSync();
			return e;
		};
		return { ...v, plays, popup, key };
	}

	it('shows both labels as text, with no field, no move, no Cancel or OK: Play, Play across and Close', () => {
		const v = view();
		expect(document.querySelector('input')).toBeNull();
		expect(v.q('.left-card .left-text')?.textContent).toBe('<sil>');
		expect(v.q('.right-card .right-text')?.textContent).toBe('simple');
		expect(v.q('.nudge')).toBeNull();
		expect(v.q('button.cancel')).toBeNull();
		expect(v.q('button.ok')).toBeNull();
		expect(v.q('button.close')?.textContent).toBe('Close');
		expect(v.q('button.play-left')).not.toBeNull();
		expect(v.q('button.play-across')).not.toBeNull();
		expect(document.activeElement).toBe(v.popup());
	});

	it('says when a side has no label', () => {
		const v = view({ left: { text: '', span: '' } });
		expect(v.q('.left-text')?.textContent).toBe('no label');
		expect(v.q('.left-text')?.classList.contains('none')).toBe(true);
	});

	it('plays the chosen side with Alt+P (a click on a card chooses it) and both with Alt+A', () => {
		const v = view();
		v.key({ key: 'p', code: 'KeyP', altKey: true });
		v.q('.left-card').dispatchEvent(new MouseEvent('pointerdown', { bubbles: true, cancelable: true }));
		flushSync();
		expect(v.q('.left-card').classList.contains('focus')).toBe(true);
		v.key({ key: 'p', code: 'KeyP', altKey: true });
		v.key({ key: 'a', code: 'KeyA', altKey: true });
		expect(v.plays).toEqual(['right', 'left', 'across']);
		v.q<HTMLButtonElement>('button.play-left').click();
		flushSync();
		expect(v.plays).toEqual(['right', 'left', 'across', 'left']);
	});

	it('closes with Close, Escape, Enter or by being left, and never commits or cancels anything', () => {
		const v = view();
		v.q<HTMLButtonElement>('button.close').click();
		flushSync();
		expect(v.calls).toEqual(['keep']);
		for (const how of ['Escape', 'Enter', 'leave']) {
			unmount(mounted.pop()!);
			document.body.innerHTML = '';
			const w = view();
			if (how === 'leave') {
				w.popup().dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: null }));
				flushSync();
			} else w.key({ key: how });
			expect(w.calls, how).toEqual(['keep']);
		}
	});
});

describe('LabelPopup on a label read with a space at an end (review of W150)', () => {
	it('keeps it, and commits nothing, when it is left alone, by Enter or by leaving', () => {
		for (const how of ['Enter', 'leave']) {
			const v = show({ title: 'Boundary in words', text: 'she ', fresh: false, left: { text: 'a', span: '' }, span: '' });
			const f = v.q<HTMLInputElement>('input.right-field');
			if (how === 'Enter') f.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
			else v.q('.popup').dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: null }));
			flushSync();
			expect(v.calls, how).toEqual(['keep']);
			unmount(mounted.pop()!);
			document.body.innerHTML = '';
		}
	});
});

describe('LabelPopup says which side is being named (design 22 step 4)', () => {
	const two = (over: Record<string, unknown> = {}) => {
		const sides: unknown[] = [];
		const v = show({ title: 'New boundary in words', text: '', left: { text: '', span: '' }, span: '', onSide: (x: unknown) => sides.push(x), ...over });
		return { ...v, sides };
	};

	it('says the side it opens on, and each one the focus moves to', () => {
		const v = two();
		expect(v.sides).toEqual(['left']);
		v.q<HTMLInputElement>('input.right-field').focus();
		flushSync();
		v.q<HTMLInputElement>('input.left-field').focus();
		flushSync();
		expect(v.sides).toEqual(['left', 'right', 'left']);
	});

	it('says it in View too, when a card is clicked', () => {
		const v = two({ readOnly: true, left: { text: 'a', span: '' }, text: 'b' });
		v.q('.left-card').dispatchEvent(new MouseEvent('pointerdown', { bubbles: true, cancelable: true }));
		flushSync();
		expect(v.sides).toEqual(['right', 'left']);
	});

	it('says there is none with one card', () => {
		const sides: unknown[] = [];
		show({ onSide: (x: unknown) => sides.push(x) });
		expect(sides).toEqual([null]);
	});
});

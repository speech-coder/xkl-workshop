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
				onCommit: (t: string, m: { ms: number; alone: boolean } | null, target: unknown) => calls.push('commit:' + t + (m ? '@' + m.ms + (m.alone ? ' alone' : ' linked') : '') + (target ? '>' + target : '')),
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
		const props = $state({ title: 'New landmark in LM', at: '1250 ms', what: 'the landmark', text: '?', anchor: { x: 400, laneTop: 300, laneBottom: 340 }, target: 'item-1' as unknown, onCommit: (t: string, _m: unknown, target: unknown) => calls.push('commit:' + t + '>' + target), onKeep: (target: unknown) => calls.push('keep>' + target) });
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
		const props: Record<string, unknown> = { title: 'Label of the landmark in LM', at: '1250 ms', what: 'the landmark', anchor: { x: 400, laneTop: 300, laneBottom: 340 }, fresh: false, onCommit: (t: string, m: unknown, target: unknown) => calls.push('commit:' + t + '>' + target), onKeep: (target: unknown) => calls.push('keep>' + target) };
		Object.defineProperty(props, 'text', { get: alive('V'), enumerable: true });
		Object.defineProperty(props, 'target', { get: alive('item-1'), enumerable: true });
		Object.defineProperty(props, 'time', { get: alive({ text: '1250.00', locked: null }), enumerable: true });
		Object.defineProperty(props, 'linked', { get: alive(0), enumerable: true });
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

describe('the Time field', () => {
	const time = { time: { text: '1250.00', locked: null as string | null }, timeProblemOf: (ms: number) => (ms < 1200 || ms > 1300 ? 'It can go from 1200.00 to 1300.00 ms' : null) };
	const timeField = () => document.querySelector<HTMLInputElement>('input.time-field')!;
	const typeTime = (v: string) => {
		timeField().value = v;
		timeField().dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
	};
	const enterOnTime = () => {
		timeField().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
		flushSync();
	};

	it('is not there without a time, and shows the start in ms with one', () => {
		const none = show();
		expect(none.q('input.time-field')).toBeNull();
		document.body.innerHTML = '';
		const v = show(time);
		expect(timeField().value).toBe('1250.00');
		expect(v.q('.unit').textContent).toBe('ms');
		expect(timeField().getAttribute('aria-label')).toMatch(/Start of the landmark, in ms/);
	});
	it('moves the start on Enter, with the label as it is, and says it was not asked to be alone', () => {
		const v = show({ ...time, linked: 2 });
		typeTime('1262.5');
		enterOnTime();
		expect(v.calls).toEqual(['commit:?@1262.5 linked']);
	});
	it('takes a comma as a decimal point', () => {
		const v = show(time);
		typeTime('1262,5');
		enterOnTime();
		expect(v.calls).toEqual(['commit:?@1262.5 linked']);
	});
	it('goes alone when the tick for the linked boundaries is cleared', () => {
		const v = show({ ...time, linked: 1 });
		const tick = document.querySelector<HTMLInputElement>('.check input')!;
		expect(document.querySelector('.check')!.textContent).toMatch(/with the 1 boundary at the same instant in other lanes/);
		tick.click();
		flushSync();
		typeTime('1270');
		enterOnTime();
		expect(v.calls).toEqual(['commit:?@1270 alone']);
	});
	it('has no tick when nothing goes with it', () => {
		show({ ...time, linked: 0 });
		expect(document.querySelector('.check')).toBeNull();
	});
	it('says where it may go, and stays open, when the place is not allowed', () => {
		const v = show(time);
		typeTime('1500');
		enterOnTime();
		expect(v.calls).toEqual([]);
		expect(v.q('[role=alert]').textContent).toMatch(/can go from 1200.00 to 1300.00 ms/);
		typeTime('1280');
		enterOnTime();
		expect(v.calls).toEqual(['commit:?@1280 linked']);
	});
	it('says a time that is not a number is not, and does not move on an empty one', () => {
		const v = show(time);
		typeTime('soon');
		enterOnTime();
		expect(v.q('[role=alert]').textContent).toMatch(/not a number/);
		typeTime('');
		enterOnTime();
		expect(v.calls).toEqual([]);
	});
	it('keeps the label and the place when both are changed, as one commit', () => {
		const v = show(time);
		v.type('Sc');
		typeTime('1210');
		enterOnTime();
		expect(v.calls).toEqual(['commit:Sc@1210 linked']);
	});
	it('leaves the place as it was when only the label is changed', () => {
		const v = show(time);
		v.type('Sc');
		v.press('Enter');
		expect(v.calls).toEqual(['commit:Sc']);
	});
	it('cannot be changed at the start of the recording, and says why', () => {
		const v = show({ ...time, time: { text: '0.00', locked: 'This is the start of the recording: it cannot move' } });
		expect(timeField().disabled).toBe(true);
		expect(timeField().title).toMatch(/start of the recording/);
		v.press('Enter');
		expect(v.calls).toEqual(['keep']);
	});
	it('does not close when the keyboard moves from the label to the time, and does when it leaves the popup', () => {
		const v = show(time);
		v.type('Sc');
		v.field().dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: timeField() }));
		expect(v.calls).toEqual([]);
		v.field().dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: document.body }));
		expect(v.calls).toEqual(['commit:Sc']);
	});
	it('leaves things as they were on leaving with a place that is not allowed', () => {
		const v = show(time);
		typeTime('9999');
		v.field().dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: null }));
		expect(v.calls).toEqual(['keep']);
	});



	it('is not left by a press on its caption or its frame, which are not fields: the popup itself takes the focus', () => {
		const v = show(time);
		const dialog = v.q<HTMLElement>('[role=dialog]');
		expect(dialog.tabIndex).toBe(-1);
		v.field().dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: dialog }));
		expect(v.calls).toEqual([]);
	});
	it('keeps the good one when the other is not: a good label with a place that is not allowed, and a good place with an empty label', () => {
		const a = show(time);
		a.type('Sc');
		typeTime('9999');
		a.field().dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: null }));
		expect(a.calls).toEqual(['commit:Sc']);
		document.body.innerHTML = '';
		const b = show(time);
		b.type('   ');
		typeTime('1262.5');
		b.field().dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: null }));
		expect(b.calls).toEqual(['commit:?@1262.5 linked']);
	});
});

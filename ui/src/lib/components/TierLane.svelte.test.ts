import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { readFileSync } from 'node:fs';
// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import TierLane from './TierLane.svelte';
import type { TimelineState } from '../timeline/timeline';

/**
 * A long interval keeps its label in view when the view is inside it. TIMIT's whole sentence is
 * one interval on the text tier; zoomed in on a word, its start is far off the left edge and the
 * tier looked empty.
 */

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

function lane(
	timeline: TimelineState,
	intervals: { id: string; start_sample: number; end_sample: number; label: string; empty?: string }[],
	extra: Record<string, unknown> = {}
) {
	mounted.push(mount(TierLane, { target: document.body, props: { name: 'text', intervals, timeline, ...extra } }));
	flushSync();
	return [...document.querySelectorAll<HTMLButtonElement>('button.interval')];
}

// 16 kHz, a 46,797-sample sentence, 10 samples per pixel, scrolled 20,000 samples in.
const zoomed: TimelineState = { sampleRate: 16000, totalSamples: 46797, viewStartSample: 20000, samplesPerPixel: 10 };

describe('TierLane label', () => {
	it('keeps a long interval in the lane, starting at its left edge, when it began off screen', () => {
		const [b] = lane(zoomed, [{ id: 'a', start_sample: 0, end_sample: 46797, label: 'She had your dark suit.' }]);
		// It started 2,000 px to the left of the lane and ends 2,679.7 px into it: the box is cut to the lane,
		// so its label is where the reader looks.
		expect(b.style.left).toBe('0px');
		expect(parseFloat(b.style.width)).toBeCloseTo(2679.7, 1);
		expect(b.classList.contains('clipped')).toBe(true);
		expect(b.textContent?.trim()).toBe('She had your dark suit.');
	});

	it('leaves an interval that starts in the lane exactly as it is', () => {
		const [b] = lane(zoomed, [{ id: 'w', start_sample: 21000, end_sample: 22000, label: 'dark' }]);
		expect(b.style.left).toBe('100px');
		expect(b.style.width).toBe('100px');
		expect(b.classList.contains('clipped')).toBe(false);
	});

	it('draws nothing for an interval that ended before the lane began', () => {
		const bs = lane(zoomed, [
			{ id: 'gone', start_sample: 18000, end_sample: 19500, label: 'il' },
			{ id: 'edge', start_sample: 19500, end_sample: 20000, label: 'ends at the edge' },
			{ id: 'in', start_sample: 20000, end_sample: 21000, label: 'dark' }
		]);
		expect(bs.map((b) => b.textContent?.trim())).toEqual(['dark']);
	});

	it('never lets two labels share a spot at the left edge: il and gatto (the regression)', () => {
		// "il" ended before the lane began; its padding used to push its box back in, over "gatto" and "della".
		const bs = lane(zoomed, [
			{ id: 'il', start_sample: 18200, end_sample: 19900, label: 'il' },
			{ id: 'gatto', start_sample: 19900, end_sample: 20600, label: 'gatto' },
			{ id: 'della', start_sample: 20600, end_sample: 21700, label: 'della' }
		]);
		expect(bs.map((b) => b.textContent?.trim())).toEqual(['gatto', 'della']);
		const boxes = bs.map((b) => ({ left: parseFloat(b.style.left), right: parseFloat(b.style.left) + parseFloat(b.style.width) }));
		for (let i = 1; i < boxes.length; i++) expect(boxes[i].left).toBeGreaterThanOrEqual(boxes[i - 1].right - 0.01);
	});

	it('draws no left rule on a box whose own boundary is off screen', () => {
		const [cut, whole] = lane(zoomed, [
			{ id: 'cut', start_sample: 19000, end_sample: 20500, label: 'cut' },
			{ id: 'whole', start_sample: 20500, end_sample: 21000, label: 'whole' }
		]);
		expect(cut.classList.contains('clipped')).toBe(true);
		expect(whole.classList.contains('clipped')).toBe(false);
	});
});

describe('TierLane double-click', () => {
	const ivs = [
		{ id: 'a', start_sample: 21000, end_sample: 22000, label: 'dark' },
		{ id: 'b', start_sample: 22000, end_sample: 23000, label: 'suit' }
	];

	it('opens the interval that was double-clicked, as a right click does, and only that one', () => {
		const opened: string[] = [];
		const [a, b] = lane(zoomed_view(), ivs, { onContext: (iv: { id: string }) => opened.push(iv.id) });
		b.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
		expect(opened).toEqual(['b']);
		a.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
		expect(opened).toEqual(['b', 'a']);
	});

	it('leaves a single click to select, not to open', () => {
		const opened: string[] = [];
		const selected: string[] = [];
		const [a] = lane(zoomed_view(), ivs, {
			onContext: (iv: { id: string }) => opened.push(iv.id),
			onSelect: (iv: { id: string }) => selected.push(iv.id)
		});
		a.click();
		expect(selected).toEqual(['a']);
		expect(opened).toEqual([]);
	});
});

describe('TierLane: a double or right click near an edge of a label is on the boundary there (W150)', () => {
	const ivs = [
		{ id: 'a', start_sample: 21000, end_sample: 22000, label: 'dark' },
		{ id: 'b', start_sample: 22000, end_sample: 23000, label: 'suit' }
	];
	// the box measured as the page would (happy-dom measures nothing): 100 px from x = 100
	const boxAt = (b: HTMLElement, left: number, width: number) => {
		b.getBoundingClientRect = () => ({ left, right: left + width, width, top: 0, bottom: 20, height: 20, x: left, y: 0, toJSON: () => ({}) }) as DOMRect;
	};
	const at = (b: HTMLElement, type: string, clientX: number) => b.dispatchEvent(new MouseEvent(type, { bubbles: true, cancelable: true, clientX }));

	it('hands the boundary at the near edge to the page, and the label when it is not that near', () => {
		const bounds: number[] = [];
		const opened: string[] = [];
		const [a] = lane(zoomed_view(), ivs, { onContext: (iv: { id: string }) => opened.push(iv.id), onBoundaryOpen: (bd: { sample: number }) => (bounds.push(bd.sample), true) });
		boxAt(a, 100, 100);
		at(a, 'dblclick', 102);
		at(a, 'contextmenu', 197);
		expect(bounds).toEqual([21000, 22000]);
		expect(opened).toEqual([]);
		at(a, 'dblclick', 0); // no place (a synthetic event): the label, not the left edge it lies beyond
		expect(opened).toEqual(['a']);
		opened.length = 0;
		at(a, 'dblclick', 106); // 6 px in: the label
		at(a, 'contextmenu', 150);
		expect(opened).toEqual(['a', 'a']);
		expect(bounds).toHaveLength(2);
	});

	it('a click on a boundary selects nothing, so the cursor stays; a click on the label, or a key, selects (W154)', () => {
		const picked: string[] = [];
		const [a] = lane(zoomed_view(), ivs, { onSelect: (iv: { id: string }) => picked.push(iv.id) });
		boxAt(a, 100, 100);
		const click = (clientX: number, detail: number) => a.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, clientX, detail }));
		click(102, 1);
		click(197, 1);
		expect(picked).toEqual([]);
		click(150, 1);
		click(0, 0); // Enter or Space: no place
		expect(picked).toEqual(['a', 'a']);
	});

	it('leaves a box too narrow to have a middle to its label, wherever it is clicked (review)', () => {
		const opened: string[] = [];
		const bounds: number[] = [];
		const [a] = lane(zoomed_view(), ivs, { onContext: (iv: { id: string }) => opened.push(iv.id), onBoundaryOpen: (bd: { sample: number }) => (bounds.push(bd.sample), true) });
		boxAt(a, 100, 10);
		at(a, 'dblclick', 101);
		at(a, 'contextmenu', 109);
		expect(opened).toEqual(['a', 'a']);
		expect(bounds).toEqual([]);
	});

	it('opens the label when the page has no boundary there (the edge of the lane), and takes no edge cut off by the view', () => {
		const opened: string[] = [];
		const bounds: number[] = [];
		const [a] = lane(zoomed_view(), ivs, { onContext: (iv: { id: string }) => opened.push(iv.id), onBoundaryOpen: (bd: { sample: number }) => (bounds.push(bd.sample), false) });
		boxAt(a, 100, 100);
		at(a, 'dblclick', 101);
		expect(bounds).toEqual([21000]);
		expect(opened).toEqual(['a']);
		unmount(mounted.pop()!);
		document.body.innerHTML = '';
		const taken: number[] = [];
		const [c] = lane(zoomed_view(), [{ id: 'c', start_sample: 10000, end_sample: 22000, label: 'long' }], { onContext: () => {}, onBoundaryOpen: (bd: { sample: number }) => (taken.push(bd.sample), true) });
		boxAt(c, 0, 200);
		at(c, 'dblclick', 1); // its start is off the left of the view: the box's edge there is the view's, not a boundary
		expect(taken).toEqual([]);
	});
});

function zoomed_view(): TimelineState {
	return { sampleRate: 16000, totalSamples: 46797, viewStartSample: 20000, samplesPerPixel: 10 };
}

describe('TierLane hover label', () => {
	const ivs = [
		{ id: 'a', start_sample: 21000, end_sample: 22000, label: 'dark' },
		{ id: 'b', start_sample: 22000, end_sample: 23000, label: 'suit in greasy wash water' }
	];
	const tip = () => document.querySelector<HTMLElement>('.hover-label');
	// happy-dom lays nothing out: these labels are told to be cut (wider than their box) unless a test says one fits (W145)
	let fits = new Set<string>();
	beforeEach(() => {
		fits = new Set();
		vi.spyOn(HTMLElement.prototype, 'scrollWidth', 'get').mockImplementation(function (this: HTMLElement) {
			return this.classList.contains('interval') && !fits.has(this.dataset.id ?? '') ? 200 : 0;
		});
		vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(function (this: HTMLElement) {
			return this.classList.contains('interval') ? 60 : 0;
		});
	});
	afterEach(() => vi.restoreAllMocks());
	const enter = (b: HTMLElement) => {
		b.dispatchEvent(new MouseEvent('mouseenter'));
		flushSync();
	};
	const leave = (b: HTMLElement) => {
		b.dispatchEvent(new MouseEvent('mouseleave'));
		flushSync();
	};

	it('says how long the interval is, beside its label (design 19, §3.1)', () => {
		const [a, b] = lane(zoomed, ivs);
		enter(a);
		expect(tip()!.querySelector('.hover-duration')!.textContent).toBe('length: 63 ms');
		leave(a);
		enter(b);
		expect(tip()!.querySelector('.hover-duration')!.textContent).toBe('length: 63 ms');
	});

	it('reads "label, length: …" whole, with the comma and a space between them (W137)', () => {
		const [a] = lane(zoomed, ivs);
		enter(a);
		expect(tip()!.textContent).toBe('dark,\u00a0length: 63 ms');
	});

	it('writes the length in the unit it is told to', () => {
		const [a] = lane(zoomed, ivs, { durationUnit: 's' });
		enter(a);
		expect(tip()!.querySelector('.hover-duration')!.textContent).toBe('length: 0.06 s');
	});

	it('shows the whole label in a layer of its own when the pointer is over an interval', () => {
		const [a, b] = lane(zoomed, ivs);
		expect(tip()).toBeNull();
		enter(b);
		expect(tip()!.querySelector('.hover-text')!.textContent?.trim()).toBe('suit in greasy wash water');
		expect(tip()!.getAttribute('role')).toBe('tooltip');
		enter(a);
		expect(tip()!.querySelector('.hover-text')!.textContent?.trim()).toBe('dark');
	});

	it('is gone when the pointer leaves', () => {
		const [a] = lane(zoomed, ivs);
		enter(a);
		expect(tip()).not.toBeNull();
		leave(a);
		expect(tip()).toBeNull();
	});

	it('shows on keyboard focus too, and goes on blur', () => {
		const [a] = lane(zoomed, ivs);
		a.dispatchEvent(new FocusEvent('focus'));
		flushSync();
		expect(tip()!.querySelector('.hover-text')!.textContent?.trim()).toBe('dark');
		a.dispatchEvent(new FocusEvent('blur'));
		flushSync();
		expect(tip()).toBeNull();
	});

	it('is placed, and visible once it is (a position, not the corner it was measured in)', () => {
		const [a] = lane(zoomed, ivs);
		enter(a);
		const t = tip()!;
		expect(t.style.visibility).toBe('visible');
		expect(t.style.left).toMatch(/^-?[\d.]+px$/);
		expect(t.style.top).toMatch(/^-?[\d.]+px$/);
	});

	it("does not leave the browser's own tooltip on the interval as well", () => {
		const [a, b] = lane(zoomed, ivs);
		expect(a.hasAttribute('title')).toBe(false);
		expect(b.hasAttribute('title')).toBe(false);
	});

	it('is dropped when the view moves, because the interval it named is no longer under the pointer', () => {
		const view = $state({ ...zoomed });
		mounted.push(mount(TierLane, { target: document.body, props: { name: 'text', intervals: ivs, get timeline() { return view; } } }));
		flushSync();
		const [a] = [...document.querySelectorAll<HTMLButtonElement>('button.interval')];
		enter(a);
		expect(tip()).not.toBeNull();
		view.viewStartSample = 20500;
		flushSync();
		expect(tip()).toBeNull();
	});

	it('is placed again when the view moves under a focused label that is cut, with no loop of updates (Copilot on #205)', () => {
		const view = $state({ ...zoomed });
		mounted.push(mount(TierLane, { target: document.body, props: { name: 'text', intervals: ivs, get timeline() { return view; } } }));
		flushSync();
		const [a] = [...document.querySelectorAll<HTMLButtonElement>('button.interval')];
		a.dispatchEvent(new FocusEvent('focus'));
		flushSync();
		expect(tip()!.querySelector('.hover-text')!.textContent?.trim()).toBe('dark');
		expect(() => {
			view.samplesPerPixel = 8;
			flushSync();
			view.viewStartSample = 20200;
			flushSync();
		}).not.toThrow();
		expect(tip()!.querySelector('.hover-text')!.textContent?.trim()).toBe('dark');
	});

	it('stays while the button is focused after the pointer leaves, and goes on blur', () => {
		const [a] = lane(zoomed, ivs);
		a.dispatchEvent(new FocusEvent('focus'));
		enter(a);
		leave(a);
		expect(tip()!.querySelector('.hover-text')!.textContent?.trim()).toBe('dark');
		a.dispatchEvent(new FocusEvent('blur'));
		flushSync();
		expect(tip()).toBeNull();
	});

	it('stays while the pointer is over it after the focus moves away', () => {
		const [a] = lane(zoomed, ivs);
		a.dispatchEvent(new FocusEvent('focus'));
		enter(a);
		a.dispatchEvent(new FocusEvent('blur'));
		flushSync();
		expect(tip()).not.toBeNull();
		leave(a);
		expect(tip()).toBeNull();
	});

	it('is dropped when the tier stack or the page scrolls under a still pointer', () => {
		const [a] = lane(zoomed, ivs);
		enter(a);
		window.dispatchEvent(new Event('scroll'));
		flushSync();
		expect(tip()).toBeNull();
	});

	it('is placed again, not dropped, on scroll while the button is focused', () => {
		const [a] = lane(zoomed, ivs);
		a.dispatchEvent(new FocusEvent('focus'));
		enter(a);
		document.body.dispatchEvent(new Event('scroll'));
		flushSync();
		expect(tip()!.querySelector('.hover-text')!.textContent?.trim()).toBe('dark');
	});

	it('is not shown for a label that can be read in its box: it would hide the cursor and the place edited (W145)', () => {
		fits = new Set(['a']);
		const [a, b] = lane(zoomed, ivs);
		enter(a);
		expect(tip()).toBeNull();
		leave(a);
		a.dispatchEvent(new FocusEvent('focus'));
		flushSync();
		expect(tip()).toBeNull(); // nor on keyboard focus
		enter(b); // b's is cut
		expect(tip()!.querySelector('.hover-text')!.textContent?.trim()).toBe('suit in greasy wash water');
	});

	it('drops the label of a cut one when the pointer moves to one that fits', () => {
		fits = new Set(['a']);
		const [a, b] = lane(zoomed, ivs);
		enter(b);
		expect(tip()).not.toBeNull();
		leave(b);
		enter(a);
		expect(tip()).toBeNull();
	});

	it('is shown for a label that runs past the lane\'s right edge, though its own box has room (review finding)', () => {
		fits = new Set(['a', 'b']);
		const [, b] = lane(zoomed, ivs);
		vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
			const r = (left: number, right: number) => ({ left, right, top: 0, bottom: 20, width: right - left, height: 20, x: left, y: 0, toJSON: () => ({}) }) as DOMRect;
			if (this.classList.contains('track')) return r(0, 300);
			if (this.parentElement?.classList.contains('interval')) return r(280, 420); // the label's text, past the track's right edge
			return r(0, 0);
		});
		enter(b);
		expect(tip()!.querySelector('.hover-text')!.textContent?.trim()).toBe('suit in greasy wash water');
	});

	it('keeps the focused label\'s when the pointer is on one that fits (review finding)', () => {
		fits = new Set(['a']);
		const [a, b] = lane(zoomed, ivs);
		b.dispatchEvent(new FocusEvent('focus'));
		flushSync();
		enter(a);
		expect(tip()!.querySelector('.hover-text')!.textContent?.trim()).toBe('suit in greasy wash water');
	});

	it('is measured again when the label under the pointer changes (review finding)', () => {
		fits = new Set(['a']);
		const list = $state({ ivs: ivs.map((x) => ({ ...x })) });
		mounted.push(mount(TierLane, { target: document.body, props: { name: 'text', get intervals() { return list.ivs; }, timeline: zoomed } }));
		flushSync();
		const [a] = [...document.querySelectorAll<HTMLButtonElement>('button.interval')];
		enter(a);
		expect(tip()).toBeNull();
		fits = new Set(); // renamed to a label its box cuts
		list.ivs = [{ ...ivs[0], label: 'a much longer label than the box' }, ivs[1]];
		flushSync();
		expect(tip()!.querySelector('.hover-text')!.textContent?.trim()).toBe('a much longer label than the box');
		fits = new Set(['a']); // and back to one that fits
		list.ivs = [{ ...ivs[0], label: 'dark' }, ivs[1]];
		flushSync();
		expect(tip()).toBeNull();
	});

	it('is narrow, so that a long label takes two or three lines rather than one long one (W145)', () => {
		const [, b] = lane(zoomed, ivs);
		enter(b);
		expect(tip()!.style.maxWidth).toMatch(/^min\(18rem, [\d.]+px\)$/);
	});

	it('is border-box, so its padding counts inside the viewport cap', () => {
		const css = readFileSync(join(dirname(fileURLToPath(import.meta.url)), 'TierLane.svelte'), 'utf8');
		const rule = css.slice(css.indexOf('.hover-label {'));
		expect(rule.slice(0, rule.indexOf('}'))).toContain('box-sizing: border-box');
	});
});

describe('TierLane label editing', () => {
	const ivs = [
		{ id: 'a', start_sample: 21000, end_sample: 22000, label: 'dark', edited: false },
		{ id: 'b', start_sample: 22000, end_sample: 23000, label: 'suit', edited: true }
	];
	const field = () => document.querySelector<HTMLInputElement>('input.label-field');
	function editing(id: string | null) {
		const calls = { commit: [] as [string, string][], cancel: 0, keep: 0, unshown: 0 };
		lane(zoomed, ivs, {
			editingId: id,
			onEditCommit: (iv: { id: string }, text: string) => calls.commit.push([iv.id, text]),
			onEditCancel: () => calls.cancel++,
			onEditKeep: () => calls.keep++,
			onEditUnshown: () => calls.unshown++
		});
		return calls;
	}
	const type = (text: string) => {
		field()!.value = text;
		field()!.dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
	};
	const key = (k: string) => {
		field()!.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true }));
		flushSync();
	};

	it('puts a field with the label in it over the interval being edited, and nowhere else', () => {
		editing('a');
		expect(field()!.value).toBe('dark');
		expect(document.querySelectorAll('input.label-field')).toHaveLength(1);
		expect(field()!.getAttribute('aria-label')).toMatch(/Label of the interval in text/);
	});

	it('has no field when nothing is being edited', () => {
		editing(null);
		expect(field()).toBeNull();
	});

	it('commits the new label, trimmed, on Enter', () => {
		const c = editing('a');
		type('  darker ');
		key('Enter');
		expect(c.commit).toEqual([['a', 'darker']]);
		expect(c.cancel).toBe(0);
	});

	it('Escape drops what was typed', () => {
		const c = editing('a');
		type('darker');
		key('Escape');
		expect(c.commit).toEqual([]);
		expect(c.cancel).toBe(1);
	});

	it('an unchanged label is no commit', () => {
		const c = editing('a');
		type(' dark ');
		key('Enter');
		expect(c.commit).toEqual([]);
		expect([c.keep, c.cancel]).toEqual([1, 0]); // kept as it is: not an Escape, which drops a cut interval
	});

	it('a label made empty with Enter is committed as empty: that is how a stretch is made unlabeled', () => {
		const c = editing('a');
		type('   ');
		key('Enter');
		expect(c.commit).toEqual([['a', '']]);
		expect(c.cancel).toBe(0);
		expect(document.querySelector('[role=alert]')).toBeNull();
	});

	it('a label of two lines is still refused, and the field stays for another try', () => {
		const c = editing('a');
		type('a\u2028b'); // a text field takes no newline, but a line separator can be pasted
		key('Enter');
		expect(c.commit).toEqual([]);
		expect(c.cancel).toBe(0);
		expect(field()!.getAttribute('aria-invalid')).toBe('true');
		expect(document.querySelector('[role=alert]')!.textContent).toMatch(/one line/);
		type('x');
		expect(field()!.getAttribute('aria-invalid')).toBeNull();
		key('Enter');
		expect(c.commit).toEqual([['a', 'x']]);
	});

	it('clicking away from a field that has been emptied clears nothing: it takes Enter', () => {
		const c = editing('a');
		type('');
		field()!.dispatchEvent(new FocusEvent('blur'));
		flushSync();
		expect(c.commit).toEqual([]);
		expect([c.keep, c.cancel]).toEqual([1, 0]);
	});

	it('leaving the field keeps a good label and drops a bad one, and never reports twice', () => {
		let c = editing('a');
		type('darker');
		field()!.dispatchEvent(new FocusEvent('blur'));
		flushSync();
		expect(c.commit).toEqual([['a', 'darker']]);
		field()!.dispatchEvent(new FocusEvent('blur'));
		expect(c.commit).toHaveLength(1);

		document.body.innerHTML = '';
		c = editing('a');
		type('');
		field()!.dispatchEvent(new FocusEvent('blur'));
		flushSync();
		expect(c.commit).toEqual([]);
		expect([c.keep, c.cancel]).toEqual([1, 0]);

		document.body.innerHTML = '';
		c = editing('a');
		type('x');
		key('Enter');
		field()!.dispatchEvent(new FocusEvent('blur'));
		expect(c.commit).toEqual([['a', 'x']]);
	});

	it('ignores an interval that is another lane’s, and types over one that is its own', () => {
		const c = editing('gone'); // not one of this lane's intervals
		expect(field()).toBeNull();
		expect(c.cancel).toBe(0); // not this lane's: another lane's business
		document.body.innerHTML = '';
		const out = [{ id: 'far', start_sample: 90000, end_sample: 91000, label: 'far' }];
		const calls = { cancel: 0 };
		mounted.push(
			mount(TierLane, {
				target: document.body,
				props: { name: 't', intervals: out, timeline: zoomed, editingId: 'far', onEditCancel: () => calls.cancel++ }
			})
		);
		flushSync();
		expect(calls.cancel).toBe(0); // happy-dom has no layout: a lane of no width keeps what it is given
		expect(field()).not.toBeNull();
	});

	it('says it could not be shown when its interval is drawn past the lane’s edge, and that is not an Escape', () => {
		const calls = { cancel: 0, unshown: 0 };
		const box = (left: number, right: number) => ({ left, right, top: 0, bottom: 36, width: right - left, height: 36 }) as DOMRect;
		const orig = Element.prototype.getBoundingClientRect;
		Element.prototype.getBoundingClientRect = function () {
			if ((this as HTMLElement).classList.contains('track')) return box(0, 1000);
			if ((this as HTMLElement).dataset?.id === 'far') return box(7000, 7100);
			return orig.call(this);
		};
		try {
			mounted.push(
				mount(TierLane, {
					target: document.body,
					props: {
						name: 't',
						intervals: [{ id: 'far', start_sample: 90000, end_sample: 91000, label: 'far' }],
						timeline: zoomed,
						editingId: 'far',
						onEditCancel: () => calls.cancel++,
						onEditUnshown: () => calls.unshown++
					}
				})
			);
			flushSync();
		} finally {
			Element.prototype.getBoundingClientRect = orig;
		}
		expect([calls.unshown, calls.cancel]).toEqual([1, 0]);
		expect(field()).toBeNull();
	});

	it('follows its interval when the page or the tier stack scrolls, or the window is resized', () => {
		let shift = 0;
		const orig = Element.prototype.getBoundingClientRect;
		const rect = (left: number, top: number, w: number, h: number) =>
			({ left, top: top + shift, right: left + w, bottom: top + shift + h, width: w, height: h }) as DOMRect;
		Element.prototype.getBoundingClientRect = function () {
			const el = this as HTMLElement;
			if (el.classList.contains('track')) return rect(0, 100, 1000, 36);
			if (el.dataset?.id === 'a') return rect(100, 100, 100, 36);
			return orig.call(this);
		};
		try {
			editing('a');
			const box = () => document.querySelector<HTMLElement>('.editor')!;
			const top0 = parseFloat(box().style.top);
			expect(top0).toBe(100);
			for (const [target, name] of [
				[document, 'scroll'],
				[window, 'resize']
			] as const) {
				shift += 40;
				target.dispatchEvent(new Event(name, { bubbles: false }));
				flushSync();
				expect(parseFloat(box().style.top), `after ${name}`).toBe(100 + shift);
			}
		} finally {
			Element.prototype.getBoundingClientRect = orig;
		}
	});

	it('shows no hover label while one is being edited', () => {
		editing('a');
		const [a] = [...document.querySelectorAll<HTMLButtonElement>('button.interval')];
		a.dispatchEvent(new MouseEvent('mouseenter'));
		flushSync();
		expect(document.querySelector('.hover-label')).toBeNull();
	});

	it('Enter or F2 on a focused label asks to edit that one, and does not select it as well', () => {
		const asked: string[] = [];
		const selected: string[] = [];
		lane(zoomed, ivs, {
			onEdit: (iv: { id: string }) => asked.push(iv.id),
			onSelect: (iv: { id: string }) => selected.push(iv.id)
		});
		const [a, b] = [...document.querySelectorAll<HTMLButtonElement>('button.interval')];
		const press = (el: HTMLElement, k: string) => {
			const e = new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true });
			el.dispatchEvent(e);
			return e.defaultPrevented;
		};
		expect(press(a, 'Enter')).toBe(true); // the click an Enter would make is suppressed
		expect(press(b, 'F2')).toBe(true);
		expect(press(a, 'x')).toBe(false);
		expect(asked).toEqual(['a', 'b']);
		expect(selected).toEqual([]);
	});

	it('marks an edited label until it is saved', () => {
		editing(null);
		const [a, b] = [...document.querySelectorAll<HTMLButtonElement>('button.interval')];
		expect(a.classList.contains('edited')).toBe(false);
		expect(b.classList.contains('edited')).toBe(true);
	});
});

describe('TierLane boundaries', () => {
	// three intervals over 21000..24000, boundaries at 22000 and 23000, 10 samples per pixel from 20000:
	// 22000 is at x = 200, 23000 at x = 300
	const ivs = [
		{ id: 'a', start_sample: 21000, end_sample: 22000, label: 'dark' },
		{ id: 'b', start_sample: 22000, end_sample: 23000, label: 'suit' }
	];
	const bds = [
		{ id: 'b1', bound: 1, sample: 22000, lo: 21001, hi: 22999, label: 'dark and suit' },
		{ id: 'b2', bound: 2, sample: 23000, lo: 22001, hi: 23999, moved: true, label: 'suit and (empty)' }
	];
	const handles = () => [...document.querySelectorAll<HTMLElement>('.boundary')];
	function withBoundaries(extra: Record<string, unknown> = {}) {
		const moves: [number, number][] = [];
		lane(zoomed, ivs, {
			boundaries: bds,
			onBoundaryMove: (b: { bound: number }, sample: number) => moves.push([b.bound, sample]),
			...extra
		});
		return moves;
	}
	const ptr = (el: Element, type: string, clientX = 0, extra: PointerEventInit = {}) => {
		el.dispatchEvent(new PointerEvent(type, { bubbles: true, cancelable: true, clientX, button: 0, pointerId: 1, ...extra }));
		flushSync();
	};

	it('puts a slider handle on each boundary, where the boundary is, named for what it divides', () => {
		withBoundaries();
		expect(handles()).toHaveLength(2);
		expect(handles().map((h) => h.style.left)).toEqual(['200px', '300px']);
		expect(handles()[0].getAttribute('role')).toBe('slider');
		expect(handles()[0].getAttribute('aria-label')).toBe('Boundary between dark and suit');
		expect(handles()[0].getAttribute('aria-valuenow')).toBe('1375'); // 22000 samples at 16 kHz, ms
		expect(handles()[1].classList.contains('moved')).toBe(true);
		expect(handles()[0].classList.contains('moved')).toBe(false);
	});

	it('changes nothing until the pointer is let go, then reports where', () => {
		const moves = withBoundaries();
		const [h] = handles();
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointermove', 250);
		expect(moves).toEqual([]);
		expect(h.querySelector('.drag-time')!.textContent).toBe('1406 ms'); // 22500 samples at 16 kHz
		expect(h.style.left).toBe('250px');
		ptr(h, 'pointerup', 250);
		expect(moves).toEqual([[1, 22500]]);
		expect(h.querySelector('.drag-time')).toBeNull();
	});

	it('cannot be dragged past its neighbours', () => {
		const moves = withBoundaries();
		const [h] = handles();
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointermove', 5000);
		ptr(h, 'pointerup', 5000);
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointermove', -5000);
		ptr(h, 'pointerup', -5000);
		expect(moves).toEqual([[1, 22999], [1, 21001]]);
	});

	it('snaps onto the cursor when near it', () => {
		const moves = withBoundaries({ cursorSample: 22300 }); // x = 230
		const [h] = handles();
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointermove', 233); // 3 px from the cursor
		ptr(h, 'pointerup', 233);
		expect(moves).toEqual([[1, 22300]]);
	});

	it('snaps to where the cursor was when the handle was taken, not to the cursor that goes with it', () => {
		// The page moves the cursor onto the boundary being held; snapping to that would stick the boundary to its last place.
		const props = $state({ name: 'text', intervals: ivs, timeline: zoomed, boundaries: bds, cursorSample: 22300 as number | null, onBoundaryMove: (_b: unknown, _s: number, _a: boolean) => {} });
		const moves: number[] = [];
		props.onBoundaryMove = (_b, s) => moves.push(s);
		mounted.push(mount(TierLane, { target: document.body, props }));
		flushSync();
		const [h] = handles();
		ptr(h, 'pointerdown', 200);
		props.cursorSample = 22500; // the page's cursor follows the held boundary
		flushSync();
		ptr(h, 'pointermove', 250); // 22500 is x = 250: the cursor is right there, but it is not what was snapped to at the press
		props.cursorSample = 22520;
		flushSync();
		ptr(h, 'pointermove', 251); // 1 px from the cursor, 51 px from where it was at the press
		ptr(h, 'pointerup', 251);
		expect(moves).toEqual([22510]);
	});

	it('reports nothing for a drag that ends where it began, or is cancelled', () => {
		const moves = withBoundaries();
		const [h] = handles();
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointermove', 260);
		ptr(h, 'pointermove', 200);
		ptr(h, 'pointerup', 200);
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointermove', 260);
		ptr(h, 'pointercancel', 260);
		ptr(h, 'pointerup', 260);
		expect(moves).toEqual([]);
		expect(h.querySelector('.drag-time')).toBeNull();
	});

	it('Escape drops a drag under way', () => {
		const moves = withBoundaries();
		const [h] = handles();
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointermove', 260);
		h.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
		flushSync();
		ptr(h, 'pointerup', 260);
		expect(moves).toEqual([]);
	});

	describe('going alone (Ctrl or Cmd held)', () => {
		// the group's room (roomFor) is narrower than the boundary's own: 22400..22600 against 21001..22999
		const narrow = () => ({ lo: 22400, hi: 22600 });
		function alone() {
			const seen: [number, number, boolean][] = [];
			const previews: boolean[] = [];
			lane(zoomed, ivs, {
				boundaries: bds,
				roomFor: narrow,
				onBoundaryMove: (b: { bound: number }, s: number, a: boolean) => seen.push([b.bound, s, a]),
				onBoundaryDrag: (b: unknown, _s: number, a: boolean) => b && previews.push(a)
			});
			return { seen, previews };
		}

		it('a plain drag is held to the group room and says it is not alone', () => {
			const { seen, previews } = alone();
			const [h] = handles();
			ptr(h, 'pointerdown', 200);
			ptr(h, 'pointermove', 400);
			ptr(h, 'pointerup', 400);
			expect(seen).toEqual([[1, 22600, false]]);
			expect(previews.every((a) => !a)).toBe(true);
		});

		it('with Ctrl the drag has the boundary\'s own room and says it is alone, in preview and on release', () => {
			const { seen, previews } = alone();
			const [h] = handles();
			ptr(h, 'pointerdown', 200, { ctrlKey: true });
			ptr(h, 'pointermove', 400, { ctrlKey: true });
			expect(previews.at(-1)).toBe(true);
			ptr(h, 'pointerup', 400, { ctrlKey: true });
			expect(seen).toEqual([[1, 22999, true]]);
		});

		it('Cmd does the same, and the key as it is let go decides', () => {
			const { seen } = alone();
			const [h] = handles();
			ptr(h, 'pointerdown', 200, { metaKey: true });
			ptr(h, 'pointermove', 250, { metaKey: true });
			ptr(h, 'pointerup', 250); // let go without it
			expect(seen[0][2]).toBe(false);
			ptr(h, 'pointerdown', 250, { metaKey: true });
			ptr(h, 'pointermove', 260, { metaKey: true });
			ptr(h, 'pointerup', 260, { metaKey: true });
			expect(seen[1][2]).toBe(true);
		});

		it('letting Ctrl go before the button puts the sample back inside the group room', () => {
			const { seen } = alone();
			const [h] = handles();
			ptr(h, 'pointerdown', 200, { ctrlKey: true });
			ptr(h, 'pointermove', 400, { ctrlKey: true }); // 22999, the boundary's own room
			ptr(h, 'pointerup', 400); // released without Ctrl: the group's room is 22400..22600
			expect(seen).toEqual([[1, 22600, false]]);
		});

		it('Ctrl with an arrow key moves alone', () => {
			const { seen } = alone();
			const [h] = handles();
			h.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', ctrlKey: true, bubbles: true, cancelable: true }));
			h.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }));
			expect(seen).toEqual([[1, 22016, true], [1, 22400, false]]);
		});
	});

	it('moves with the arrow keys, a millisecond at a time and ten with Shift, and keeps them from the page', () => {
		const moves = withBoundaries();
		let reached = 0;
		const onKey = () => reached++;
		window.addEventListener('keydown', onKey);
		try {
			const [h] = handles();
			const key = (k: string, shiftKey = false) => {
				const e = new KeyboardEvent('keydown', { key: k, shiftKey, bubbles: true, cancelable: true });
				h.dispatchEvent(e);
				return e.defaultPrevented;
			};
			expect(key('ArrowRight')).toBe(true);
			expect(key('ArrowLeft')).toBe(true);
			expect(key('ArrowRight', true)).toBe(true);
			expect(key('ArrowLeft', true)).toBe(true);
			expect(key('b')).toBe(false);
			expect(moves).toEqual([[1, 22016], [1, 21984], [1, 22160], [1, 21840]]);
			expect(reached).toBe(1); // only "b" got through to the page
		} finally {
			window.removeEventListener('keydown', onKey);
		}
	});

	it('does not nudge past the room', () => {
		const moves = withBoundaries({ boundaries: [{ ...bds[0], sample: 22999 }] });
		handles()[0].dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }));
		expect(moves).toEqual([]);
	});

	it('does not move while a save is under way, or while a label is typed over', () => {
		let moves = withBoundaries({ locked: true });
		let [h] = handles();
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointermove', 260);
		ptr(h, 'pointerup', 260);
		h.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }));
		expect(moves).toEqual([]);

		document.body.innerHTML = '';
		moves = withBoundaries({ editingId: 'a' });
		[h] = handles();
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointermove', 260);
		ptr(h, 'pointerup', 260);
		expect(moves).toEqual([]);
	});

	it('a click on a handle is not a click on the lane', () => {
		withBoundaries();
		// Svelte handles clicks at the document, where a stopPropagation marks the event as stopped for whatever
		// the page listens with after it (the workspace's own click, which would move the cursor).
		for (const type of ['click', 'dblclick']) {
			const e = new MouseEvent(type, { bubbles: true, cancelable: true });
			handles()[0].dispatchEvent(e);
			expect(e.cancelBubble, type).toBe(true);
		}
		const other = new MouseEvent('click', { bubbles: true, cancelable: true });
		document.querySelector('button.interval')!.dispatchEvent(other);
		expect(other.cancelBubble).toBe(false);
	});

	it('only the right mouse button or another is ignored', () => {
		const moves = withBoundaries();
		const [h] = handles();
		ptr(h, 'pointerdown', 200, { button: 2 });
		ptr(h, 'pointermove', 260);
		ptr(h, 'pointerup', 260);
		expect(moves).toEqual([]);
	});
});

describe('TierLane edit state', () => {
	const ivs = [
		{ id: 'a', start_sample: 21000, end_sample: 22000, label: 'dark' },
		{ id: 'b', start_sample: 22000, end_sample: 23000, label: 'suit' }
	];
	const bds = [
		{ id: 'b1', bound: 1, sample: 22000, lo: 21001, hi: 22999, label: 'dark and suit' },
		{ id: 'b2', bound: 2, sample: 23000, lo: 22001, hi: 23999, label: 'suit and (empty)', reachable: true }
	];
	const tier = () => document.querySelector<HTMLElement>('.tier')!;

	it('marks the lane being edited, in words for a screen reader too, and a viewed lane is not marked', () => {
		lane(zoomed, ivs, { editState: 'editing' });
		expect(tier().classList.contains('editing')).toBe(true);
		expect(tier().textContent).toContain('(being edited)');
		document.body.innerHTML = '';
		lane(zoomed, ivs, { editState: 'off' });
		expect(tier().classList.contains('editing')).toBe(false);
		expect(document.querySelector('button.choose')).toBeNull();
	});

	it('another lane in Edit mode has its name as a button that chooses it', () => {
		let chosen = 0;
		lane(zoomed, ivs, { editState: 'choose', onChooseEdit: () => chosen++ });
		const b = document.querySelector<HTMLButtonElement>('button.tier-name.choose')!;
		expect(b.textContent).toBe('text');
		b.click();
		expect(chosen).toBe(1);
		expect(tier().classList.contains('editing')).toBe(false);
	});

	it('in Edit mode a click anywhere in another lane\'s side column chooses it, except on the step arrows', () => {
		let chosen = 0;
		lane(zoomed, ivs, { editState: 'choose', onChooseEdit: () => chosen++ });
		const col = document.querySelector<HTMLElement>('.name')!;
		col.click();
		expect(chosen).toBe(1);
		col.querySelector<HTMLElement>('.tier-value')!.click();
		expect(chosen).toBe(2);
		col.querySelector<HTMLElement>('button.choose')!.click(); // its own button: once, not twice
		expect(chosen).toBe(3);
		col.querySelector<HTMLElement>('.steps button')!.click();
		expect(chosen).toBe(3);
		expect(col.classList.contains('choosable')).toBe(true);
	});

	it('the side column of a lane that is being edited, or in View mode, chooses nothing', () => {
		for (const editState of ['editing', 'off'] as const) {
			document.body.innerHTML = '';
			let chosen = 0;
			lane(zoomed, ivs, { editState, onChooseEdit: () => chosen++ });
			document.querySelector<HTMLElement>('.name')!.click();
			expect(chosen).toBe(0);
			expect(document.querySelector('.name')!.classList.contains('choosable')).toBe(false);
		}
	});

	it('a passive boundary is drawn, marked, and cannot be taken hold of', () => {
		const moves: number[] = [];
		lane(zoomed, ivs, {
			boundaries: [{ ...bds[0], passive: true, moved: true }, { ...bds[1], passive: true, linked: true }],
			onBoundaryMove: (_b: unknown, s: number) => moves.push(s)
		});
		const hs = [...document.querySelectorAll<HTMLElement>('.boundary')];
		expect(hs).toHaveLength(2);
		expect(hs[0].classList.contains('moved') && hs[1].classList.contains('linked')).toBe(true);
		expect(hs.every((h) => h.getAttribute('role') === null && h.getAttribute('aria-hidden') === 'true')).toBe(true);
		hs[0].dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, cancelable: true, clientX: 200, button: 0, pointerId: 1 }));
		hs[0].dispatchEvent(new PointerEvent('pointerup', { bubbles: true, cancelable: true, clientX: 260, button: 0, pointerId: 1 }));
		flushSync();
		expect(moves).toEqual([]);
	});

	it('only the reachable boundaries are tab stops', () => {
		lane(zoomed, ivs, { boundaries: bds, editState: 'editing' });
		const hs = [...document.querySelectorAll<HTMLElement>('.boundary')];
		expect(hs.map((h) => h.getAttribute('tabindex'))).toEqual(['-1', '0']);
	});

	it('a drag ends when its handle goes (the mode was left)', () => {
		const seen: (string | null)[] = [];
		const props = $state({ boundaries: bds as typeof bds | never[] });
		mounted.push(
			mount(TierLane, {
				target: document.body,
				props: {
					name: 'text',
					intervals: ivs,
					timeline: zoomed,
					get boundaries() {
						return props.boundaries;
					},
					onBoundaryDrag: (b: { id: string } | null) => seen.push(b ? b.id : null)
				}
			})
		);
		flushSync();
		const h = document.querySelector('.boundary')!;
		h.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, cancelable: true, clientX: 200, button: 0, pointerId: 1 }));
		flushSync();
		expect(seen).toEqual(['b1']);
		props.boundaries = [];
		flushSync();
		expect(seen).toEqual(['b1', null]);
	});
});


describe('TierLane intervals with no label', () => {
	const view: TimelineState = { sampleRate: 16000, totalSamples: 32000, viewStartSample: 0, samplesPerPixel: 10 };
	const ivs = [
		{ id: 'a', start_sample: 0, end_sample: 1000, label: 'dark' },
		{ id: 'g', start_sample: 1000, end_sample: 2000, label: '', empty: 'silence' },
		{ id: 'z', start_sample: 2000, end_sample: 3000, label: 'suit' }
	];

	it('are drawn with the word for what they are, in brackets, and marked as empty; labelled ones are not', () => {
		const [a, g, z] = lane(view, ivs);
		expect(g.textContent?.trim()).toBe('(silence)');
		expect(g.classList.contains('empty')).toBe(true);
		expect(a.classList.contains('empty')).toBe(false);
		expect(z.classList.contains('empty')).toBe(false);
		expect(a.textContent?.trim()).toBe('dark');
	});

	it('an interval whose word is empty text is still empty: only `empty` says so', () => {
		const [g] = lane(view, [{ id: 'g', start_sample: 0, end_sample: 100, label: '', empty: 'unlabeled' }]);
		expect(g.textContent?.trim()).toBe('(unlabeled)');
	});

	it('can be selected like any interval, and named: the field opens empty and Enter commits what was typed', () => {
		const sel: string[] = [];
		const commit: [string, string][] = [];
		lane(view, ivs, { editingId: 'g', onSelect: (iv: { id: string }) => sel.push(iv.id), onEditCommit: (iv: { id: string }, t: string) => commit.push([iv.id, t]) });
		const f = document.querySelector<HTMLInputElement>('input.label-field')!;
		expect(f.value).toBe('');
		f.value = 'sil';
		f.dispatchEvent(new Event('input', { bubbles: true }));
		f.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
		flushSync();
		expect(commit).toEqual([['g', 'sil']]);
		document.querySelector<HTMLButtonElement>('button.interval.empty')!.click();
		expect(sel).toEqual(['g']);
	});

	it('Enter on the empty field of one with no label changes nothing', () => {
		let cancels = 0;
		let keeps = 0;
		const commit: string[] = [];
		lane(view, ivs, { editingId: 'g', onEditCancel: () => cancels++, onEditKeep: () => keeps++, onEditCommit: (_i: unknown, t: string) => commit.push(t) });
		document.querySelector<HTMLInputElement>('input.label-field')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
		flushSync();
		expect([commit.length, keeps, cancels]).toEqual([0, 1, 0]);
	});

	it('the label shown on hover is the word in brackets (when its box cuts it, W145)', () => {
		vi.spyOn(HTMLElement.prototype, 'scrollWidth', 'get').mockReturnValue(200);
		vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(60);
		onTestFinished(() => {
			vi.restoreAllMocks();
		});
		const [, g] = lane(view, ivs);
		g.dispatchEvent(new MouseEvent('mouseenter', { bubbles: false }));
		flushSync();
		expect(document.querySelector('.hover-text')?.textContent?.trim()).toBe('(silence)');
	});
});

describe('TierLane right-click', () => {
	const ivs = [
		{ id: 'a', start_sample: 21000, end_sample: 22000, label: 'dark' },
		{ id: 'b', start_sample: 22000, end_sample: 23000, label: 'suit' }
	];
	const rightClick = (el: HTMLElement) => {
		const e = new MouseEvent('contextmenu', { bubbles: true, cancelable: true });
		el.dispatchEvent(e);
		return e.defaultPrevented;
	};

	it('asks to change the label of the interval that was right-clicked, only that one, and keeps the browser menu away', () => {
		const asked: string[] = [];
		const [a, b] = lane(zoomed, ivs, { onContext: (iv: { id: string }) => asked.push(iv.id) });
		expect(rightClick(b)).toBe(true);
		expect(asked).toEqual(['b']);
		expect(rightClick(a)).toBe(true);
		expect(asked).toEqual(['b', 'a']);
	});
	it('does not select or zoom on a right click', () => {
		const selected: string[] = [];
		const zoomedTo: string[] = [];
		const [a] = lane(zoomed, ivs, { onContext: () => {}, onSelect: (iv: { id: string }) => selected.push(iv.id), onZoom: (iv: { id: string }) => zoomedTo.push(iv.id) });
		rightClick(a);
		expect(selected).toEqual([]);
		expect(zoomedTo).toEqual([]);
	});
	it('leaves the click to the page when there is no one to ask', () => {
		const [a] = lane(zoomed, ivs, {});
		expect(rightClick(a)).toBe(false);
	});
});


describe('TierLane with the Insert tool (design 18)', () => {
	const ivs = [{ id: 'w', start_sample: 21000, end_sample: 22000, label: 'dark' }];
	const click = (b: HTMLElement, x: number, detail = 1) => b.dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: x, detail }));
	it('cuts where the pointer is instead of selecting, and a second click of a double-click is not another cut', () => {
		const at: number[] = [];
		const sel: string[] = [];
		const [b] = lane(zoomed, ivs, { onInsertAt: (n: number) => at.push(n), onSelect: (iv: { id: string }) => sel.push(iv.id) });
		click(b, 130);
		click(b, 130, 2);
		expect(at).toEqual([20000 + 130 * 10]);
		expect(sel).toEqual(['w']); // what was clicked is the selection, cut or not, so Cut, Delete and Merge act on it
	});
	const ptr = (el: Element, type: string, x: number, button = 0) => el.dispatchEvent(new MouseEvent(type, { bubbles: true, clientX: x, button }));
	it('makes a span of a drag across the lane, and the click that ends it cuts nothing', () => {
		const at: number[] = [];
		const spans: number[][] = [];
		const [b] = lane(zoomed, ivs, { onInsertAt: (n: number) => at.push(n), onInsertSpan: (a: number, c: number) => spans.push([a, c]) });
		ptr(b, 'pointerdown', 110);
		ptr(b, 'pointerup', 150);
		click(b, 150);
		expect(spans).toEqual([[20000 + 110 * 10, 20000 + 150 * 10]]);
		expect(at).toEqual([]);
		click(b, 150); // the next click is a cut again
		expect(at).toEqual([21500]);
	});
	it('makes the span of a drag that is let go outside the lane, up to where the pointer was, and to the edge of the recording past it', () => {
		const spans: number[][] = [];
		const [b] = lane(zoomed, ivs, { onInsertAt: () => {}, onInsertSpan: (a: number, c: number) => spans.push([a, c]) });
		ptr(b, 'pointerdown', 110);
		ptr(document.body, 'pointerup', 150); // below the lane: not the track's own event
		expect(spans).toEqual([[21100, 21500]]);
		ptr(b, 'pointerdown', 110);
		ptr(document.body, 'pointerup', 99999); // far past the end of the recording
		expect(spans[1]).toEqual([21100, 46797]);
		ptr(b, 'pointerdown', 110);
		ptr(document.body, 'pointerup', -5000); // before its start
		expect(spans[2]).toEqual([21100, 0]);
	});
	it('a drag that is cancelled makes nothing, and the next press starts afresh', () => {
		const spans: number[][] = [];
		const [b] = lane(zoomed, ivs, { onInsertAt: () => {}, onInsertSpan: (a: number, c: number) => spans.push([a, c]) });
		ptr(b, 'pointerdown', 110);
		ptr(document.body, 'pointercancel', 150);
		ptr(document.body, 'pointerup', 300); // not part of anything
		expect(spans).toEqual([]);
	});
	it('does not make a span of a click, or of a drag that began on a boundary handle', () => {
		const spans: number[][] = [];
		const [b] = lane(zoomed, ivs, { onInsertAt: () => {}, onInsertSpan: (a: number, c: number) => spans.push([a, c]) });
		ptr(b, 'pointerdown', 110);
		ptr(b, 'pointerup', 112);
		expect(spans).toEqual([]);
		const handle = document.createElement('div');
		handle.className = 'boundary';
		b.parentElement!.append(handle);
		ptr(handle, 'pointerdown', 110);
		ptr(handle, 'pointerup', 200);
		expect(spans).toEqual([]);
	});
	it('selects, and does not cut, on a click that is not a pointer\'s (Enter or Space on the focused interval)', () => {
		const at: number[] = [];
		const sel: string[] = [];
		const [b] = lane(zoomed, ivs, { onInsertAt: (n: number) => at.push(n), onSelect: (iv: { id: string }) => sel.push(iv.id) });
		click(b, 0, 0);
		expect(at).toEqual([]);
		expect(sel).toEqual(['w']);
	});
	it('a double-click is not an open with the tool on (it is two cuts), as it is without the tool', () => {
		const opened: string[] = [];
		const [b] = lane(zoomed, ivs, { onInsertAt: () => {}, onContext: (iv: { id: string }) => opened.push(iv.id) });
		b.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
		expect(opened).toEqual([]);
		document.body.innerHTML = '';
		const [c] = lane(zoomed, ivs, { onContext: (iv: { id: string }) => opened.push(iv.id) });
		c.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
		expect(opened).toEqual(['w']);
	});
	it('selects as before when the tool is not on', () => {
		const sel: string[] = [];
		const [b] = lane(zoomed, ivs, { onSelect: (iv: { id: string }) => sel.push(iv.id) });
		click(b, 130);
		expect(sel).toEqual(['w']);
	});
});

describe('TierLane with the Delete tool (design 18)', () => {
	const ivs = [
		{ id: 'a', start_sample: 21000, end_sample: 22000, label: 'dark' },
		{ id: 'b', start_sample: 22000, end_sample: 23000, label: 'suit' }
	];
	const bds = [{ id: 'b1', bound: 1, sample: 22000, lo: 21001, hi: 22999, label: 'dark and suit' }];
	const click = (el: HTMLElement, detail = 1) => el.dispatchEvent(new MouseEvent('click', { bubbles: true, detail }));
	const handle = () => document.querySelector<HTMLElement>('.boundary')!;
	it('selects the interval clicked and then asks to delete it; nothing zooms on a double-click, and a quick click on another interval still asks', () => {
		const calls: string[] = [];
		const [a] = lane(zoomed, ivs, { onDeleteClick: (iv: { id: string }) => calls.push('ask ' + iv.id), onSelect: (iv: { id: string }) => calls.push('select ' + iv.id), onZoom: () => calls.push('zoom') });
		const b = document.querySelectorAll<HTMLElement>('button.interval')[1];
		click(a);
		click(b, 2); // the browser's click count does not reset when the target changes: this is another interval
		a.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
		expect(calls).toEqual(['select a', 'ask a', 'select b', 'ask b']);
	});
	it('only selects on a click that is not a pointer\'s (Enter or Space on the interval)', () => {
		const calls: string[] = [];
		const [a] = lane(zoomed, ivs, { onDeleteClick: () => calls.push('ask'), onSelect: () => calls.push('select') });
		click(a, 0);
		expect(calls).toEqual(['select']);
	});
	it('asks about a boundary that is clicked, and about one that has the focus when Enter or Space is pressed, and does not take hold of it', () => {
		const asked: number[] = [];
		const moves: number[] = [];
		lane(zoomed, ivs, { boundaries: bds, onBoundaryClick: (b: { bound: number }) => asked.push(b.bound), onBoundaryMove: (_: unknown, n: number) => moves.push(n) });
		const h = handle();
		h.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, cancelable: true, clientX: 200, button: 0, pointerId: 1 }));
		h.dispatchEvent(new PointerEvent('pointermove', { bubbles: true, clientX: 260, pointerId: 1 }));
		h.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, clientX: 260, pointerId: 1 }));
		click(h);
		h.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
		h.dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true, cancelable: true }));
		h.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }));
		expect(moves).toEqual([]);
		expect(asked).toEqual([1, 1, 1]);
	});
	it('moves a boundary by its handle as before when the tool is not on', () => {
		const moves: number[] = [];
		lane(zoomed, ivs, { boundaries: bds, onBoundaryMove: (_: unknown, n: number) => moves.push(n) });
		handle().dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }));
		expect(moves).toHaveLength(1);
	});
});

describe('TierLane with the Select tool properties (design 18)', () => {
	const ivs = [{ id: 'a', start_sample: 21000, end_sample: 22000, label: 'dark' }, { id: 'b', start_sample: 22000, end_sample: 23000, label: 'suit' }];
	const bds = [{ id: 'b1', bound: 1, sample: 22000, lo: 21001, hi: 22999, label: 'dark and suit' }];
	it('a double click and a right click on a boundary open it, and neither moves it', () => {
		const opened: number[] = [];
		const moves: number[] = [];
		lane(zoomed, ivs, { boundaries: bds, onBoundaryOpen: (b: { sample: number }) => opened.push(b.sample), onBoundaryMove: (_: unknown, n: number) => moves.push(n) });
		const h = document.querySelector<HTMLElement>('.boundary')!;
		h.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
		const menu = new MouseEvent('contextmenu', { bubbles: true, cancelable: true });
		h.dispatchEvent(menu);
		expect(opened).toEqual([22000, 22000]);
		expect(menu.defaultPrevented).toBe(true);
		expect(moves).toEqual([]);
	});
	it('a double click on a boundary does not open it with the Insert tool on either', () => {
		const opened: number[] = [];
		lane(zoomed, ivs, { boundaries: bds, onInsertAt: () => {}, onBoundaryOpen: (b: { sample: number }) => opened.push(b.sample) });
		document.querySelector<HTMLElement>('.boundary')!.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
		expect(opened).toEqual([]);
	});
	it('a double click on a boundary does not open it with the Delete tool on (the click asked)', () => {
		const opened: number[] = [];
		lane(zoomed, ivs, { boundaries: bds, onBoundaryClick: () => {}, onBoundaryOpen: (b: { sample: number }) => opened.push(b.sample) });
		document.querySelector<HTMLElement>('.boundary')!.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
		expect(opened).toEqual([]);
	});
});

describe('TierLane with the Select tool: a run (design 18, T5)', () => {
	const ivs = [
		{ id: 'a', start_sample: 21000, end_sample: 22000, label: 'dark' },
		{ id: 'b', start_sample: 22000, end_sample: 23000, label: 'suit' },
		{ id: 'c', start_sample: 23000, end_sample: 24000, label: 'in' }
	];
	const ptr = (el: Element, type: string, x: number, shiftKey = false) => el.dispatchEvent(new MouseEvent(type, { bubbles: true, clientX: x, button: 0, shiftKey }));
	it('a drag over the lane gives the span to onRange, and the click that ends it does not select', () => {
		const spans: number[][] = [];
		const sel: string[] = [];
		const [a] = lane(zoomed, ivs, { onRange: (x: number, y: number) => spans.push([x, y]), onSelect: (iv: { id: string }) => sel.push(iv.id) });
		ptr(a, 'pointerdown', 110);
		ptr(document.body, 'pointerup', 250);
		a.click();
		expect(spans).toEqual([[21100, 22500]]);
		expect(sel).toEqual([]);
		a.click();
		expect(sel).toEqual(['a']);
	});
	it('a press on a field being typed in, or on a boundary handle, is not the start of a range', () => {
		const spans: number[][] = [];
		const [a] = lane(zoomed, ivs, { onRange: (x: number, y: number) => spans.push([x, y]) });
		const field = document.createElement('input');
		a.parentElement!.append(field);
		ptr(field, 'pointerdown', 110);
		ptr(document.body, 'pointerup', 250);
		expect(spans).toEqual([]);
	});
	it('a click soon after a drag is a click: only the one that ends the drag is taken, and only a press that went somewhere', () => {
		const sel: string[] = [];
		const spans: number[][] = [];
		const [a] = lane(zoomed, ivs, { onRange: (x: number, y: number) => spans.push([x, y]), onSelect: (iv: { id: string }) => sel.push(iv.id) });
		ptr(a, 'pointerdown', 110);
		ptr(document.body, 'pointerup', 250); // let go off the label: no click follows
		ptr(a, 'pointerdown', 110); // the next press starts afresh
		a.click();
		expect(sel).toEqual(['a']);
		expect(spans.length).toBe(1);
	});
	it('a press that does not move is a click, not a range', () => {
		const spans: number[][] = [];
		const [a] = lane(zoomed, ivs, { onRange: (x: number, y: number) => spans.push([x, y]) });
		ptr(a, 'pointerdown', 110);
		ptr(a, 'pointerup', 112);
		expect(spans).toEqual([]);
	});
	it('Shift+click takes the run to the label; without Shift it selects; with Shift but no run handler it selects', () => {
		const ext: string[] = [];
		const sel: string[] = [];
		const [a, b] = lane(zoomed, ivs, { onExtend: (iv: { id: string }) => ext.push(iv.id), onSelect: (iv: { id: string }) => sel.push(iv.id) });
		b.dispatchEvent(new MouseEvent('click', { bubbles: true, shiftKey: true, detail: 1 }));
		a.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 1 }));
		expect(ext).toEqual(['b']);
		expect(sel).toEqual(['a']);
		document.body.innerHTML = '';
		const [c] = lane(zoomed, ivs, { onSelect: (iv: { id: string }) => sel.push(iv.id) });
		c.dispatchEvent(new MouseEvent('click', { bubbles: true, shiftKey: true, detail: 1 }));
		expect(sel).toEqual(['a', 'a']);
	});
	it('marks the labels of the run as selected, with a mark that is not only a colour', () => {
		const bs = lane(zoomed, ivs, { runIds: ['a', 'b'] });
		expect(bs.map((b) => b.classList.contains('active'))).toEqual([true, true, false]);
		expect(bs.map((b) => b.classList.contains('run'))).toEqual([true, true, false]);
	});
});

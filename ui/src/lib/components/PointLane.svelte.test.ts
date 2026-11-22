// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import PointLane from './PointLane.svelte';
import type { TimelineState } from '../timeline/timeline';

/** A double-click on a landmark asks to zoom to it; one on empty space asks for nothing. */

let mounted: ReturnType<typeof mount>[] = [];
beforeEach(() => {
	// happy-dom has no canvas: a stand-in context that accepts the drawing calls.
	const ctx = new Proxy({}, { get: (_t, prop) => (prop === 'measureText' ? () => ({ width: 0 }) : () => {}), set: () => true });
	vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation(() => ctx as never);
});
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
	vi.restoreAllMocks();
});

// 16 kHz, one second in 800 px: 20 samples per pixel. Landmarks at 0.25 s (x=200) and 0.75 s (x=600).
const view: TimelineState = { sampleRate: 16000, totalSamples: 16000, viewStartSample: 0, samplesPerPixel: 20 };
const points = [
	{ t_s: 0.25, text: 'V' },
	{ t_s: 0.75, text: 'Sc' }
];

function lane() {
	const calls = { zoom: [] as number[], select: [] as number[] };
	mounted.push(
		mount(PointLane, {
			target: document.body,
			props: {
				name: 'LM',
				points,
				timeline: view,
				width: 800,
				onZoom: (s: number) => calls.zoom.push(s),
				onSelect: (s: number) => calls.select.push(s)
			}
		})
	);
	flushSync();
	const canvas = document.querySelector('canvas') as HTMLCanvasElement;
	// the canvas sits at the left edge of the page: clientX is x
	vi.spyOn(canvas, 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, right: 800, bottom: 40, width: 800, height: 40, x: 0, y: 0, toJSON() {} });
	const dbl = (x: number) => canvas.dispatchEvent(new MouseEvent('dblclick', { bubbles: true, clientX: x }));
	const click = (x: number) => canvas.dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: x }));
	return { calls, dbl, click, canvas };
}

describe('PointLane double-click', () => {
	it('zooms to the landmark under the pointer, as the sample the annotator put it at', () => {
		const { calls, dbl } = lane();
		dbl(201); // a pixel from the first landmark
		expect(calls.zoom).toEqual([4000]);
		dbl(598);
		expect(calls.zoom).toEqual([4000, 12000]);
	});

	it('asks for nothing on empty space', () => {
		const { calls, dbl } = lane();
		dbl(400);
		expect(calls.zoom).toEqual([]);
	});

	it('a click on a landmark stops there, so the page does not overwrite the snap with the pixel', () => {
		const { canvas } = lane();
		const hit = new MouseEvent('click', { bubbles: true, cancelable: true, clientX: 203 }); // 3 px off the landmark
		canvas.dispatchEvent(hit);
		expect(hit.cancelBubble).toBe(true);
	});

	it('a click on empty space bubbles, so the page seeks to the pixel', () => {
		const { canvas } = lane();
		const miss = new MouseEvent('click', { bubbles: true, cancelable: true, clientX: 400 });
		canvas.dispatchEvent(miss);
		expect(miss.cancelBubble).toBe(false);
	});

	it('leaves a single click to select the landmark, not to zoom', () => {
		const { calls, click } = lane();
		click(200);
		expect(calls.select).toEqual([4000]);
		expect(calls.zoom).toEqual([]);
	});
});

describe('PointLane editing', () => {
	const sel = { sample: 4000, text: 'V', lo: 3000, hi: 5000 };
	function edit(extra: Record<string, unknown> = {}) {
		const log = { moves: [] as number[], commits: [] as string[], cancels: 0, keeps: 0, unshown: 0 };
		// the lane's track sits at the left edge of the page, 800 px wide, before it is mounted (the field is placed on mount)
		vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, right: 800, bottom: 30, width: 800, height: 30, x: 0, y: 0, toJSON() {} });
		mounted.push(
			mount(PointLane, {
				target: document.body,
				props: {
					name: 'LM',
					points,
					timeline: view,
					width: 800,
					editState: 'editing',
					selection: sel,
					onPointMove: (s: number) => log.moves.push(s),
					onEditCommit: (t: string) => log.commits.push(t),
					onEditCancel: () => log.cancels++,
					onEditKeep: () => log.keeps++,
					onEditUnshown: () => log.unshown++,
					...extra
				}
			})
		);
		flushSync();
		return log;
	}
	const handle = () => document.querySelector<HTMLElement>('.handle');
	const ptr = (el: Element, type: string, x: number, extra: PointerEventInit = {}) => {
		el.dispatchEvent(new PointerEvent(type, { bubbles: true, cancelable: true, clientX: x, button: 0, pointerId: 1, ...extra }));
		flushSync();
	};

	it('marks the lane being edited, and offers another lane\'s name as a button that chooses it', () => {
		edit();
		expect(document.querySelector('.pointlane')!.classList.contains('editing')).toBe(true);
		expect(document.body.textContent).toContain('(being edited)');
		document.body.innerHTML = '';
		let chosen = 0;
		edit({ editState: 'choose', selection: null, onChooseEdit: () => chosen++ });
		document.querySelector<HTMLButtonElement>('button.label.choose')!.click();
		expect(chosen).toBe(1);
		expect(handle()).toBeNull();
	});

	it('in Edit mode a click anywhere in another lane\'s side column chooses it, except on the step arrows', () => {
		let chosen = 0;
		edit({ editState: 'choose', selection: null, onChooseEdit: () => chosen++ });
		const col = document.querySelector<HTMLElement>('.name')!;
		col.click();
		expect(chosen).toBe(1);
		col.querySelector<HTMLElement>('.value')!.click();
		expect(chosen).toBe(2);
		col.querySelector<HTMLElement>('button.choose')!.click();
		expect(chosen).toBe(3);
		col.querySelector<HTMLElement>('.steps button')!.click();
		expect(chosen).toBe(3);
	});

	it('the side column of the lane being edited chooses nothing', () => {
		let chosen = 0;
		edit({ onChooseEdit: () => chosen++ });
		document.querySelector<HTMLElement>('.name')!.click();
		expect(chosen).toBe(0);
	});

	it('shows the handle of the selected landmark but does not let it be dragged or nudged when it is locked (the Delete tool)', () => {
		const log = edit({ dragLocked: true });
		const h = handle()!;
		expect(h).not.toBeNull();
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointermove', 230);
		ptr(h, 'pointerup', 230);
		h.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }));
		flushSync();
		expect(log.moves).toEqual([]);
	});

	it('reports where the landmark is while it is held, and null when it is let go or dropped', () => {
		const held: (number | null)[] = [];
		const log = edit({ onPointDrag: (s: number | null) => held.push(s) });
		held.length = 0;
		const h = handle()!;
		ptr(h, 'pointerdown', 200); // 4000 samples at 20 per pixel
		ptr(h, 'pointermove', 220);
		ptr(h, 'pointermove', 230);
		expect(held.filter((s) => s !== null)).toEqual([4000, 4400, 4600]);
		ptr(h, 'pointerup', 230);
		expect(held.at(-1)).toBeNull();
		expect(log.moves).toEqual([4600]);
		held.length = 0;
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointermove', 220);
		h.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
		flushSync();
		expect(held.at(-1)).toBeNull();
		expect(log.moves).toEqual([4600]);
	});

	it('snaps to where the cursor was when the handle was taken, not to the cursor that follows it', () => {
		const props = $state({ name: 'LM', points, timeline: view, width: 800, editState: 'editing' as 'editing' | 'off' | 'choose', selection: sel, cursorSample: 4600 as number | null, onPointMove: (_s: number) => {} });
		const moves: number[] = [];
		props.onPointMove = (s) => moves.push(s);
		mounted.push(mount(PointLane, { target: document.body, props }));
		flushSync();
		const h = handle()!;
		ptr(h, 'pointerdown', 200);
		props.cursorSample = 4400; // the page's cursor goes with the held landmark
		flushSync();
		ptr(h, 'pointermove', 220); // 4400: on the cursor now
		ptr(h, 'pointermove', 222); // 4440, 2 px from the cursor, 12 px from where it was at the press: not snapped
		ptr(h, 'pointerup', 222);
		expect(moves).toEqual([4440]);
	});

	it('only the lane being edited has a handle, on the selected landmark, where it is', () => {
		edit();
		expect(handle()).not.toBeNull();
		expect(handle()!.style.left).toBe('200px'); // sample 4000 at 20 samples a pixel
		expect(handle()!.getAttribute('aria-valuetext')).toBe('250 ms');
		document.body.innerHTML = '';
		edit({ editState: 'off' });
		expect(handle()).toBeNull();
		document.body.innerHTML = '';
		edit({ selection: null });
		expect(handle()).toBeNull();
	});

	it('a drag shows its time, changes nothing until released, stays in its room, and the release moves it once', () => {
		const log = edit();
		const h = handle()!;
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointermove', 240); // sample 4800
		expect(h.querySelector('.drag-time')!.textContent).toBe('300 ms');
		expect(log.moves).toEqual([]);
		ptr(h, 'pointermove', 400); // sample 8000: past the room's hi
		expect(h.querySelector('.drag-time')!.textContent).toBe('313 ms'); // 5000 samples at 16 kHz
		ptr(h, 'pointerup', 400);
		expect(log.moves).toEqual([5000]);
	});

	it('a release where it started is no move, and the right button does not start one', () => {
		const log = edit();
		const h = handle()!;
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointerup', 200);
		ptr(h, 'pointerdown', 200, { button: 2 });
		ptr(h, 'pointermove', 260);
		ptr(h, 'pointerup', 260);
		expect(log.moves).toEqual([]);
	});

	it('the arrow keys nudge 1 ms, 10 ms with Shift, inside the room, and are not passed on', () => {
		const log = edit();
		const h = handle()!;
		const key = (k: string, shiftKey = false) => {
			const e = new KeyboardEvent('keydown', { key: k, shiftKey, bubbles: true, cancelable: true });
			h.dispatchEvent(e);
			flushSync();
			return e;
		};
		expect(key('ArrowRight').defaultPrevented).toBe(true);
		key('ArrowLeft', true);
		expect(log.moves).toEqual([4016, 3840]);
		document.body.innerHTML = '';
		const log2 = edit({ selection: { ...sel, sample: 5000 } });
		const e = new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true });
		handle()!.dispatchEvent(e);
		expect(log2.moves).toEqual([]); // already at the end of its room
	});

	it('a click on the handle is not a click on the lane', () => {
		edit();
		const e = new MouseEvent('click', { bubbles: true, cancelable: true });
		handle()!.dispatchEvent(e);
		expect(e.cancelBubble).toBe(true);
	});

	it('typing over the label: the field has it, Enter keeps a changed one, Escape keeps nothing', async () => {
		const log = edit({ editingLabel: true });
		await Promise.resolve();
		const f = document.querySelector<HTMLInputElement>('input.label-field')!;
		expect(f.value).toBe('V');
		f.value = 'G';
		f.dispatchEvent(new Event('input', { bubbles: true }));
		f.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
		flushSync();
		expect(log.commits).toEqual(['G']);
		document.body.innerHTML = '';
		const l2 = edit({ editingLabel: true });
		await Promise.resolve();
		const g = document.querySelector<HTMLInputElement>('input.label-field')!;
		g.value = 'zz';
		g.dispatchEvent(new Event('input', { bubbles: true }));
		g.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
		flushSync();
		expect(l2.commits).toEqual([]);
		expect(l2.cancels).toBe(1);
	});

	it('an empty label is refused, and the same label is no change', async () => {
		const log = edit({ editingLabel: true });
		await Promise.resolve();
		const f = document.querySelector<HTMLInputElement>('input.label-field')!;
		f.value = '  ';
		f.dispatchEvent(new Event('input', { bubbles: true }));
		f.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
		flushSync();
		expect(log.commits).toEqual([]);
		expect(document.querySelector('.problem')!.textContent).toContain('cannot be empty');
		f.value = 'V';
		f.dispatchEvent(new Event('input', { bubbles: true }));
		f.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
		flushSync();
		expect(log.commits).toEqual([]);
		expect(log.cancels).toBe(0); // not an Escape: a landmark just added is kept
		expect(log.keeps).toBe(1);
	});

	it('Enter on the text it opened with keeps the landmark; Escape alone drops it', async () => {
		const log = edit({ editingLabel: true, selection: { ...sel, text: '?' } });
		await Promise.resolve();
		const f = document.querySelector<HTMLInputElement>('input.label-field')!;
		f.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
		flushSync();
		expect([log.keeps, log.cancels, log.commits.length]).toEqual([1, 0, 0]);
		document.body.innerHTML = '';
		const esc = edit({ editingLabel: true, selection: { ...sel, text: '?' } });
		await Promise.resolve();
		document.querySelector<HTMLInputElement>('input.label-field')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
		flushSync();
		expect([esc.keeps, esc.cancels]).toEqual([0, 1]);
	});

	it('leaving the field (blur) keeps the landmark: with the text as it was, or with nothing usable; typed text is kept as the name', async () => {
		const same = edit({ editingLabel: true });
		await Promise.resolve();
		document.querySelector<HTMLInputElement>('input.label-field')!.dispatchEvent(new FocusEvent('blur'));
		flushSync();
		expect([same.keeps, same.cancels, same.commits.length]).toEqual([1, 0, 0]);
		document.body.innerHTML = '';
		const empty = edit({ editingLabel: true });
		await Promise.resolve();
		const f = document.querySelector<HTMLInputElement>('input.label-field')!;
		f.value = '  ';
		f.dispatchEvent(new Event('input', { bubbles: true }));
		f.dispatchEvent(new FocusEvent('blur'));
		flushSync();
		expect([empty.keeps, empty.cancels, empty.commits.length]).toEqual([1, 0, 0]);
		document.body.innerHTML = '';
		const typed = edit({ editingLabel: true });
		await Promise.resolve();
		const g = document.querySelector<HTMLInputElement>('input.label-field')!;
		g.value = 'Gx';
		g.dispatchEvent(new Event('input', { bubbles: true }));
		g.dispatchEvent(new FocusEvent('blur'));
		flushSync();
		expect(typed.commits).toEqual(['Gx']);
	});

	it('a landmark out of view cannot be typed over: that is said, and is not an Escape', async () => {
		const log = edit({ editingLabel: true, selection: { ...sel, sample: 9_000_000 } });
		await Promise.resolve();
		expect(document.querySelector('input.label-field')).toBeNull();
		expect([log.unshown, log.cancels, log.keeps]).toEqual([1, 0, 0]);
	});
});

describe('PointLane right-click', () => {
	function withContext(onContext: ((sample: number) => void) | null) {
		const calls: number[] = [];
		mounted.push(mount(PointLane, { target: document.body, props: { name: 'LM', points, timeline: view, width: 800, onContext: onContext === null ? null : (s: number) => (calls.push(s), onContext(s)) } }));
		flushSync();
		const canvas = document.querySelector('canvas') as HTMLCanvasElement;
		// the canvas sits at the left edge of the page: clientX is x; 20 samples to a pixel, so the landmarks are at x 200 and 600
		vi.spyOn(canvas, 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, right: 800, bottom: 40, width: 800, height: 40, x: 0, y: 0, toJSON() {} });
		const right = (x: number) => {
			const e = new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: x });
			canvas.dispatchEvent(e);
			return e.defaultPrevented;
		};
		return { calls, right };
	}

	it('asks to change the label of the landmark that was right-clicked, as its sample, and keeps the browser menu away', () => {
		const v = withContext(() => {});
		expect(v.right(200)).toBe(true);
		expect(v.right(600)).toBe(true);
		expect(v.calls).toEqual([4000, 12000]);
	});
	it('takes a click within a few pixels of a landmark for it, and not one away from every landmark', () => {
		const v = withContext(() => {});
		expect(v.right(203)).toBe(true);
		expect(v.calls).toEqual([4000]);
		expect(v.right(400)).toBe(false);
		expect(v.calls).toEqual([4000]);
	});
	it('leaves the click to the page when there is no one to ask', () => {
		const v = withContext(null);
		expect(v.right(200)).toBe(false);
	});
});

describe('PointLane with the Select tool handles (design 18)', () => {
	// every landmark has a handle: 0.25 s (x = 200) may go between x = 100 and 350, 0.75 s (x = 600) between 400 and 700 (20 samples a pixel)
	const hs = [
		{ index: 1, sample: 4000, text: 'V', lo: 2000, hi: 7000 },
		{ index: 2, sample: 12000, text: 'Sc', lo: 8000, hi: 14000 }
	];
	const log = { selected: [] as number[], moved: [] as [number, number][], doubled: [] as number[] };
	function adjust(extra: Record<string, unknown> = {}) {
		log.selected = [];
		log.moved = [];
		log.doubled = [];
		mounted.push(
			mount(PointLane, {
				target: document.body,
				props: {
					name: 'LM', points, timeline: view, width: 800, editState: 'editing', handles: hs,
					onSelect: (s: number) => log.selected.push(s),
					onPointMoveAt: (i: number, s: number) => log.moved.push([i, s]),
					onDouble: (s: number) => log.doubled.push(s),
					...extra
				}
			})
		);
		flushSync();
		const track = document.querySelector<HTMLElement>('.track')!;
		vi.spyOn(track, 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, right: 800, bottom: 40, width: 800, height: 40, x: 0, y: 0, toJSON() {} });
	}
	const handles = () => [...document.querySelectorAll<HTMLElement>('.handle')];
	const ptr = (el: Element, type: string, x: number) => {
		el.dispatchEvent(new PointerEvent(type, { bubbles: true, cancelable: true, clientX: x, button: 0, pointerId: 1 }));
		flushSync();
	};

	it('puts a handle on every landmark, where it is', () => {
		adjust();
		expect(handles().map((h) => h.style.left)).toEqual(['200px', '600px']);
		expect(handles().map((h) => h.getAttribute('aria-label'))).toEqual(['Landmark V', 'Landmark Sc']);
	});
	it('selects the landmark pressed and moves that one, wherever the pointer is let go within its room', () => {
		adjust();
		const h = handles()[1];
		ptr(h, 'pointerdown', 600);
		ptr(h, 'pointermove', 650);
		expect(h.querySelector('.drag-time')).not.toBeNull();
		ptr(h, 'pointerup', 650);
		expect(log.selected).toEqual([12000]);
		expect(log.moved).toEqual([[2, 13000]]);
	});
	it('keeps the landmark in its room, and does nothing for a press let go where it was', () => {
		adjust();
		const h = handles()[0];
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointermove', 900);
		ptr(h, 'pointerup', 900);
		expect(log.moved).toEqual([[1, 7000]]);
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointerup', 200);
		expect(log.moved).toEqual([[1, 7000]]);
	});
	it('nudges the focused handle with the arrows, 1 ms and 10 ms with Shift', () => {
		adjust();
		const h = handles()[0];
		h.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }));
		h.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft', shiftKey: true, bubbles: true, cancelable: true }));
		expect(log.moved).toEqual([[1, 4016], [1, 3840]]);
	});
	it('reports a double-click on a handle, or on the landmark, instead of zooming', () => {
		const zoomed: number[] = [];
		adjust({ onZoom: (s: number) => zoomed.push(s) });
		handles()[0].dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
		const canvas = document.querySelector('canvas')!;
		vi.spyOn(canvas, 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, right: 800, bottom: 40, width: 800, height: 40, x: 0, y: 0, toJSON() {} });
		canvas.dispatchEvent(new MouseEvent('dblclick', { bubbles: true, clientX: 601 }));
		expect(log.doubled).toEqual([4000, 12000]);
		expect(zoomed).toEqual([]);
	});
	it('opens the properties with Enter on a focused handle, selecting that landmark first', () => {
		adjust();
		handles()[1].dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
		expect(log.selected).toEqual([12000]);
		expect(log.doubled).toEqual([12000]);
	});
	it('snaps to where the cursor was when the handle was pressed, not to the landmark that the press then seeks to', () => {
		// the page's onSelect seeks to the landmark: the cursor prop follows it, as it does on the page
		const props = $state({ name: 'LM', points, timeline: view, width: 800, editState: 'editing' as const, handles: hs, cursorSample: 4100 as number | null, onSelect: (s: number) => void (props.cursorSample = s), onPointMoveAt: (i: number, s: number) => void log.moved.push([i, s]) });
		log.moved = [];
		mounted.push(mount(PointLane, { target: document.body, props }));
		flushSync();
		vi.spyOn(document.querySelector<HTMLElement>('.track')!, 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, right: 800, bottom: 40, width: 800, height: 40, x: 0, y: 0, toJSON() {} });
		const h = handles()[0];
		ptr(h, 'pointerdown', 200); // 4000 samples; the cursor was at 4100
		ptr(h, 'pointermove', 204); // 4080: within 6 px of where the cursor was
		ptr(h, 'pointerup', 204);
		expect(log.moved).toEqual([[1, 4100]]);
	});
	it('does not move a handle that is locked', () => {
		adjust({ dragLocked: true });
		const h = handles()[0];
		ptr(h, 'pointerdown', 200);
		ptr(h, 'pointermove', 250);
		ptr(h, 'pointerup', 250);
		h.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }));
		expect(log.moved).toEqual([]);
	});
});

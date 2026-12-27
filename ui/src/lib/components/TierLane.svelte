<script lang="ts">
	import SideShade from './SideShade.svelte';
	import { onDestroy, untrack } from 'svelte';
	import { sampleToX, spanToWidth, xToSample, type TimelineState } from '../timeline/timeline';
	import StepButtons from './StepButtons.svelte';
	import { visibleBox } from '../tiers/visible';
	import { placeLabel, type Placement } from '../tiers/hoverplace';
	import { formatDuration, type DurationUnit } from '../tiers/duration';
	import { intervalLabelProblem } from '../tiers/edits';
	import { emptyName } from '../tiers/empty';
	import { dragSample, nudgeSample, type Room } from '../tiers/bounds';

	/**
	 * An annotation tier.
	 *
	 * The point of this component is what it does NOT do: it never computes
	 * `(start / duration) * 100`. Every interval's position and width come
	 * from the same timeline the waveform uses, which is the only reason the
	 * two stay aligned through zoom and scroll (W6).
	 *
	 * Intervals carry `start_sample`/`end_sample` and a stable `id` (W8). The
	 * id is not decoration: annotations created without one are permanently
	 * unmergeable, because nothing can tell a moved boundary from a different
	 * annotation that happens to be nearby.
	 */
	export interface Interval {
		id: string;
		start_sample: number;
		end_sample: number;
		label: string;
		/** The label differs from the file's: marked, until it is saved. */
		edited?: boolean;
		/**
		 * An interval with no label, drawn only in the lane being edited so it can be named, deleted or have its
		 * boundaries moved: the word for what it is ("silence", "unlabeled"; the schema's `empty_means`).
		 */
		empty?: string;
	}

	/**
	 * A boundary between two intervals of this tier, which can be moved: where it is, and how far each way it
	 * may go. Every boundary is listed, those beside an empty interval included (a word and the silence after
	 * it), because the empty ones are not drawn and so have no edge of their own to take hold of.
	 */
	export interface Boundary {
		id: string;
		/** Its number in the tier: the end of interval `bound`, the start of the next. */
		bound: number;
		sample: number;
		/** The room it has: one sample short of each neighbour (tiers/bounds.ts). */
		lo: number;
		hi: number;
		/** Moved from the file's place and not yet saved. */
		moved?: boolean;
		/** Being carried along by a boundary dragged in another lane (the page sets it, and `sample`). */
		linked?: boolean;
		/** A tab stop: the boundaries of the selected interval, so the keyboard can reach them. */
		reachable?: boolean;
		/** Drawn, not handled: a boundary of a lane that is not the one being edited (moved, or going along). */
		passive?: boolean;
		/** What it divides, for a screen reader: "words 2 and 3". */
		label: string;
	}

	// Unique to this instance: with several views on the page, a fixed id would be on the page twice.
	const uid = $props.id();
	let {
		name,
		intervals = [],
		timeline,
		cursorSample = null,
		endSample = null,
		height = 36,
		gutter = '7rem',
		readout = null,
		flushTop = false,
		flushBottom = false,
		active = false,
		canStepBack = true,
		canStepForward = true,
		onStep = (_direction: number) => {},
		onSelect = (_interval: Interval) => {},
		onInsertAt = null,
		onInsertSpan = null,
		onDeleteClick = null,
		onBoundaryOpen = null,
		sides = null,
		runIds = null,
		onRange = null,
		onExtend = null,
		onBoundaryClick = null,
		boundaries = [],
		locked = false,
		editState = 'off',
		onChooseEdit = () => {},
		chosen = false,
		durationUnit = 'auto',
		onChoose = null,
		onMenu = null,
		onBoundaryMove = (_boundary: Boundary, _sample: number, _alone: boolean) => {},
		onBoundaryDrag = (_boundary: Boundary | null, _sample: number, _alone: boolean) => {},
		roomFor = (b: Boundary): Room => b,
		editingId = null,
		hotSample = null,
		onEdit = (_interval: Interval) => {},
		onContext = null,
		onEditCommit = (_interval: Interval, _text: string) => {},
		onEditCancel = () => {},
		onEditKeep = () => {},
		onEditUnshown = () => {}
	}: {
		name: string;
		intervals?: Interval[];
		timeline: TimelineState;
		cursorSample?: number | null;
		/** The end of the interval just selected, drawn as a thin line (tiers/endmark.ts); null draws none. */
		endSample?: number | null;
		height?: number;
		gutter?: string;
		/** What this lane reads at the cursor, e.g. "-38 dB". Supplied by the
		 *  owner rather than taken from the interval under the cursor, because
		 *  a lane may draw a decimated view of the data while the readout must
		 *  answer for the instant. */
		readout?: string | null;
		/** Stacked flush against the lane above or below: no rounded corner
		 *  between them and one shared border, so a group of tiers reads as
		 *  one block rather than as separate panels. */
		flushTop?: boolean;
		flushBottom?: boolean;
		/** The tier the keyboard steps. Marked, because with ten lanes on
		 *  screen "which one does < move" cannot be guessed. */
		active?: boolean;
		canStepBack?: boolean;
		canStepForward?: boolean;
		onStep?: (direction: number) => void;
		onSelect?: (interval: Interval) => void;
		/** The Insert tool is on in this lane (design 18): a click on an interval cuts it at the pointer, instead of selecting it, and a double-click does nothing more. */
		onInsertAt?: ((sample: number) => void) | null;
		/** The Insert tool: a drag across the lane made this span (its two samples, in the order they were pressed and released). */
		onInsertSpan?: ((from: number, to: number) => void) | null;
		/** The Delete tool is on in this lane: a click on an interval asks to delete it (after selecting it), and a double-click does nothing more. */
		onDeleteClick?: ((interval: Interval) => void) | null;
		/** The two sides of the boundary whose popup is open in this lane: the one being named lit, the other hatched (design 22 step 4). */
		sides?: { lit: [number, number]; dim: [number, number] } | null;
		/** A double or right click on a boundary; true when it was taken (false: there is none there, and the label is opened instead). */
		onBoundaryOpen?: ((boundary: { sample: number }) => boolean | void) | null;
		/** The labels of a run (design 18, T5): marked as selected, with the one that is the selection. */
		runIds?: string[] | null;
		/** The Select tool is on in this lane: a drag across it takes the labels it crosses, from one sample to the other. */
		onRange?: ((from: number, to: number) => void) | null;
		/** The Select tool is on in this lane: a Shift+click takes the run to this label. */
		onExtend?: ((interval: Interval) => void) | null;
		/** The Delete tool is on in this lane: a click on a boundary asks about it, and a boundary is not dragged or nudged. */
		onBoundaryClick?: ((boundary: Boundary) => void) | null;
		/** The tier's boundaries that can be moved, by dragging or with the arrow keys (tiers/bounds.ts). */
		boundaries?: Boundary[];
		/** Nothing is moved or edited now: a save is under way. */
		locked?: boolean;
		/** The reader put a boundary at `sample`. The owner applies it; the lane keeps what it is given. */
		onBoundaryMove?: (boundary: Boundary, sample: number, alone: boolean) => void;
		/**
		 * 'off' in View mode; 'choose' in Edit mode for a lane that is not the one being edited (its name is a
		 * button that makes it so); 'editing' for the one lane whose labels and boundaries can be changed.
		 */
		editState?: 'off' | 'choose' | 'editing';
		onChooseEdit?: () => void;
		/** View mode: this is the lane chosen to look at (design 19): drawn like the lane being edited, in the lane-focus colour. */
		chosen?: boolean;
		/** The unit of the length in the hover label (design 19, §3.1). */
		durationUnit?: DurationUnit;
		/** View mode: a click on the lane's name chooses it, or, if it is chosen, none. null: the name is not a button (Edit mode). */
		onChoose?: (() => void) | null;
		/** Opens the lane's commands (design 13 §7), where the page says so (Edit mode): by the ⋮ button or a right click. */
		onMenu?: ((x: number, y: number) => void) | null;
		/** Where a drag is now, so the page can show what goes with it; null when it has ended or been given up. */
		onBoundaryDrag?: (boundary: Boundary | null, sample: number, alone: boolean) => void;
		/** How far the boundary may go. Its own room, unless others go with it and have less (tiers/links.ts). */
		roomFor?: (boundary: Boundary) => Room;
		/** The interval whose label is being typed over, if it is one of this lane's. */
		editingId?: string | null;
		/** Where the lane's label popup is pointing: a heavy line is drawn there, so the place named cannot be missed. */
		hotSample?: number | null;
		/** Enter or F2 on a focused label: the reader wants to type over it. */
		onEdit?: (interval: Interval) => void;
		/** A right click on an interval (anywhere in it): the page changes its label. Null: the click is left to the page. */
		onContext?: ((interval: Interval) => void) | null;
		/** Enter, or the field losing focus, with a label that is valid and different. */
		onEditCommit?: (interval: Interval, text: string) => void;
		/** Escape: what was typed is dropped, and with it an interval that was just cut. */
		onEditCancel?: () => void;
		/** The field was left with nothing to change (the same text, or nothing typed in an emptied one): the interval stays as it is. */
		onEditKeep?: () => void;
		/** The field could not be put over the interval (it is out of view), so nothing could be typed. */
		onEditUnshown?: () => void;
	} = $props();

	// The cursor, drawn as it is in the time lane: every lane on the shared
	// axis should show the same instant, and a tier without it is the one
	// place you cannot see where you are.
	let cursorX = $derived(cursorSample === null ? null : sampleToX(timeline, cursorSample));
	let endX = $derived(endSample === null ? null : sampleToX(timeline, endSample));
	let hotX = $derived(hotSample === null ? null : sampleToX(timeline, hotSample));

	// The label under the pointer, shown whole in a layer of its own: a label wider than its interval is
	// cut to the interval's box, and this is where the rest can be read. Not on a click: on hover and focus.
	// Only for a label that is cut (W145): one that can be read in its box needs nothing more, and a layer over the lane would hide
	// the cursor and the place being edited.
	type Box = { left: number; top: number; right: number; bottom: number };
	let hover = $state<{ id: string; text: string; anchor: Box; track: Box } | null>(null);
	// Read from the interval as it is NOW, by its id: a boundary moved or undone under a still pointer changes the length.
	let hoverDuration = $derived.by(() => {
		const id = hover?.id;
		const iv = id === undefined ? undefined : intervals.find((x) => x.id === id);
		return iv ? formatDuration(iv.end_sample - iv.start_sample, timeline.sampleRate, durationUnit) : '';
	});
	let tip = $state<HTMLDivElement | null>(null);
	// Two or three lines rather than one long one (W145): a long label wraps at about forty characters.
	const HOVER_WIDTH = '18rem';
	/**
	 * Whether the interval's label cannot all be read in the lane (W145): wider than its box, which clips it, or running past the
	 * lane's right edge, which clips an interval that goes on beyond it. Measured, not reckoned from the text; a part of a pixel of
	 * rounding is not a cut.
	 */
	function labelCut(button: HTMLElement): boolean {
		if (button.scrollWidth > button.clientWidth + 1) return true;
		const text = button.firstElementChild?.getBoundingClientRect();
		const track = button.closest('.track')?.getBoundingClientRect();
		return !!text && !!track && text.right > track.right + 1;
	}
	let placed = $state<Placement | null>(null);

	// True when the label is shown (false when it fits, and nothing is).
	function showLabel(iv: Interval, button: HTMLElement): boolean {
		if (!labelCut(button)) return false;
		const b = button.getBoundingClientRect();
		const lane = button.closest('.track')?.getBoundingClientRect() ?? b;
		// the part of the interval that is in the lane: one wider than the lane is cut to it
		hover = {
			text: iv.empty !== undefined ? emptyName(iv.empty) : iv.label,
			id: iv.id,
			anchor: { left: Math.max(b.left, lane.left), right: Math.min(b.right, lane.right), top: b.top, bottom: b.bottom },
			track: { left: lane.left, right: lane.right, top: lane.top, bottom: lane.bottom }
		};
		return true;
	}

	// The label belongs to the pointer and to keyboard focus separately: it stays while either is on
	// an interval, and shows the pointer's interval when both are.
	let pointerOn: { iv: Interval; el: HTMLElement } | null = null;
	let focusOn: { iv: Interval; el: HTMLElement } | null = null;

	// The pointer's interval first; if its label is not cut, the focused one's (W145: one that fits must not hide one that is cut).
	// Each is read as it is now, by its id: a label renamed under a still pointer is measured again. Untracked, wherever it is
	// called from: it writes `hover`, and an effect that called it would otherwise depend on what it writes, and loop (a Copilot review finding, W145).
	function refreshLabel() {
		untrack(() => {
			hover = null;
			for (const t of [pointerOn, focusOn]) {
				const iv = t && intervals.find((x) => x.id === t.iv.id);
				if (t && iv && t.el.isConnected && showLabel(iv, t.el)) return;
			}
		});
	}
	// A label renamed, an interval moved or cut: what is under the pointer or the focus may now fit, or now be cut.
	$effect(() => {
		void intervals;
		refreshLabel();
	});

	function pointerEnter(iv: Interval, el: HTMLElement) {
		pointerOn = { iv, el };
		refreshLabel();
	}
	function pointerLeave() {
		pointerOn = null;
		refreshLabel();
	}
	function focusEnter(iv: Interval, el: HTMLElement) {
		focusOn = { iv, el };
		refreshLabel();
	}
	function focusLeave() {
		focusOn = null;
		refreshLabel();
	}

	// The tier stack and the page scroll on their own: an interval moves from a still pointer without
	// the timeline changing. The pointer's interval is then unknown; the focused one is placed again.
	function onAnyScroll() {
		pointerOn = null;
		refreshLabel();
		// A field typed in is fixed to the window too: it follows its interval.
		if (editingId !== null) measureEditor();
	}

	// Measured once it is in the document, then placed: it needs its own size to be centred and kept in the window.
	$effect(() => {
		if (!hover || !tip) {
			placed = null;
			return;
		}
		const r = tip.getBoundingClientRect();
		placed = placeLabel(hover.anchor, hover.track, { width: r.width, height: r.height }, { width: window.innerWidth, height: window.innerHeight });
	});

	// Zooming or scrolling moves the intervals from under a pointer that has not moved: the label would
	// name one that is no longer there.
	$effect(() => {
		void [timeline.viewStartSample, timeline.samplesPerPixel];
		pointerOn = null;
		refreshLabel();
	});

	// Typing over a label. The field is a layer of its own over the interval's lane, like the hover label,
	// so it can be wider than a narrow interval; the interval stays where it is underneath.
	let trackEl = $state<HTMLDivElement | null>(null);
	let field = $state<HTMLInputElement | null>(null);
	let draft = $state('');
	let problem = $state<string | null>(null);
	let editBox = $state<{ left: number; top: number; width: number; height: number } | null>(null);
	let finished = false;
	let editing = $derived(editingId === null ? null : (intervals.find((iv) => iv.id === editingId) ?? null));

	function measureEditor(): boolean {
		if (!trackEl || !editing) return false;
		const button = [...trackEl.querySelectorAll<HTMLElement>('button.interval')].find((b) => b.dataset.id === editing.id);
		if (!button) return false;
		const b = button.getBoundingClientRect();
		const t = trackEl.getBoundingClientRect();
		// Off to the right of the lane (drawn, but past its edge): nothing visible to type over.
		if (t.width > 0 && (b.left >= t.right || b.right <= t.left)) return false;
		const width = Math.min(Math.max(b.width, 200), t.width);
		const visible = { left: Math.max(b.left, t.left), right: Math.min(b.right, t.right), top: t.top, bottom: t.bottom };
		const at = placeLabel(visible, { left: t.left, right: t.right, top: t.top, bottom: t.bottom }, { width, height: t.height }, {
			width: window.innerWidth,
			height: window.innerHeight
		});
		editBox = { left: at.left, top: at.top, width, height: t.height };
		return true;
	}

	// Starting: the label as it is, selected, in the field.
	$effect(() => {
		const id = editingId;
		if (id === null) {
			editBox = null;
			return;
		}
		if (!editing) {
			editBox = null; // another lane's interval
			return;
		}
		hover = null;
		finished = false;
		problem = null;
		draft = editing.label;
		if (!measureEditor()) {
			onEditUnshown(); // not in view: there is nothing to type over
			return;
		}
		queueMicrotask(() => {
			field?.focus();
			field?.select();
		});
	});

	// Zooming or scrolling while typing: the field follows its interval.
	$effect(() => {
		void [timeline.viewStartSample, timeline.samplesPerPixel];
		if (editingId !== null) measureEditor();
	});

	function finish(commit: boolean) {
		if (finished || !editing) return;
		if (!commit) {
			finished = true;
			onEditCancel();
			return;
		}
		const text = draft.trim();
		if (text === editing.label) {
			finished = true;
			onEditKeep();
			return;
		}
		const why = intervalLabelProblem(text);
		if (why) {
			problem = why;
			return;
		}
		finished = true;
		onEditCommit(editing, text);
	}

	function editKey(event: KeyboardEvent) {
		if (event.key === 'Enter') {
			event.preventDefault();
			finish(true);
		} else if (event.key === 'Escape') {
			event.preventDefault();
			event.stopPropagation();
			finish(false);
		}
	}

	function editBlur() {
		// Leaving the field keeps what was typed if it is a good label, and drops it if it is not. Nothing typed is
		// not a label to keep: making a stretch unlabeled takes Enter, never just clicking away.
		if (problem || draft.trim() === '' || intervalLabelProblem(draft.trim())) {
			if (finished || !editing) return;
			finished = true;
			onEditKeep();
		} else finish(true);
	}

	// Moving a boundary. A handle sits on each boundary in view; dragging it shows where it would go and the
	// time, and the move is made on release, so a half-made drag changes nothing. The arrow keys nudge a
	// handle that has the focus: 1 ms, 10 ms with Shift.
	let trackW = $state(0);
	// With Ctrl (Cmd) held the boundary goes alone: the boundaries of other lanes at the same instant stay put.
	const aloneKey = (e: { ctrlKey: boolean; metaKey: boolean }) => e.ctrlKey || e.metaKey;
	let drag = $state<{ bd: Boundary; sample: number; room: Room; alone: boolean; snap: number | null } | null>(null);
	function setDrag(next: { bd: Boundary; sample: number; room: Room; alone: boolean; snap: number | null } | null) {
		drag = next;
		if (next) onBoundaryDrag(next.bd, next.sample, next.alone);
		else onBoundaryDrag(null, 0, false);
	}
	/** The room a boundary has: its own when it goes alone, else the whole group's. */
	const roomWith = (bd: Boundary, alone: boolean): Room => (alone ? bd : roomFor(bd));

	let handles = $derived(
		trackW === 0
			? boundaries
			: boundaries.filter((b) => {
					const x = sampleToX(timeline, b.sample);
					return x >= -8 && x <= trackW + 8;
				})
	);

	// A drag whose handle is gone (the mode was left, the lane is no longer the edited one) is over.
	$effect(() => {
		const d = drag;
		if (d && !boundaries.some((b) => b.id === d.bd.id && !b.passive)) setDrag(null);
	});

	function pressBoundary(event: PointerEvent, bd: Boundary) {
		if (onBoundaryClick) return; // the Delete tool: a boundary is clicked, not taken hold of
		if (event.button !== 0 || locked || editingId !== null) return;
		event.preventDefault();
		event.stopPropagation();
		const el = event.currentTarget as HTMLElement;
		try {
			el.setPointerCapture?.(event.pointerId); // so the drag goes on outside the handle; not every pointer can
		} catch {
			/* the move events then come from where the pointer is */
		}
		el.focus();
		hover = null;
		pointerOn = null;
		const alone = aloneKey(event);
		// It snaps to where the cursor was when the handle was taken: the cursor then goes with the boundary.
		setDrag({ bd, sample: bd.sample, room: roomWith(bd, alone), alone, snap: cursorSample });
	}

	function dragBoundary(event: PointerEvent) {
		if (!drag || !trackEl) return;
		const left = trackEl.getBoundingClientRect().left;
		const alone = aloneKey(event);
		const room = roomWith(drag.bd, alone);
		setDrag({ ...drag, alone, room, sample: dragSample(timeline, event.clientX - left, drag.snap, room) });
	}

	function releaseBoundary(event: PointerEvent) {
		if (!drag) return;
		const d = drag;
		setDrag(null);
		// The key as it is on release decides; the preview followed it as it changed.
		const alone = aloneKey(event);
		// The sample was found with the room as of the last move; the key may have changed since, so keep it in this one.
		const room = roomWith(d.bd, alone);
		const sample = Math.min(Math.max(d.sample, room.lo), room.hi);
		if (sample !== d.bd.sample) onBoundaryMove(d.bd, sample, alone);
	}

	function boundaryKey(event: KeyboardEvent, bd: Boundary) {
		if (event.key === 'Escape') {
			if (drag) {
				setDrag(null);
				event.preventDefault();
			}
			(event.currentTarget as HTMLElement).blur();
			return;
		}
		if (onBoundaryClick) {
			// the Delete tool: Enter or Space on a focused boundary asks, as a click does; the arrows do not move it
			if (event.key === 'Enter' || event.key === ' ') {
				event.preventDefault();
				event.stopPropagation();
				onBoundaryClick(bd);
			}
			return;
		}
		if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
		// These keys move the page's cursor and view; on a boundary they move the boundary.
		event.preventDefault();
		event.stopPropagation();
		if (locked) return;
		const ms = (event.shiftKey ? 10 : 1) * (event.key === 'ArrowLeft' ? -1 : 1);
		const alone = aloneKey(event);
		const sample = nudgeSample(bd.sample, ms, timeline.sampleRate, roomWith(bd, alone));
		if (sample !== bd.sample) onBoundaryMove(bd, sample, alone);
	}

	// Insert tool: the click cuts where the pointer is. The second click of a double-click is not another cut.
	// A click that is not a pointer's (Enter or Space on the focused interval: detail 0, no place) selects, as without the tool. The
	// interval clicked is the selected one first, so that Cut, Delete and Merge act on what was last clicked, whether or not the cut is made.
	// A drag across the lane makes an interval of the span (Insert); the click that ends it is not a cut.
	let pressedAt: number | null = null;
	let draggedAway = false;
	let pressedFor: 'span' | 'range' = 'span'; // what the press was for, whatever the tool is when it is let go
	let draggedTimer: ReturnType<typeof setTimeout> | undefined;
	function pressLane(e: PointerEvent) {
		pressedAt = null;
		if (!(onInsertSpan || onRange) || !trackEl || e.button !== 0) return;
		// a boundary is taken hold of, a label being typed is the field's, and step buttons are buttons
		if ((e.target as Element).closest('.boundary, .editor, input, textarea, .steps')) return;
		pressedAt = e.clientX;
		draggedAway = false; // a new press: what the last drag left to swallow is not for this click
		pressedFor = onInsertSpan ? 'span' : 'range';
		// The release is looked for on the window: a drag that ends below the lane, above it or off the side is still a drag, and
		// makes its interval up to where the pointer left (the lane's edge, if that is beyond it).
		window.addEventListener('pointerup', releaseLane);
		window.addEventListener('pointercancel', cancelLane);
	}
	function stopLooking() {
		window.removeEventListener('pointerup', releaseLane);
		window.removeEventListener('pointercancel', cancelLane);
	}
	function cancelLane() {
		pressedAt = null;
		stopLooking();
	}
	function releaseLane(e: PointerEvent) {
		stopLooking();
		const x0 = pressedAt;
		pressedAt = null;
		const make = pressedFor === 'span' ? onInsertSpan : onRange;
		if (x0 === null || !make || !trackEl || Math.abs(e.clientX - x0) <= 4) return;
		draggedAway = true;
		clearTimeout(draggedTimer);
		draggedTimer = setTimeout(() => (draggedAway = false), 50);
		const r = trackEl.getBoundingClientRect();
		const at = (x: number) => Math.min(timeline.totalSamples, Math.max(0, xToSample(timeline, x - r.left)));
		make(at(x0), at(e.clientX));
	}
	onDestroy(cancelLane);

	// Select tool: a click selects; with Shift it takes the run to this label; the click that ends a drag across the lane selects nothing more.
	function selectClick(e: MouseEvent, iv: Interval, box: { clippedLeft: boolean }) {
		if (draggedAway) {
			draggedAway = false;
			return;
		}
		if (e.shiftKey && e.detail !== 0 && onExtend) return onExtend(iv);
		// A click on a boundary is not a click on the label beside it: the cursor stays where it is (W154). A click that
		// is not a pointer's (Enter or Space) has no place and selects.
		if (e.detail !== 0 && boundaryAt(e, box) !== null) return;
		onSelect(iv);
	}

	function insertClick(e: MouseEvent, iv: Interval) {
		if (!trackEl || !onInsertAt) return;
		if (draggedAway) {
			draggedAway = false;
			return;
		}
		if (e.detail === 0) return onSelect(iv);
		if (e.detail > 1) return;
		onSelect(iv);
		onInsertAt(xToSample(timeline, e.clientX - trackEl.getBoundingClientRect().left));
	}

	// Delete tool: the interval clicked is the selected one, and asks. A click that is not a pointer's (detail 0) only selects. The click
	// count is not used otherwise: the question is modal, so the second click of a double-click lands on it and not here, and a quick click
	// on another interval after Cancel must ask, which a count (it does not reset when the target changes) would swallow.
	function deleteClick(e: MouseEvent, iv: Interval) {
		if (!onDeleteClick) return;
		if (e.detail === 0) return onSelect(iv);
		onSelect(iv);
		onDeleteClick(iv);
	}

	function isActive(iv: Interval): boolean {
		return (
			cursorSample !== null &&
			cursorSample >= iv.start_sample &&
			cursorSample < iv.end_sample
		);
	}

	// How near an edge of a label's box a double or right click must be to be on the boundary there (W150): a lane that is not being
	// edited has no handles, so the edge of the box is all there is to aim at; a handle, where there is one, takes the click first.
	const EDGE_PX = 4;

	/**
	 * The boundary a pointer is on: the edge of the label's box it is that near to, or null. An edge cut off by the view
	 * is not one, nor are the signal's own start and end, and a box too narrow to have a middle is all label.
	 */
	function boundaryAt(e: MouseEvent, box: { clippedLeft: boolean }): number | null {
		const el = e.currentTarget as HTMLElement;
		const r = el.getBoundingClientRect();
		const fromLeft = e.clientX - r.left;
		const fromRight = r.right - e.clientX;
		// inside the box only: an event with no place (a synthetic one, at 0) is on the label
		if (fromLeft < 0 || fromRight < 0 || Math.min(fromLeft, fromRight) > EDGE_PX || r.width <= 3 * EDGE_PX) return null;
		const iv = intervals.find((x) => x.id === el.dataset.id);
		if (!iv) return null;
		const edge = fromLeft <= fromRight ? (box.clippedLeft ? null : iv.start_sample) : iv.end_sample;
		return edge === null || edge <= 0 || edge >= timeline.totalSamples ? null : edge;
	}

	/**
	 * A double or right click on a label: on the boundary at either edge of its box when it is that near, else on the label. A box too
	 * narrow to have a middle is the label's, wherever it is clicked: zoom in to open its boundaries.
	 */
	function openAt(e: MouseEvent, iv: Interval, clippedLeft: boolean) {
		const edge = boundaryAt(e, { clippedLeft });
		if (edge !== null && onBoundaryOpen?.({ sample: edge }) === true) return;
		onContext?.(iv);
	}
</script>

<svelte:window onscrollcapture={onAnyScroll} onresize={onAnyScroll} />

<div
	class="tier"
	data-tier={name}
	class:active
	class:editing={editState === 'editing'}
	class:chosen={chosen && editState === 'off'}
	class:flush-top={flushTop}
	class:flush-bottom={flushBottom}
	style="height: {height}px"
>
	<!-- Edit mode: the whole side column of another lane chooses it, not only its small name. The keyboard has the
	     name button inside; a click on a button here (the step arrows) is theirs. -->
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div
		class="name"
		class:choosable={editState === 'choose'}
		style="flex-basis: {gutter}"
		oncontextmenu={(e) => {
			if (!onMenu) return;
			e.preventDefault();
			onMenu(e.clientX, e.clientY);
		}}
		onclick={(e) => {
			if (editState === 'choose' && !(e.target as Element).closest('button')) onChooseEdit();
		}}
	>
		{#if editState === 'choose'}
			<button type="button" class="tier-name choose" title="Edit this lane" onclick={onChooseEdit}>{name}</button>
		{:else if editState === 'editing'}
			<span class="tier-name"><span aria-hidden="true">✎ </span>{name}<span class="sr-only"> (being edited)</span></span>
		{:else if onChoose}
			<button type="button" class="tier-name choose view-choose" aria-pressed={chosen} title={chosen ? 'Stop looking at this lane' : 'Look at this lane: its boundaries show over the signal'} onclick={onChoose}>{name}</button>
		{:else}
			<span class="tier-name">{name}</span>
		{/if}
		{#if onMenu}
			<button
				type="button"
				class="lane-menu"
				aria-label="Commands for the lane {name}"
				aria-haspopup="menu"
				title="Lane commands: add, properties, move, delete"
				onclick={(e) => {
					const r = e.currentTarget.getBoundingClientRect();
					onMenu(r.left, r.bottom);
				}}>⋮</button
			>
		{/if}
		<StepButtons
			{onStep}
			canBack={canStepBack}
			canForward={canStepForward}
			label="{name} interval"
		/>
		<span class="tier-value">{readout ?? '—'}</span>
	</div>
	<!-- A drag across the lane (Insert) has its keyboard form in Enter at the cursor. -->
	<!-- svelte-ignore a11y_no_static_element_interactions -->
	<div class="track" class:sided={sides !== null} data-timeline bind:this={trackEl} bind:clientWidth={trackW} onpointerdown={pressLane}>
		{#each intervals as iv (iv.id)}
			<!-- Cut to the lane: one that ended before it began is not drawn, and one that began before it
			     starts at its left edge, so its label is there and no two boxes overlap (tiers/visible.ts). -->
			{@const box = visibleBox(
				sampleToX(timeline, iv.start_sample),
				spanToWidth(timeline, iv.start_sample, iv.end_sample)
			)}
			{#if box}
				<button
					class="interval"
					class:active={isActive(iv) || (runIds?.includes(iv.id) ?? false)}
					class:run={runIds?.includes(iv.id) ?? false}
					class:clipped={box.clippedLeft}
					class:edited={iv.edited}
					class:empty={iv.empty !== undefined}
					data-id={iv.id}
					style="left: {box.left}px; width: {box.width}px"
					onclick={(e) => (onInsertAt ? insertClick(e, iv) : onDeleteClick ? deleteClick(e, iv) : selectClick(e, iv, box))}
					ondblclick={(e) => !onInsertAt && !onDeleteClick && openAt(e, iv, box.clippedLeft)}
					oncontextmenu={(e) => {
						if (!onContext && !onBoundaryOpen) return;
						e.preventDefault();
						openAt(e, iv, box.clippedLeft);
					}}
					onmouseenter={(e) => pointerEnter(iv, e.currentTarget)}
					onmouseleave={pointerLeave}
					onfocus={(e) => focusEnter(iv, e.currentTarget)}
					onblur={focusLeave}
					onkeydown={(e) => {
						// Enter on a focused label would otherwise click it again; it means "edit this one".
						if (e.key === 'Enter' || e.key === 'F2') {
							e.preventDefault();
							e.stopPropagation();
							onEdit(iv);
						}
					}}
				>
					<span>{iv.empty !== undefined ? emptyName(iv.empty) : iv.label}</span>
				</button>
			{/if}
		{/each}
		{#if sides}
			<SideShade lit={sides.lit} dim={sides.dim} {timeline} width={trackW} />
		{/if}
		{#each handles as bd (bd.id)}
			{@const at = drag && drag.bd.id === bd.id ? drag.sample : bd.sample}
			{#if bd.passive}
				<div class="boundary passive" class:moved={bd.moved} class:linked={bd.linked} aria-hidden="true" style="left: {sampleToX(timeline, at)}px"></div>
			{:else}
			<div
				class="boundary"
				class:moved={bd.moved}
				class:linked={bd.linked}
				class:dragging={drag?.bd.id === bd.id}
				role="slider"
				aria-orientation="horizontal"
				aria-label="Boundary between {bd.label}"
				aria-valuemin={Math.round((bd.lo / timeline.sampleRate) * 1000)}
				aria-valuemax={Math.round((bd.hi / timeline.sampleRate) * 1000)}
				aria-valuenow={Math.round((at / timeline.sampleRate) * 1000)}
				aria-valuetext="{((at / timeline.sampleRate) * 1000).toFixed(0)} ms"
				tabindex={bd.reachable ? 0 : -1}
				style="left: {sampleToX(timeline, at)}px"
				onpointerdown={(e) => pressBoundary(e, bd)}
				onpointermove={dragBoundary}
				onpointerup={releaseBoundary}
				onpointercancel={() => setDrag(null)}
				onkeydown={(e) => boundaryKey(e, bd)}
				onclick={(e) => {
					e.stopPropagation();
					if (onBoundaryClick) onBoundaryClick(bd);
				}}
				ondblclick={(e) => {
					e.stopPropagation();
					if (!onBoundaryClick && !onInsertAt) onBoundaryOpen?.(bd); // not with Delete or Insert on: a double click is two clicks of the tool
				}}
				oncontextmenu={(e) => {
					if (!onBoundaryOpen) return;
					e.preventDefault();
					e.stopPropagation();
					onBoundaryOpen(bd);
				}}
			>
				{#if drag?.bd.id === bd.id}
					<span class="drag-time">{((at / timeline.sampleRate) * 1000).toFixed(0)} ms</span>
				{/if}
			</div>
			{/if}
		{/each}
		{#if editing && editBox}
			<div class="editor" style="left: {editBox.left}px; top: {editBox.top}px; width: {editBox.width}px; height: {editBox.height}px">
				<input
					bind:this={field}
					bind:value={draft}
					type="text"
					class="label-field"
					autocomplete="off"
					spellcheck="false"
					aria-label="Label of the interval in {name}"
					aria-invalid={problem ? 'true' : undefined}
					aria-describedby={problem ? `${uid}-problem` : undefined}
					oninput={() => (problem = null)}
					onkeydown={editKey}
					onblur={editBlur}
				/>
				{#if problem}<span id="{uid}-problem" class="problem" role="alert">{problem}</span>{/if}
			</div>
		{/if}
		{#if hover && !editing}
			<div
				bind:this={tip}
				class="hover-label"
				role="tooltip"
				style="left: {placed?.left ?? 0}px; top: {placed?.top ?? 0}px; max-width: min({HOVER_WIDTH}, {hover.track.right - hover.track.left}px); visibility: {placed ? 'visible' : 'hidden'}"
			>
				<span class="hover-text">{hover.text}</span>{#if hoverDuration},&nbsp;<span class="hover-duration">length: {hoverDuration}</span>{/if}
			</div>
		{/if}
		{#if cursorX !== null}
			<div class="cursor" style="left: {cursorX}px"></div>
		{/if}
		{#if hotX !== null}
			<div class="hot-mark" style="left: {hotX}px"></div>
		{/if}
		{#if endX !== null}
			<div class="end-cursor" style="left: {endX}px"></div>
		{/if}
	</div>
</div>

<style>
	.tier {
		display: flex;
		align-items: stretch;
		border: 1px solid var(--border);
		border-radius: 6px;
		overflow: hidden;
		background: var(--surface);
	}
	.lane-menu {
		padding: 0 0.3rem;
		border: 1px solid transparent;
		border-radius: 4px;
		background: transparent;
		color: var(--muted);
		font: inherit;
		line-height: 1;
		cursor: pointer;
	}
	.lane-menu:hover,
	.lane-menu:focus-visible {
		border-color: var(--border);
		color: var(--text);
	}
	.name {
		/* Containment: this lane positions its intervals absolutely, and an
		   unpositioned gutter would let a stray one lay itself out against the
		   page instead of the lane. */
		position: relative;
		flex-grow: 0;
		flex-shrink: 0;
		display: flex;
		align-items: baseline;
		gap: 0.35rem;
		padding: 0 0.75rem;
		border-right: 1px solid var(--border);
		background: var(--surface-sunken);
		overflow: hidden;
	}
	/* An OUTLINE, not a border colour. Stacked lanes drop their top border so
	   two neighbours do not draw a double rule between them - and a border
	   that is not there cannot be recoloured, so the active lane was missing
	   its top edge. An outline is drawn on all four sides regardless, sits
	   inside the element with a negative offset, and takes up no space, so
	   marking a lane active never nudges the stack by a pixel. */
	.tier.active {
		outline: 1px solid var(--accent);
		outline-offset: -1px;
		/* Above its neighbours, or the lane below paints over the bottom
		   edge of the outline where the two meet. */
		position: relative;
		z-index: 1;
	}
	/* The lane chosen to look at in View mode: the shape of the lane being edited, in its own colour (not the edit colour). */
	.tier.chosen {
		outline: 2px solid var(--lane-focus);
		outline-offset: -2px;
		position: relative;
		z-index: 2;
	}
	.tier.chosen .tier-name {
		color: var(--lane-focus);
		font-weight: 700;
	}
	.tier button.tier-name.view-choose:hover,
	.tier button.tier-name.view-choose:focus-visible {
		color: var(--lane-focus);
	}
	/* The one lane being edited: a heavier outline in the edit colour, which is the colour of what has been
	   changed, and its name in the same. Not the accent: that marks the lane stepping goes along. */
	.tier.editing {
		outline: 2px solid var(--edited);
		outline-offset: -2px;
		position: relative;
		z-index: 2;
	}
	.tier.editing .tier-name {
		color: var(--edited);
		font-weight: 700;
	}
	button.tier-name.choose {
		background: none;
		border: 0;
		padding: 0;
		font: inherit;
		font-size: 0.7rem;
		letter-spacing: 0.06em;
		text-transform: uppercase;
		cursor: pointer;
		text-decoration: underline dotted;
		text-underline-offset: 3px;
	}
	button.tier-name.choose:hover,
	button.tier-name.choose:focus-visible {
		color: var(--edited);
	}
	.name.choosable {
		cursor: pointer;
	}
	.name.choosable:hover {
		background: var(--surface-hover);
	}
	.sr-only {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
	}
	.boundary.passive {
		pointer-events: none;
	}
	.tier-name {
		flex: 0 1 auto;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		color: var(--muted);
		font-size: 0.7rem;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}
	.tier-value {
		margin-left: auto;
		color: var(--text);
		font-size: 0.74rem;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.track {
		position: relative;
		flex: 1;
		min-width: 0;
		overflow: hidden;
	}
	.interval {
		position: absolute;
		top: 0;
		bottom: 0;
		display: flex;
		align-items: center;
		padding: 0 0.4rem;
		border: 0;
		border-left: 1px solid var(--border);
		background: transparent;
		color: var(--muted);
		font: inherit;
		font-family: var(--font-annotation);
		font-size: 0.82rem;
		font-variant-numeric: tabular-nums;
		cursor: pointer;
		overflow: hidden;
		white-space: nowrap;
	}
	/* The hover label: the theme turned over (a dark label on a light page and the reverse), in the annotation
	   face the labels are set in. It lies over its own lane (tiers/hoverplace.ts), fixed to the window so the
	   lane's clipping does not cut it; its max-width, set inline, is the lane's track. */
	.hover-label {
		position: fixed;
		z-index: 1000;
		box-sizing: border-box;
		/* its own width up to the cap, wherever it stands: measured to be placed, it must not be squeezed by the window's edge first */
		width: max-content;
		max-width: min(36rem, 100vw);
		padding: 0.15rem 0.6rem;
		border-radius: 5px;
		background: var(--hover-bg);
		color: var(--hover-fg);
		font-family: var(--font-annotation);
		font-size: 0.95rem;
		line-height: 1.3;
		white-space: pre-wrap;
		overflow-wrap: anywhere;
		box-shadow: 0 2px 8px rgb(0 0 0 / 0.3);
		pointer-events: none;
	}
	/* The length, set apart from the label and quieter. */
	.hover-duration {
		margin-left: 0.3em;
		opacity: 0.75;
		font-size: 0.8em;
		font-variant-numeric: tabular-nums;
	}
	/* Its own left boundary is off screen: no rule at the lane's edge to look like a boundary. */
	.interval.clipped {
		border-left-color: transparent;
	}
	/* Above the intervals and ignoring the pointer, so a click still lands on
	   the interval underneath rather than on the cursor. */
	.cursor {
		position: absolute;
		top: 0;
		bottom: 0;
		width: 1px;
		background: var(--wave-cursor);
		pointer-events: none;
	}
	/* Where the label popup points: wider than the cursor, in the colour of the lane being edited, with a halo */
	.hot-mark {
		position: absolute;
		top: 0;
		bottom: 0;
		width: 3px;
		margin-left: -1px;
		background: var(--edited);
		box-shadow: 0 0 0 3px color-mix(in srgb, var(--edited) 28%, transparent);
		pointer-events: none;
	}
	/* The end of the interval just selected: its own colour, not a second cursor. */
	.end-cursor {
		position: absolute;
		top: 0;
		bottom: 0;
		width: 1px;
		background: var(--interval-end);
		pointer-events: none;
	}
	.tier.flush-top {
		border-top: 0;
		border-top-left-radius: 0;
		border-top-right-radius: 0;
	}
	.tier.flush-bottom {
		border-bottom-left-radius: 0;
		border-bottom-right-radius: 0;
	}
	.interval:hover {
		background: var(--surface-hover);
	}
	.interval.active {
		background: var(--accent-soft);
		color: var(--accent-text);
	}
	/* While the two sides of a boundary are lit and hatched, the selected label's own fill would make its side look lit too. */
	.sided .interval.active {
		background: transparent;
		color: inherit;
	}
	/* A run of labels: each is selected, and a bar along the top says so as well as the colour does. */
	.interval.run {
		box-shadow: inset 0 3px 0 var(--accent-text);
	}
	/* An interval with no label, shown while editing so it can be taken hold of: a dashed outline and the word for what
	   it is, quieter than a label. */
	.interval.empty {
		border: 1px dashed var(--border);
		border-radius: 3px;
		color: var(--subtle);
		font-style: italic;
	}
	.interval.empty.active {
		color: var(--accent-text);
	}
	/* Changed and not yet saved: a bar along the bottom, in a colour nothing else uses. */
	.interval.edited {
		box-shadow: inset 0 -3px 0 var(--edited);
	}
	/* The handle on a boundary: a few pixels wide to take hold of, and a hairline where it is. */
	.boundary {
		position: absolute;
		top: 0;
		bottom: 0;
		width: 9px;
		margin-left: -4px;
		z-index: 2;
		cursor: col-resize;
		touch-action: none;
	}
	.boundary::after {
		content: '';
		position: absolute;
		top: 0;
		bottom: 0;
		left: 4px;
		width: 1px;
		background: transparent;
	}
	/* a finger: the handle takes hold 24 px wide (a transparent reach on each side), the hairline stays where it is */
	@media (pointer: coarse) {
		.boundary::before {
			content: '';
			position: absolute;
			top: 0;
			bottom: 0;
			left: -8px;
			right: -8px;
		}
	}
	.boundary:hover::after,
	.boundary:focus-visible::after,
	.boundary.dragging::after {
		background: var(--accent);
		width: 2px;
		left: 3px;
	}
	.boundary:focus-visible {
		outline: none;
	}
	.boundary.moved::after {
		background: var(--edited);
		width: 2px;
		left: 3px;
	}
	/* After .moved: a carried boundary that has been moved before is still shown as carried. */
	.boundary.linked::after {
		background: var(--accent);
		width: 2px;
		left: 3px;
		opacity: 0.7;
	}
	.drag-time {
		position: absolute;
		top: 2px;
		left: 12px;
		padding: 0 0.3rem;
		border-radius: 3px;
		background: var(--accent);
		color: var(--bg);
		font-family: var(--font-ui);
		font-size: 0.72rem;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
		pointer-events: none;
	}
	/* Typing over a label: over the lane, in the page's own colours, with the focus ring. */
	.editor {
		position: fixed;
		z-index: 1000;
		box-sizing: border-box;
	}
	.label-field {
		box-sizing: border-box;
		width: 100%;
		height: 100%;
		padding: 0 0.5rem;
		border: 2px solid var(--accent);
		border-radius: 4px;
		background: var(--surface);
		color: var(--text);
		font-family: var(--font-annotation);
		font-size: 0.95rem;
	}
	.label-field:focus-visible {
		outline: none;
	}
	.label-field[aria-invalid='true'] {
		border-color: var(--danger);
	}
	.problem {
		position: absolute;
		top: 100%;
		left: 0;
		margin-top: 2px;
		padding: 0.1rem 0.4rem;
		border-radius: 3px;
		background: var(--surface);
		border: 1px solid var(--danger);
		color: var(--danger);
		font-family: var(--font-ui);
		font-size: 0.78rem;
		white-space: nowrap;
	}
</style>

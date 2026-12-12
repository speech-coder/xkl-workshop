<script lang="ts">
	import { untrack } from 'svelte';
	import { canvasFont } from '../theme/fonts';
	import { sampleToX, type TimelineState } from '../timeline/timeline';
	import { marks, at, type TierPoint } from '../tiers/points';
	import { nudgeSample, type Room } from '../tiers/bounds';
	import { labelProblem } from '../tiers/edits';
	import StepButtons from './StepButtons.svelte';

	/** The landmark that is selected, with the room it may be moved in (tiers/landmarks.ts). */
	export interface PointSel extends Room {
		sample: number;
		text: string;
	}

	/**
	 * A point tier: annotations at an instant rather than over a span.
	 *
	 * Praat calls these TextTiers, and in this corpus they carry the
	 * Klatt/Stevens landmark alphabet — G, V, Nc, Nr — which is the layer this
	 * application exists to look at. They were parsed and counted and then
	 * thrown away, so the richest LaMIT level showed two of its ten tiers.
	 *
	 * Drawn as a tick, not as a box with two edges: a landmark marks an event,
	 * and giving it a width would invite reading a duration into it that
	 * nobody annotated.
	 *
	 * Canvas rather than DOM (W14). `VG Place` holds 195 marks in four
	 * seconds; 195 absolutely-positioned elements re-laid out on every cursor
	 * move is not a thing to ask of the layout engine.
	 *
	 * No $app, $env or store imports (W17).
	 */
	let {
		name,
		points = [],
		timeline,
		width,
		cursorSample = null,
		endSample = null,
		height = 30,
		gutter = '7rem',
		themeKey = '',
		flushTop = false,
		flushBottom = false,
		active = false,
		canStepBack = true,
		canStepForward = true,
		onStep = (_direction: number) => {},
		onSelect = (_sample: number, _detail?: number) => {},
		dragLocked = false,
		handles = null,
		onDouble = null,
		onPointMoveAt = (_index: number, _sample: number) => {},
		onZoom = (_sample: number) => {},
		editState = 'off',
		onChooseEdit = () => {},
		chosen = false,
		onChoose = null,
		onMenu = null,
		selection = null,
		editingLabel = false,
		hotSample = null,
		onPointMove = (_sample: number) => {},
		onPointDrag = (_sample: number | null) => {},
		onEditCommit = (_text: string) => {},
		onContext = null,
		onEditCancel = () => {},
		onEditKeep = () => {},
		onEditUnshown = () => {}
	}: {
		name: string;
		points?: TierPoint[];
		timeline: TimelineState;
		width: number;
		cursorSample?: number | null;
		/** The end of the interval just selected, drawn as a thin line (tiers/endmark.ts); null draws none. */
		endSample?: number | null;
		height?: number;
		gutter?: string;
		themeKey?: string;
		flushTop?: boolean;
		flushBottom?: boolean;
		active?: boolean;
		canStepBack?: boolean;
		canStepForward?: boolean;
		onStep?: (direction: number) => void;
		/**
		 * The Select tool (design 18): every landmark of the lane being edited has a handle, not only the selected one. Pressing one selects
		 * it (`onSelect`), dragging or nudging it asks the page to move that landmark (`onPointMoveAt`). Null: the selected landmark's alone.
		 */
		handles?: (PointSel & { index: number })[] | null;
		onPointMoveAt?: (index: number, sample: number) => void;
		/** A double-click on a landmark: the page opens it, as a right click does (not with Insert or Delete on). */
		onDouble?: ((sample: number) => void) | null;
		/** The selected landmark's handle is shown but cannot be dragged or nudged (the Delete tool: a landmark is clicked, not taken hold of). */
		dragLocked?: boolean;
		/** A click on a landmark; `detail` is the browser's click count. */
		onSelect?: (sample: number, detail?: number) => void;
		/** A double-click on a landmark when the page does not open it: nothing by default. */
		onZoom?: (sample: number) => void;
		/** 'off' in View mode; 'choose' in Edit mode for a lane that is not the one edited; 'editing' for the one that is. */
		editState?: 'off' | 'choose' | 'editing';
		onChooseEdit?: () => void;
		/** View mode: this is the lane chosen to look at (design 19): drawn like the lane being edited, in the lane-focus colour. */
		chosen?: boolean;
		/** View mode: a click on the lane's name chooses it, or, if it is chosen, none. null: the name is not a button (Edit mode). */
		onChoose?: (() => void) | null;
		/** Opens the lane's commands (design 13 §7), where the page says so (Edit mode): by the ⋮ button or a right click. */
		onMenu?: ((x: number, y: number) => void) | null;
		/** The selected landmark, for the lane being edited: it gets a handle to move it with. */
		selection?: PointSel | null;
		/** Its label is being typed over. */
		editingLabel?: boolean;
		/** Where the lane's label popup is pointing: a heavy line is drawn there, so the place named cannot be missed. */
		hotSample?: number | null;
		onPointMove?: (sample: number) => void;
		/** Where the landmark is while it is held, and null when it is let go or the drag is dropped. */
		onPointDrag?: (sample: number | null) => void;
		onEditCommit?: (text: string) => void;
		/** A right click on a landmark: the page changes its label. Away from one, or null: the click is left to the page. */
		onContext?: ((sample: number) => void) | null;
		/** Escape: the typing is dropped, and with it a landmark that was just added. */
		onEditCancel?: () => void;
		/** The field was left with nothing to change (the same text, or what cannot be a label): the landmark stays as it is. */
		onEditKeep?: () => void;
		/** The field could not be put over the lane (the landmark is out of view), so nothing could be typed. */
		onEditUnshown?: () => void;
	} = $props();

	let canvas = $state<HTMLCanvasElement | null>(null);

	// What the cursor is actually on, within a few pixels - never the nearest
	// mark at any distance, which would name a landmark half a second away.
	let readout = $derived(
		cursorSample === null ? null : (at(points, timeline, cursorSample)?.text ?? null)
	);

	$effect(() => {
		const el = canvas;
		if (!el || width <= 0) return;
		const t = timeline;
		const data = points;
		const cursor = cursorSample;
		const end = endSample;
		const hot = hotSample;
		void themeKey;

		const dpr = window.devicePixelRatio || 1;
		if (el.width !== Math.round(width * dpr) || el.height !== Math.round(height * dpr)) {
			el.width = Math.round(width * dpr);
			el.height = Math.round(height * dpr);
		}
		const g = el.getContext('2d');
		if (!g) return;
		g.setTransform(dpr, 0, 0, dpr, 0, 0);
		g.clearRect(0, 0, width, height);

		const style = getComputedStyle(el);
		const ink = style.getPropertyValue('--wave-progress').trim() || style.color;
		const muted = style.getPropertyValue('--muted').trim();
		const cursorColour = style.getPropertyValue('--wave-cursor').trim();
		const endColour = style.getPropertyValue('--interval-end').trim();
		const editedColour = style.getPropertyValue('--edited').trim();

		g.font = canvasFont(style, '10px', 'annotation');
		g.textBaseline = 'alphabetic';
		g.textAlign = 'left';

		// The canvas measures its own labels, which is the only honest source:
		// the module doing the thinning cannot know the font.
		const list = marks(data, t, width, (text) => g.measureText(text).width);

		const tickTop = 2;
		const tickBottom = height - 12;
		for (const m of list) {
			const x = Math.round(m.x) + 0.5;
			g.strokeStyle = m.edited && editedColour ? editedColour : ink;
			g.lineWidth = m.edited ? 2 : 1;
			g.beginPath();
			g.moveTo(x, tickTop);
			g.lineTo(x, tickBottom);
			g.stroke();
			if (m.labelled) {
				g.fillStyle = m.edited && editedColour ? editedColour : muted || ink;
				g.fillText(m.text, x + 2, height - 2);
			}
		}

		if (end !== null && endColour) {
			const x = Math.round(sampleToX(t, end)) + 0.5;
			if (x >= 0 && x <= width) {
				g.strokeStyle = endColour;
				g.lineWidth = 1;
				g.beginPath();
				g.moveTo(x, 0);
				g.lineTo(x, height);
				g.stroke();
			}
		}

		if (cursor !== null && cursorColour) {
			const x = Math.round(sampleToX(t, cursor)) + 0.5;
			g.strokeStyle = cursorColour;
			g.lineWidth = 1;
			g.beginPath();
			g.moveTo(x, 0);
			g.lineTo(x, height);
			g.stroke();
		}

		// where the label popup points: a halo, then the line itself, in the colour of the lane being edited
		if (hot !== null && editedColour) {
			const x = Math.round(sampleToX(t, hot)) + 0.5;
			g.globalAlpha = 0.28;
			g.strokeStyle = editedColour;
			g.lineWidth = 7;
			g.beginPath();
			g.moveTo(x, 0);
			g.lineTo(x, height);
			g.stroke();
			g.globalAlpha = 1;
			g.lineWidth = 3;
			g.beginPath();
			g.moveTo(x, 0);
			g.lineTo(x, height);
			g.stroke();
		}
	});

	/** The landmark under the pointer, within a few pixels, as the sample the annotator put it at. */
	function landmarkAt(event: MouseEvent & { currentTarget: HTMLCanvasElement }): number | null {
		const rect = event.currentTarget.getBoundingClientRect();
		const sample = Math.round(
			timeline.viewStartSample + (event.clientX - rect.left) * timeline.samplesPerPixel
		);
		const hit = at(points, timeline, sample);
		return hit ? Math.round(hit.t_s * timeline.sampleRate) : null;
	}

	function onClick(event: MouseEvent & { currentTarget: HTMLCanvasElement }) {
		// Snap to the landmark itself when one is near, so clicking a tick puts the cursor exactly
		// where the annotator put it rather than on whichever pixel was hit.
		//
		// The click must then STOP here. The stack's own handler (the page's onLaneClick) listens
		// further up and seeks to the pixel under the pointer; reached after this, it overwrote the
		// snap, so a click 3 px from a landmark landed 20 ms away from it. On empty space nothing is
		// hit, the click bubbles, and the stack's handler seeks to the pixel as it should.
		const sample = landmarkAt(event);
		if (sample === null) return;
		event.stopPropagation();
		onSelect(sample, event.detail);
	}

	function onDoubleClick(event: MouseEvent & { currentTarget: HTMLCanvasElement }) {
		const sample = landmarkAt(event);
		if (sample !== null) (onDouble ?? onZoom)(sample);
	}
	// Moving a landmark. The selected one has a handle (in the lane being edited): drag it, or press the arrow
	// keys on it, 1 ms and 10 ms with Shift. It shows where it would go and the move is made on release, as for
	// a boundary (TierLane.svelte); the room it may go in is the page's (tiers/landmarks.ts).
	let trackEl = $state<HTMLDivElement | null>(null);
	let drag = $state<number | null>(null);
	// the Select tool's handle being held: which landmark, and where it would go
	let hold = $state<{ index: number; sample: number } | null>(null);
	/** Where the cursor was when the handle was taken: the drag snaps to that, not to the cursor that then follows it. */
	let snapTo: number | null = null;
	$effect(() => {
		// the cursor and the readout go with whichever handle is held (the selected one's, or any of the lane's)
		onPointDrag(hold ? hold.sample : drag);
	});

	function pressHandle(event: PointerEvent) {
		if (event.button !== 0 || !selection || editingLabel || dragLocked) return;
		event.preventDefault();
		event.stopPropagation();
		const el = event.currentTarget as HTMLElement;
		try {
			el.setPointerCapture?.(event.pointerId);
		} catch {
			/* the move events then come from where the pointer is */
		}
		el.focus();
		snapTo = cursorSample;
		drag = selection.sample;
	}

	function dragHandle(event: PointerEvent) {
		if (drag === null || !selection || !trackEl) return;
		const left = trackEl.getBoundingClientRect().left;
		const raw = Math.round(timeline.viewStartSample + (event.clientX - left) * timeline.samplesPerPixel);
		const snapped = snapTo !== null && Math.abs(raw - snapTo) / timeline.samplesPerPixel <= 6 ? snapTo : raw;
		drag = Math.min(Math.max(snapped, selection.lo), selection.hi);
	}

	function releaseHandle() {
		if (drag === null) return;
		const to = drag;
		drag = null;
		if (selection && to !== selection.sample) onPointMove(to);
	}

	function pressAny(event: PointerEvent, h: PointSel & { index: number }) {
		if (event.button !== 0 || editingLabel || dragLocked) return;
		event.preventDefault();
		event.stopPropagation();
		const el = event.currentTarget as HTMLElement;
		try {
			el.setPointerCapture?.(event.pointerId);
		} catch {
			/* the move events then come from where the pointer is */
		}
		el.focus();
		// the cursor as it is before the press: selecting seeks to the landmark, and the drag snaps to where the cursor WAS
		snapTo = cursorSample;
		onSelect(h.sample); // the landmark held is the selected one
		hold = { index: h.index, sample: h.sample };
	}
	function dragAny(event: PointerEvent, h: PointSel & { index: number }) {
		if (!hold || hold.index !== h.index || !trackEl) return;
		const left = trackEl.getBoundingClientRect().left;
		const raw = Math.round(timeline.viewStartSample + (event.clientX - left) * timeline.samplesPerPixel);
		const snapped = snapTo !== null && Math.abs(raw - snapTo) / timeline.samplesPerPixel <= 6 ? snapTo : raw;
		hold = { index: h.index, sample: Math.min(Math.max(snapped, h.lo), h.hi) };
	}
	function releaseAny(h: PointSel & { index: number }) {
		if (!hold || hold.index !== h.index) return;
		const to = hold.sample;
		hold = null;
		if (to !== h.sample) onPointMoveAt(h.index, to);
	}
	function anyKey(event: KeyboardEvent, h: PointSel & { index: number }) {
		if (event.key === 'Escape') {
			if (hold) {
				hold = null;
				event.preventDefault();
			}
			(event.currentTarget as HTMLElement).blur();
			return;
		}
		if (event.key === 'Enter') {
			// the keyboard's double-click: the landmark is the selected one, and its properties open
			event.preventDefault();
			event.stopPropagation();
			if (editingLabel || dragLocked) return;
			onSelect(h.sample);
			onDouble?.(h.sample);
			return;
		}
		if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
		event.preventDefault();
		event.stopPropagation();
		if (editingLabel || dragLocked) return;
		const ms = (event.shiftKey ? 10 : 1) * (event.key === 'ArrowLeft' ? -1 : 1);
		const to = nudgeSample(h.sample, ms, timeline.sampleRate, h);
		if (to !== h.sample) onPointMoveAt(h.index, to);
	}

	function handleKey(event: KeyboardEvent) {
		if (event.key === 'Escape') {
			if (drag !== null) {
				drag = null;
				event.preventDefault();
			}
			(event.currentTarget as HTMLElement).blur();
			return;
		}
		if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
		event.preventDefault();
		event.stopPropagation();
		if (!selection || editingLabel || dragLocked) return;
		const ms = (event.shiftKey ? 10 : 1) * (event.key === 'ArrowLeft' ? -1 : 1);
		const to = nudgeSample(selection.sample, ms, timeline.sampleRate, selection);
		if (to !== selection.sample) onPointMove(to);
	}

	// A drag whose landmark is gone (another was selected, the mode was left) is over.
	$effect(() => {
		if (drag !== null && !selection) drag = null;
	});

	// Typing over the landmark's label: a field fixed over the lane at the landmark, so it can be wider than the lane's
	// room for it.
	let field = $state<HTMLInputElement | null>(null);
	let draft = $state('');
	let problem = $state<string | null>(null);
	let box = $state<{ left: number; top: number; height: number } | null>(null);
	let finished = false;
	const FIELD_W = 180;

	function measureField(): boolean {
		if (!trackEl || !selection) return false;
		const t = trackEl.getBoundingClientRect();
		const x = t.left + sampleToX(timeline, selection.sample);
		if (x < t.left || x > t.right) return false;
		box = {
			left: Math.min(Math.max(x - FIELD_W / 2, 4), Math.max(window.innerWidth - FIELD_W - 4, 4)),
			top: t.top,
			height: t.height
		};
		return true;
	}

	$effect(() => {
		if (!editingLabel || !selection) {
			box = null;
			return;
		}
		finished = false;
		problem = null;
		draft = untrack(() => selection?.text ?? '');
		if (!measureField()) {
			onEditUnshown();
			return;
		}
		queueMicrotask(() => {
			field?.focus();
			field?.select();
		});
	});

	$effect(() => {
		void [timeline.viewStartSample, timeline.samplesPerPixel];
		if (editingLabel) measureField();
	});

	function finish(commit: boolean) {
		if (finished || !selection) return;
		if (!commit) {
			finished = true;
			onEditCancel();
			return;
		}
		const text = draft.trim();
		if (text === selection.text) {
			finished = true;
			onEditKeep();
			return;
		}
		const why = labelProblem(text);
		if (why) {
			problem = why;
			return;
		}
		finished = true;
		onEditCommit(text);
	}

	function fieldKey(event: KeyboardEvent) {
		if (event.key === 'Enter') {
			event.preventDefault();
			finish(true);
		} else if (event.key === 'Escape') {
			event.preventDefault();
			event.stopPropagation();
			finish(false);
		}
	}

	function fieldBlur() {
		// Leaving the field with nothing usable in it changes nothing, as pressing Enter on the same text does.
		if (problem || labelProblem(draft.trim())) {
			if (finished || !selection) return;
			finished = true;
			onEditKeep();
		} else finish(true);
	}
</script>

<svelte:window onscrollcapture={() => editingLabel && measureField()} onresize={() => editingLabel && measureField()} />

<div
	class="pointlane"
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
			<button type="button" class="label choose" title="Edit this lane" onclick={onChooseEdit}>{name}</button>
		{:else if editState === 'editing'}
			<span class="label"><span aria-hidden="true">✎ </span>{name}<span class="sr-only"> (being edited)</span></span>
		{:else if onChoose}
			<button type="button" class="label choose view-choose" aria-pressed={chosen} title={chosen ? 'Stop looking at this lane' : 'Look at this lane: its boundaries show over the signal'} onclick={onChoose}>{name}</button>
		{:else}
			<span class="label">{name}</span>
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
			label="{name} landmark"
		/>
		<span class="value">{readout ?? '—'}</span>
	</div>
	<div class="track" data-timeline bind:this={trackEl}>
		<canvas
			bind:this={canvas}
			onclick={onClick}
			ondblclick={onDoubleClick}
			oncontextmenu={(e) => {
				const sample = onContext ? landmarkAt(e) : null;
				if (sample === null || !onContext) return;
				e.preventDefault();
				onContext(sample);
			}}
			style="width: {width}px; height: {height}px"
		></canvas>
		{#if editState === 'editing' && handles}
			{#each handles as h (h.index)}
				{@const shown = hold?.index === h.index ? hold.sample : h.sample}
				<div
					class="handle"
					class:dragging={hold?.index === h.index}
					class:picked={selection?.sample === h.sample}
					role="slider"
					data-index={h.index}
					aria-orientation="horizontal"
					aria-label="Landmark {h.text || '(unnamed)'}"
					aria-valuemin={Math.round((h.lo / timeline.sampleRate) * 1000)}
					aria-valuemax={Math.round((h.hi / timeline.sampleRate) * 1000)}
					aria-valuenow={Math.round((shown / timeline.sampleRate) * 1000)}
					aria-valuetext="{((shown / timeline.sampleRate) * 1000).toFixed(0)} ms"
					tabindex="0"
					style="left: {sampleToX(timeline, shown)}px"
					onpointerdown={(e) => pressAny(e, h)}
					onpointermove={(e) => dragAny(e, h)}
					onpointerup={() => releaseAny(h)}
					onpointercancel={() => (hold = null)}
					onkeydown={(e) => anyKey(e, h)}
					onclick={(e) => e.stopPropagation()}
					ondblclick={(e) => {
						e.stopPropagation();
						onDouble?.(h.sample);
					}}
				>
					{#if hold?.index === h.index}
						<span class="drag-time">{((hold.sample / timeline.sampleRate) * 1000).toFixed(0)} ms</span>
					{/if}
				</div>
			{/each}
		{:else if editState === 'editing' && selection}
			{@const shown = drag ?? selection.sample}
			<div
				class="handle"
				class:dragging={drag !== null}
				role="slider"
				aria-orientation="horizontal"
				aria-label="Landmark {selection.text || '(unnamed)'}"
				aria-valuemin={Math.round((selection.lo / timeline.sampleRate) * 1000)}
				aria-valuemax={Math.round((selection.hi / timeline.sampleRate) * 1000)}
				aria-valuenow={Math.round((shown / timeline.sampleRate) * 1000)}
				aria-valuetext="{((shown / timeline.sampleRate) * 1000).toFixed(0)} ms"
				tabindex="0"
				style="left: {sampleToX(timeline, shown)}px"
				onpointerdown={pressHandle}
				onpointermove={dragHandle}
				onpointerup={releaseHandle}
				onpointercancel={() => (drag = null)}
				onkeydown={handleKey}
				onclick={(e) => e.stopPropagation()}
				ondblclick={(e) => e.stopPropagation()}
			>
				{#if drag !== null}
					<span class="drag-time">{((drag / timeline.sampleRate) * 1000).toFixed(0)} ms</span>
				{/if}
			</div>
		{/if}
	</div>
	{#if editingLabel && box}
		<div class="editor" style="left: {box.left}px; top: {box.top}px; width: {FIELD_W}px; height: {box.height}px">
			<input
				bind:this={field}
				bind:value={draft}
				type="text"
				class="label-field"
				autocomplete="off"
				spellcheck="false"
				aria-label="Label of the landmark in {name}"
				aria-invalid={problem ? 'true' : undefined}
				oninput={() => (problem = null)}
				onkeydown={fieldKey}
				onblur={fieldBlur}
			/>
			{#if problem}<span class="problem" role="alert">{problem}</span>{/if}
		</div>
	{/if}
</div>

<style>
	.pointlane {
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
	.pointlane.active {
		outline: 1px solid var(--accent);
		outline-offset: -1px;
		/* Above its neighbours, or the lane below paints over the bottom
		   edge of the outline where the two meet. */
		position: relative;
		z-index: 1;
	}
	/* The lane chosen to look at in View mode: the shape of the lane being edited, in its own colour (not the edit colour). */
	.pointlane.chosen {
		outline: 2px solid var(--lane-focus);
		outline-offset: -2px;
		position: relative;
		z-index: 2;
	}
	.pointlane.chosen .label {
		color: var(--lane-focus);
		font-weight: 700;
	}
	.pointlane button.label.view-choose:hover,
	.pointlane button.label.view-choose:focus-visible {
		color: var(--lane-focus);
	}
	.pointlane.editing {
		outline: 2px solid var(--edited);
		outline-offset: -2px;
		position: relative;
		z-index: 2;
	}
	.pointlane.editing .label {
		color: var(--edited);
		font-weight: 700;
	}
	button.label.choose {
		background: none;
		border: 0;
		padding: 0;
		font: inherit;
		font-size: 0.66rem;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		cursor: pointer;
		text-decoration: underline dotted;
		text-underline-offset: 3px;
	}
	button.label.choose:hover,
	button.label.choose:focus-visible {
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
	/* The selected landmark's handle, over its tick: wide enough to take hold of. */
	.handle {
		position: absolute;
		top: 0;
		bottom: 0;
		width: 9px;
		margin-left: -4px;
		z-index: 2;
		cursor: col-resize;
		touch-action: none;
	}
	.handle::after {
		content: '';
		position: absolute;
		top: 0;
		bottom: 0;
		left: 3px;
		width: 3px;
		background: var(--edited);
		opacity: 0.55;
	}
	/* a finger: the handle takes hold 24 px wide (a transparent reach on each side), the hairline stays where it is */
	@media (pointer: coarse) {
		.handle::before {
			content: '';
			position: absolute;
			top: 0;
			bottom: 0;
			left: -8px;
			right: -8px;
		}
	}
	.handle.picked::after {
		opacity: 0.9;
	}
	.handle:hover::after,
	.handle:focus-visible::after,
	.handle.dragging::after {
		opacity: 1;
	}
	.handle:focus-visible {
		outline: none;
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
	.label {
		flex: 0 1 auto;
		color: var(--muted);
		font-size: 0.66rem;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.value {
		color: var(--text);
		font-size: 0.72rem;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
		margin-left: auto;
	}
	.track {
		position: relative;
		flex: 1;
		min-width: 0;
		overflow: hidden;
	}
	canvas {
		display: block;
	}
	.pointlane.flush-top {
		border-top: 0;
		border-top-left-radius: 0;
		border-top-right-radius: 0;
	}
	.pointlane.flush-bottom {
		border-bottom-left-radius: 0;
		border-bottom-right-radius: 0;
	}
</style>

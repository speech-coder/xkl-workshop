<script lang="ts">
	import { canvasFont } from '../theme/fonts';
	import { sampleToX, type TimelineState } from '../timeline/timeline';
	import { marks, at, type TierPoint } from '../tiers/points';
	import StepButtons from './StepButtons.svelte';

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
		onSelect = (_sample: number) => {},
		onZoom = (_sample: number) => {}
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
		onSelect?: (sample: number) => void;
		/** A double-click on a landmark: zoom to it, half a second either side (timeline/focus.ts). */
		onZoom?: (sample: number) => void;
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
			g.strokeStyle = ink;
			g.lineWidth = 1;
			g.beginPath();
			g.moveTo(x, tickTop);
			g.lineTo(x, tickBottom);
			g.stroke();
			if (m.labelled) {
				g.fillStyle = muted || ink;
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
		onSelect(sample);
	}

	function onDoubleClick(event: MouseEvent & { currentTarget: HTMLCanvasElement }) {
		const sample = landmarkAt(event);
		if (sample !== null) onZoom(sample);
	}
</script>

<div
	class="pointlane"
	data-tier={name}
	class:active
	class:flush-top={flushTop}
	class:flush-bottom={flushBottom}
	style="height: {height}px"
>
	<div class="name" style="flex-basis: {gutter}">
		<span class="label">{name}</span>
		<StepButtons
			{onStep}
			canBack={canStepBack}
			canForward={canStepForward}
			label="{name} landmark"
		/>
		<span class="value">{readout ?? '—'}</span>
	</div>
	<div class="track" data-timeline>
		<canvas
			bind:this={canvas}
			onclick={onClick}
			ondblclick={onDoubleClick}
			style="width: {width}px; height: {height}px"
		></canvas>
	</div>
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

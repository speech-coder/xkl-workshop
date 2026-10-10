<script lang="ts">
	import { sampleToX, spanToWidth, type TimelineState } from '../timeline/timeline';
	import StepButtons from './StepButtons.svelte';
	import { labelInset } from '../tiers/inset';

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
	}

	let {
		name,
		intervals = [],
		timeline,
		cursorSample = null,
		height = 36,
		gutter = '7rem',
		readout = null,
		flushTop = false,
		flushBottom = false,
		active = false,
		canStepBack = true,
		canStepForward = true,
		onStep = (_direction: number) => {},
		onSelect = (_interval: Interval) => {}
	}: {
		name: string;
		intervals?: Interval[];
		timeline: TimelineState;
		cursorSample?: number | null;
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
	} = $props();

	// The cursor, drawn as it is in the time lane: every lane on the shared
	// axis should show the same instant, and a tier without it is the one
	// place you cannot see where you are.
	let cursorX = $derived(cursorSample === null ? null : sampleToX(timeline, cursorSample));

	function isActive(iv: Interval): boolean {
		return (
			cursorSample !== null &&
			cursorSample >= iv.start_sample &&
			cursorSample < iv.end_sample
		);
	}
</script>

<div
	class="tier"
	data-tier={name}
	class:active
	class:flush-top={flushTop}
	class:flush-bottom={flushBottom}
	style="height: {height}px"
>
	<div class="name" style="flex-basis: {gutter}">
		<span class="tier-name">{name}</span>
		<StepButtons
			{onStep}
			canBack={canStepBack}
			canForward={canStepForward}
			label="{name} interval"
		/>
		<span class="tier-value">{readout ?? '—'}</span>
	</div>
	<div class="track" data-timeline>
		{#each intervals as iv (iv.id)}
			{@const left = sampleToX(timeline, iv.start_sample)}
			<button
				class="interval"
				class:active={isActive(iv)}
				style="left: {left}px;
				       width: {spanToWidth(timeline, iv.start_sample, iv.end_sample)}px;
				       padding-left: calc(0.4rem + {labelInset(left)}px)"
				onclick={() => onSelect(iv)}
				title={iv.label}
			>
				<span>{iv.label}</span>
			</button>
		{/each}
		{#if cursorX !== null}
			<div class="cursor" style="left: {cursorX}px"></div>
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
</style>

<script lang="ts">
	import { sampleToX, spanToWidth, type TimelineState } from '../timeline/timeline';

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
		onSelect = (_interval: Interval) => {}
	}: {
		name: string;
		intervals?: Interval[];
		timeline: TimelineState;
		cursorSample?: number | null;
		height?: number;
		gutter?: string;
		onSelect?: (interval: Interval) => void;
	} = $props();

	function isActive(iv: Interval): boolean {
		return (
			cursorSample !== null &&
			cursorSample >= iv.start_sample &&
			cursorSample < iv.end_sample
		);
	}
</script>

<div class="tier" style="height: {height}px">
	<div class="name" style="flex-basis: {gutter}">{name}</div>
	<div class="track">
		{#each intervals as iv (iv.id)}
			<button
				class="interval"
				class:active={isActive(iv)}
				style="left: {sampleToX(timeline, iv.start_sample)}px;
				       width: {spanToWidth(timeline, iv.start_sample, iv.end_sample)}px"
				onclick={() => onSelect(iv)}
				title={iv.label}
			>
				<span>{iv.label}</span>
			</button>
		{/each}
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
		flex-grow: 0;
		flex-shrink: 0;
		display: flex;
		align-items: center;
		padding: 0 0.75rem;
		border-right: 1px solid var(--border);
		background: var(--surface-sunken);
		color: var(--muted);
		font-size: 0.7rem;
		letter-spacing: 0.06em;
		text-transform: uppercase;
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
		font-size: 0.78rem;
		font-variant-numeric: tabular-nums;
		cursor: pointer;
		overflow: hidden;
		white-space: nowrap;
	}
	.interval:hover {
		background: var(--surface-hover);
	}
	.interval.active {
		background: var(--accent-soft);
		color: var(--accent-text);
	}
</style>

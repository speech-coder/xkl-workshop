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
		readout = null,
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
	<div class="name" style="flex-basis: {gutter}">
		<span class="tier-name">{name}:</span>
		<span class="tier-value">{readout ?? '—'}</span>
	</div>
	<div class="track" data-timeline>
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
	.tier-name {
		color: var(--muted);
		font-size: 0.7rem;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}
	.tier-value {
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

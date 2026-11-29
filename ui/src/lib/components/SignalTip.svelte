<script lang="ts">
	import { sampleToX, type TimelineState } from '../timeline/timeline';
	import { formatDuration, type DurationUnit } from '../tiers/duration';
	import { emptyName } from '../tiers/empty';
	import type { TipItem } from '../tiers/pointertip';

	/**
	 * What the chosen lane has under the pointer, shown over the signal tracks (design 19, §3.2): a small tip near the
	 * pointer with the label and the length (a landmark: its time), and the item's span shaded over the tracks. Placed inside
	 * the signal stack, which is positioned, so the shade is a layer of its own: moving the pointer redraws neither the
	 * waveform nor the spectrogram.
	 *
	 * No $app, $env or store imports (W17).
	 */
	let {
		item,
		pointer,
		timeline,
		width,
		gutter = '7rem',
		durationUnit = 'auto',
		tip = true,
		shade = true
	}: {
		item: TipItem | null;
		/** Where the pointer is in the window. */
		pointer: { clientX: number; clientY: number } | null;
		timeline: TimelineState;
		width: number;
		gutter?: string;
		durationUnit?: DurationUnit;
		/** The tip itself (`ui.annotation.hover.over_signal`). */
		tip?: boolean;
		/** The span shaded over the tracks (`ui.annotation.hover.shade_span`). */
		shade?: boolean;
	} = $props();

	let text = $derived.by(() => {
		if (!item) return null;
		if (item.kind === 'landmark') {
			return { label: item.label, extra: `${(item.sample / timeline.sampleRate).toFixed(3)} s` };
		}
		return {
			label: item.empty !== undefined ? emptyName(item.empty) : item.label,
			extra: formatDuration(item.end - item.start, timeline.sampleRate, durationUnit)
		};
	});

	// the span, cut to the lane's track
	let span = $derived.by(() => {
		if (!item || item.kind !== 'interval') return null;
		const left = Math.max(0, sampleToX(timeline, item.start));
		const right = Math.min(width, sampleToX(timeline, item.end));
		return right > left ? { left, width: right - left } : null;
	});

	let box = $state<HTMLDivElement | null>(null);
	let size = $state({ width: 0, height: 0 });
	$effect(() => {
		if (box && text) size = { width: box.offsetWidth, height: box.offsetHeight };
	});

	// near the pointer, under and to its right; turned to the other side of it at the window's edge
	let place = $derived.by(() => {
		if (!pointer) return { left: 0, top: 0 };
		const gap = 14;
		const w = typeof window === 'undefined' ? 1000 : window.innerWidth;
		const h = typeof window === 'undefined' ? 1000 : window.innerHeight;
		const left = pointer.clientX + gap + size.width > w ? Math.max(0, pointer.clientX - gap - size.width) : pointer.clientX + gap;
		const top = pointer.clientY + gap + size.height > h ? Math.max(0, pointer.clientY - gap - size.height) : pointer.clientY + gap;
		return { left, top };
	});
</script>

{#if shade && span}
	<div class="shade-layer" data-tip-shade style="left: {gutter}; width: {width}px">
		<div class="shade" style="left: {span.left}px; width: {span.width}px"></div>
	</div>
{/if}
{#if tip && text && pointer}
	<div bind:this={box} class="tip" data-signal-tip role="tooltip" style="left: {place.left}px; top: {place.top}px">
		<span class="tip-text">{text.label}</span>{#if text.extra}&nbsp;<span class="tip-extra">{text.extra}</span>{/if}
	</div>
{/if}

<style>
	.shade-layer {
		position: absolute;
		top: 0;
		bottom: 0;
		overflow: hidden;
		pointer-events: none;
		z-index: 2;
	}
	.shade {
		position: absolute;
		top: 0;
		bottom: 0;
		background: var(--lane-focus);
		opacity: 0.12;
	}
	/* The same face and colours as the lane's own hover label: the theme turned over. Fixed to the window, over everything. */
	.tip {
		position: fixed;
		z-index: 1000;
		box-sizing: border-box;
		max-width: min(30rem, 100vw);
		padding: 0.15rem 0.6rem;
		border-radius: 5px;
		background: var(--hover-bg);
		color: var(--hover-fg);
		font-family: var(--font-annotation);
		font-size: 0.95rem;
		line-height: 1.3;
		pointer-events: none;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.tip-extra {
		margin-left: 0.1em;
		opacity: 0.75;
		font-size: 0.8em;
		font-variant-numeric: tabular-nums;
	}
</style>

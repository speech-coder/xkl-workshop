<script lang="ts">
	import { sampleToX, type TimelineState } from '../timeline/timeline';
	import { formatDuration, type DurationUnit } from '../tiers/duration';
	import { emptyName } from '../tiers/empty';
	import type { TipItem } from '../tiers/pointertip';
	import { msText, timeText } from '../trace/readout';

	/**
	 * What is under the pointer over the signal tracks (design 19, §3.2; W137): a small tip near the pointer with the time
	 * and what the track has there (F0, energy, the spectrogram's frequency and level), and, when a lane is chosen, its
	 * item's label and length (a landmark: its time) above them, with the item's span shaded over the tracks. Placed inside
	 * the signal stack, which is positioned, so the shade is a layer of its own: moving the pointer redraws neither the
	 * waveform nor the spectrogram.
	 *
	 * No $app, $env or store imports (W17).
	 */
	let {
		item,
		sample = null,
		reading = null,
		pointer,
		timeline,
		width,
		gutter = '7rem',
		durationUnit = 'auto',
		tip = true,
		shade = true
	}: {
		item: TipItem | null;
		/** The time under the pointer, in samples; null shows no time. */
		sample?: number | null;
		/** What the track under the pointer has at that time ("F0: 120 Hz"); null for nothing. */
		reading?: string | null;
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
			return { label: item.label, extra: `at: ${msText(item.sample, timeline.sampleRate)}` };
		}
		const length = formatDuration(item.end - item.start, timeline.sampleRate, durationUnit);
		return {
			label: item.empty !== undefined ? emptyName(item.empty) : item.label,
			extra: length ? `length: ${length}` : ''
		};
	});

	// the time, then what the track has there: "time: 866 ms · F0: 120 Hz"
	let readout = $derived(
		[sample === null ? '' : timeText(sample, timeline.sampleRate), reading ?? ''].filter((x) => x).join(' · ')
	);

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
		// both read before the test: a readout that grows under an unchanged item must measure again
		const t = text;
		const r = readout;
		if (box && (t || r)) size = { width: box.offsetWidth, height: box.offsetHeight };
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
{#if tip && (text || readout) && pointer}
	<div bind:this={box} class="tip" data-signal-tip role="tooltip" style="left: {place.left}px; top: {place.top}px">
		{#if text}<div class="tip-line" data-tip-item><span class="tip-text">{text.label}</span>{#if text.extra},&nbsp;<span class="tip-extra">{text.extra}</span>{/if}</div>{/if}
		{#if readout}<div class="tip-line tip-readout" data-tip-readout>{readout}</div>{/if}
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
		/* its own width up to the cap, wherever it stands: measured to be placed (left of the pointer near the window's right edge), it
		   must not be squeezed by that edge first */
		width: max-content;
		max-width: min(18rem, 100vw);
		padding: 0.15rem 0.6rem;
		border-radius: 5px;
		background: var(--hover-bg);
		color: var(--hover-fg);
		font-family: var(--font-annotation);
		font-size: 0.95rem;
		line-height: 1.3;
		pointer-events: none;
		overflow: hidden;
	}
	/* Each line wraps (W145): narrow beats long, and nothing is cut, the length at the end of a long label least of all. */
	.tip-line {
		overflow-wrap: anywhere;
	}
	.tip-readout {
		opacity: 0.75;
		font-size: 0.8em;
		font-family: var(--font-ui);
		font-variant-numeric: tabular-nums;
	}
	.tip-extra {
		margin-left: 0.1em;
		opacity: 0.75;
		font-size: 0.8em;
		font-variant-numeric: tabular-nums;
	}
</style>

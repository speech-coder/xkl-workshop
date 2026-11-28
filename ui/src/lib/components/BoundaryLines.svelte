<script lang="ts">
	import { focusLines, type BoundaryLinesSetting } from '../tiers/focuslines';
	import type { TimelineState } from '../timeline/timeline';

	/**
	 * The boundaries of the chosen lane, drawn over the signal tracks beneath it (design 19, §1).
	 *
	 * One layer over the whole stack, not a pass in each track: where a line falls comes from the Timeline and nothing
	 * else (W6), so it is on the pixel of the boundary in the lane at every zoom and scroll. It takes no pointer events, so
	 * a click still moves the cursor. It starts after the lanes' name gutter, as the tracks themselves do.
	 *
	 * No $app, $env or store imports (W17).
	 */
	let {
		samples,
		timeline,
		width,
		gutter = '7rem',
		nearSample = null,
		setting
	}: {
		/** The chosen lane's boundaries, in samples, in order. Empty draws nothing. */
		samples: number[];
		timeline: TimelineState;
		/** The width of a lane's track, in pixels. */
		width: number;
		gutter?: string;
		/** The time cursor: the boundary at it is drawn stronger. */
		nearSample?: number | null;
		setting: BoundaryLinesSetting;
	} = $props();

	let lines = $derived(
		setting.enabled ? focusLines(samples, timeline, width, { minSpacingPx: setting.minSpacingPx, nearSample }) : []
	);
</script>

{#if lines.length}
	<div class="lines" data-boundary-lines style="left: {gutter}; width: {width}px">
		{#each lines as l (l.sample)}
			<span class="line" class:near={l.near} style="left: {l.x}px; width: {setting.thicknessPx}px; margin-left: {-setting.thicknessPx / 2}px"><i style="opacity: {l.near ? setting.alphaNear : setting.alpha}"></i></span>
		{/each}
	</div>
{/if}

<style>
	.lines {
		position: absolute;
		top: 0;
		bottom: 0;
		overflow: hidden;
		pointer-events: none;
		z-index: 3;
	}
	/* The halo is the lane's own ground, so that the line is seen over the spectrogram's light and dark alike
	   (theme/hover.test.ts says over which). */
	.line {
		position: absolute;
		top: 0;
		bottom: 0;
		box-shadow: 0 0 0 1px color-mix(in srgb, var(--surface) 60%, transparent);
	}
	/* The colour is its own element, so that its opacity does not thin the halo round it. */
	.line i {
		position: absolute;
		inset: 0;
		background: var(--lane-focus);
	}
</style>

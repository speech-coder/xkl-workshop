<script lang="ts">
	import { sampleToX, spanToWidth, type TimelineState } from '../timeline/timeline';

	/**
	 * The two sides of the boundary the popup is open on (design 22 step 4): the one being named is lit in the lane-focus colour, the
	 * other is hatched, so it is seen which part a label is for. Drawn twice, by the same component: in the popup's lane, and over the
	 * signal tracks. It is placed by the timeline (W6), takes no pointer, and follows the boundary as it moves.
	 */
	let {
		lit,
		dim,
		timeline,
		width,
		gutter = '0px'
	}: {
		/** The side being named, in samples. */
		lit: [number, number];
		/** The other side. */
		dim: [number, number];
		timeline: TimelineState;
		/** The width of the track it lies over, and where the track begins inside the box it is placed in. */
		width: number;
		gutter?: string;
	} = $props();

	const place = (span: [number, number]) => `left: ${sampleToX(timeline, span[0])}px; width: ${spanToWidth(timeline, span[0], span[1])}px`;
</script>

<div class="sides-layer" aria-hidden="true" style="left: {gutter}; width: {width}px">
	<div class="side-lit" style={place(lit)}></div>
	<div class="side-dim" style={place(dim)}></div>
</div>

<style>
	.sides-layer {
		position: absolute;
		top: 0;
		bottom: 0;
		overflow: hidden;
		pointer-events: none;
		z-index: 2;
	}
	.side-lit,
	.side-dim {
		position: absolute;
		top: 0;
		bottom: 0;
	}
	.side-lit {
		background: var(--lane-focus);
		opacity: 0.14;
	}
	/* stripes in the text's own colour, so that they show in a dark theme as in a light one */
	.side-dim {
		background: repeating-linear-gradient(135deg, color-mix(in srgb, var(--text) 11%, transparent) 0 6px, transparent 6px 12px);
	}
	@media print {
		.sides-layer {
			display: none;
		}
	}
</style>

<script lang="ts">
	import { compactMiddle } from '../tiers/source';

	/**
	 * A name on one line that is cut in the middle when it does not fit: its start, an ellipsis and its end (the end is the file name, which
	 * tells recordings apart). The whole text stays in `data-full` and in the page's text for a screen reader and for a search; the
	 * owner puts the whole text in a tooltip. It is measured with the font it is drawn in, and again when its width changes.
	 */
	let { text }: { text: string } = $props();

	let box = $state<HTMLElement | null>(null);
	let width = $state(0);
	let font = $state('');

	let canvas: CanvasRenderingContext2D | null = null;
	let shown = $derived.by(() => {
		if (!box || width <= 0) return text; // no layout yet (or none at all): the whole text
		canvas ??= document.createElement('canvas').getContext('2d');
		if (!canvas) return text;
		if (font) canvas.font = font;
		const ctx = canvas;
		return compactMiddle(text, (c) => ctx.measureText(c).width <= width);
	});

	$effect(() => {
		if (!box) return;
		const el = box;
		const read = () => {
			width = el.clientWidth;
			font = getComputedStyle(el).font;
		};
		read();
		const watcher = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(read);
		watcher?.observe(el);
		// the font may arrive after the first measure
		void document.fonts?.ready.then(read);
		return () => watcher?.disconnect();
	});
</script>

<span class="compact" bind:this={box} data-full={text}>{shown}</span>

<style>
	.compact {
		display: block;
		overflow: hidden;
		white-space: nowrap;
	}
</style>

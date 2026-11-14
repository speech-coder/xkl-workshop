<script lang="ts">
	import type { Snippet } from 'svelte';

	/**
	 * The annotation part of a recording's page: the toolbar that edits it, the bars that search and check it, the lanes, and the notes
	 * under them, as one component that is there or is not.
	 *
	 * That is the rule it keeps: **the toolbar is visible only when the lanes are**. It cannot be on the page without them, or the lanes
	 * without it, because both are drawn here and nowhere else; hiding the annotations hides all of it, and showing them brings all
	 * of it back. It adds no box of its own (`display: contents`), so what is inside lays out as the page's own children did.
	 *
	 * It holds no state and imports nothing from SvelteKit (W17). Its parts come in as snippets, which is as far as it goes until the
	 * page's state is out of the page (the view controller of design 15, WR1 and WR2): then the parts are this component's, and it is
	 * one thing that a notebook (anywidget, Marimo) can take whole.
	 */
	let {
		shown = true,
		toolbar,
		bars,
		lanes,
		notes
	}: {
		/** The annotations are shown; nothing at all is drawn when they are not. */
		shown?: boolean;
		/** The editing toolbar. */
		toolbar?: Snippet;
		/** The bars under it that search and check. */
		bars?: Snippet;
		/** The lanes. */
		lanes?: Snippet;
		/** What is said under the lanes: the levels, the import's notes, the form that makes another annotation. */
		notes?: Snippet;
	} = $props();
</script>

{#if shown}
	<section class="annotations" aria-label="Annotations">
		{@render toolbar?.()}
		{@render bars?.()}
		{@render lanes?.()}
		{@render notes?.()}
	</section>
{/if}

<style>
	.annotations {
		display: contents;
	}
</style>

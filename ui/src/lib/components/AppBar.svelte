<script lang="ts">
	import ThemeToggle from '$lib/theme/ThemeToggle.svelte';
	import { BRAND_NAME, WORDMARK } from '$lib/brand';
	import type { ThemeMode } from '$lib/theme/theme';
	import type { Columns } from '$lib/view/cards';

	/**
	 * The bar across the top of the page: what is for the whole window and every view, not one of them (design 15). The mark, then Add view
	 * and the keys list, then (with more than one view) how many columns, then the theme. Everything comes in through props, so that it can
	 * be shipped on its own (W17); what a view shows (its tracks) stays in the view.
	 */
	let {
		themeMode,
		onTheme,
		columns = $bindable<Columns>('auto'),
		showColumns = false,
		canAdd = true,
		maxViews = 12,
		note = null,
		onAdd = () => {},
		onKeys = () => {},
		onPrint = () => {},
		onExport = () => {}
	}: {
		themeMode: ThemeMode;
		onTheme: (mode: ThemeMode) => void;
		columns?: Columns;
		/** There is more than one view, so there is something to lay out. */
		showColumns?: boolean;
		/** Another view can be added. */
		canAdd?: boolean;
		/** The most views the page holds: said when Add view is dimmed. */
		maxViews?: number;
		/** What the last Print or Export did, in words (or null). */
		note?: string | null;
		onAdd?: () => void;
		onKeys?: () => void;
		onPrint?: () => void;
		onExport?: () => void;
	} = $props();
</script>

<header class="bar">
	<!-- aria-label carries the word; the spans are one letter each and a screen reader given them bare can spell it out. -->
	<h1 aria-label={BRAND_NAME}>
		{#each WORDMARK as { letter, token }, i (i)}<span aria-hidden="true" style:color="var({token})">{letter}</span>{/each}
	</h1>
	<button class="xk-button xk-small no-print" type="button" disabled={!canAdd} title={canAdd ? 'Open another view of the recording on show' : `At most ${maxViews} views`} onclick={onAdd}>Add view</button>
	<button class="help xk-button xk-small no-print" type="button" onclick={onKeys}>? keys</button>
	<button class="xk-button xk-small no-print" type="button" title="Print the page: every view as it is on screen (Ctrl+P)" onclick={onPrint}>Print</button>
	<button class="xk-button xk-small no-print" type="button" title="Save what the views show as a CSV table" onclick={onExport}>Export</button>
	{#if note}<span class="note no-print" role="status">{note}</span>{/if}
	<span class="grow"></span>
	{#if showColumns}
		<label class="columns no-print">
			Columns
			<select bind:value={columns}>
				<option value="auto">Auto</option>
				<option value={1}>1</option>
				<option value={2}>2</option>
				<option value={3}>3</option>
				<option value={4}>4</option>
			</select>
		</label>
	{/if}
	<span class="no-print"><ThemeToggle mode={themeMode} onChange={onTheme} /></span>
</header>

<style>
	/* One row, every item centred on it */
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem 1rem;
	}
	.grow {
		flex: 1;
	}
	h1 {
		display: flex;
		margin: 0;
		font-size: 1.35rem;
		font-weight: 600;
		letter-spacing: 0.01em;
		/* The letters are the logotype, so they should not be re-flowed or half-selected by a stray drag across the header. */
		user-select: none;
	}
	.note {
		color: var(--muted);
		font-size: 0.75rem;
		max-width: 40ch;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	/* On the page, not on paper: the controls of the window. (The page's own print rules are in routes/+page.svelte and ViewCard.) */
	@media print {
		.no-print {
			display: none !important;
		}
	}
	.columns {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		color: var(--muted);
		font-size: 0.75rem;
	}
</style>

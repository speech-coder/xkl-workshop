<script lang="ts">
	/**
	 * A check's findings, gone through one by one as a search's results are: where they are, one of them said in words,
	 * and a step to the previous and next. The page owns them and which is current (this only shows them), and what
	 * "going to" one means.
	 */
	let {
		label,
		summary,
		sentence = null,
		enforced = false,
		zoom = $bindable(false),
		onStep = (_direction: 1 | -1) => {},
		onClose = () => {}
	}: {
		/** What is checked ("Nesting"). */
		label: string;
		/** "3 of 7", "No disagreements". */
		summary: string;
		/** The current finding, in words. */
		sentence?: string | null;
		/** The schema holds the check to more than advice: said, so that a save that asks is not a surprise. */
		enforced?: boolean;
		/** Zoom to each as it is stepped to; off, the view only moves to show it. */
		zoom?: boolean;
		onStep?: (direction: 1 | -1) => void;
		onClose?: () => void;
	} = $props();

	function keydown(event: KeyboardEvent) {
		if (event.key === 'Escape') {
			event.preventDefault();
			event.stopPropagation();
			onClose();
		}
	}

	/** After a mouse press, give the keyboard back to the page (as the find bar does): a focused button would end every shortcut. */
	function release(event: MouseEvent & { currentTarget: HTMLElement }) {
		if (event.detail > 0) event.currentTarget.blur();
	}
</script>

<!-- Escape closes it from any of its controls; the keyboard is the page's, not this region's. -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div class="check" role="region" aria-label="{label} check" onkeydown={keydown}>
	<strong class="label">{label}</strong>
	{#if enforced}<span class="enforced" title="The schema asks before a file with one is saved">enforced</span>{/if}
	<button type="button" title="Previous (Shift+F8)" aria-label="Previous finding" onclick={(e) => { onStep(-1); release(e); }}>↑</button>
	<button type="button" title="Next (F8)" aria-label="Next finding" onclick={(e) => { onStep(1); release(e); }}>↓</button>
	<span class="summary" role="status">{summary}</span>
	{#if sentence}<span class="sentence">{sentence}</span>{/if}
	<label class="zoom" title="Zoom to each as it is stepped to; otherwise the view only moves to show it">
		<input type="checkbox" bind:checked={zoom} onchange={(e) => e.currentTarget.blur()} /> Zoom to it
	</label>
	<button type="button" class="close" title="Close (Esc)" aria-label="Close {label} check" onclick={(e) => { onClose(); release(e); }}>✕</button>
</div>

<style>
	.check {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.4rem;
		margin-bottom: 0.4rem;
		color: var(--muted);
		font-size: 0.85rem;
	}
	.label {
		color: var(--text);
	}
	.enforced {
		padding: 0 0.4rem;
		border: 1px solid var(--edited);
		border-radius: 4px;
		color: var(--edited);
		font-size: 0.75rem;
	}
	button {
		padding: 0.1rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: 4px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
		cursor: pointer;
	}
	.summary {
		min-width: 6rem;
	}
	.sentence {
		color: var(--text);
		font-family: var(--font-annotation);
	}
	.zoom {
		display: inline-flex;
		align-items: center;
		gap: 0.25rem;
	}
</style>

<script lang="ts">
	import type { Snippet } from 'svelte';

	/**
	 * The buttons at the foot of a dialog (W113): Cancel first and the action last, so the action is in the bottom right corner, in
	 * every dialog. The look of the buttons is here too: a plain one, and `class="primary"` for the answer. `flush`: a row that sits in a footer the dialog
	 * lays out itself (the keys list), with no space of its own around it.
	 */
	let { flush = false, children }: { flush?: boolean; children: Snippet } = $props();
</script>

<div class="actions" class:flush>
	{@render children()}
</div>

<style>
	.actions {
		display: flex;
		justify-content: flex-end;
		align-items: center;
		gap: 0.5rem;
		margin-top: 0.4rem;
	}
	.actions.flush {
		margin: 0;
	}
	.actions :global(button) {
		padding: 0.35rem 0.9rem;
		border: 1px solid var(--border);
		border-radius: 5px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
		cursor: pointer;
	}
	.actions :global(button:hover:not(:disabled)) {
		background: var(--surface-hover);
	}
	.actions :global(button:focus-visible) {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
	}
	.actions :global(button:disabled) {
		opacity: 0.5;
		cursor: default;
	}
	.actions :global(button.primary) {
		border-color: var(--accent);
		background: var(--accent);
		color: var(--bg);
		font-weight: 600;
	}
	.actions :global(button.primary:hover:not(:disabled)) {
		background: var(--accent);
		filter: brightness(1.08);
	}
</style>

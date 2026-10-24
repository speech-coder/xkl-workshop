<script lang="ts">
	/**
	 * A question with a few answers, as a dialog of the page's own.
	 *
	 * For the same reason as GoToTime: `window.confirm` is titled by the engine ("JavaScript - wails://…")
	 * in the desktop window, and cannot name its buttons. Here the title is the page's, each answer is a
	 * button that says what it does, and Escape asks nothing and changes nothing (`onClose`).
	 */
	export interface Choice {
		value: string;
		label: string;
		/** A line under the label, for what the answer will do. */
		hint?: string;
		/** The answer that has the focus and the accent: the safe one, not the likely one. */
		primary?: boolean;
	}

	let {
		open = false,
		title,
		body = '',
		choices,
		note = '',
		cancelPrimary = false,
		onChoose = (_value: string) => {},
		onClose = () => {}
	}: {
		open?: boolean;
		title: string;
		body?: string;
		choices: Choice[];
		/** Small print under the buttons. */
		note?: string;
		/** The built-in Cancel is the answer with the focus and the accent, for a question whose safe answer is to do nothing. */
		cancelPrimary?: boolean;
		onChoose?: (value: string) => void;
		onClose?: () => void;
	} = $props();

	let dialog = $state<HTMLDialogElement | null>(null);
	const titleId = `choice-title-${Math.random().toString(36).slice(2, 8)}`;

	$effect(() => {
		if (!dialog) return;
		if (open && !dialog.open) {
			dialog.showModal();
			dialog.querySelector<HTMLElement>('button.primary')?.focus();
		} else if (!open && dialog.open) {
			dialog.close();
		}
	});

	// Escape closes through the owner, so `open` and the element cannot disagree.
	function cancel(event: Event) {
		event.preventDefault();
		onClose();
	}
</script>

<dialog bind:this={dialog} aria-labelledby={titleId} oncancel={cancel}>
	<h2 id={titleId}>{title}</h2>
	{#if body}<p class="body">{body}</p>{/if}
	<div class="choices">
		{#each choices as c (c.value)}
			<button type="button" class:primary={c.primary} data-choice={c.value} onclick={() => onChoose(c.value)}>
				<span class="label">{c.label}</span>
				{#if c.hint}<span class="hint">{c.hint}</span>{/if}
			</button>
		{/each}
		<button type="button" class="cancel" class:primary={cancelPrimary} data-choice="cancel" onclick={onClose}>Cancel</button>
	</div>
	{#if note}<p class="note">{note}</p>{/if}
</dialog>

<style>
	dialog {
		min-width: 20rem;
		max-width: min(32rem, 90vw);
		padding: 1rem 1.25rem;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--surface);
		color: var(--text);
		font-family: var(--font-ui);
	}
	dialog::backdrop {
		background: rgb(0 0 0 / 0.4);
	}
	h2 {
		margin: 0 0 0.6rem;
		font-size: 1rem;
		font-weight: 600;
	}
	.body {
		margin: 0 0 0.9rem;
		font-size: 0.9rem;
		color: var(--muted);
		overflow-wrap: anywhere;
	}
	.choices {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
	}
	button {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 0.1rem;
		padding: 0.5rem 0.8rem;
		border: 1px solid var(--border);
		border-radius: 5px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
		text-align: left;
		cursor: pointer;
	}
	button:hover {
		background: var(--surface-hover);
	}
	button:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
	}
	button.primary {
		border-color: var(--accent);
	}
	button.cancel {
		align-items: center;
		color: var(--muted);
	}
	.hint {
		font-size: 0.8rem;
		color: var(--muted);
		overflow-wrap: anywhere;
	}
	.note {
		margin: 0.8rem 0 0;
		font-size: 0.8rem;
		color: var(--muted);
	}
</style>

<script lang="ts">
	import { BINDINGS, type Binding } from '../timeline/keys';

	/**
	 * The '?' help, which the Motif xkl also had as its own menu entry.
	 *
	 * The list is not written here: it comes from BINDINGS, which the
	 * dispatcher reads too, so the help cannot advertise a key that does
	 * nothing. A test asserts the correspondence in both directions.
	 *
	 * No $app, $env or store imports (W17).
	 */
	let { open = false, onClose = () => {} }: { open?: boolean; onClose?: () => void } = $props();

	// The reading order of the overlay, and the only reason this is a list
	// rather than derived from BINDINGS. keys.test.ts holds the two to the
	// same SET, in both directions: a group renamed in one place and not the
	// other drops its whole section off the overlay in silence.
	const GROUPS = [
		'Move',
		'Zoom',
		'Select',
		'Audio',
		'Spectrum slice',
		'Spectrogram',
		'Annotation',
		'Mouse',
		'Page',
		'Help'
	];
	const byGroup = (g: string): Binding[] => BINDINGS.filter((b) => b.group === g);

	let dialog = $state<HTMLDialogElement | null>(null);
	const titleId = `keyhelp-title-${Math.random().toString(36).slice(2, 8)}`;

	$effect(() => {
		if (!dialog) return;
		if (open && !dialog.open) {
			dialog.showModal();
			dialog.querySelector<HTMLElement>('button.close')?.focus();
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

<!-- A dialog of the page's own, in the top layer, like the others (GoToTime, ChoiceDialog): the browser takes the keyboard into it, closes it on
     Escape, and paints a backdrop, and it cannot be sized by anything but the window it is in. -->
<dialog bind:this={dialog} aria-labelledby={titleId} oncancel={cancel} onclick={(e) => e.target === dialog && onClose()} onkeydown={(e) => e.key === '?' && (e.preventDefault(), onClose())}>
	<header>
		<div>
			<h2 id={titleId}>Keyboard commands</h2>
			<p>From the Motif xkl Time and Audio menus.</p>
		</div>
		<button type="button" class="close" aria-label="Close" title="Close (Esc)" onclick={onClose}>×</button>
	</header>
	<div class="scroll">
		<div class="groups">
			{#each GROUPS as group (group)}
				<section>
					<h3>{group}</h3>
					<dl>
						{#each byGroup(group) as binding (binding.display)}
							<dt><kbd>{binding.display}</kbd></dt>
							<dd>{binding.action}</dd>
						{/each}
					</dl>
				</section>
			{/each}
		</div>
	</div>
	<footer>Press <kbd>?</kbd> or <kbd>Esc</kbd> to close.</footer>
</dialog>

<style>
	/* Never bigger than the window it is in: the width is the window's less a margin, up to a width that reads, and the list scrolls
	   inside it; the header with its close button and the footer stay where they are. */
	dialog {
		box-sizing: border-box;
		width: min(1100px, calc(100vw - 2rem));
		max-width: none;
		max-height: calc(100vh - 2rem);
		max-height: calc(100dvh - 2rem);
		padding: 0;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--surface);
		color: var(--text);
		font-family: var(--font-ui);
		text-align: left;
		overflow: hidden;
	}
	dialog[open] {
		display: flex;
		flex-direction: column;
	}
	dialog::backdrop {
		background: rgb(0 0 0 / 0.45);
	}
	header {
		flex: none;
		display: flex;
		align-items: flex-start;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.9rem 1.1rem 0.4rem 1.25rem;
	}
	.scroll {
		flex: 1;
		min-height: 0;
		overflow: auto;
		padding: 0.3rem 1.25rem 0.6rem;
	}
	footer {
		flex: none;
		padding: 0.5rem 1.25rem 0.8rem;
		border-top: 1px solid var(--border);
	}
	.close {
		flex: none;
		width: 2rem;
		height: 2rem;
		border: 1px solid var(--border);
		border-radius: 6px;
		background: var(--surface);
		color: var(--muted);
		font: inherit;
		font-size: 1.3rem;
		line-height: 1;
		cursor: pointer;
	}
	.close:hover {
		background: var(--surface-hover);
		color: var(--text);
	}
	.close:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
	}
	header h2 {
		margin: 0;
		font-size: 0.95rem;
		font-weight: 600;
		color: var(--text);
	}
	header p {
		margin: 0.2rem 0 0;
		font-size: 0.75rem;
		color: var(--faint);
	}
	.groups {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 260px), 1fr));
		gap: 0.9rem 1.5rem;
	}
	h3 {
		margin: 0 0 0.35rem;
		font-size: 0.68rem;
		letter-spacing: 0.06em;
		text-transform: uppercase;
		color: var(--muted);
	}
	dl {
		margin: 0;
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 0.28rem 0.6rem;
		align-items: baseline;
	}
	dt {
		white-space: nowrap;
	}
	dd {
		margin: 0;
		font-size: 0.78rem;
		color: var(--text);
		overflow-wrap: anywhere;
	}
	kbd {
		display: inline-block;
		min-width: 1.1em;
		padding: 0.08rem 0.35rem;
		border: 1px solid var(--border);
		border-bottom-width: 2px;
		border-radius: 4px;
		background: var(--surface-sunken);
		color: var(--muted);
		font: inherit;
		font-family: var(--font-code);
		font-size: 0.72rem;
		font-variant-numeric: tabular-nums;
		text-align: center;
	}
	footer {
		font-size: 0.72rem;
		color: var(--faint);
	}
</style>

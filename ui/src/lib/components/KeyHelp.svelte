<script lang="ts">
	import { BINDINGS, type Binding } from '../timeline/keys';
	import ModalDialog from './ModalDialog.svelte';
	import DialogActions from './DialogActions.svelte';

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

	const titleId = `keyhelp-title-${Math.random().toString(36).slice(2, 8)}`;
</script>

<!-- The frame is the page's own (ModalDialog): the browser takes the keyboard into it, closes it on Escape and on a click outside, and paints a
     backdrop. The key that opened it closes it too. -->
<ModalDialog {open} labelledBy={titleId} {onClose} size="xl" padded={false} onOpen={(d) => d.querySelector<HTMLElement>('button.close')?.focus()} onKey={(e) => e.key === '?' && (e.preventDefault(), onClose())}>
	<header>
		<div>
			<h2 id={titleId}>Keyboard commands</h2>
			<p>From the Motif xkl Time and Audio menus.</p>
		</div>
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
	<footer>
		<span>Press <kbd>?</kbd> or <kbd>Esc</kbd> to close.</span>
		<DialogActions flush><button type="button" class="primary close" onclick={onClose}>Close</button></DialogActions>
	</footer>
</ModalDialog>

<style>
	header {
		flex: none;
		display: flex;
		align-items: flex-start;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.9rem 1.1rem 0.4rem 1.25rem;
	}
	/* `auto`, not `0`: a basis of 0% in a dialog with no height of its own collapses to one line in WebKit (the desktop window), while
	   Chromium lays it out. The content sets the height, and the dialog's max-height makes it scroll. */
	.scroll {
		flex: 1 1 auto;
		min-height: 0;
		overflow: auto;
		padding: 0.3rem 1.25rem 0.6rem;
	}
	footer {
		flex: none;
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.5rem 1.25rem 0.8rem;
		border-top: 1px solid var(--border);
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
		color: var(--subtle);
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
		color: var(--subtle);
	}
</style>

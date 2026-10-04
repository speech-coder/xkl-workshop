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
		'Help'
	];
	const byGroup = (g: string): Binding[] => BINDINGS.filter((b) => b.group === g);
</script>

{#if open}
	<div
		class="scrim"
		role="button"
		tabindex="-1"
		aria-label="Close help"
		onclick={(e) => e.target === e.currentTarget && onClose()}
		onkeydown={(e) => e.key === 'Escape' && onClose()}
	>
		<!-- Closing only on a click that lands on the scrim itself, rather than
		     stopping propagation inside the panel, keeps the panel a plain
		     non-interactive container. -->
		<div class="panel" role="dialog" tabindex="-1" aria-label="Keyboard commands">
			<header>
				<h2>Keyboard commands</h2>
				<p>From the Motif xkl Time and Audio menus.</p>
			</header>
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
			<footer>Press <kbd>?</kbd> or <kbd>Esc</kbd> to close.</footer>
		</div>
	</div>
{/if}

<style>
	.scrim {
		position: fixed;
		inset: 0;
		display: grid;
		place-items: center;
		padding: 1.5rem;
		background: rgb(0 0 0 / 0.45);
		border: 0;
		z-index: 50;
	}
	.panel {
		max-width: 640px;
		width: 100%;
		max-height: 100%;
		overflow: auto;
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: 8px;
		padding: 1.1rem 1.25rem;
		text-align: left;
		cursor: default;
	}
	header h2 {
		margin: 0;
		font-size: 0.95rem;
		font-weight: 600;
		color: var(--text);
	}
	header p {
		margin: 0.2rem 0 0.9rem;
		font-size: 0.75rem;
		color: var(--faint);
	}
	.groups {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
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
		margin-top: 1rem;
		font-size: 0.72rem;
		color: var(--faint);
	}
</style>

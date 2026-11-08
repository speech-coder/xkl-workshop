<script lang="ts">
	import type { ThemeMode } from './theme';

	/**
	 * No $app, $env or store imports (W17): the mode arrives as a prop and
	 * changes leave as a callback, so the route owns the state and this
	 * component works outside SvelteKit.
	 */
	let {
		mode,
		onChange
	}: { mode: ThemeMode; onChange: (mode: ThemeMode) => void } = $props();

	const LABEL: Record<ThemeMode, string> = {
		sand: 'Sand',
		light: 'Light',
		dark: 'Dark'
	};
</script>

<div class="toggle" role="group" aria-label="Colour theme">
	{#each ['sand', 'light', 'dark'] as const as option (option)}
		<button
			type="button"
			class:selected={mode === option}
			aria-pressed={mode === option}
			onclick={() => onChange(option)}
		>
			{LABEL[option]}
		</button>
	{/each}
</div>

<style>
	.toggle {
		display: inline-flex;
		border: 1px solid var(--border);
		border-radius: 6px;
		overflow: hidden;
	}
	button {
		border: 0;
		background: transparent;
		color: var(--muted);
		font: inherit;
		font-size: 0.75rem;
		padding: 0.25rem 0.6rem;
		white-space: nowrap;
		cursor: pointer;
	}
	button + button {
		border-left: 1px solid var(--border);
	}
	button:hover {
		background: var(--surface-hover);
		color: var(--text);
	}
	button.selected {
		background: var(--accent-soft);
		color: var(--accent-text);
	}
</style>

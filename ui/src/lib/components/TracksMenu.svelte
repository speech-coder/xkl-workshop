<script lang="ts">
	import { PRESETS, TRACKS, TRACK_INFO, presetOf, type Shown, type Track } from '../tracks/tracks';

	/**
	 * Which tracks of the view are shown (design 15, §4): a button with a check-list, and the presets above it.
	 *
	 * It decides nothing: it says which track was toggled, or which preset was chosen, and the page changes the choice.
	 * The waveform is listed, ticked and dimmed, so it is plain that it is there and why it cannot be turned off. A track
	 * that cannot be turned off now is dimmed with the reason in its tooltip (the lane menu's way), not left out.
	 *
	 * The menu stays open while tracks are ticked, since changing several at once is what it is for; Escape, a click
	 * elsewhere, or choosing a preset closes it. `open` is bindable so that the page can leave its own keys alone while
	 * the menu has the keyboard.
	 */
	let {
		shown,
		reasons = {},
		open = $bindable(false),
		onToggle = (_: Track) => {},
		onPreset = (_: readonly Track[]) => {}
	}: {
		shown: Shown;
		/** Why a track cannot be turned off now (or on), by track. */
		reasons?: Partial<Record<Track, string>>;
		open?: boolean;
		onToggle?: (track: Track) => void;
		onPreset?: (tracks: readonly Track[]) => void;
	} = $props();

	let root = $state<HTMLElement | null>(null);
	let trigger = $state<HTMLButtonElement | null>(null);
	let panel = $state<HTMLDivElement | null>(null);
	let current = $derived(presetOf(shown));

	const items = () => Array.from(panel?.querySelectorAll<HTMLButtonElement>('[role^="menuitem"]:not(:disabled)') ?? []);

	// Opening puts the keyboard in the menu, on the first track that can be changed.
	$effect(() => {
		if (open) panel?.querySelector<HTMLButtonElement>('[data-track]:not(:disabled)')?.focus();
	});

	function close(refocus: boolean) {
		open = false;
		if (refocus) trigger?.focus();
	}

	function keydown(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			e.preventDefault();
			e.stopPropagation();
			close(true);
		} else if (e.key === 'ArrowDown' || e.key === 'ArrowUp' || e.key === 'Home' || e.key === 'End') {
			e.preventDefault();
			const all = items();
			if (!all.length) return;
			const at = all.indexOf(document.activeElement as HTMLButtonElement);
			const next = e.key === 'Home' ? 0 : e.key === 'End' ? all.length - 1 : (at + (e.key === 'ArrowDown' ? 1 : -1) + all.length) % all.length;
			all[next].focus();
		} else if (e.key === 'Tab') {
			close(false);
		}
	}
</script>

<svelte:window onpointerdown={(e) => open && root && !root.contains(e.target as Node) && close(false)} />

<span class="tracks" bind:this={root}>
	<button
		type="button"
		class="xk-button xk-small"
		aria-haspopup="menu"
		aria-expanded={open}
		bind:this={trigger}
		title="Show or hide the tracks of the page"
		onclick={() => (open = !open)}
	>Show ▾</button>
	{#if open}
		<div class="xk-menu" role="menu" aria-label="Show" bind:this={panel} onkeydown={keydown} tabindex="-1">
			<div class="xk-menu-heading" role="presentation">Presets</div>
			{#each PRESETS as p (p.name)}
				<button type="button" class="xk-menu-item" role="menuitemradio" aria-checked={current === p.name} data-preset={p.name} onclick={() => (onPreset(p.tracks), close(true))}>{p.name}</button>
			{/each}
			<hr class="xk-menu-rule" />
			<div class="xk-menu-heading" role="presentation">Tracks</div>
			<button type="button" class="xk-menu-item" role="menuitemcheckbox" aria-checked="true" disabled title="The waveform is always shown, with its time axis">Waveform</button>
			{#each TRACKS as t (t)}
				<button
					type="button"
					class="xk-menu-item"
					role="menuitemcheckbox"
					aria-checked={shown.has(t)}
					data-track={t}
					disabled={!!reasons[t]}
					title={reasons[t] ?? ''}
					onclick={() => onToggle(t)}
				>{TRACK_INFO[t].label}</button>
			{/each}
		</div>
	{/if}
</span>

<style>
	.tracks {
		position: relative;
		display: inline-block;
	}
	/* opens under the button, towards the page's middle: the button is at the right of the header */
	.tracks :global(.xk-menu) {
		top: calc(100% + 0.2rem);
		right: 0;
	}
</style>

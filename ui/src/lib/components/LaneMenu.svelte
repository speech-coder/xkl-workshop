<script lang="ts">
	import type { LaneTools } from '../tiers/lanes';

	/**
	 * The commands of one lane (design 13 §7): opened from the lane's header, by its ⋮ button or a right click. A command that
	 * cannot act is dimmed with the reason in its tooltip, not left out. It decides nothing: it says which was chosen.
	 */
	let {
		lane,
		x,
		y,
		tools,
		onChoose = (_: 'add' | 'properties' | 'up' | 'down' | 'delete') => {},
		onClose = () => {}
	}: {
		lane: string;
		/** Where it opens, in page coordinates. */
		x: number;
		y: number;
		tools: LaneTools;
		onChoose?: (command: 'add' | 'properties' | 'up' | 'down' | 'delete') => void;
		onClose?: () => void;
	} = $props();

	let menu = $state<HTMLDivElement | null>(null);
	const items: { key: 'add' | 'properties' | 'up' | 'down' | 'delete'; label: string }[] = [
		{ key: 'add', label: 'Add lane…' },
		{ key: 'properties', label: 'Properties…' },
		{ key: 'up', label: 'Move up' },
		{ key: 'down', label: 'Move down' },
		{ key: 'delete', label: 'Delete lane…' }
	];

	$effect(() => {
		menu?.querySelector<HTMLButtonElement>('button:not(:disabled)')?.focus();
	});

	function keydown(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			e.preventDefault();
			e.stopPropagation();
			onClose();
		} else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			const buttons = Array.from(menu?.querySelectorAll<HTMLButtonElement>('button:not(:disabled)') ?? []);
			const at = buttons.indexOf(document.activeElement as HTMLButtonElement);
			buttons[(at + (e.key === 'ArrowDown' ? 1 : -1) + buttons.length) % buttons.length]?.focus();
		}
	}
</script>

<svelte:window onpointerdown={(e) => menu && !menu.contains(e.target as Node) && onClose()} />

<div class="lane-menu-popup" role="menu" aria-label="Commands for the lane {lane}" bind:this={menu} style="left: {x}px; top: {y}px" onkeydown={keydown} tabindex="-1">
	{#each items as it (it.key)}
		<span class="item" title={tools[it.key].title}>
			<button type="button" role="menuitem" class:danger={it.key === 'delete'} data-command={it.key} disabled={!tools[it.key].enabled} title={tools[it.key].title} onclick={() => onChoose(it.key)}>{it.label}</button>
		</span>
	{/each}
</div>

<style>
	.lane-menu-popup {
		position: fixed;
		z-index: 30;
		min-width: 11rem;
		padding: 0.25rem;
		border: 1px solid var(--border);
		border-radius: 6px;
		background: var(--surface);
		box-shadow: 0 4px 16px rgb(0 0 0 / 0.18);
		display: flex;
		flex-direction: column;
	}
	.item {
		display: flex;
	}
	button {
		flex: 1;
		text-align: left;
		padding: 0.3rem 0.6rem;
		border: 0;
		border-radius: 4px;
		background: transparent;
		color: var(--text);
		font: inherit;
		cursor: pointer;
	}
	button:hover:not(:disabled),
	button:focus-visible {
		background: var(--surface-hover);
	}
	/* the hover tint is too faint to be the focus indicator (WCAG 2.4.7, 1.4.11: 3:1) */
	button:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: -2px;
	}
	button:disabled {
		color: var(--faint);
		cursor: default;
	}
	button.danger:not(:disabled) {
		color: var(--danger);
	}
</style>

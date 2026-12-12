<script lang="ts" module>
	/**
	 * The page's icons, drawn here and nowhere else (design 16, Q2: no icon library): 24 by 24, stroked, in the colour of the
	 * text they sit in. A shape is a path (its `d`), a circle, or a rectangle. Each has a name, and a button that shows one
	 * alone must also have an accessible name of its own: an icon says nothing to a screen reader.
	 */
	type Shape = ['path', string] | ['circle', number, number, number] | ['rect', number, number, number, number, number];
	export const ICONS = {
		undo: [['path', 'M9 14 4 9l5-5'], ['path', 'M4 9h10.5a5.5 5.5 0 0 1 0 11H11']],
		redo: [['path', 'm15 14 5-5-5-5'], ['path', 'M20 9H9.5a5.5 5.5 0 0 0 0 11H13']],
		plus: [['path', 'M5 12h14'], ['path', 'M12 5v14']],
		merge: [['path', 'm8 6 4-4 4 4'], ['path', 'M12 2v10.3a4 4 0 0 1-1.2 2.9L4 22'], ['path', 'm20 22-5-5']],
		cut: [['circle', 6, 6, 3], ['circle', 6, 18, 3], ['path', 'M20 4 8.1 15.9'], ['path', 'M14.5 14.5 20 20'], ['path', 'M8.1 8.1 12 12']],
		copy: [['rect', 8, 8, 14, 14, 2], ['path', 'M4 16a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2']],
		paste: [['rect', 8, 2, 8, 4, 1], ['path', 'M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2']],
		trash: [['path', 'M3 6h18'], ['path', 'M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6'], ['path', 'M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2']],
		search: [['circle', 11, 11, 8], ['path', 'm21 21-4.3-4.3']],
		nesting: [['rect', 3, 4, 18, 16, 2], ['path', 'M3 10h18'], ['path', 'M9 10v10']],
		save: [['path', 'M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z'], ['path', 'M17 21v-8H7v8'], ['path', 'M7 3v5h8']],
		pointer: [['path', 'm4 4 7.1 17 2.4-7.5L21 11.1z']],
		pencil: [['path', 'M17 3a2.8 2.8 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5z'], ['path', 'm15 5 4 4']],
		check: [['path', 'M20 6 9 17l-5-5']],
		tag: [['path', 'M12.6 2.6A2 2 0 0 0 11.2 2H4a2 2 0 0 0-2 2v7.2a2 2 0 0 0 .6 1.4l8.7 8.7a2.4 2.4 0 0 0 3.4 0l6.6-6.6a2.4 2.4 0 0 0 0-3.4z'], ['circle', 7.5, 7.5, 0.5]],
		warn: [['path', 'm21.7 18-8-14a2 2 0 0 0-3.5 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.7-3'], ['path', 'M12 9v4'], ['path', 'M12 17h.01']],
		chevron: [['path', 'm6 9 6 6 6-6']],
		more: [['circle', 5, 12, 1], ['circle', 12, 12, 1], ['circle', 19, 12, 1]],
		spinner: [['path', 'M21 12a9 9 0 1 1-6.2-8.6']],
		mic: [['path', 'M12 2a3 3 0 0 0-3 3v7a3 3 0 0 0 6 0V5a3 3 0 0 0-3-3z'], ['path', 'M19 10v2a7 7 0 0 1-14 0v-2'], ['path', 'M12 19v3']],
		record: [['circle', 12, 12, 7]],
		play: [['path', 'M6 3l14 9-14 9z']],
		stop: [['rect', 6, 6, 12, 12, 2]]
	} satisfies Record<string, Shape[]>;
	export type IconName = keyof typeof ICONS;
</script>

<script lang="ts">
	/** `filled`: the inside is the colour of the text too (the dot of a recording). */
	let { name, size = '1.1em', filled = false }: { name: IconName; size?: string; filled?: boolean } = $props();
	let shapes = $derived<Shape[]>(ICONS[name]);
</script>

<svg class="icon" class:spin={name === 'spinner'} width={size} height={size} viewBox="0 0 24 24" fill={filled ? 'currentColor' : 'none'} stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">
	{#each shapes as s, i (i)}
		{#if s[0] === 'path'}<path d={s[1]} />{:else if s[0] === 'circle'}<circle cx={s[1]} cy={s[2]} r={s[3]} />{:else}<rect x={s[1]} y={s[2]} width={s[3]} height={s[4]} rx={s[5]} />{/if}
	{/each}
</svg>

<style>
	.icon {
		flex: none;
		vertical-align: -0.15em;
	}
	.spin {
		animation: spin 0.9s linear infinite;
	}
	@keyframes spin {
		to {
			transform: rotate(360deg);
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.spin {
			animation: none;
		}
	}
</style>

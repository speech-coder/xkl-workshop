<script lang="ts">
	import { legendOf, type LegendData } from '../export/legend';

	/**
	 * The legend under a view's figure, for the printed page only (it is not on screen): what the figure is, in words, and a key to its
	 * colours, which are the theme's own so that the key matches the figure.
	 */
	let { data }: { data: LegendData | null } = $props();
	let legend = $derived(data ? legendOf(data) : null);
</script>

{#if legend}
	<div class="legend">
		<strong>{legend.title}</strong>
		{#each legend.lines as line (line)}<p>{line}</p>{/each}
		<ul>
			{#each legend.key as k (k.swatch)}
				<li><span class="swatch {k.swatch}"></span>{k.text}</li>
			{/each}
		</ul>
	</div>
{/if}

<style>
	.legend {
		display: none;
	}
	@media print {
		.legend {
			display: block;
			border-top: 1px solid var(--border);
			padding-top: 0.4rem;
			font-size: 0.8rem;
			color: var(--text);
		}
		p {
			margin: 0.15rem 0 0;
		}
		ul {
			display: flex;
			flex-wrap: wrap;
			gap: 0.2rem 1.2rem;
			margin: 0.35rem 0 0;
			padding: 0;
			list-style: none;
			color: var(--muted);
		}
		.swatch {
			display: inline-block;
			width: 1.6em;
			height: 0.2em;
			margin-right: 0.4em;
			vertical-align: middle;
		}
		.wave {
			background: var(--wave-progress);
		}
		.cursor {
			background: var(--wave-cursor);
		}
		.smoothed {
			background: var(--wave-progress);
		}
		.lpc {
			background: var(--spectrum-lpc);
		}
	}
</style>

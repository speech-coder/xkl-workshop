<script lang="ts">
	import { onMount } from 'svelte';
	import WaveSurfer from 'wavesurfer.js';
	import { sampleToX, type TimelineState } from '../timeline/timeline';

	/**
	 * The waveform lane.
	 *
	 * wavesurfer.js is a CONSUMER of the timeline, not the owner of it (W6).
	 * The route owns the TimelineState; this component reads it and reports
	 * interactions back through callbacks. Data flows one way, which is what
	 * stops wavesurfer's internal zoom and ours from chasing each other.
	 *
	 * No $app, $env or store imports — W17, enforced by eslint. Everything
	 * arrives through props, which is also what lets this component be
	 * embedded outside SvelteKit.
	 */
	let {
		audioUrl,
		timeline,
		height = 128,
		themeKey = '',
		name = 'waveform',
		gutter = '7rem',
		onSeek = (_sample: number) => {},
		onZoom = (_factor: number, _anchorX: number) => {},
		onScroll = (_deltaSamples: number) => {},
		onReady = (_totalSamples: number, _sampleRate: number) => {}
	}: {
		audioUrl: string;
		timeline: TimelineState;
		height?: number;
		name?: string;
		/** Width of the name column. Every lane on the page uses the same one,
		 *  which is what puts a given sample at the same x in all of them. */
		gutter?: string;
		/** Changes when the resolved theme changes, so the canvas is repainted
		 *  in the new palette. wavesurfer draws to a canvas and takes colours
		 *  as strings, so it cannot pick up a CSS variable on its own. */
		themeKey?: string;
		onSeek?: (sample: number) => void;
		onZoom?: (factor: number, anchorX: number) => void;
		onScroll?: (deltaSamples: number) => void;
		onReady?: (totalSamples: number, sampleRate: number) => void;
	} = $props();

	let container = $state<HTMLDivElement | null>(null);
	let ws: WaveSurfer | null = null;
	let ready = $state(false);

	// Colours still live in the stylesheet; they are read back out here
	// because a canvas needs a concrete string. One source, two consumers.
	function palette(el: HTMLElement) {
		const style = getComputedStyle(el);
		const read = (name: string, fallback: string) =>
			style.getPropertyValue(name).trim() || fallback;
		return {
			waveColor: read('--wave', 'rgb(109 74 255 / 0.35)'),
			progressColor: read('--wave-progress', 'rgb(109 74 255)'),
			cursorColor: read('--wave-cursor', 'rgb(109 74 255)')
		};
	}

	onMount(() => {
		if (!container) return;

		ws = WaveSurfer.create({
			container,
			height,
			...palette(container),
			cursorWidth: 2,
			normalize: true,
			// We do the scrolling. wavesurfer's own autoScroll would fight the
			// timeline for control of the viewport.
			autoScroll: false,
			autoCenter: false,
			url: audioUrl
		});

		ws.on('ready', () => {
			ready = true;
			const decoded = ws!.getDecodedData();
			if (decoded) onReady(decoded.length, decoded.sampleRate);
		});

		// Report the click as a SAMPLE, not a time. The route owns the
		// conversion and the units (W7), so a lane never invents its own.
		ws.on('click', (relativeX: number) => {
			const decoded = ws!.getDecodedData();
			if (!decoded) return;
			onSeek(Math.round(relativeX * decoded.length));
		});

		return () => {
			ws?.destroy();
			ws = null;
		};
	});

	// Drive wavesurfer from the timeline. wavesurfer measures zoom in pixels
	// per second; the timeline measures it in samples per pixel, which is the
	// unit the analysis actually uses.
	$effect(() => {
		if (!ws || !ready) return;
		const pxPerSec = timeline.sampleRate / timeline.samplesPerPixel;
		try {
			ws.zoom(pxPerSec);
			ws.setScroll(sampleToX({ ...timeline, viewStartSample: 0 }, timeline.viewStartSample));
		} catch {
			// zoom() throws before a waveform is decoded; the next effect run
			// after 'ready' applies it.
		}
	});

	// Repaint on a theme change. Reading `themeKey` is what subscribes this
	// effect to it; the value itself is not used, only the fact that it moved.
	$effect(() => {
		void themeKey;
		if (!ws || !container) return;
		ws.setOptions(palette(container));
	});

	function handleWheel(event: WheelEvent) {
		const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
		const x = event.clientX - rect.left;
		if (event.ctrlKey || event.metaKey) {
			event.preventDefault();
			// Zoom about the pointer, so the sample under it stays under it.
			onZoom(event.deltaY < 0 ? 1.2 : 1 / 1.2, x);
		} else if (Math.abs(event.deltaX) > Math.abs(event.deltaY)) {
			event.preventDefault();
			onScroll(Math.round(event.deltaX * timeline.samplesPerPixel));
		}
	}
</script>

<div class="lane" style="height: {height}px">
	<div class="name" style="flex-basis: {gutter}">{name}</div>
	<div class="track" onwheel={handleWheel} role="presentation">
		<div bind:this={container} class="surface"></div>
		{#if !ready}
			<div class="placeholder">{audioUrl ? 'Loading…' : 'No audio'}</div>
		{/if}
	</div>
</div>

<style>
	.lane {
		display: flex;
		align-items: stretch;
		overflow: hidden;
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: 6px;
	}
	.name {
		flex-grow: 0;
		flex-shrink: 0;
		display: flex;
		align-items: center;
		padding: 0 0.75rem;
		border-right: 1px solid var(--border);
		background: var(--surface-sunken);
		color: var(--muted);
		font-size: 0.7rem;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}
	.track {
		position: relative;
		flex: 1;
		min-width: 0;
		overflow: hidden;
	}
	.surface {
		width: 100%;
		height: 100%;
	}
	.placeholder {
		position: absolute;
		inset: 0;
		display: grid;
		place-items: center;
		color: var(--muted);
		font-size: 0.85rem;
		pointer-events: none;
	}
</style>

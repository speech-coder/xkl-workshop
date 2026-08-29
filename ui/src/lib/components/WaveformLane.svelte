<script lang="ts">
	import { onMount } from 'svelte';
	import WaveSurfer from 'wavesurfer.js';
	import { sampleToX, spanToWidth, xToSample, type TimelineState } from '../timeline/timeline';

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
		cursorSample = null,
		selectionStart = null,
		selectionEnd = null,
		onSeek = (_sample: number) => {},
		onScroll = (_deltaSamples: number) => {},
		onReady = () => {}
	}: {
		audioUrl: string;
		timeline: TimelineState;
		height?: number;
		name?: string;
		/** Drawn by us, on our timeline, rather than by wavesurfer on its own
		 *  - so the cursor and the region sit exactly where the tier and time
		 *  lanes put the same samples (W6). */
		cursorSample?: number | null;
		selectionStart?: number | null;
		selectionEnd?: number | null;
		/** Width of the name column. Every lane on the page uses the same one,
		 *  which is what puts a given sample at the same x in all of them. */
		gutter?: string;
		/** Changes when the resolved theme changes, so the canvas is repainted
		 *  in the new palette. wavesurfer draws to a canvas and takes colours
		 *  as strings, so it cannot pick up a CSS variable on its own. */
		themeKey?: string;
		onSeek?: (sample: number) => void;
		onScroll?: (deltaSamples: number) => void;
		/** Fired once the waveform is drawn. Deliberately carries NO length or
		 *  rate: the browser decodes at the AudioContext's rate, commonly
		 *  48 kHz, so those numbers are not in the domain the service and the
		 *  timeline speak. The manifest is the authority on both (4.3), and
		 *  handing out the decoded pair invited exactly the bug that put the
		 *  cursor somewhere other than the click. */
		onReady?: () => void;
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
			// wavesurfer draws the waveform and nothing else. Its own cursor
			// and its own click-to-seek are both switched off, because there
			// must be exactly one time cursor and it must be the one the other
			// lanes are reading - ours, positioned from the timeline (W6).
			cursorWidth: 0,
			interact: false,
			normalize: true,
			// We do the scrolling. wavesurfer's own autoScroll would fight the
			// timeline for control of the viewport.
			autoScroll: false,
			autoCenter: false,
			url: audioUrl
		});

		ws.on('ready', () => {
			ready = true;
			onReady();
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

	/**
	 * Playback, driven from the keyboard by the route (p, P, 0, space).
	 *
	 * Exposed as functions rather than as props-that-are-commands because
	 * playing is an event, not a state: a `playing` prop would have to be
	 * toggled back by whoever set it, and would replay on every unrelated
	 * re-render. bind:this keeps W17 intact - still no $app, $env or stores.
	 */
	export function playPause() {
		ws?.playPause();
	}

	export function playAll() {
		if (!ws) return;
		ws.setTime(0);
		ws.play();
	}

	export function playRegion(startSample: number, endSample: number) {
		if (!ws) return;
		const rate = timeline.sampleRate;
		ws.play(startSample / rate, endSample / rate);
	}

	export function stop() {
		ws?.stop();
	}

	/** Sample positions of our own overlay, in lane pixels. */
	let cursorX = $derived(cursorSample === null ? null : sampleToX(timeline, cursorSample));
	let region = $derived.by(() => {
		if (selectionStart === null || selectionEnd === null) return null;
		const lo = Math.min(selectionStart, selectionEnd);
		const hi = Math.max(selectionStart, selectionEnd);
		if (hi <= lo) return null;
		return { x: sampleToX(timeline, lo), w: spanToWidth(timeline, lo, hi) };
	});

	/**
	 * The wheel pans. It does not zoom.
	 *
	 * Ctrl+wheel used to zoom here, which was a mistake: Ctrl+wheel is the
	 * browser's own page zoom, a genuine accessibility control, and taking it
	 * over means either fighting it or - as happened - doing both at once.
	 * Zoom belongs to the up and down arrows, which is where the Motif xkl put
	 * it anyway.
	 *
	 * Either wheel axis pans, so a plain mouse with only a vertical wheel can
	 * move along the signal. That was the real gap: before this there was no
	 * way at all to pan without a trackpad.
	 */
	/**
	 * Report the click as a SAMPLE, computed from our own timeline.
	 *
	 * It used to come from wavesurfer's click event as
	 * `relativeX * decodedData.length`, which was wrong twice over. The
	 * browser decodes at the AudioContext's rate - commonly 48 kHz - so
	 * `decoded.length` is not in the 16 kHz domain the service and every other
	 * lane speak; and `relativeX` is a fraction of the whole waveform, not of
	 * the visible viewport, so it drifted further the more you zoomed. The
	 * cursor landed somewhere other than where you clicked, and the readouts
	 * duly reported that other place.
	 *
	 * xToSample is the same function the tier and time lanes position through,
	 * so a click now lands exactly under the pointer at every zoom.
	 */
	function handleClick(event: MouseEvent) {
		const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
		onSeek(xToSample(timeline, event.clientX - rect.left));
	}

	function handleWheel(event: WheelEvent) {
		if (event.ctrlKey || event.metaKey) return; // the browser's, not ours
		const delta = Math.abs(event.deltaX) > Math.abs(event.deltaY)
			? event.deltaX
			: event.deltaY;
		if (delta === 0) return;
		event.preventDefault();
		onScroll(Math.round(delta * timeline.samplesPerPixel));
	}
</script>

<div class="lane" style="height: {height}px">
	<div class="name" style="flex-basis: {gutter}">{name}</div>
	<div class="track" onwheel={handleWheel} onclick={handleClick} role="presentation">
		<div bind:this={container} class="surface"></div>
		{#if region}
			<div class="region" style="left: {region.x}px; width: {region.w}px"></div>
		{/if}
		{#if cursorX !== null}
			<div class="cursor" style="left: {cursorX}px"></div>
		{/if}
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
	/* w -> e, the original's selected region. */
	.region {
		position: absolute;
		top: 0;
		bottom: 0;
		background: var(--accent-soft);
		border-left: 1px solid var(--accent);
		border-right: 1px solid var(--accent);
		pointer-events: none;
	}
	.cursor {
		position: absolute;
		top: 0;
		bottom: 0;
		width: 1px;
		background: var(--wave-cursor);
		pointer-events: none;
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

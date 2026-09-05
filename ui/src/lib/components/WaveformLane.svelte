<script lang="ts">
	import { onMount } from 'svelte';
	import { sampleToX, spanToWidth, xToSample, type TimelineState } from '../timeline/timeline';
	import { decodeAtRate, type DecodedAudio } from '../waveform/decode';
	import {
		amplitudeTicks,
		bridgeColumns,
		columns,
		samplePoints,
		showsIndividualSamples,
		wheelPixels,
		windowCurve,
		xklAmplitude
	} from '../waveform/render';

	/**
	 * The waveform lane, drawn on a canvas (W14).
	 *
	 * This replaced wavesurfer.js, for reasons that were about correctness
	 * rather than taste:
	 *
	 *   - it drew a MIRRORED envelope. Speech is asymmetric about zero and
	 *     that asymmetry is the shape of the glottal pulse; plotting
	 *     |amplitude| on both sides throws the information away.
	 *   - it drew that envelope at every zoom, so at ten pixels per sample it
	 *     was taking a min and a max over less than one sample. The Motif
	 *     application draws the samples themselves once there is room.
	 *   - its geometry lived in its own decoded-sample domain, which is not
	 *     the domain the analysis, the manifest and the other lanes use.
	 *
	 * What the original shows and a general waveform widget does not: the
	 * signed samples, an amplitude axis in xkl's own units, and the analysis
	 * window laid over the cursor so it is visible exactly what the spectral
	 * slice is weighting.
	 *
	 * No $app, $env or store imports (W17).
	 */
	let {
		audioUrl,
		timeline,
		height = 160,
		themeKey = '',
		name = 'waveform',
		gutter = '7rem',
		cursorSample = null,
		selectionStart = null,
		selectionEnd = null,
		windowSamples = 0,
		onSeek = (_sample: number) => {},
		onScroll = (_deltaSamples: number) => {},
		onNudgeCursor = (_deltaSamples: number) => {},
		onReady = () => {},
		onTrackWidth = (_px: number) => {}
	}: {
		audioUrl: string;
		timeline: TimelineState;
		height?: number;
		/** Changes when the theme changes, so the canvas repaints in the new
		 *  palette. A canvas takes colours as strings and cannot follow a CSS
		 *  variable on its own. */
		themeKey?: string;
		name?: string;
		gutter?: string;
		cursorSample?: number | null;
		selectionStart?: number | null;
		selectionEnd?: number | null;
		/** Width of the analysis window to overlay at the cursor. 0 draws none. */
		windowSamples?: number;
		onSeek?: (sample: number) => void;
		/** Shift + wheel: move the window, leaving the cursor alone. */
		onScroll?: (deltaSamples: number) => void;
		/** Wheel: move the cursor, as every other control here does. */
		onNudgeCursor?: (deltaSamples: number) => void;
		onReady?: () => void;
		onTrackWidth?: (px: number) => void;
	} = $props();

	let canvas = $state<HTMLCanvasElement | null>(null);
	let audio = $state<HTMLAudioElement | null>(null);
	let trackWidth = $state(0);
	let decoded = $state<DecodedAudio | null>(null);
	let error = $state<string | null>(null);
	let stopAt = $state<number | null>(null);

	$effect(() => {
		if (trackWidth > 0) onTrackWidth(trackWidth);
	});

	// Decode whenever the file changes, at the timeline's rate so that index i
	// is sample i. The controller aborts a decode still running when the
	// selection moves on, so a slow file cannot overwrite a newer one.
	$effect(() => {
		const url = audioUrl;
		const rate = timeline.sampleRate;
		if (!url || !rate) return;
		const ac = new AbortController();
		decoded = null;
		error = null;
		decodeAtRate(url, rate, ac.signal)
			.then((got) => {
				decoded = got;
				onReady();
			})
			.catch((e) => {
				if (!ac.signal.aborted) error = String(e);
			});
		return () => ac.abort();
	});

	/**
	 * Colours still live in the stylesheet; a canvas needs concrete strings, so
	 * they are read back out here.
	 *
	 * The fallback is the element's own resolved `color` rather than a literal.
	 * A literal cannot follow the palette - which is the whole reason the token
	 * test forbids one in a component - and a missing token then shows up as
	 * visibly wrong in the right theme instead of subtly wrong in one of them.
	 * tokens.test.ts already proves every name below is defined in all four
	 * palettes, so this only covers a stylesheet that failed to load at all.
	 */
	function palette(el: HTMLElement) {
		const s = getComputedStyle(el);
		const fallback = s.color;
		const read = (n: string) => s.getPropertyValue(n).trim() || fallback;
		return {
			wave: read('--wave'),
			line: read('--wave-progress'),
			cursor: read('--wave-cursor'),
			accentSoft: read('--accent-soft'),
			grid: read('--tick'),
			axis: read('--tick-major'),
			muted: read('--muted'),
			text: read('--text')
		};
	}

	function draw() {
		const el = canvas;
		if (!el || trackWidth <= 0) return;
		const dpr = window.devicePixelRatio || 1;
		const w = trackWidth;
		const h = height;
		if (el.width !== Math.round(w * dpr) || el.height !== Math.round(h * dpr)) {
			el.width = Math.round(w * dpr);
			el.height = Math.round(h * dpr);
		}
		const g = el.getContext('2d');
		if (!g) return;
		g.setTransform(dpr, 0, 0, dpr, 0, 0);
		g.clearRect(0, 0, w, h);

		const c = palette(el);
		const mid = h / 2;
		const data = decoded;
		// Scale to the signal's own peak, never below a floor - a quiet file
		// otherwise draws as a flat line and reads as silence.
		const peak = Math.max(data?.peak ?? 1, 0.02);
		const toY = (v: number) => mid - (v / peak) * (mid - 10);

		// --- amplitude grid, in xkl units (help.h:37) -----------------------
		g.font = '10px system-ui, sans-serif';
		g.textBaseline = 'middle';
		for (const value of amplitudeTicks(xklAmplitude(peak))) {
			const y = toY(value / xklAmplitude(1));
			g.strokeStyle = value === 0 ? c.axis : c.grid;
			g.beginPath();
			g.moveTo(0, Math.round(y) + 0.5);
			g.lineTo(w, Math.round(y) + 0.5);
			g.stroke();
			if (value !== 0) {
				g.fillStyle = c.muted;
				g.fillText(String(value), 4, y - 6);
			}
		}

		if (!data) return;

		// --- selected region w->e -------------------------------------------
		if (selectionStart !== null && selectionEnd !== null) {
			const lo = Math.min(selectionStart, selectionEnd);
			const hi = Math.max(selectionStart, selectionEnd);
			if (hi > lo) {
				g.fillStyle = c.accentSoft;
				g.fillRect(sampleToX(timeline, lo), 0, spanToWidth(timeline, lo, hi), h);
			}
		}

		// --- the signal ------------------------------------------------------
		if (showsIndividualSamples(timeline)) {
			// A line through the actual samples. This is the case the envelope
			// renderer got wrong: at ten pixels per sample there is nothing to
			// take a min and a max over.
			const pts = samplePoints(data.samples, timeline, w);
			g.strokeStyle = c.line;
			g.lineWidth = 1;
			g.beginPath();
			pts.forEach((p, i) => (i ? g.lineTo(p.x, toY(p.v)) : g.moveTo(p.x, toY(p.v))));
			g.stroke();
		} else {
			// Signed min/max per column, joined so the outline is continuous.
			// Not mirrored: a column of wholly positive samples is drawn
			// wholly above the axis.
			g.fillStyle = c.wave;
			const cols = bridgeColumns(columns(data.samples, timeline, w));
			for (const [px, col] of cols.entries()) {
				if (!col) continue;
				const top = toY(col.max);
				g.fillRect(px, top, 1, Math.max(1, toY(col.min) - top));
			}
		}

		// --- the analysis window over the cursor -----------------------------
		// What the spectral slice is actually weighting, drawn the way the
		// Motif application draws it.
		if (cursorSample !== null && windowSamples > 0) {
			const curve = windowCurve(timeline, cursorSample, windowSamples);
			g.strokeStyle = c.cursor;
			g.lineWidth = 1.25;
			g.beginPath();
			curve.forEach((p, i) =>
				i ? g.lineTo(p.x, mid - p.y * (mid - 10)) : g.moveTo(p.x, mid - p.y * (mid - 10))
			);
			g.stroke();
		}

		// --- cursor, and its reading -----------------------------------------
		if (cursorSample !== null) {
			const x = sampleToX(timeline, cursorSample);
			g.strokeStyle = c.cursor;
			g.lineWidth = 1;
			g.beginPath();
			g.moveTo(Math.round(x) + 0.5, 0);
			g.lineTo(Math.round(x) + 0.5, h);
			g.stroke();

			// "3348.00 ms (981)" - the original's label. The number in
			// parentheses is the AMPLITUDE at the cursor, not the sample index
			// (xspec_util.c:2363).
			const v = data.samples[cursorSample];
			if (v !== undefined) {
				const label = `${((cursorSample / timeline.sampleRate) * 1000).toFixed(2)} ms (${Math.round(xklAmplitude(v))})`;
				g.fillStyle = c.text;
				g.textBaseline = 'top';
				g.fillText(label, Math.min(x + 5, w - g.measureText(label).width - 4), 4);
			}
		}
	}

	// Redraw on anything that changes the picture. themeKey is read for its
	// dependency, not its value.
	$effect(() => {
		void [timeline, decoded, cursorSample, selectionStart, selectionEnd, windowSamples, themeKey, trackWidth, height];
		draw();
	});

	onMount(() => {
		const onResize = () => draw();
		window.addEventListener('resize', onResize);
		return () => window.removeEventListener('resize', onResize);
	});

	/** Playback. A plain audio element: the canvas draws, this makes sound. */
	export function playPause() {
		if (!audio) return;
		if (audio.paused) audio.play();
		else audio.pause();
	}
	export function playAll() {
		if (!audio) return;
		stopAt = null;
		audio.currentTime = 0;
		audio.play();
	}
	export function playRegion(startSample: number, endSample: number) {
		if (!audio) return;
		stopAt = endSample / timeline.sampleRate;
		audio.currentTime = startSample / timeline.sampleRate;
		audio.play();
	}
	export function stop() {
		if (!audio) return;
		stopAt = null;
		audio.pause();
		audio.currentTime = 0;
	}

	function onTimeUpdate() {
		if (stopAt !== null && audio && audio.currentTime >= stopAt) {
			audio.pause();
			stopAt = null;
		}
	}

	function handleClick(event: MouseEvent) {
		const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
		onSeek(xToSample(timeline, event.clientX - rect.left));
	}

	/**
	 * The wheel moves the CURSOR, and the window follows only if the cursor
	 * would leave it - the same rule as b/f and the arrow keys, which is the
	 * Motif application's own (see keys.ts). A wheel that panned the view
	 * instead was the one control in this app that did something else.
	 *
	 * Shift holds the cursor still and moves the window, for looking ahead
	 * without giving up the instant being analysed.
	 */
	function handleWheel(event: WheelEvent) {
		if (event.ctrlKey || event.metaKey) return; // the browser's page zoom
		// deltaY is not pixels until wheelPixels says what it is - see there.
		const px = wheelPixels(event, trackWidth || 1);
		if (px === 0) return;
		event.preventDefault();
		// The lane reports the gesture in samples; what it MEANS - how far a
		// notch should carry the cursor - is navigation policy and belongs to
		// the owner of the navigation state, not to a lane.
		const samples = Math.round(px * timeline.samplesPerPixel);
		if (event.shiftKey) onScroll(samples);
		else onNudgeCursor(samples);
	}
</script>

<audio bind:this={audio} src={audioUrl} preload="auto" ontimeupdate={onTimeUpdate}></audio>

<!-- The wheel is bound to the whole lane, not just the drawing area: a pointer
     resting over the name column is still over the waveform as far as anyone
     using it is concerned. -->
<div class="lane" style="height: {height}px" onwheel={handleWheel} role="presentation">
	<div class="name" style="flex-basis: {gutter}">{name}</div>
	<div class="track" bind:clientWidth={trackWidth} onclick={handleClick} role="presentation">
		<canvas bind:this={canvas} style="width: 100%; height: {height}px"></canvas>
		{#if error}
			<div class="placeholder">{error}</div>
		{:else if !decoded}
			<div class="placeholder">{audioUrl ? 'Decoding…' : 'No audio'}</div>
		{/if}
	</div>
</div>

<style>
	audio {
		display: none;
	}
	.lane {
		display: flex;
		align-items: stretch;
		overflow: hidden;
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: 6px;
	}
	.name {
		position: relative;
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
	canvas {
		display: block;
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

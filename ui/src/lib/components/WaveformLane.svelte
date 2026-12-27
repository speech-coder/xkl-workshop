<script lang="ts">
	import { onSoundReset } from '../audio/wasreset';
	import { report } from '../log';
	import { canvasFont } from '../theme/fonts';
	import { onDestroy, onMount } from 'svelte';
	import { createBlobSource, needsBlobSource } from '../audio/source';
	import { sampleToX, spanToWidth, type TimelineState } from '../timeline/timeline';
	import { describeLoadError, playFailed } from '../audio/playerror';
	import { watchStall } from '../audio/devices';
	import type { DecodedAudio } from '../waveform/decode';
	import {
		amplitudeTicks,
		bridgeColumns,
		columns,
		samplePoints,
		showsIndividualSamples,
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
		decoded = null,
		error = null,
		name = 'waveform',
		gutter = '7rem',
		cursorSample = null,
		endSample = null,
		selectionStart = null,
		selectionEnd = null,
		windowSamples = 0,

		onTrackWidth = (_px: number) => {},
		onPlayError = (_message: string) => {},
		spanReadout = null,
		onPress = null,
		onDrag = null,
		onRelease = null,
		onAbort = null,
		onDouble = null
	}: {
		audioUrl: string;
		timeline: TimelineState;
		height?: number;
		/** Changes when the theme changes, so the canvas repaints in the new
		 *  palette. A canvas takes colours as strings and cannot follow a CSS
		 *  variable on its own. */
		themeKey?: string;
		/** Decoded PCM, owned by the route. Decoding here meant re-running it
		 *  on every view change - the timeline object is replaced on each zoom,
		 *  scroll and cursor move - and a second waveform panel would have
		 *  decoded the same file again. One decode per file, shared. */
		decoded?: DecodedAudio | null;
		error?: string | null;
		name?: string;
		gutter?: string;
		cursorSample?: number | null;
		/** The end of the interval just selected, drawn as a thin line (tiers/endmark.ts); null draws none. */
		endSample?: number | null;
		selectionStart?: number | null;
		selectionEnd?: number | null;
		/** Width of the analysis window to overlay at the cursor. 0 draws none. */
		windowSamples?: number;
		onTrackWidth?: (px: number) => void;
		/** The system would not play (no output device, the sound server, its autoplay rule): what to tell the person. It is also logged to the console. */
		onPlayError?: (message: string) => void;
		/** The length of the span being dragged, drawn over it (design 17); null when none is. */
		spanReadout?: string | null;
		/** The pointer, for dragging a span over the waveform (the page decides what it means). Each is given the track element. */
		onPress?: ((e: PointerEvent, track: HTMLElement) => void) | null;
		onDrag?: ((e: PointerEvent, track: HTMLElement) => void) | null;
		onRelease?: ((e: PointerEvent, track: HTMLElement) => void) | null;
		onAbort?: (() => void) | null;
		onDouble?: ((e: MouseEvent, track: HTMLElement) => void) | null;
	} = $props();

	let canvas = $state<HTMLCanvasElement | null>(null);
	let audio = $state<HTMLAudioElement | null>(null);
	let trackWidth = $state(0);
	let stopAt = $state<number | null>(null);

	$effect(() => {
		if (trackWidth > 0) onTrackWidth(trackWidth);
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
			intervalEnd: read('--interval-end'),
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
		g.font = canvasFont(getComputedStyle(el), '10px', 'ui');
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
				if (spanReadout) {
					g.fillStyle = c.text;
					g.textBaseline = 'bottom';
					g.fillText(spanReadout, Math.max(2, Math.min(sampleToX(timeline, lo) + 4, w - g.measureText(spanReadout).width - 4)), h - 4);
				}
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

		// --- the end of the interval just selected -----------------------------
		if (endSample !== null) {
			const x = Math.round(sampleToX(timeline, endSample)) + 0.5;
			if (x >= 0 && x <= w) {
				g.strokeStyle = c.intervalEnd;
				g.lineWidth = 1;
				g.beginPath();
				g.moveTo(x, 0);
				g.lineTo(x, h);
				g.stroke();
			}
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
		void [timeline, decoded, cursorSample, endSample, selectionStart, selectionEnd, spanReadout, windowSamples, themeKey, trackWidth, height];
		draw();
	});

	onMount(() => {
		const onResize = () => draw();
		window.addEventListener('resize', onResize);
		return () => window.removeEventListener('resize', onResize);
	});

	/**
	 * Playback. A plain audio element: the canvas draws, this makes sound.
	 *
	 * In a browser the element streams `audioUrl` itself. Where the page is not served over
	 * http (the desktop shell) the element cannot play from the page's own scheme, so the
	 * bytes are fetched into a blob URL on the first play and the element is pointed at that
	 * (see audio/source.ts). The first press then waits for the fetch; later ones do not.
	 */
	const blobMode = needsBlobSource();
	const blobs = createBlobSource();
	onDestroy(() => blobs.release());
	$effect(() => {
		void audioUrl; // another recording: drop the bytes of the last one
		blobs.release();
	});

	function withSource(go: (a: HTMLAudioElement) => void) {
		const el = audio;
		if (!el) return;
		if (!blobMode) return go(el);
		const wanted = audioUrl;
		blobs.load(wanted).then(
			(objectUrl) => {
				if (wanted !== audioUrl) return; // the person moved on while it loaded
				if (el.src !== objectUrl) el.src = objectUrl;
				go(el);
			},
			(e) => {
				report('error', 'Play: the sound could not be played', e);
				onPlayError(describeLoadError(e));
			}
		);
	}

	/** play(), and what the system says when it refuses is told (an interrupted play is not a failure). */
	// No warning from the list of output devices (W141): WebKitGTK lists none even while it plays, and WKWebView none at all. A sound that
	// does not come out is told by what it does: refused, failing, or not moving (watchStall).
	let stopWatching: (() => void) | null = null;
	// After a play that stalled or failed, the next one rebuilds the element's playback (W142). The web view keeps its pipeline, and with it
	// its connection to the sound server: under WSLg, once that server was restarted (desktop/wslg-audio-reset.sh) the old connection
	// went nowhere, and every later play played a scrap of what was buffered, or nothing, until the app was restarted.
	let rebuild = false;
	$effect(() =>
		onSoundReset(() => {
			stopWatching?.();
			stopWatching = null;
			stop();
			rebuild = true;
		})
	);
	function failed(message: string) {
		rebuild = true;
		onPlayError(message);
	}
	/**
	 * A new pipeline for the same source, at the same time: the source let go and loaded again. The time is set at once (the spec keeps it
	 * as where to start) and again when the metadata is there, for a web view that drops a seek made before it; a newer play cancels that.
	 */
	let seekAgain: (() => void) | null = null;
	function rebuilt(a: HTMLAudioElement) {
		const src = a.getAttribute('src');
		const at = a.currentTime;
		a.pause();
		a.removeAttribute('src');
		a.load();
		if (src !== null) a.setAttribute('src', src);
		a.load();
		a.currentTime = at;
		const again = () => {
			seekAgain = null;
			if (Math.abs(a.currentTime - at) > 0.001) a.currentTime = at;
		};
		a.addEventListener('loadedmetadata', again, { once: true });
		seekAgain = () => a.removeEventListener('loadedmetadata', again);
	}
	function start(a: HTMLAudioElement) {
		stopWatching?.();
		stopWatching = null;
		if (rebuild) {
			rebuild = false;
			rebuilt(a);
		}
		a.play()?.then(
			() => (stopWatching = watchStall(a, failed)),
			(e) => {
				if (e?.name !== 'AbortError') failed(playFailed('Play', e));
			}
		);
	}
	/** Every play but the one just rebuilt starts where it was told: a rebuild's late seek must not move it. */
	function cancelSeekAgain() {
		seekAgain?.();
		seekAgain = null;
	}
	export function playPause() {
		withSource((a) => {
			cancelSeekAgain();
			if (a.paused) start(a);
			else a.pause();
		});
	}
	export function playAll() {
		withSource((a) => {
			cancelSeekAgain();
			stopAt = null;
			a.currentTime = 0;
			start(a);
		});
	}
	export function playRegion(startSample: number, endSample: number) {
		withSource((a) => {
			cancelSeekAgain();
			stopAt = endSample / timeline.sampleRate;
			a.currentTime = startSample / timeline.sampleRate;
			start(a);
		});
	}
	export function stop() {
		if (!audio) return;
		cancelSeekAgain();
		stopAt = null;
		audio.pause();
		audio.currentTime = 0;
	}

	function onElementError() {
		if (audio?.error) failed(playFailed('Audio element', audio.error));
	}
	function onTimeUpdate() {
		if (stopAt !== null && audio && audio.currentTime >= stopAt) {
			audio.pause();
			stopAt = null;
		}
	}

</script>

<!-- preload="none": the route already fetches and decodes this file to draw
     it, and an eager audio element fetched it twice more - a range probe and
     the whole thing - for a playback that may never happen. It loads on the
     first p, P or space instead. -->
<audio bind:this={audio} src={blobMode ? undefined : audioUrl} preload="none" ontimeupdate={onTimeUpdate} onerror={onElementError}></audio>

<div class="lane" style="height: {height}px">
	<div class="name" style="flex-basis: {gutter}">{name}</div>
	<div
		class="track"
		data-timeline
		data-signal="waveform"
		bind:clientWidth={trackWidth}
		onpointerdown={(e) => onPress?.(e, e.currentTarget)}
		onpointermove={(e) => onDrag?.(e, e.currentTarget)}
		onpointerup={(e) => onRelease?.(e, e.currentTarget)}
		onpointercancel={() => onAbort?.()}
		ondblclick={(e) => onDouble?.(e, e.currentTarget)}
		role="presentation"
	>
		<!-- svelte-ignore a11y_no_interactive_element_to_noninteractive_role (ARIA in HTML allows role=img on a canvas that only draws) -->
		<canvas bind:this={canvas} role="img" aria-label="{name} plot" style="width: 100%; height: {height}px"></canvas>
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
		touch-action: pan-y;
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

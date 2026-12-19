<script lang="ts">
	import { onDestroy } from 'svelte';
	import { canvasFont } from '../theme/fonts';
	import { sampleToX, type TimelineState } from '../timeline/timeline';
	import { spectrogram, type GramResult } from '../api/client';
	import {
		buildImage,
		channelHz,
		chooseParams,
		DEFAULT_WINDOW_MS,
		parseRgb,
		maxOf,
		shadingFrom,
		type Rgb
	} from '../spectrogram/gram';

	/**
	 * The spectrogram, on a canvas (W14).
	 *
	 * It fetches only the VISIBLE range, at a hop matched to the zoom, so a
	 * request costs the same for six seconds or twenty minutes - see
	 * chooseParams. Re-requested on zoom and scroll, debounced and with the
	 * previous request aborted (W15): dragging a zoom fires and abandons
	 * dozens, and a slow early one must not paint over a fast later one.
	 *
	 * No $app, $env or store imports (W17).
	 */
	let {
		item,
		timeline,
		width,
		cursorSample = null,
		endSample = null,
		height = 180,
		gutter = '7rem',
		name = 'spectrogram',
		themeKey = '',
		rangeDb = 50,
		shiftDb = 0,
		levels = 0,
		gamma = 1,
		windowMs = DEFAULT_WINDOW_MS,
		onGram = null
	}: {
		item: string | null;
		timeline: TimelineState;
		width: number;
		cursorSample?: number | null;
		/** The end of the interval just selected, drawn as a thin line (tiers/endmark.ts); null draws none. */
		endSample?: number | null;
		height?: number;
		gutter?: string;
		name?: string;
		themeKey?: string;
		/** Width of the shaded window, in dB: maxmag - minmag in the original. */
		rangeDb?: number;
		/** Slides that window up or down, which is what the original's lighten
		 *  and darken do - it moves both ends together. */
		shiftDb?: number;
		/** Grey steps. 9 reproduces xkl's numcol and its stylised look; 0 is a
		 *  smooth ramp, which no version of xkl could draw. */
		levels?: number;
		/** Shapes the curve before quantising: below 1 lifts quiet detail. */
		gamma?: number;
		/** 6.4 ms is wideband and shows glottal pulses; 25.6 ms is narrowband
		 *  and shows harmonics. Two pictures, not a better and a worse. */
		windowMs?: number;
		/** Each reply as it is drawn, with the recording it is of: the tip over the signal reads the cell under the pointer (W137).
		 *  null when there is nothing to read: a failed request, or the lane gone. */
		onGram?: ((item: string | null, gram: GramResult | null) => void) | null;
	} = $props();

	let canvas = $state<HTMLCanvasElement | null>(null);
	// a hidden lane leaves nothing behind for the tip to read
	onDestroy(() => onGram?.(null, null));
	let gram = $state<GramResult | null>(null);
	let error = $state<string | null>(null);
	let pending = $state(false);

	// The request the current picture came from, so a scroll that changes
	// nothing material does not refetch.
	let served = '';

	/**
	 * The dB the shading is anchored on: the loudest value seen for this file
	 * at these parameters, kept ACROSS zooms.
	 *
	 * Anchoring on each view's own maximum made the picture lose its white as
	 * you zoomed in - a narrow view of a vowel spans less than the shading
	 * range, so nothing in it reaches the floor. Holding the anchor makes the
	 * mapping stable, which is what the original gets from having absolute
	 * minmag and maxmag.
	 *
	 * It only ever RISES within a file. The app opens on the whole signal, so
	 * the first fetch already sees the loudest frame; a later, louder view
	 * raises it and zooming back in does not lower it again.
	 */
	let anchorDb = $state<number | null>(null);
	let anchorKey = '';

	let params = $derived(chooseParams(timeline, width, windowMs));
	let visible = $derived({
		from: Math.max(0, Math.floor(timeline.viewStartSample)),
		to: Math.min(timeline.totalSamples, Math.ceil(timeline.viewStartSample + width * timeline.samplesPerPixel))
	});

	$effect(() => {
		const id = item;
		const { from, to } = visible;
		const p = params;
		if (!id || to <= from || width <= 0) return;

		const key = `${id}:${from}:${to}:${p.hop_ms.toFixed(4)}:${p.window_ms.toFixed(4)}`;
		if (key === served) return;

		const ac = new AbortController();
		const timer = setTimeout(() => {
			pending = true;
			const rate = timeline.sampleRate;
			spectrogram(id, (from / rate) * 1000, (to / rate) * 1000, p, ac.signal)
				.then((got) => {
					gram = got;
					onGram?.(id, got);
					served = key;
					error = null;
					// Reset when the ANALYSIS changes, not when the view does:
					// a different window or DFT size produces different dB
					// values, and carrying an anchor across would misplace the
					// whole scale.
					const ak = `${id}:${p.window_ms}:${p.sizfft}`;
					const seen = maxOf(got.values);
					if (ak !== anchorKey) {
						anchorKey = ak;
						anchorDb = seen;
					} else if (seen !== null && (anchorDb === null || seen > anchorDb)) {
						anchorDb = seen;
					}
				})
				.catch((e) => {
					if (!ac.signal.aborted) {
						error = String(e);
						// nothing to read, and the view drawn before is to be asked for again: coming back to it must publish its cells
						served = '';
						onGram?.(null, null);
					}
				})
				.finally(() => {
					if (!ac.signal.aborted) pending = false;
				});
		}, 140);

		return () => {
			clearTimeout(timer);
			ac.abort();
		};
	});

	function draw() {
		const el = canvas;
		if (!el || width <= 0) return;
		const dpr = window.devicePixelRatio || 1;
		if (el.width !== Math.round(width * dpr) || el.height !== Math.round(height * dpr)) {
			el.width = Math.round(width * dpr);
			el.height = Math.round(height * dpr);
		}
		const g = el.getContext('2d');
		if (!g) return;
		g.setTransform(dpr, 0, 0, dpr, 0, 0);

		const style = getComputedStyle(el);
		// The ramp, quiet to loud, from the theme. Custom properties come back
		// as the token was authored - hex - which is why parseRgb reads hex;
		// the fallbacks are the canvas's own resolved background and colour,
		// which the browser HAS normalised to rgb(), so a missing stop degrades
		// to the old two-tone rather than to nothing.
		const ground = parseRgb(style.backgroundColor, [255, 255, 255]);
		const ink = parseRgb(style.color, [0, 0, 0]);
		const stops: Rgb[] = [
			parseRgb(style.getPropertyValue('--gram-1'), ground),
			parseRgb(style.getPropertyValue('--gram-2'), ground),
			parseRgb(style.getPropertyValue('--gram-3'), ink),
			parseRgb(style.getPropertyValue('--gram-4'), ink),
			parseRgb(style.getPropertyValue('--gram-5'), ink)
		];

		// The empty lane is the ramp's own quiet end, so "no data yet" and
		// "no energy here" are the same colour rather than two.
		const [lr, lg, lb] = stops[0];
		g.fillStyle = `rgb(${lr} ${lg} ${lb})`;
		g.fillRect(0, 0, width, height);

		const data = gram;
		if (!data || data.frames === 0) return;

		// The layer carries dB times ten, so the parameters scale with it.
		const { floorDb, ceilDb } = shadingFrom(
			anchorDb ?? maxOf(data.values) ?? 0,
			rangeDb * 10,
			shiftDb * 10
		);
		const pixels = buildImage(
			data.values,
			data.frames,
			data.channels,
			floorDb,
			ceilDb,
			stops,
			gamma,
			levels
		);

		// Painted through an offscreen image the size of the DATA, then scaled
		// onto the lane by the timeline. Positioning by the frames' own t0 is
		// what keeps a column over the sample it measured while a request is
		// still in flight for a newer view (W6).
		const off = new OffscreenCanvas(data.frames, data.channels);
		const octx = off.getContext('2d');
		if (!octx) return;
		octx.putImageData(new ImageData(pixels, data.frames, data.channels), 0, 0);

		const x0 = sampleToX(timeline, data.t0[0]);
		const x1 = sampleToX(timeline, data.t0[data.frames - 1] + data.hop_samples);
		g.imageSmoothingEnabled = false;
		g.drawImage(off, 0, 0, data.frames, data.channels, x0, 0, Math.max(1, x1 - x0), height);

		// Frequency gridlines, at whole kilohertz.
		const nyquist = data.sampleRate / 2;
		g.strokeStyle = style.getPropertyValue('--tick').trim() || 'rgb(128 128 128 / 0.3)';
		g.fillStyle = style.getPropertyValue('--muted').trim() || 'rgb(128 128 128)';
		g.font = canvasFont(style, '10px', 'ui');
		g.textBaseline = 'bottom';
		const stepHz = nyquist > 12000 ? 5000 : nyquist > 6000 ? 2000 : 1000;
		for (let hz = stepHz; hz < nyquist; hz += stepHz) {
			const y = height - (hz / nyquist) * height;
			g.beginPath();
			g.moveTo(0, Math.round(y) + 0.5);
			g.lineTo(width, Math.round(y) + 0.5);
			g.stroke();
			g.fillText(`${hz / 1000}k`, 4, y - 2);
		}

		if (endSample !== null) {
			const x = Math.round(sampleToX(timeline, endSample)) + 0.5;
			if (x >= 0 && x <= width) {
				g.strokeStyle = style.getPropertyValue('--interval-end').trim() || style.color;
				g.lineWidth = 1;
				g.beginPath();
				g.moveTo(x, 0);
				g.lineTo(x, height);
				g.stroke();
			}
		}

		if (cursorSample !== null) {
			const x = sampleToX(timeline, cursorSample);
			g.strokeStyle = style.getPropertyValue('--wave-cursor').trim() || 'rgb(109 74 255)';
			g.beginPath();
			g.moveTo(Math.round(x) + 0.5, 0);
			g.lineTo(Math.round(x) + 0.5, height);
			g.stroke();
		}
	}

	$effect(() => {
		void [gram, anchorDb, timeline, cursorSample, endSample, themeKey, width, height, rangeDb, shiftDb, levels, gamma];
		draw();
	});

	let channelsLabel = $derived(
		gram ? `${gram.channels} ch · ${Math.round(channelHz(gram.channels - 1, gram.channels, gram.sampleRate) / 100) / 10} kHz` : ''
	);
</script>

<div class="lane" data-track="spectrogram" style="height: {height}px">
	<div class="name" style="flex-basis: {gutter}">
		<span class="label">{name}</span>
		<span class="value">{params.window_ms.toFixed(1)} ms</span>
		<span class="sub">{params.window_ms <= 10 ? 'wideband' : 'narrowband'}</span>
		{#if channelsLabel}<span class="sub">{channelsLabel}</span>{/if}
		<span class="sub">
			{rangeDb} dB{shiftDb ? (shiftDb > 0 ? ` +${shiftDb}` : ` ${shiftDb}`) : ''} ·
			{levels ? `${levels} levels` : 'smooth'}{gamma !== 1 ? ` · γ ${gamma}` : ''}
		</span>
	</div>
	<div class="track" data-timeline data-signal="spectrogram">
		<!-- svelte-ignore a11y_no_interactive_element_to_noninteractive_role (ARIA in HTML allows role=img on a canvas that only draws) -->
		<canvas bind:this={canvas} role="img" aria-label="{name} plot" style="width: 100%; height: {height}px"></canvas>
		{#if error}
			<div class="placeholder">{error}</div>
		{:else if !gram && pending}
			<div class="placeholder">Analysing…</div>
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
		position: relative;
		flex-grow: 0;
		flex-shrink: 0;
		display: flex;
		flex-direction: column;
		justify-content: center;
		gap: 0.15rem;
		padding: 0 0.75rem;
		border-right: 1px solid var(--border);
		background: var(--surface-sunken);
		overflow: hidden;
	}
	.name .label {
		color: var(--muted);
		font-size: 0.7rem;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}
	.name .value {
		color: var(--text);
		font-size: 0.74rem;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
	}
	.name .sub {
		color: var(--subtle);
		font-size: 0.68rem;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
	}
	.track {
		position: relative;
		flex: 1;
		min-width: 0;
		overflow: hidden;
	}
	canvas {
		display: block;
		/* Not decoration: draw() reads these back resolved, to shade the
		   spectrogram in the theme's own ink on the theme's own ground. */
		color: var(--text);
		background: var(--surface);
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

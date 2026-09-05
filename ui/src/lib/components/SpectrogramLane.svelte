<script lang="ts">
	import { sampleToX, type TimelineState } from '../timeline/timeline';
	import { spectrogram, type GramResult } from '../api/client';
	import {
		buildImage,
		channelHz,
		chooseParams,
		DEFAULT_WINDOW_MS,
		parseRgb,
		shadingRange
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
		height = 180,
		gutter = '7rem',
		name = 'spectrogram',
		themeKey = '',
		rangeDb = 50,
		windowMs = DEFAULT_WINDOW_MS
	}: {
		item: string | null;
		timeline: TimelineState;
		width: number;
		cursorSample?: number | null;
		height?: number;
		gutter?: string;
		name?: string;
		themeKey?: string;
		/** How many dB below the loudest value are shaded. ',' and '.' in the
		 *  original lighten and darken exactly this. */
		rangeDb?: number;
		/** 6.4 ms is wideband and shows glottal pulses; 25.6 ms is narrowband
		 *  and shows harmonics. Two pictures, not a better and a worse. */
		windowMs?: number;
	} = $props();

	let canvas = $state<HTMLCanvasElement | null>(null);
	let gram = $state<GramResult | null>(null);
	let error = $state<string | null>(null);
	let pending = $state(false);

	// The request the current picture came from, so a scroll that changes
	// nothing material does not refetch.
	let served = '';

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
					served = key;
					error = null;
				})
				.catch((e) => {
					if (!ac.signal.aborted) error = String(e);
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
		// Read RESOLVED properties, not the custom properties behind them. The
		// browser normalises `color` and `background-color` to rgb(); it hands
		// back a custom property as the token was authored - a bare hex string -
		// which needs parsing this code should not be doing. The
		// canvas carries `color: var(--text)` and `background: var(--surface)`
		// in the stylesheet for exactly this - the palette still lives in one
		// place, and the browser converts it.
		const ground = parseRgb(style.backgroundColor, [255, 255, 255]);
		const ink = parseRgb(style.color, [0, 0, 0]);

		g.fillStyle = `rgb(${ground[0]} ${ground[1]} ${ground[2]})`;
		g.fillRect(0, 0, width, height);

		const data = gram;
		if (!data || data.frames === 0) return;

		const { floorDb, ceilDb } = shadingRange(data.values, rangeDb * 10); // dB x10
		const pixels = buildImage(
			data.values,
			data.frames,
			data.channels,
			floorDb,
			ceilDb,
			ground,
			ink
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
		g.font = '10px system-ui, sans-serif';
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
		void [gram, timeline, cursorSample, themeKey, width, height, rangeDb];
		draw();
	});

	let channelsLabel = $derived(
		gram ? `${gram.channels} ch · ${Math.round(channelHz(gram.channels - 1, gram.channels, gram.sampleRate) / 100) / 10} kHz` : ''
	);
</script>

<div class="lane" style="height: {height}px">
	<div class="name" style="flex-basis: {gutter}">
		<span class="label">{name}</span>
		<span class="value">{params.window_ms.toFixed(1)} ms</span>
		<span class="sub">{params.window_ms <= 10 ? 'wideband' : 'narrowband'}</span>
		{#if channelsLabel}<span class="sub">{channelsLabel}</span>{/if}
	</div>
	<div class="track">
		<canvas bind:this={canvas} style="width: 100%; height: {height}px"></canvas>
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
		color: var(--faint);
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

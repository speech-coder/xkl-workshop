<script lang="ts">
	import { canvasFont } from '../theme/fonts';
	import { sampleToX, type TimelineState } from '../timeline/timeline';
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
	 * The waveform immediately around the cursor, at a fixed span.
	 *
	 * This is the original's window_1 to the main lane's window_0: an overview
	 * and a detail, rather than one lane you have to keep zooming. It always
	 * shows the same amount of time, centred on the cursor, so the analysis
	 * window drawn over it is always the same size on screen and you can read
	 * what the slice is actually weighting.
	 *
	 * It builds its OWN TimelineState rather than taking one. That is what the
	 * kernel is for: a lane is anything that can say where it starts and how
	 * many samples a pixel covers, so every drawing helper works unchanged
	 * (W6). Nothing here duplicates the waveform lane's geometry.
	 *
	 * No $app, $env or store imports (W17).
	 */
	let {
		decoded = null,
		sampleRate,
		totalSamples,
		cursorSample = null,
		windowSamples = 0,
		spanMs = 40,
		height = 150,
		gutter = '7rem',
		name = 'detail',
		themeKey = ''
	}: {
		decoded?: DecodedAudio | null;
		sampleRate: number;
		totalSamples: number;
		cursorSample?: number | null;
		/** The analysis window to draw over it, in samples. */
		windowSamples?: number;
		/** How much time the panel shows, centred on the cursor. */
		spanMs?: number;
		height?: number;
		gutter?: string;
		name?: string;
		themeKey?: string;
	} = $props();

	let canvas = $state<HTMLCanvasElement | null>(null);
	let width = $state(0);

	// A timeline of its own: centred on the cursor, spanning spanMs. Not
	// clamped to the signal - a cursor near either end should stay in the
	// middle of this panel rather than the view sliding off it.
	let view = $derived<TimelineState>({
		sampleRate,
		totalSamples,
		viewStartSample: (cursorSample ?? 0) - (spanMs * sampleRate) / 2000,
		samplesPerPixel: Math.max(1e-6, (spanMs * sampleRate) / 1000 / Math.max(1, width))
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
		g.clearRect(0, 0, width, height);

		const style = getComputedStyle(el);
		const read = (n: string) => style.getPropertyValue(n).trim() || style.color;
		const mid = height / 2;
		const peak = Math.max(decoded?.peak ?? 1, 0.02);
		const toY = (v: number) => mid - (v / peak) * (mid - 10);

		g.font = canvasFont(style, '10px', 'ui');
		g.textBaseline = 'middle';
		for (const value of amplitudeTicks(xklAmplitude(peak))) {
			const y = toY(value / xklAmplitude(1));
			g.strokeStyle = value === 0 ? read('--tick-major') : read('--tick');
			g.beginPath();
			g.moveTo(0, Math.round(y) + 0.5);
			g.lineTo(width, Math.round(y) + 0.5);
			g.stroke();
		}

		if (!decoded) return;

		if (showsIndividualSamples(view)) {
			const pts = samplePoints(decoded.samples, view, width);
			g.strokeStyle = read('--wave-progress');
			g.lineWidth = 1;
			g.beginPath();
			pts.forEach((p, i) => (i ? g.lineTo(p.x, toY(p.v)) : g.moveTo(p.x, toY(p.v))));
			g.stroke();
		} else {
			g.fillStyle = read('--wave');
			for (const [px, col] of bridgeColumns(columns(decoded.samples, view, width)).entries()) {
				if (!col) continue;
				const top = toY(col.max);
				g.fillRect(px, top, 1, Math.max(1, toY(col.min) - top));
			}
		}

		// The analysis window, which is the reason this panel exists.
		if (cursorSample !== null && windowSamples > 0) {
			const curve = windowCurve(view, cursorSample, windowSamples);
			g.strokeStyle = read('--wave-cursor');
			g.lineWidth = 1.25;
			g.beginPath();
			curve.forEach((p, i) =>
				i ? g.lineTo(p.x, mid - p.y * (mid - 10)) : g.moveTo(p.x, mid - p.y * (mid - 10))
			);
			g.stroke();
		}

		if (cursorSample !== null) {
			const x = sampleToX(view, cursorSample);
			g.strokeStyle = read('--wave-cursor');
			g.lineWidth = 1;
			g.beginPath();
			g.moveTo(Math.round(x) + 0.5, 0);
			g.lineTo(Math.round(x) + 0.5, height);
			g.stroke();
		}
	}

	$effect(() => {
		void [decoded, cursorSample, windowSamples, spanMs, themeKey, width, height, sampleRate];
		draw();
	});
</script>

<div class="lane" data-track="detail" style="height: {height}px">
	<div class="name" style="flex-basis: {gutter}">
		<span class="label">{name}</span>
		<span class="value">{spanMs} ms</span>
	</div>
	<div class="track" bind:clientWidth={width}>
		<!-- svelte-ignore a11y_no_interactive_element_to_noninteractive_role (ARIA in HTML allows role=img on a canvas that only draws) -->
		<canvas bind:this={canvas} role="img" aria-label="{name} plot" style="width: 100%; height: {height}px"></canvas>
		{#if !decoded}<div class="placeholder">Decoding…</div>{/if}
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
	.track {
		position: relative;
		flex: 1;
		min-width: 0;
		overflow: hidden;
	}
	canvas {
		display: block;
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

<script lang="ts">
	import type { Peak } from '../api/client';
	import {
		binHz,
		dbRange,
		dbTicks,
		dbToY,
		f0Marker,
		hzToX,
		hzTicks,
		peakMarker
	} from '../spectrum/plot';

	/**
	 * The spectrum at the cursor: frequency across, dB up.
	 *
	 * The only lane whose x axis is not time, which is why it shares none of
	 * the timeline kernel - a TimelineState that sometimes meant frequency
	 * would force every consumer to ask which it was holding.
	 *
	 * Two curves are drawn together, as the Motif "Smoothed spectrum + DFT"
	 * view does: the raw DFT underneath and the smoothed envelope over it.
	 * The peaks belong to the SMOOTHED curve - they are its maxima - so they
	 * are marked on that one.
	 *
	 * No $app, $env or store imports (W17).
	 */
	let {
		dft = null,
		envelope = null,
		envelopeName = 'smoothed',
		peaks = [],
		f0Hz = 0,
		sampleRate,
		windowMs = 25.6,
		height = 300,
		gutter = '7rem',
		themeKey = '',
		note = null
	}: {
		dft?: number[] | null;
		envelope?: number[] | null;
		envelopeName?: string;
		peaks?: Peak[];
		/** 0 means unvoiced, which is a reading rather than a gap - see
		 *  f0Marker. Nothing is drawn for it. */
		f0Hz?: number;
		sampleRate: number;
		windowMs?: number;
		height?: number;
		gutter?: string;
		themeKey?: string;
		note?: string | null;
	} = $props();

	let canvas = $state<HTMLCanvasElement | null>(null);
	let width = $state(0);

	const PAD_L = 34;
	const PAD_B = 22;
	const PAD_T = 8;
	const PAD_R = 8;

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

		const plotW = Math.max(1, width - PAD_L - PAD_R);
		const plotH = Math.max(1, height - PAD_T - PAD_B);
		const maxHz = sampleRate / 2;

		const curves = [dft, envelope].filter((c): c is number[] => !!c && c.length > 0);
		if (curves.length === 0) return;
		const { minDb, maxDb } = dbRange(curves);

		g.font = '10px system-ui, sans-serif';

		// --- grid -----------------------------------------------------------
		g.strokeStyle = read('--tick');
		g.fillStyle = read('--muted');
		g.textAlign = 'right';
		g.textBaseline = 'middle';
		for (const db of dbTicks(minDb, maxDb, 10)) {
			const y = PAD_T + dbToY(db, minDb, maxDb, plotH);
			g.beginPath();
			g.moveTo(PAD_L, Math.round(y) + 0.5);
			g.lineTo(PAD_L + plotW, Math.round(y) + 0.5);
			g.stroke();
			g.fillText(String(db), PAD_L - 5, y);
		}
		g.textAlign = 'center';
		g.textBaseline = 'top';
		for (const hz of hzTicks(maxHz, maxHz > 12000 ? 5000 : 1000)) {
			const x = PAD_L + hzToX(hz, maxHz, plotW);
			g.beginPath();
			g.moveTo(Math.round(x) + 0.5, PAD_T);
			g.lineTo(Math.round(x) + 0.5, PAD_T + plotH);
			g.stroke();
			g.fillText(String(hz / 1000), x, PAD_T + plotH + 4);
		}
		g.fillText('kHz', PAD_L + plotW / 2, PAD_T + plotH + 13);

		// --- curves ---------------------------------------------------------
		const stroke = (values: number[], colour: string, lineWidth: number) => {
			g.strokeStyle = colour;
			g.lineWidth = lineWidth;
			g.beginPath();
			for (let i = 0; i < values.length; i++) {
				const x = PAD_L + hzToX(binHz(i, values.length, sampleRate), maxHz, plotW);
				const y = PAD_T + dbToY(values[i], minDb, maxDb, plotH);
				if (i === 0) g.moveTo(x, y);
				else g.lineTo(x, y);
			}
			g.stroke();
		};
		// The DFT first and thinner: it is the detail the envelope summarises,
		// so it should read as texture behind rather than compete with it.
		if (dft) stroke(dft, read('--wave'), 0.8);
		if (envelope) stroke(envelope, read('--wave-progress'), 1.4);

		// --- f0 -------------------------------------------------------------
		// On the AXIS, not against the curve: f0 is a pitch estimate from the
		// DFT, not a maximum of the envelope, so it has no amplitude to sit at.
		const f0 = f0Marker(f0Hz, maxHz, plotW);
		if (f0) {
			const x = PAD_L + f0.x;
			g.strokeStyle = read('--wave-cursor');
			g.lineWidth = 1.5;
			g.beginPath();
			g.moveTo(Math.round(x) + 0.5, PAD_T + plotH);
			g.lineTo(Math.round(x) + 0.5, PAD_T + plotH - 14);
			g.stroke();
			g.fillStyle = read('--wave-cursor');
			g.textAlign = 'left';
			g.textBaseline = 'bottom';
			// Left-aligned and nudged right: f0 sits near the y axis on a
			// 0..8 kHz scale, where a centred label would run under it.
			g.fillText('F0', Math.min(x + 3, PAD_L + plotW - 14), PAD_T + plotH - 16);
		}

		// --- peaks ----------------------------------------------------------
		// In the cursor's colour, so "what the analysis picked out" is the same
		// visual language as "where the cursor is".
		if (envelope) {
			const accent = read('--wave-cursor');
			g.strokeStyle = accent;
			g.fillStyle = accent;
			g.lineWidth = 1;
			g.textAlign = 'center';
			g.textBaseline = 'bottom';
			for (const [i, p] of peaks.entries()) {
				const m = peakMarker(p.freq_hz, p.amp, maxHz, plotW, minDb, maxDb, plotH);
				const x = PAD_L + m.x;
				const y = PAD_T + m.y;
				// Labelled F1..Fn in the same order the formant lane numbers
				// them, so an arrow can be matched to a chip by eye rather
				// than by counting.
				g.fillText(`F${i + 1}`, x, Math.max(PAD_T + 9, y - 28));
				g.beginPath();
				if (m.inferred) g.setLineDash([2, 2]);
				g.moveTo(x, Math.max(PAD_T, y - 26));
				g.lineTo(x, y - 6);
				g.stroke();
				g.setLineDash([]);
				// A downward arrowhead, as the Motif plot draws.
				g.beginPath();
				g.moveTo(x - 3.5, y - 10);
				g.lineTo(x + 3.5, y - 10);
				g.lineTo(x, y - 3);
				g.closePath();
				g.fill();
			}
		}
	}

	$effect(() => {
		void [dft, envelope, peaks, f0Hz, sampleRate, themeKey, width, height];
		draw();
	});
</script>

<div class="lane" style="height: {height}px">
	<div class="name" style="flex-basis: {gutter}">
		<span class="label">spectrum</span>
		<span class="value">{windowMs} ms</span>
		<span class="sub">DFT + {envelopeName}</span>
		{#if f0Hz > 0}<span class="sub">F0 {f0Hz} Hz</span>{/if}
		{#if peaks.length}<span class="sub">{peaks.length} peaks</span>{/if}
	</div>
	<div class="track" bind:clientWidth={width}>
		<canvas bind:this={canvas} style="width: 100%; height: {height}px"></canvas>
		{#if note}<div class="placeholder">{note}</div>{/if}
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
		gap: 0.12rem;
		padding: 0.5rem 0.75rem;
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
	}
	.name .sub {
		color: var(--faint);
		font-size: 0.66rem;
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
		padding: 1rem;
		text-align: center;
		color: var(--muted);
		font-size: 0.8rem;
		pointer-events: none;
	}
</style>

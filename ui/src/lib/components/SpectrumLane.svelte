<script lang="ts">
	import { canvasFont } from '../theme/fonts';
	import type { Peak } from '../api/client';
	import {
		binHz,
		dbRange,
		dbTicks,
		dbToY,
		f0Marker,
		hzToX,
		hzTicks,
		labelRows,
		maxLabelRows,
		peakMarker,
		pinMarks
	} from '../spectrum/plot';
	import type { Pin } from '../view/pins';

	/**
	 * The spectrum at the cursor: frequency across, dB up.
	 *
	 * The only lane whose x axis is not time, which is why it shares none of
	 * the timeline kernel - a TimelineState that sometimes meant frequency
	 * would force every consumer to ask which it was holding.
	 *
	 * Up to three curves together. The raw DFT underneath, as the Motif
	 * "Smoothed spectrum + DFT" view draws it, and over it either envelope or
	 * both at once - which the Motif application cannot do, since its spectrum
	 * window holds one representation at a time.
	 *
	 * Showing both is the point of having them: the smoothed spectrum follows
	 * the signal and the LPC envelope follows a pole model of it, so where
	 * they disagree is exactly where the model is deciding something. That is
	 * invisible when you can only flip between them.
	 *
	 * The peaks belong to ONE curve - they are its maxima - and are marked in
	 * the cursor's colour on that one. `peaksOn` says which, so the markers,
	 * the formant lane and the numbers under them are all the same reading.
	 *
	 * No $app, $env or store imports (W17).
	 */
	let {
		dft = null,
		smoothed = null,
		lpc = null,
		showSmoothed = false,
		showLpc = false,
		onToggle = (_which: 'smoothed' | 'lpc', _on: boolean) => {},
		lpcCoefficients = 0,
		annotations = [],
		peaksOn = 'smoothed',
		peaks = [],
		f0Hz = 0,
		pins = [],
		sampleRate,
		windowMs = 25.6,
		height = 300,
		gutter = '7rem',
		themeKey = '',
		note = null
	}: {
		dft?: number[] | null;
		smoothed?: number[] | null;
		lpc?: number[] | null;
		/** What is REQUESTED, which is not the same as what has arrived: the
		 *  boxes must stay ticked while a slice is in flight, or every cursor
		 *  move would flicker them off and back on. */
		showSmoothed?: boolean;
		showLpc?: boolean;
		/** The lane reports the click; the route owns the mode (W6's rule for
		 *  the timeline, applied to everything else a lane can be asked to
		 *  change). */
		onToggle?: (which: 'smoothed' | 'lpc', on: boolean) => void;
		/** The LPC order the envelope was computed with, for the legend. 0
		 *  hides it, which is what a view with no LPC curve wants. */
		lpcCoefficients?: number;
		/** What the annotation says about this instant, a line per tier: the word, the smallest
		 *  label that contains it, and the tier being stepped when that is a third thing
		 *  (tiers/caption.ts). Stepping a tier re-analyses the slice, and the question that
		 *  follows is always "of what?". */
		annotations?: { tier: string; text: string }[];
		/** Which curve the peaks are maxima of. Drawn in the cursor's colour
		 *  on that curve only: marking both would put two arrows on one
		 *  formant and leave the formant lane unable to say which it listed. */
		peaksOn?: 'smoothed' | 'lpc' | 'none';
		peaks?: Peak[];
		/** 0 means unvoiced, which is a reading rather than a gap - see
		 *  f0Marker. Nothing is drawn for it. */
		f0Hz?: number;
		/** The values pinned in the f0 / formants lane that are in this frame (design 21): drawn over the plot, in the pin colours. */
		pins?: Pin[];
		sampleRate: number;
		windowMs?: number;
		height?: number;
		gutter?: string;
		themeKey?: string;
		note?: string | null;
	} = $props();

	let canvas = $state<HTMLCanvasElement | null>(null);
	let width = $state(0);

	/**
	 * Give the keyboard back after a MOUSE toggle.
	 *
	 * The page ignores shortcuts while focus is in an input, which is right -
	 * otherwise typing in a dialog would drive the cursor. But it means a
	 * clicked checkbox silently disables s / l / L / n until focus moves, and
	 * the reader has no way to know why the keys stopped.
	 *
	 * detail > 0 distinguishes a real pointer click from a keyboard-activated
	 * one, so someone tabbing through and pressing Space keeps their place.
	 */
	function releaseFocus(event: MouseEvent & { currentTarget: HTMLElement }) {
		if (event.detail > 0) event.currentTarget.blur();
	}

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

		const curves = [dft, smoothed, lpc].filter((c): c is number[] => !!c && c.length > 0);
		if (curves.length === 0) return;
		const { minDb, maxDb } = dbRange(curves);

		g.font = canvasFont(style, '10px', 'ui');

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
		// The DFT first and thinner: it is the detail the envelopes summarise,
		// so it should read as texture behind rather than compete with them.
		if (dft) stroke(dft, read('--wave'), 0.8);
		if (smoothed) stroke(smoothed, read('--wave-progress'), 1.4);
		// LPC last, so where the two envelopes coincide the pole model is the
		// one you can see - it is the curve with a parameter under it, and the
		// one a reader is adjusting when both are up.
		if (lpc) stroke(lpc, read('--spectrum-lpc'), 1.4);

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
		if (peaksOn !== 'none' && peaks.length) {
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

		// --- pins (design 21) -------------------------------------------------
		// Over everything: a faint band at the frequency, a line down its middle, and the label with the value. A pinned peak's arrow is
		// drawn again heavier, in the pin colour. The band's width is what the analysis can tell apart (spectrum/plot.ts, pinMarks).
		// In three passes (bands and lines, arrows, labels) so that no pin's band is painted over another's label.
		g.save();
		const marks = pinMarks(pins, { maxHz, plotW, minDb, maxDb, plotH, windowMs });
		const colourOf = (m: { alt: boolean }) => read(m.alt ? '--pin-alt' : '--pin');
		for (const m of marks) {
			g.fillStyle = colourOf(m);
			g.globalAlpha = 0.16;
			g.fillRect(PAD_L + m.left, PAD_T, m.right - m.left, plotH);
			g.globalAlpha = 1;
			g.strokeStyle = colourOf(m);
			g.lineWidth = 1;
			if (m.hidden) g.setLineDash([2, 2]);
			g.beginPath();
			g.moveTo(Math.round(PAD_L + m.x) + 0.5, PAD_T);
			g.lineTo(Math.round(PAD_L + m.x) + 0.5, PAD_T + plotH);
			g.stroke();
			g.setLineDash([]);
		}
		for (const m of marks) {
			if (m.y === null) continue;
			const x = PAD_L + m.x;
			const y = PAD_T + m.y;
			g.strokeStyle = colourOf(m);
			g.fillStyle = colourOf(m);
			g.lineWidth = 2.2;
			g.beginPath();
			g.moveTo(x, Math.max(PAD_T, y - 26));
			g.lineTo(x, y - 6);
			g.stroke();
			g.beginPath();
			g.moveTo(x - 4.5, y - 11);
			g.lineTo(x + 4.5, y - 11);
			g.lineTo(x, y - 2);
			g.closePath();
			g.fill();
		}
		// the labels are laid out together, on rows, so that F0 and F1 (about 60 px apart) do not cover each other; rows beyond what the
		// plot can spare are not drawn (the line and the chip still name the pin)
		g.font = canvasFont(style, '10px', 'ui');
		const place = labelRows(marks.map((m) => ({ x: m.x, w: g.measureText(m.text).width + 6 })), plotW);
		g.textAlign = 'center';
		g.textBaseline = 'top';
		for (const [k, m] of marks.entries()) {
			if (place[k].row >= maxLabelRows(plotH)) continue;
			const w = g.measureText(m.text).width + 6;
			const lx = PAD_L + place[k].x;
			const top = PAD_T + place[k].row * 13;
			g.fillStyle = read('--surface');
			g.fillRect(lx - w / 2, top, w, 13);
			g.fillStyle = colourOf(m);
			g.fillText(m.text, lx, top + 1.5);
		}
		g.restore();
	}

	$effect(() => {
		void [dft, smoothed, lpc, peaksOn, peaks, f0Hz, pins, windowMs, sampleRate, themeKey, width, height];
		draw();
	});
</script>

<div class="lane" data-track="slice" style="height: {height}px">
	<div class="name" style="flex-basis: {gutter}">
		<span class="label">spectrum</span>
		<span class="value">{windowMs} ms</span>
		<!-- The legend IS the control. Each curve names itself in its own
		     colour - the only thing that makes two envelopes readable at once -
		     and the box beside the name turns it on. Keeping the two together
		     means there is nothing to look up: what you can see is what you
		     can switch. The keys still work and the tooltip names them. -->
		<span class="sub">DFT</span>
		<label class="sub toggle key-smoothed" title="Smoothed spectrum (key: s)">
			<input
				type="checkbox"
				checked={showSmoothed}
				onchange={(e) => onToggle('smoothed', e.currentTarget.checked)}
				onclick={releaseFocus}
			/>
			smoothed
		</label>
		<label class="sub toggle key-lpc" title="LPC envelope (keys: l, and n / N for the order)">
			<input
				type="checkbox"
				checked={showLpc}
				onchange={(e) => onToggle('lpc', e.currentTarget.checked)}
				onclick={releaseFocus}
			/>
			LPC{#if showLpc && lpcCoefficients > 0}&nbsp;{lpcCoefficients}{/if}
		</label>
		{#each annotations as annotation (annotation.tier)}
			<!-- In the annotation ink, the colour its own ticks are drawn in,
			     so the caption and the lane it came from read as one thing. -->
			<span class="sub annotation" title="{annotation.tier}: {annotation.text}">
				<span class="ann-tier">{annotation.tier}</span>
				<span class="ann-text">{annotation.text || '(unnamed)'}</span>
			</span>
		{/each}
		{#if f0Hz > 0}<span class="sub">F0 {f0Hz} Hz</span>{/if}
		{#if peaks.length}<span class="sub">{peaks.length} peaks · {peaksOn}</span>{/if}
	</div>
	<div class="track" bind:clientWidth={width}>
		<!-- svelte-ignore a11y_no_interactive_element_to_noninteractive_role (ARIA in HTML allows role=img on a canvas that only draws) -->
		<canvas bind:this={canvas} role="img" aria-label="Spectrum at the cursor" style="width: 100%; height: {height}px"></canvas>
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
		color: var(--subtle);
		font-size: 0.66rem;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
	}
	.name .toggle {
		display: inline-flex;
		align-items: center;
		gap: 0.2rem;
		cursor: pointer;
		user-select: none;
	}
	.name .toggle input {
		/* Small enough to sit in a 0.66rem legend without dominating it, and
		   tinted to its own curve so the box and the line match even before
		   the label is read. */
		width: 0.72rem;
		height: 0.72rem;
		margin: 0;
		accent-color: currentColor;
		cursor: pointer;
	}
	/* Each envelope's name in its own curve's colour. With two curves up, a
	   legend that does not carry the colour makes the reader match a word to
	   a line from memory. */
	.name .key-smoothed {
		color: var(--wave-progress);
	}
	.name .key-lpc {
		color: var(--spectrum-lpc);
	}
	.name .annotation {
		display: inline-flex;
		align-items: baseline;
		gap: 0.3rem;
		min-width: 0;
		color: var(--wave-progress);
	}
	.name .ann-tier {
		font-size: 0.6rem;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		opacity: 0.75;
		flex: none;
	}
	.name .ann-text {
		font-size: 0.78rem;
		font-weight: 500;
		overflow: hidden;
		text-overflow: ellipsis;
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

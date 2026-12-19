<script lang="ts">
	import { canvasFont } from '../theme/fonts';
	import { sampleToX, type TimelineState } from '../timeline/timeline';
	import {
		traceRange,
		traceSegments,
		traceTicks,
		tickCountFor,
		tickLabelY,
		rangeLabel,
		valueAt,
		valueToY,
		clipToAxis,
		type TraceLayer
	} from '../trace/trace';

	/**
	 * One scalar per analysis frame, drawn as a line over the shared timeline.
	 *
	 * Energy was the first of these and was drawn as text boxes, every
	 * twenty-fifth frame. That is a readout pretending to be a lane: it cannot
	 * show a contour at all, and the label on a box is wrong for everything
	 * except the single instant it was sampled from. The line shows the shape;
	 * the gutter shows the number, and the number answers for the frame the
	 * cursor is on rather than for whichever box it happens to be inside.
	 *
	 * Generic on purpose. F0 differs from energy only in its unit, its colour
	 * and in having a value that means "no reading" — nothing structural — so
	 * the two share this rather than diverging into a second lane that drifts.
	 *
	 * Canvas rather than DOM (W14): one path of up to a lane-width of points,
	 * redrawn on every cursor move, is not a thing to ask the layout engine to
	 * do a thousand times.
	 *
	 * No $app, $env or store imports (W17).
	 */
	let {
		name,
		layer = null,
		timeline,
		width,
		cursorSample = null,
		endSample = null,
		height = 38,
		gutter = '7rem',
		unit = '',
		gapBelow = -Infinity,
		decimals = 0,
		themeKey = '',
		note = null,
		axis = null
	}: {
		name: string;
		layer?: TraceLayer | null;
		timeline: TimelineState;
		width: number;
		cursorSample?: number | null;
		/** The end of the interval just selected, drawn as a thin line (tiers/endmark.ts); null draws none. */
		endSample?: number | null;
		height?: number;
		gutter?: string;
		/** Appended to the readout: "dB", "Hz". */
		unit?: string;
		/** Values at or below this are not readings. F0 passes 0, because 0 Hz
		 *  means unvoiced rather than a pitch that happens to be zero. */
		gapBelow?: number;
		decimals?: number;
		/** Changes when the palette does, so the canvas repaints on a theme
		 *  switch — nothing else in the props has changed and the effect would
		 *  otherwise not re-run. */
		themeKey?: string;
		note?: string | null;
		/** A fixed y axis (F0's, design 19 §2). null fits the range of the whole layer. A value beyond it is drawn on its edge. */
		axis?: { min: number; max: number } | null;
	} = $props();

	let canvas = $state<HTMLCanvasElement | null>(null);

	// Over the whole layer, not the visible part (W26). A range that re-fits
	// as you scroll makes a quiet passage look as loud as a shout, and nothing
	// on screen says the axis moved.
	let range = $derived(axis ?? (layer ? traceRange(layer.values, gapBelow) : { min: 0, max: 1 }));

	let readout = $derived.by(() => {
		if (!layer || cursorSample === null) return null;
		const v = valueAt(layer, cursorSample, gapBelow);
		return v === null ? null : `${v.toFixed(decimals)}${unit ? ' ' + unit : ''}`;
	});

	// What the y axis actually spans, which is the range the gridlines are
	// drawn against - not a separate figure computed beside them. A legend
	// that can disagree with its own axis is worse than no legend.
	//
	// An ellipsis rather than a dash: these ranges are routinely negative, and
	// "-54 - -14 dB" is three minus signs in six characters.
	let axisLabel = $derived(
		layer ? rangeLabel(range.min, range.max, unit, decimals) : null
	);

	$effect(() => {
		const el = canvas;
		if (!el || width <= 0) return;
		// Read every reactive value before the first early return, so the
		// effect re-runs when any of them changes.
		const t = timeline;
		const data = layer;
		const key = themeKey;
		const { min, max } = range;
		const cursor = cursorSample;
		const end = endSample;
		void key;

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
		const ink = style.getPropertyValue('--wave-progress').trim() || style.color;
		const tickColour = style.getPropertyValue('--tick').trim();
		const mutedColour = style.getPropertyValue('--muted').trim();
		const cursorColour = style.getPropertyValue('--wave-cursor').trim();
		const endColour = style.getPropertyValue('--interval-end').trim();

		// Gridlines and their labels first, so the trace is never drawn under
		// one. Labelled on the canvas at the left edge, exactly as the
		// waveform lane labels its amplitude axis: the gutter width is fixed
		// so that sampleToX lands on the same pixel in every lane, and an axis
		// column added beside it would push this track out of line with all
		// the others.
		if (tickColour) {
			g.font = canvasFont(style, '10px', 'ui');
			g.textBaseline = 'middle';
			g.lineWidth = 1;
			for (const v of traceTicks(min, max, tickCountFor(height))) {
				const y = Math.round(valueToY(v, min, max, height)) + 0.5;
				g.strokeStyle = tickColour;
				g.beginPath();
				g.moveTo(0, y);
				g.lineTo(width, y);
				g.stroke();
				if (mutedColour) {
					g.fillStyle = mutedColour;
					g.fillText(v.toFixed(decimals), 4, tickLabelY(y, height));
				}
			}
		}

		if (data) {
			g.strokeStyle = ink;
			g.lineWidth = 1.5;
			g.lineJoin = 'round';
			g.lineCap = 'round';
			for (const segment of traceSegments(data, t, width, gapBelow)) {
				g.beginPath();
				segment.forEach((p, i) => {
					const y = valueToY(clipToAxis(p.value, min, max), min, max, height);
					if (i === 0) g.moveTo(p.x, y);
					else g.lineTo(p.x, y);
				});
				// A segment of one point is a real reading between two
				// silences. A stroked path with a single moveTo draws nothing,
				// so it needs a dot of its own or the lane loses it.
				if (segment.length === 1) {
					const p = segment[0];
					const y = valueToY(clipToAxis(p.value, min, max), min, max, height);
					g.moveTo(p.x, y);
					g.arc(p.x, y, 1.2, 0, Math.PI * 2);
					g.fillStyle = ink;
					g.fill();
				}
				g.stroke();
			}
		}

		if (end !== null && endColour) {
			const x = Math.round(sampleToX(t, end)) + 0.5;
			if (x >= 0 && x <= width) {
				g.strokeStyle = endColour;
				g.lineWidth = 1;
				g.beginPath();
				g.moveTo(x, 0);
				g.lineTo(x, height);
				g.stroke();
			}
		}

		if (cursor !== null && cursorColour) {
			const x = Math.round(sampleToX(t, cursor)) + 0.5;
			g.strokeStyle = cursorColour;
			g.lineWidth = 1;
			g.beginPath();
			g.moveTo(x, 0);
			g.lineTo(x, height);
			g.stroke();
		}
	});
</script>

<div class="trace" data-track={name} style="height: {height}px">
	<div class="name" style="flex-basis: {gutter}">
		<div class="line">
			<span class="label">{name}:</span>
			<span class="value">{readout ?? '—'}</span>
		</div>
		<div class="range" title="the range the y axis spans">{axisLabel ?? '—'}</div>
	</div>
	<div class="track" data-timeline data-signal={name}>
		<!-- svelte-ignore a11y_no_interactive_element_to_noninteractive_role (ARIA in HTML allows role=img on a canvas that only draws) -->
		<canvas bind:this={canvas} role="img" aria-label="{name} plot" style="width: {width}px; height: {height}px"></canvas>
		{#if note}<div class="placeholder">{note}</div>{/if}
	</div>
</div>

<style>
	.trace {
		display: flex;
		align-items: stretch;
		border: 1px solid var(--border);
		border-radius: 6px;
		overflow: hidden;
		background: var(--surface);
	}
	.name {
		position: relative;
		flex-grow: 0;
		flex-shrink: 0;
		display: flex;
		flex-direction: column;
		justify-content: center;
		gap: 0.1rem;
		padding: 0 0.75rem;
		border-right: 1px solid var(--border);
		background: var(--surface-sunken);
		overflow: hidden;
	}
	.line {
		display: flex;
		align-items: baseline;
		gap: 0.35rem;
		min-width: 0;
	}
	/* The axis, not a second reading - so it is quieter than the value above
	   it and matches the tick labels drawn inside the lane. */
	.range {
		color: var(--muted);
		font-size: 0.66rem;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.label {
		color: var(--muted);
		font-size: 0.7rem;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}
	.value {
		color: var(--text);
		font-size: 0.74rem;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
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
		display: flex;
		align-items: center;
		justify-content: center;
		color: var(--muted);
		font-size: 0.78rem;
	}
</style>

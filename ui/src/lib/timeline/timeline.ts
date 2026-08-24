/**
 * The single source of truth for time-to-pixel geometry.
 *
 * W6. Every lane — waveform, tiers, spectrogram, F0, energy — derives its
 * geometry from one of these. No component computes its own
 * `(value / duration) * 100`, and wavesurfer.js is a CONSUMER of this rather
 * than the owner of it.
 *
 * The reason is that four lanes each deriving geometry independently do not
 * stay aligned: not under zoom, not under scroll, and not at fractional device
 * pixels. The drift is gradual and shows up as annotation boundaries that no
 * longer sit where the analyst put them — which is fatal for a tool whose
 * entire product thesis is that the panels are time-aligned.
 *
 * Everything here is in INTEGER SAMPLES (W7). Milliseconds appear only at the
 * xkl-ws boundary, because a client cannot know the canonical rate before it
 * asks; seconds are a display format produced by a formatter and never stored.
 * `float32` milliseconds cannot address this corpus at all — past 17.5 minutes
 * two adjacent 16 kHz samples collapse onto the same value.
 *
 * Pure functions over a plain object: no framework imports, no stores, nothing
 * to mock. That is what makes it testable and what lets the components that
 * use it be embedded outside SvelteKit (W17).
 */

export interface TimelineState {
	/** Canonical rate of the loaded source, in Hz. */
	sampleRate: number;
	/** Length of the whole signal, in samples. Exact. */
	totalSamples: number;
	/** Sample at the left edge of the viewport. */
	viewStartSample: number;
	/** Zoom: how many samples one CSS pixel covers. Must be > 0. */
	samplesPerPixel: number;
}

export function createTimeline(
	sampleRate: number,
	totalSamples: number,
	widthPx: number
): TimelineState {
	const spp = widthPx > 0 ? Math.max(totalSamples / widthPx, Number.MIN_VALUE) : 1;
	return {
		sampleRate,
		totalSamples,
		viewStartSample: 0,
		samplesPerPixel: spp
	};
}

/** Absolute sample → x offset in CSS pixels from the left edge of the lane. */
export function sampleToX(t: TimelineState, sample: number): number {
	return (sample - t.viewStartSample) / t.samplesPerPixel;
}

/**
 * x offset → absolute sample, rounded to an integer.
 *
 * Integer because a sample index is a count, not a measurement: a fractional
 * one cannot index the signal, and letting fractions circulate is how two
 * lanes end up disagreeing by half a pixel.
 */
export function xToSample(t: TimelineState, x: number): number {
	return Math.round(t.viewStartSample + x * t.samplesPerPixel);
}

/** Samples visible in a lane of the given width. `to` is exclusive. */
export function visibleRange(
	t: TimelineState,
	widthPx: number
): { from: number; to: number } {
	return {
		from: t.viewStartSample,
		to: Math.min(t.totalSamples, t.viewStartSample + Math.ceil(widthPx * t.samplesPerPixel))
	};
}

/** Width in pixels of a span of samples. */
export function spanToWidth(t: TimelineState, fromSample: number, toSample: number): number {
	return (toSample - fromSample) / t.samplesPerPixel;
}

/**
 * Zoom about a fixed point on screen, so the sample under the cursor stays
 * under the cursor. Anchoring at the viewport edge instead makes zooming feel
 * like the signal is sliding away.
 */
export function zoomAt(
	t: TimelineState,
	anchorX: number,
	factor: number,
	widthPx: number
): TimelineState {
	const anchorSample = xToSample(t, anchorX);
	const next = clampZoom({ ...t, samplesPerPixel: t.samplesPerPixel / factor }, widthPx);
	return clampScroll({ ...next, viewStartSample: anchorSample - anchorX * next.samplesPerPixel }, widthPx);
}

export function scrollBySamples(
	t: TimelineState,
	deltaSamples: number,
	widthPx: number
): TimelineState {
	return clampScroll({ ...t, viewStartSample: t.viewStartSample + deltaSamples }, widthPx);
}

/**
 * Keep the viewport inside the signal.
 *
 * When the whole signal is narrower than the lane there is nothing to scroll,
 * so the view pins to 0 rather than drifting into negative samples — which
 * would render the waveform detached from the left edge for no reason a user
 * could explain.
 */
export function clampScroll(t: TimelineState, widthPx: number): TimelineState {
	const visible = widthPx * t.samplesPerPixel;
	const maxStart = Math.max(0, t.totalSamples - visible);
	return { ...t, viewStartSample: Math.min(Math.max(0, t.viewStartSample), maxStart) };
}

/** One sample per pixel is the useful floor; zooming out past the whole signal is pointless. */
export function clampZoom(t: TimelineState, widthPx: number): TimelineState {
	const minSpp = 1 / 32; // 32 px per sample: enough to see individual samples
	const maxSpp = widthPx > 0 ? Math.max(t.totalSamples / widthPx, minSpp) : t.samplesPerPixel;
	return { ...t, samplesPerPixel: Math.min(Math.max(minSpp, t.samplesPerPixel), maxSpp) };
}

/** Seconds, for display only — never stored, never used for geometry. */
export function sampleToSeconds(t: TimelineState, sample: number): number {
	return sample / t.sampleRate;
}

export function secondsToSample(t: TimelineState, seconds: number): number {
	return Math.round(seconds * t.sampleRate);
}

/** Milliseconds, which is what the xkl-ws API boundary speaks (W7). */
export function sampleToMs(t: TimelineState, sample: number): number {
	return (sample * 1000) / t.sampleRate;
}

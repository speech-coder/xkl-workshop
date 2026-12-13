import { pinIsAlt } from '../view/pins';
/**
 * Spectrum plot geometry: frequency across, dB up.
 *
 * Pure, for the same reason the other renderers' geometry is: there is no DOM
 * in the tests, and the parts that can be wrong are the mappings.
 *
 * This is the only lane whose x axis is NOT time, which is why it takes none
 * of the timeline kernel. Everything else in the app shares that axis; mixing
 * this one into it would mean a TimelineState that sometimes means frequency,
 * and every consumer would have to ask which.
 */

/** Where a bin sits, in Hz. Bin i covers i/(n) of 0..Nyquist. */
export function binHz(bin: number, bins: number, sampleRate: number): number {
	if (bins <= 0) return 0;
	return (bin / (bins - 1)) * (sampleRate / 2);
}

/** x for a frequency, across a plot `width` wide spanning 0..maxHz. */
export function hzToX(hz: number, maxHz: number, width: number): number {
	if (maxHz <= 0) return 0;
	return (hz / maxHz) * width;
}

/** y for a value in dB, with dB increasing UPWARD. */
export function dbToY(db: number, minDb: number, maxDb: number, height: number): number {
	if (!(maxDb > minDb)) return height;
	const t = (db - minDb) / (maxDb - minDb);
	return height - (t < 0 ? 0 : t > 1 ? 1 : t) * height;
}

/**
 * The dB range to plot.
 *
 * Rounded OUT to whole decades of 10 dB so the gridlines land on round
 * numbers and the axis does not jitter as the cursor moves - a scale that
 * rescales on every frame cannot be read against itself.
 */
export function dbRange(
	curves: ArrayLike<number>[],
	padDb = 5
): { minDb: number; maxDb: number } {
	let lo = Infinity;
	let hi = -Infinity;
	for (const c of curves) {
		for (let i = 0; i < c.length; i++) {
			if (c[i] < lo) lo = c[i];
			if (c[i] > hi) hi = c[i];
		}
	}
	if (!Number.isFinite(lo) || !Number.isFinite(hi)) return { minDb: 0, maxDb: 80 };
	return {
		minDb: Math.floor((lo - padDb) / 10) * 10,
		maxDb: Math.ceil((hi + padDb) / 10) * 10
	};
}

/** Gridline values every `step` dB inside the range, inclusive. */
export function dbTicks(minDb: number, maxDb: number, step = 10): number[] {
	if (!(maxDb > minDb) || step <= 0) return [];
	const out: number[] = [];
	for (let v = Math.ceil(minDb / step) * step; v <= maxDb; v += step) {
		// Math.ceil(-0.5) is -0, and a tick of -0 is a label waiting to read
		// "-0" under any formatter that respects the sign.
		out.push(v === 0 ? 0 : v);
	}
	return out;
}

/** Gridline frequencies every `stepHz`, excluding 0 and the top edge. */
export function hzTicks(maxHz: number, stepHz = 1000): number[] {
	const out: number[] = [];
	for (let hz = stepHz; hz < maxHz; hz += stepHz) out.push(hz);
	return out;
}

/**
 * A peak's marker position.
 *
 * The frequency arrives SIGNED: a negative one marks a peak inferred from the
 * derivative rather than located as a real maximum - the "*" of the Motif
 * list - and its magnitude is still the estimate. Taking the absolute value
 * here, and reporting the sign separately, is what keeps a caller from
 * plotting an inferred formant at a negative frequency.
 */
export function peakMarker(
	freqHz: number,
	ampDb: number,
	maxHz: number,
	width: number,
	minDb: number,
	maxDb: number,
	height: number
): { x: number; y: number; hz: number; inferred: boolean } {
	const hz = Math.abs(freqHz);
	return {
		x: hzToX(hz, maxHz, width),
		y: dbToY(ampDb, minDb, maxDb, height),
		hz,
		inferred: freqHz < 0
	};
}

/**
 * Where to tick f0 on the frequency axis, or null if there is nothing to draw.
 *
 * Returns null for f0 <= 0 because ZERO IS A READING, not a gap: it means
 * unvoiced, or that detection declined to guess. Drawing a tick at 0 Hz would
 * put a confident mark on the y axis for a frame that has no pitch at all.
 *
 * Separate from peakMarker on purpose. A peak is a maximum OF the curve and
 * has an amplitude, so it is drawn against the curve; f0 comes from the DFT by
 * way of getf0 and has no place on the dB axis. Giving it a y would be
 * asserting something the analysis never computed.
 */
export function f0Marker(
	f0Hz: number,
	maxHz: number,
	width: number
): { x: number; hz: number } | null {
	if (!(f0Hz > 0)) return null;
	if (f0Hz > maxHz) return null;
	return { x: hzToX(f0Hz, maxHz, width), hz: f0Hz };
}

/**
 * Which envelopes are drawn over the DFT.
 *
 * 'none' is the original's `d` — the DFT alone; 'smoothed' and 'lpc' are its
 * `s` and `l`. 'both' is not in the original, whose spectrum window holds one
 * representation at a time.
 */
export type EnvelopeMode = 'none' | 'smoothed' | 'lpc' | 'both';

/**
 * The mode as two independent switches, which is what a pair of checkboxes is.
 *
 * A four-valued enum and two booleans carry the same information, and the app
 * needs both shapes: the fetch asks "which representations do I request", the
 * legend asks "is this one on". Converting in one tested place is what stops a
 * third encoding appearing inline the first time someone needs the other form.
 */
export function envelopeFlags(mode: EnvelopeMode): { smoothed: boolean; lpc: boolean } {
	return {
		smoothed: mode === 'smoothed' || mode === 'both',
		lpc: mode === 'lpc' || mode === 'both'
	};
}

/** The inverse. Clearing both gives 'none' — the DFT on its own, not nothing. */
export function envelopeMode(smoothed: boolean, lpc: boolean): EnvelopeMode {
	if (smoothed && lpc) return 'both';
	if (smoothed) return 'smoothed';
	if (lpc) return 'lpc';
	return 'none';
}

/** What the plot draws for one pinned value (design 21). All in the plot's own pixels, from its left edge. */
export interface PinMark {
	label: string;
	/** "F2 1969 Hz": the label and the value. */
	text: string;
	x: number;
	/** The band: as wide as the analysis resolves, at least 3 px, kept inside the plot. */
	left: number;
	right: number;
	/** The peak's y, for the arrow; null for F0, which is a rate and has no level. */
	y: number | null;
	hidden: boolean;
	/** The second shade (every other pin). */
	alt: boolean;
}

/**
 * Where the pinned values go on the plot. The band is as wide as the analysis can tell frequencies apart, 1 / the window (a 25.6 ms window
 * resolves about 39 Hz), and not less than 3 px, so that a pin on a wide plot is a line and not a hair. The x is the arrow's own
 * (`peakMarker`), so a pin and the arrow it emphasises cannot disagree. A value beyond the axis is left out.
 */
export function pinMarks(
	pins: { label: string; freq_hz: number; amp: number | null; hidden: boolean }[],
	a: { maxHz: number; plotW: number; minDb: number; maxDb: number; plotH: number; windowMs: number }
): PinMark[] {
	const out: PinMark[] = [];
	for (const p of pins) {
		const hz = Math.abs(p.freq_hz);
		if (!(hz > 0) || hz > a.maxHz) continue;
		const x = hzToX(hz, a.maxHz, a.plotW);
		const w = Math.max(3, a.windowMs > 0 ? hzToX(1000 / a.windowMs, a.maxHz, a.plotW) : 3);
		const left = Math.max(0, x - w / 2);
		const right = Math.min(a.plotW, x + w / 2);
		out.push({
			label: p.label,
			text: `${p.label} ${hz} Hz`,
			x,
			left,
			right,
			y: p.amp === null ? null : peakMarker(hz, p.amp, a.maxHz, a.plotW, a.minDb, a.maxDb, a.plotH).y,
			hidden: p.hidden,
			alt: pinIsAlt(p.label)
		});
	}
	return out;
}

/**
 * Rows for labels that sit at an x and must not cover each other: each is clamped inside the plot (its centre between half its width and
 * the plot's width less that), then put on the first row where it clears the last label there by 2 px. Answers in the order given.
 */
export function labelRows(items: { x: number; w: number }[], plotW: number): { x: number; row: number }[] {
	const GAP = 2;
	const out = items.map((it) => ({ x: Math.min(Math.max(it.x, it.w / 2), Math.max(it.w / 2, plotW - it.w / 2)), row: 0 }));
	const lastRight: number[] = []; // the right edge of the last label placed on each row
	for (const i of Array.from(items.keys()).sort((a, b) => out[a].x - out[b].x)) {
		const left = out[i].x - items[i].w / 2;
		let row = 0;
		while (row < lastRight.length && lastRight[row] + GAP > left) row++;
		out[i].row = row;
		lastRight[row] = out[i].x + items[i].w / 2;
	}
	return out;
}

/** How many rows of labels (13 px each) the plot may give up: two fifths of its height, so that pins close together cannot hide the curves. The lines stay; a label beyond is not drawn. */
export function maxLabelRows(plotH: number): number {
	return Math.max(1, Math.floor((plotH * 0.4) / 13));
}

/**
 * Choosing time-axis ticks that do not collide.
 *
 * "Labels that never overlap" is a computation, not a style: at 0.05
 * samples/pixel a 10 ms grid is 3200 px apart, and at 900 samples/pixel it is
 * 0.18 px apart. Any fixed interval is wrong at one end or the other, so the
 * interval has to be chosen from the zoom.
 *
 * The method is the usual one for axes: walk a 1-2-5 sequence upward until the
 * spacing exceeds the width a label actually needs, and never below one
 * sample. 1-2-5 rather than powers of two because the labels are read by
 * people — 200 ms is a quantity a phonetician thinks in, 256 ms is not.
 *
 * The width a label needs is measured from the label, not guessed once: "5 ms"
 * and "5400000 ms" are the same tick at different zooms and need very
 * different room. Guessing one number for both is how axes end up either
 * overlapping when zoomed out or absurdly sparse when zoomed in.
 *
 * Pure functions over TimelineState, in the same module and for the same
 * reason: this is the geometry every lane shares (W6), and a lane inventing
 * its own tick spacing would put its gridlines somewhere the others' are not.
 */
import type { TimelineState } from './timeline';
import { sampleToX } from './timeline';

/** A 1-2-5 sequence in milliseconds, from a millisecond to ten minutes. */
const NICE_MS = [
	1, 2, 5, 10, 20, 50, 100, 200, 500,
	1_000, 2_000, 5_000, 10_000, 20_000, 30_000,
	60_000, 120_000, 300_000, 600_000
];

/**
 * 'ms' labels everything in milliseconds. That is the unit the analysis works
 * in — the slice route takes a t_ms, the golden Motif readings are recorded at
 * 847.19 ms — so it is the unit a reading is quoted in, and mixing "1.5 s" into
 * an axis someone is reading times off is a small but real friction.
 *
 * 'auto' switches to seconds and m:ss as the span grows, which is easier on a
 * long recording where a millisecond label runs to seven digits.
 */
export type TimeUnit = 'ms' | 'auto';

export interface TickOptions {
	unit?: TimeUnit;
	/** Advance width of one label character. Labels are tabular-nums, so every
	 *  digit is the same width and one number describes them all. */
	pxPerChar?: number;
	/** Clear space demanded between the end of one label and the start of the
	 *  next, so adjacent labels read as two things rather than one. */
	minGapPx?: number;
	/** A floor, applied however narrow the labels turn out to be. */
	minPxPerLabel?: number;
}

const DEFAULTS: Required<TickOptions> = {
	unit: 'ms',
	pxPerChar: 6.2,
	minGapPx: 18,
	minPxPerLabel: 40
};

/** Milliseconds spanned by one pixel's worth of samples, inverted. */
function pxPerMs(t: TimelineState): number {
	return t.sampleRate / (1000 * t.samplesPerPixel);
}

/**
 * Room needed between two labels at this step, judged from the widest label
 * that will actually appear in the viewport.
 *
 * Only the two ends are checked. Label length grows monotonically with the
 * magnitude of the value in every format here, so the longest label in a range
 * is at one end or the other — there is no interior maximum to miss.
 */
function requiredPx(firstMs: number, lastMs: number, o: Required<TickOptions>): number {
	const chars = Math.max(formatMs(firstMs, o.unit).length, formatMs(lastMs, o.unit).length);
	return Math.max(o.minPxPerLabel, chars * o.pxPerChar + o.minGapPx);
}

/**
 * The smallest nice interval whose labels cannot collide at this zoom.
 */
export function chooseTickMs(t: TimelineState, widthPx: number, options: TickOptions = {}): number {
	const o = { ...DEFAULTS, ...options };
	const perMs = pxPerMs(t);
	const firstMs = (t.viewStartSample / t.sampleRate) * 1000;
	const lastMs = ((t.viewStartSample + widthPx * t.samplesPerPixel) / t.sampleRate) * 1000;
	const need = requiredPx(firstMs, lastMs, o);
	for (const ms of NICE_MS) {
		if (ms * perMs >= need) return ms;
	}
	return NICE_MS[NICE_MS.length - 1];
}

export interface Tick {
	sample: number;
	x: number;
	ms: number;
	label: string;
	major: boolean;
}

export function ticks(t: TimelineState, widthPx: number, options: TickOptions = {}): Tick[] {
	if (widthPx <= 0 || t.samplesPerPixel <= 0) return [];
	const o = { ...DEFAULTS, ...options };
	const stepMs = chooseTickMs(t, widthPx, o);
	const stepSamples = (stepMs * t.sampleRate) / 1000;
	if (!Number.isFinite(stepSamples) || stepSamples <= 0) return [];

	// Anchor on the absolute grid, not the viewport edge (C9 applied to the
	// axis): scrolling slides the labels past, it does not renumber them.
	const firstIndex = Math.ceil(t.viewStartSample / stepSamples);
	const lastSample = Math.min(t.totalSamples, t.viewStartSample + widthPx * t.samplesPerPixel);

	const out: Tick[] = [];
	for (let i = firstIndex; ; i++) {
		const sample = Math.round(i * stepSamples);
		if (sample > lastSample) break;
		const ms = i * stepMs;
		out.push({
			sample,
			x: sampleToX(t, sample),
			ms,
			label: formatMs(ms, o.unit),
			major: i % 5 === 0
		});
		if (out.length > 10_000) break;
	}
	return out;
}

/**
 * `msDecimals` applies only to the millisecond rendering. Tick labels keep the
 * default because a tick can fall anywhere; the cursor readout asks for 0,
 * since a phonetician reads a cursor position as a whole millisecond and
 * "1855.188 ms" is three digits of noise around the one number that matters.
 */
export function formatMs(ms: number, unit: TimeUnit = 'ms', msDecimals = 3): string {
	if (unit === 'ms') return `${round(ms, msDecimals)} ms`;

	const abs = Math.abs(ms);
	if (abs < 1000) return `${round(ms, 3)} ms`;
	if (abs < 60_000) return `${round(ms / 1000, 3)} s`;
	const totalSeconds = ms / 1000;
	const minutes = Math.floor(totalSeconds / 60);
	const seconds = totalSeconds - minutes * 60;
	return `${minutes}:${seconds < 10 ? '0' : ''}${round(seconds, 2)}`;
}

function round(value: number, decimals: number): string {
	return String(Number(value.toFixed(decimals)));
}

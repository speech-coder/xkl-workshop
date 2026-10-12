/**
 * Where a boundary goes when it is dragged or nudged.
 *
 * Pure, so the lane only has to report where the pointer is. A boundary is an integer sample (W7). It cannot
 * leave the room it has: an interval before it and one after it each keep at least one sample, which is the
 * server's rule too (a boundary may not meet or pass its neighbours).
 */
import { xToSample, type TimelineState } from '../timeline/timeline';

export interface Room {
	/** The lowest sample the boundary may take: the start of the interval before it, plus one. */
	lo: number;
	/** The highest: the end of the interval after it, minus one. */
	hi: number;
}

/** How near the cursor line a drag has to come to be taken onto it, in pixels. */
export const SNAP_PX = 6;

export const clampTo = (sample: number, room: Room) => Math.min(Math.max(sample, room.lo), room.hi);

/**
 * The sample under the pointer, `x` pixels from the lane's left edge: onto the time cursor when within
 * SNAP_PX of it (the cursor is where the reader has just listened, and is how a boundary is put exactly
 * there), and always inside the room.
 */
export function dragSample(t: TimelineState, x: number, cursorSample: number | null, room: Room): number {
	let sample = xToSample(t, x);
	if (cursorSample !== null && Math.abs(sample - cursorSample) / t.samplesPerPixel <= SNAP_PX) sample = cursorSample;
	return clampTo(sample, room);
}

/** A boundary moved by `ms` milliseconds (negative: earlier), at least one sample, inside the room. */
export function nudgeSample(sample: number, ms: number, sampleRate: number, room: Room): number {
	const raw = (ms / 1000) * sampleRate;
	const step = ms < 0 ? Math.min(-1, Math.round(raw)) : Math.max(1, Math.round(raw));
	return clampTo(sample + step, room);
}

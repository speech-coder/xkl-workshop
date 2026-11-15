/**
 * What the Annotate dialog offers (design 17): the lanes a span or a landmark can go in, the one chosen at first, and whether the times
 * typed in it are a span of the recording. Pure; the page asks the schema and the lanes, and does what is chosen.
 */
import type { SchemaLane } from '../api/client';

export interface LaneChoice {
	name: string;
	kind: 'interval' | 'point';
	/** True for a lane of the schema that the annotation lacks: choosing it adds the lane first. */
	schema: boolean;
	/** The lane's number in the annotation, or null for one to be added. */
	item: number | null;
	role?: string;
	modifies?: string;
}

/**
 * The lanes of the kind the gesture makes (a span goes in an interval lane, a landmark in a landmark lane): the annotation's own, the
 * one being edited first, then the schema's that it lacks. The first is the one chosen at first.
 */
export function laneChoices(
	gesture: 'span' | 'point',
	lanes: readonly { item: number; name: string; kind: 'interval' | 'point' }[],
	addable: readonly SchemaLane[],
	editedItem: number | null
): LaneChoice[] {
	const kind = gesture === 'span' ? 'interval' : 'point';
	const own = lanes.filter((l) => l.kind === kind).map((l): LaneChoice => ({ name: l.name, kind, schema: false, item: l.item }));
	own.sort((a, b) => Number(b.item === editedItem) - Number(a.item === editedItem));
	const more = addable.filter((l) => l.kind === kind).map((l): LaneChoice => ({ name: l.name, kind, schema: true, item: null, ...(l.role ? { role: l.role } : {}), ...(l.modifies ? { modifies: l.modifies } : {}) }));
	return [...own, ...more];
}

/** The dialog shows times to two decimals, so one rounded up from the recording's own end can be this far over it. */
const SLACK_MS = 0.005;

/** Why times typed in the dialog (ms) are not a span, or a time, of a recording `totalMs` long, or null. */
export function timesProblem(gesture: 'span' | 'point', beginMs: number, endMs: number, totalMs: number): string | null {
	if (!Number.isFinite(beginMs) || (gesture === 'span' && !Number.isFinite(endMs))) return 'A time is a number of milliseconds.';
	if (beginMs < 0) return 'Times start at 0.';
	if (gesture === 'point') return beginMs > totalMs + SLACK_MS ? 'That is past the end of the recording.' : null;
	if (endMs > totalMs + SLACK_MS) return 'The end is past the end of the recording.';
	return endMs > beginMs ? null : 'The end must be after the start.';
}

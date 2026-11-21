/**
 * The properties of an interval or a landmark (design 18, the Adjust tool): its label and its time or times, in a dialog. What may be
 * edited is what the annotation holds: a label and a place. (The file format has free attributes, but nothing in the page reads or
 * writes them, so they are not offered here.) Pure: what is wrong with the values typed, and what they change.
 */
import { intervalLabelProblem, labelProblem } from './edits';

/** How far an edge may go, in samples: one short of its neighbours and what the containment rules allow (tiers/bounds.ts, landmarks.ts). */
export interface EdgeRoom {
	lo: number;
	hi: number;
}

export interface Subject {
	kind: 'interval' | 'point';
	lane: string;
	label: string;
	/** An interval's start, or a landmark's place, in samples. */
	begin: number;
	/** An interval's end; null for a landmark. */
	end: number | null;
	/** The room each edge has; null where the edge is not movable (the start of the lane, the end of the recording). */
	beginRoom: EdgeRoom | null;
	endRoom: EdgeRoom | null;
	sampleRate: number;
}

export interface Values {
	label: string;
	beginMs: number;
	endMs: number;
}

const ms = (samples: number, rate: number) => (samples / rate) * 1000;
const fmt = (x: number) => String(Math.round(x * 100) / 100);
/** A typed time that reads as the one shown is not a move: the shown one is rounded to a hundredth of a millisecond. */
const same = (typedMs: number, samples: number, rate: number) => Math.abs(typedMs - ms(samples, rate)) < 0.005;

/** The sample a time in milliseconds is. */
export const sampleOf = (typedMs: number, rate: number) => Math.round((typedMs * rate) / 1000);

function edgeProblem(name: string, typedMs: number, at: number, room: EdgeRoom | null, rate: number): string | null {
	if (!Number.isFinite(typedMs)) return `${name} is not a time.`;
	if (same(typedMs, at, rate)) return null;
	if (room === null) return `${name} cannot be moved: it is the edge of the ${name === 'End' ? 'recording' : 'lane'}.`;
	const s = sampleOf(typedMs, rate);
	if (s < room.lo || s > room.hi) return `${name} must be between ${fmt(ms(room.lo, rate))} and ${fmt(ms(room.hi, rate))} ms.`;
	return null;
}

/** Why these values cannot be applied, in the order a person would fix them (the label, the begin, the end), or null. */
export function propertiesProblem(s: Subject, v: Values): string | null {
	const label = v.label.trim();
	const labelWhy = s.kind === 'interval' ? intervalLabelProblem(label) : labelProblem(label);
	if (labelWhy) return labelWhy;
	const name = s.kind === 'interval' ? 'Begin' : 'Time';
	const b = edgeProblem(name, v.beginMs, s.begin, s.beginRoom, s.sampleRate);
	if (b) return b;
	if (s.kind === 'interval' && s.end !== null) {
		const e = edgeProblem('End', v.endMs, s.end, s.endRoom, s.sampleRate);
		if (e) return e;
		const begin = same(v.beginMs, s.begin, s.sampleRate) ? s.begin : sampleOf(v.beginMs, s.sampleRate);
		const end = same(v.endMs, s.end, s.sampleRate) ? s.end : sampleOf(v.endMs, s.sampleRate);
		if (end <= begin) return 'It must end after it begins.';
	}
	return null;
}

export interface Change {
	label: string | null;
	begin: number | null;
	end: number | null;
}

/** What the values change: a new label, a new begin or end in samples; null for each that is as it was. */
export function propertiesChange(s: Subject, v: Values): Change {
	const label = v.label.trim();
	return {
		label: label === s.label.trim() ? null : label,
		begin: same(v.beginMs, s.begin, s.sampleRate) ? null : sampleOf(v.beginMs, s.sampleRate),
		end: s.end === null || same(v.endMs, s.end, s.sampleRate) ? null : sampleOf(v.endMs, s.sampleRate)
	};
}

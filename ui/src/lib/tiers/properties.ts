/**
 * The properties of an interval or a landmark (design 18, the Select tool): its label and its time or times, in a dialog. What may be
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
	/** The room each edge has; null where the edge is not movable. An edge at the edge of the lane has the whole inside of the interval, see `beginCuts`. */
	beginRoom: EdgeRoom | null;
	endRoom: EdgeRoom | null;
	/**
	 * The begin (or the end) is the start of the lane (the end of the recording): it cannot move, but a begin put later (an end put
	 * earlier) cuts the interval there, and what is left over at the edge is a new interval with no label.
	 */
	beginCuts?: boolean;
	endCuts?: boolean;
	/**
	 * The lane that holds this one (the schema's containment rule) and its labelled intervals around this one's place (the one that holds it
	 * and the ones just before and after), in samples, in time order: the places an edge may snap to.
	 */
	parent?: { lane: string; intervals: { label: string; begin: number; end: number }[] } | null;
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
	if (room === null) return `${name} cannot be moved here.`;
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

/**
 * What was typed in the two time fields, as times in ms. A plain number is a place. A number with a sign is an interval from the
 * OTHER edge: in End, "+10" is 10 ms after the begin; in Begin, "-10" is 10 ms before the end ("+10.00 ms" and "-10" both read; the unit
 * may be written). Only one of them can be relative, since each would be counted from the other. For a landmark there is the one time.
 * `problem` is why the text is not a time, or null; whether the time is allowed is `propertiesProblem`'s.
 */
export function resolveTimes(s: Subject, beginText: string, endText: string): { beginMs: number; endMs: number; relative: { begin: boolean; end: boolean }; problem: string | null } {
	// a space may follow the sign ("- 10"), and the unit may be written; a space inside a number is not one
	const clean = (t: string) => t.trim().replace(/\s*ms$/i, '').replace(/^([+-])\s+/, '$1');
	const b = clean(beginText);
	const e = clean(endText);
	const rel = (t: string) => /^[+-]/.test(t);
	const num = (t: string) => (t === '' ? NaN : Number(t));
	if (s.kind !== 'interval' || s.end === null) return { beginMs: rel(b) ? Number(b.slice(1)) * (b[0] === '-' ? -1 : 1) : num(b), endMs: 0, relative: { begin: false, end: false }, problem: null };
	const relative = { begin: rel(b), end: rel(e) };
	if (relative.begin && relative.end) return { beginMs: NaN, endMs: NaN, relative, problem: 'Only one edge can be typed relative to the other.' };
	let beginMs = relative.begin ? NaN : num(b);
	let endMs = relative.end ? NaN : num(e);
	// at most one is relative, so the other is a number typed: the relative one is counted from it
	if (relative.end) endMs = beginMs + num(e.slice(1)) * (e[0] === '-' ? -1 : 1);
	if (relative.begin) beginMs = endMs + num(b.slice(1)) * (b[0] === '-' ? -1 : 1);
	return { beginMs, endMs, relative, problem: null };
}

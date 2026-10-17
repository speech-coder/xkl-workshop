/**
 * How far a landmark may be moved: not past its neighbours in its lane (a TextGrid's points must increase, each
 * at least one sample from the next), not outside the file, and, by the schema's containment rules (contain.ts),
 * not out of the phone or word that holds it. Pure, in samples.
 */
import { allowedRange, type ContainRule, type CLane } from './contain';
import type { Room } from './bounds';
import type { LinkRules } from './links';

export function landmarkRoom(opts: {
	rules: (Pick<LinkRules, 'bases'> & { contain?: ContainRule[] }) | null;
	lanes: CLane[];
	lane: string;
	/** The landmark's place in its lane (0-based, in time order). */
	index: number;
	sampleRate: number;
	/** The last sample of the file. */
	endSample: number;
}): Room {
	const { rules, lanes, lane, index, sampleRate: rate } = opts;
	const items = lanes.find((l) => l.name === lane)?.items ?? [];
	let lo = index > 0 ? Math.round(items[index - 1].start * rate) + 1 : 0;
	let hi = index + 1 < items.length ? Math.round(items[index + 1].start * rate) - 1 : opts.endSample;
	const r = rules ? allowedRange(rules, lanes, lane, index) : null;
	if (r) {
		lo = Math.max(lo, Math.ceil(r.lo * rate - 1e-6));
		hi = Math.min(hi, Math.floor(r.hi * rate + 1e-6));
	}
	// A landmark stays where it is rather than get a room it is not in: if the rules and its neighbours leave
	// none (the neighbour is a sample from the parent's edge), the room is the one sample it is on.
	const at = Math.round((items[index]?.start ?? 0) * rate);
	if (lo > hi) return { lo: at, hi: at };
	return { lo: Math.min(lo, at), hi: Math.max(hi, at) };
}

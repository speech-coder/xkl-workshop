/**
 * Which boundaries of other lanes move with a boundary that is moved.
 *
 * A word's end and the end of its last phone are one instant written twice, in two lanes. Moving one of them
 * and not the other leaves the file saying two things about where the word ends, so a boundary of another
 * lane that is at the same instant moves with it (Praat's convention for a parent and its child).
 *
 * "The same instant" is the schema's `same_instant_ms` (api/annotation), not a number of this code. A lane
 * that is an overflow of the moved lane's own base ("words 2" of "words") is left alone: it holds other
 * words, which happen to overlap, and are not another reading of this one. Landmark points are not
 * boundaries and are never moved. Pure, in samples, so the page only has to say where the lanes are.
 */
import type { Room } from './bounds';
import type { ContainRule } from './contain';

/** The rules the service sends with the tiers: the tolerance, and each lane's base lane. */
export interface LinkRules {
	same_instant_ms: number;
	bases: Record<string, string>;
	/** What must be inside what (contain.ts). */
	contain?: ContainRule[];
	/** What an empty interval is called in a lane, the first match winning (empty.ts). */
	empty_means?: { lane: string; means: string }[];
	/** The schema's declared relations between lanes, and how one nobody declared is found (nesting.ts). */
	nests?: { parent: string; child: string }[];
	siblings?: string[][];
	infer?: { nesting: boolean; min_share: number };
	/** "advice": where nested lanes disagree is listed. "enforced": and a save asks first. */
	nesting_check?: 'advice' | 'enforced';
}

export interface LaneBounds {
	name: string;
	item: number;
	/** Each boundary's number in its tier and where it is now, with the room it has (bounds.ts). */
	bounds: (Room & { bound: number; sample: number })[];
}

/** One boundary of another lane that goes with the moved one. */
export interface Link extends Room {
	item: number;
	bound: number;
	sample: number;
}

/**
 * The boundaries that move with boundary `bound` of lane `item`: in each other lane, the one nearest to it
 * and within the tolerance. A lane with two equally near is left out, not guessed at: which of the two
 * belongs to this boundary is not in the numbers. So is one whose room does not overlap the group's.
 */
export function linksOf(lanes: LaneBounds[], rules: LinkRules | null, item: number, bound: number, sampleRate: number): Link[] {
	const lane = lanes.find((l) => l.item === item);
	const from = lane?.bounds.find((b) => b.bound === bound);
	if (!rules || !lane || !from || !(sampleRate > 0)) return [];
	const tol = (rules.same_instant_ms / 1000) * sampleRate;
	const base = (n: string) => rules.bases[n] ?? n;
	const out: Link[] = [];
	let taken: Room = { lo: from.lo, hi: from.hi };
	for (const other of lanes) {
		if (other.item === item || base(other.name) === base(lane.name)) continue;
		let best: Link | null = null;
		let tie = false;
		for (const b of other.bounds) {
			const d = Math.abs(b.sample - from.sample);
			if (d > tol) continue;
			const bd = best ? Math.abs(best.sample - from.sample) : Infinity;
			if (d < bd) {
				best = { item: other.item, bound: b.bound, sample: b.sample, lo: b.lo, hi: b.hi };
				tie = false;
			} else if (d === bd) tie = true;
		}
		if (!best || tie) continue;
		// Its room must overlap what the group has so far, or no place is right for all of them (a neighbour of
		// one a sample from the other's): such a boundary is not taken along, rather than given a room that is
		// upside down, which the movement code cannot clamp into.
		const room = roomOf(taken, [best]);
		if (room.lo > room.hi) continue;
		taken = room;
		out.push(best);
	}
	return out;
}

/** The room the whole group has: where every one of them may go. */
export function roomOf(own: Room, links: Room[]): Room {
	return links.reduce((r, l) => ({ lo: Math.max(r.lo, l.lo), hi: Math.min(r.hi, l.hi) }), own);
}

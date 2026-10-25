/**
 * How far a boundary may go without leaving a landmark outside the interval the schema says must hold it.
 *
 * A containment rule (contain.ts) says a landmark lies inside an interval of a parent lane: every landmark inside a phone,
 * a "p_onset" inside a "p". A boundary between two intervals of that lane decides which of them holds a landmark near
 * it. Moving the boundary past a landmark only matters when the interval that holds the landmark loses it and the
 * other cannot take it (it has no label, or its label is not the one the rule wants). Then the boundary stops at the
 * landmark, as it stops at its neighbours (bounds.ts) and a landmark stops at the edge of its phone (landmarks.ts).
 *
 * Only landmarks, and only ones that are held now: a landmark that is outside already is not held by anything, and a
 * rule that an item already breaks does not limit it (as allowedRange). A rule is met when ANY lane its parent pattern
 * names holds the landmark (contain.ts), so a landmark that another such lane's interval holds (an overflow lane,
 * "phones 2", or a second segmentation) is not stranded by this lane's boundary and does not limit it. Pure, in seconds.
 */
import { expand, globToRegExp, type CLane, type ContainRule } from './contain';
import type { LinkRules } from './links';

/** One side of a boundary: the interval of its lane, as it is now. */
export interface Side {
	start: number;
	end: number;
	label: string;
}

/** Where the boundary between `prev` and `next` may go (seconds), or null when no landmark limits it. */
export function strandRoom(opts: {
	rules: (Pick<LinkRules, 'bases'> & { contain?: ContainRule[] }) | null;
	/** The landmark lanes: every item a point. */
	landmarks: CLane[];
	/** Every lane's intervals (the lane the boundary is in included, and left out here): what else may hold a landmark. */
	lanes: CLane[];
	/** The lane the boundary is in. */
	lane: string;
	prev: Side;
	next: Side;
}): { lo: number; hi: number } | null {
	const { rules, landmarks, lanes, lane, prev, next } = opts;
	if (!rules?.contain?.length) return null;
	const base = (n: string) => rules.bases[n] ?? n;
	const names = (re: RegExp, n: string) => re.test(n) || re.test(base(n));
	let lo = -Infinity;
	let hi = Infinity;
	for (const c of rules.contain) {
		if (!names(globToRegExp(c.parent), lane)) continue;
		const childPat = globToRegExp(c.child);
		const parentPat = globToRegExp(c.parent);
		const slack = (c.slack_ms ?? 0) / 1000;
		for (const lm of landmarks) {
			if (lm.name === lane || !names(childPat, lm.name)) continue;
			for (const x of lm.items) {
				if (!x.point) continue;
				let want: string | null = null;
				if (c.child_label !== null) {
					let m: RegExpExecArray | null;
					try {
						m = new RegExp(c.child_label, 'u').exec(x.label);
					} catch {
						continue;
					}
					if (!m) continue;
					want = expand(c.parent_label ?? '', [...m]);
				}
				const can = (s: Side) => s.label.trim() !== '' && (want === null || s.label === want);
				const inside = (s: Side) => x.start >= s.start - slack && x.start <= s.end + slack;
				// held by an interval of another lane the rule names: not stranded by this lane's boundary
				const heldElsewhere = () =>
					lanes.some(
						(l) =>
							l.name !== lane &&
							names(parentPat, l.name) &&
							l.items.some((pi) => !pi.point && pi.label.trim() !== '' && (want === null || pi.label === want) && x.start >= pi.start - slack && x.start <= pi.end + slack)
					);
				// held by `prev` now, and `next` could not take it if the boundary went past it: it stops at the landmark
				if (inside(prev) && can(prev) && !can(next) && !heldElsewhere()) lo = Math.max(lo, x.start - slack);
				// the same from the other side
				if (inside(next) && can(next) && !can(prev) && !heldElsewhere()) hi = Math.min(hi, x.start + slack);
			}
		}
	}
	return lo === -Infinity && hi === Infinity ? null : { lo, hi };
}

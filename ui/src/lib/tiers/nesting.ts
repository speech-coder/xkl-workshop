/**
 * Where lanes that nest in one another disagree: a word boundary that is not a phone boundary.
 *
 * A word is a run of phones, so a word's boundary is one of its phone lane's; the schema says so with `nests` (and
 * `siblings`, for lanes that are one segmentation shown twice), and when it says nothing the editor infers it
 * (annotation-schema-defaults.md). A boundary of the parent lane with no boundary of the child lane within the
 * tolerance is a disagreement: not forbidden (a person passes through such states, and some are real elisions) but
 * worth finding, so they are listed, to be gone through one by one as search results are.
 *
 * Linking is another matter and is not touched here: boundaries are linked within the tolerance whatever the lanes
 * are, because the measurements (docs/annotation-schema-defaults.md) show that is right, and inference per file is
 * not safe to gate it on (it misses 3 % of real nestings). This only says where the lanes then disagree.
 *
 * Pure, in samples.
 */
import { globToRegExp } from './contain';
import type { LinkRules } from './links';

export interface NestingRules extends Pick<LinkRules, 'bases'> {
	nests?: { parent: string; child: string }[];
	siblings?: string[][];
	infer?: { nesting: boolean; min_share: number };
}

/** A lane as this looks at it: where its boundaries are now. */
export interface CheckLane {
	name: string;
	/** Where the tier starts and ends. */
	edges: [number, number];
	/** The labelled intervals (an empty one is not a word). */
	labelled: { start: number; end: number }[];
	/** How many intervals it has, empty ones too. */
	count: number;
	/** Its inner boundaries: its number, where it is, and what it divides (for saying where). */
	boundaries: { bound: number; sample: number; label: string }[];
}

export interface Pair {
	/** For `nests`, the lane whose boundaries must be the other's. For `siblings`, either. */
	parent: string;
	child: string;
	kind: 'nests' | 'siblings';
}

export interface Disagreement {
	parent: string;
	child: string;
	kind: 'nests' | 'siblings';
	/** The boundary of `parent` and where it is. */
	bound: number;
	sample: number;
	/** What it divides, "a and b". */
	label: string;
	/** The nearest boundary of `child`, or null when it has none. */
	nearest: number | null;
	/** How far it is, in samples (Infinity when there is none). */
	distance: number;
}

const baseOf = (rules: Pick<NestingRules, 'bases'>, name: string) => rules.bases[name] ?? name;

/** The sorted boundaries of a lane, its two ends included. */
const cuts = (l: CheckLane) => [l.edges[0], ...l.boundaries.map((b) => b.sample), l.edges[1]].sort((a, b) => a - b);

/** The nearest of the sorted numbers to x, or null when there are none. */
function nearestIn(sorted: number[], x: number): number | null {
	let lo = 0;
	let hi = sorted.length;
	while (lo < hi) {
		const mid = (lo + hi) >> 1;
		if (sorted[mid] < x) lo = mid + 1;
		else hi = mid;
	}
	let best: number | null = null;
	for (const j of [lo - 1, lo]) if (j >= 0 && j < sorted.length && (best === null || Math.abs(sorted[j] - x) < Math.abs(best - x))) best = sorted[j];
	return best;
}

/** The share of the parent's labelled intervals that are a run of the child's: both ends on a boundary of the child within `tol`. */
function nestShare(parent: CheckLane, child: CheckLane, tol: number): number {
	if (parent.labelled.length === 0) return 0;
	const cc = cuts(child);
	const on = (x: number) => {
		const n = nearestIn(cc, x);
		return n !== null && Math.abs(n - x) <= tol;
	};
	return parent.labelled.filter((iv) => on(iv.start) && on(iv.end)).length / parent.labelled.length;
}

/** The share of a lane's inner boundaries that the other has too, within `tol`. */
function sharedShare(a: CheckLane, b: CheckLane, tol: number): number {
	if (a.boundaries.length === 0) return 0;
	const bc = cuts(b);
	return a.boundaries.filter((x) => {
		const n = nearestIn(bc, x.sample);
		return n !== null && Math.abs(n - x.sample) <= tol;
	}).length / a.boundaries.length;
}

/** A tier with no intervals is valid and has no extent, so nothing to agree or disagree with: it is left out. */
const withIntervals = (lanes: CheckLane[]) => lanes.filter((l) => l.count > 0);

/** Which disagreement this is. One boundary of a parent can disagree with each of several child lanes. */
export const issueKey = (d: Disagreement) => `${d.parent}:${d.bound}:${d.child}`;

/**
 * Which pairs of lanes are to agree. What the schema declares, if it declares any (`nests` for parent and child,
 * `siblings` for lanes that are one segmentation); a kind it declares nothing of is inferred when `infer.nesting` is
 * on: P nests C when P has fewer intervals and at least `min_share` of its labelled intervals are a run of C's, and two
 * lanes with as many intervals are siblings when at least `min_share` of their boundaries are shared. Lanes that are
 * overflows of one base ("words", "words 2") are one lane and are not paired with each other.
 */
export function pairsOf(rules: NestingRules, allLanes: CheckLane[], tol: number): Pair[] {
	const lanes = withIntervals(allLanes);
	const out: Pair[] = [];
	const seen = new Set<string>();
	const add = (parent: string, child: string, kind: Pair['kind']) => {
		const key = kind === 'siblings' ? `s\u0000${[parent, child].sort().join('\u0000')}` : `n\u0000${parent}\u0000${child}`;
		if (parent === child || baseOf(rules, parent) === baseOf(rules, child) || seen.has(key)) return;
		seen.add(key);
		out.push({ parent, child, kind });
	};
	const names = (re: RegExp, n: string) => re.test(n) || re.test(baseOf(rules, n));
	const declaredNests = rules.nests ?? [];
	const declaredSiblings = rules.siblings ?? [];
	for (const n of declaredNests) {
		const p = globToRegExp(n.parent);
		const c = globToRegExp(n.child);
		for (const a of lanes) for (const b of lanes) if (names(p, a.name) && names(c, b.name)) add(a.name, b.name, 'nests');
	}
	for (const group of declaredSiblings) {
		const res = group.map(globToRegExp);
		const members = lanes.filter((l) => res.some((re) => names(re, l.name)));
		for (let i = 0; i < members.length; i++) for (let j = i + 1; j < members.length; j++) add(members[i].name, members[j].name, 'siblings');
	}
	const infer = rules.infer;
	if (infer?.nesting) {
		if (declaredNests.length === 0) {
			for (const p of lanes) for (const c of lanes) if (p.count < c.count && nestShare(p, c, tol) >= infer.min_share) add(p.name, c.name, 'nests');
		}
		if (declaredSiblings.length === 0) {
			for (let i = 0; i < lanes.length; i++) {
				for (let j = i + 1; j < lanes.length; j++) {
					const a = lanes[i];
					const b = lanes[j];
					if (a.count === b.count && sharedShare(a, b, tol) >= infer.min_share) add(a.name, b.name, 'siblings');
				}
			}
		}
	}
	return out;
}

/** Where the lanes of these pairs disagree, in the order of the recording. */
export function disagreements(pairs: Pair[], allLanes: CheckLane[], tol: number): Disagreement[] {
	const lanes = withIntervals(allLanes);
	const byName = new Map(lanes.map((l) => [l.name, l]));
	const out: Disagreement[] = [];
	const check = (parent: CheckLane, child: CheckLane, kind: Pair['kind']): Disagreement[] => {
		const cc = cuts(child);
		const found: Disagreement[] = [];
		for (const b of parent.boundaries) {
			const n = nearestIn(cc, b.sample);
			const d = n === null ? Infinity : Math.abs(n - b.sample);
			if (d > tol) found.push({ parent: parent.name, child: child.name, kind, bound: b.bound, sample: b.sample, label: b.label, nearest: n, distance: d });
		}
		return found;
	};
	for (const p of pairs) {
		const a = byName.get(p.parent);
		const b = byName.get(p.child);
		if (!a || !b) continue;
		const forward = check(a, b, p.kind);
		if (p.kind === 'nests') {
			out.push(...forward);
			continue;
		}
		// siblings: each lane's boundary that the other lacks; one that is each other's nearest is one disagreement
		const back = check(b, a, p.kind);
		out.push(...forward, ...back.filter((x) => !forward.some((f) => f.nearest === x.sample && x.nearest === f.sample)));
	}
	return out.sort((x, y) => x.sample - y.sample || x.parent.localeCompare(y.parent));
}

/** A sentence for a disagreement: where, what it divides, and how far the nearest boundary of the other lane is. */
export function describe(d: Disagreement, sampleRate: number): string {
	const at = `${(d.sample / sampleRate).toFixed(3)} s`;
	const how =
		d.nearest === null
			? `${d.child} has no boundary`
			: `the nearest boundary of ${d.child} is ${((d.distance / sampleRate) * 1000).toFixed(1)} ms ${d.nearest < d.sample ? 'before' : 'after'}`;
	return `${d.parent}, ${d.label}, at ${at}: ${how}.`;
}

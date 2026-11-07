/**
 * How far a landmark may be moved: not past its neighbours in its lane (a TextGrid's points must increase, each
 * at least one sample from the next), not outside the file, and, by the schema's containment rules (contain.ts),
 * not out of the phone or word that holds it. Pure, in samples.
 */
import { allowedRange, globToRegExp, type ContainRule, type CLane } from './contain';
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

/**
 * Whether a landmark may be put at `sample` in a lane, or why not (a sentence for the reader): inside the file, not
 * where this lane already has one (points must increase), and, by the schema's containment rules, inside what must
 * hold it. A rule that goes by the landmark's label (a `child_label` pattern) is not asked: the label is not known
 * yet, and the toolbar says afterwards if it is then outside.
 */
export function insertProblem(opts: {
	rules: (Pick<LinkRules, 'bases'> & { contain?: ContainRule[] }) | null;
	lanes: CLane[];
	lane: string;
	sample: number;
	sampleRate: number;
	/** The last sample of the file. */
	endSample: number;
}): string | null {
	const { rules, lanes, lane, sample, sampleRate: rate } = opts;
	if (!(rate > 0)) return 'The recording is not ready.';
	if (sample < 0 || sample > opts.endSample) return 'That is outside the recording.';
	const items = lanes.find((l) => l.name === lane)?.items ?? [];
	if (items.some((it) => Math.round(it.start * rate) === sample)) return 'There is a landmark here already.';
	const t = sample / rate;
	const base = (n: string) => rules?.bases[n] ?? n;
	const names = (re: RegExp, n: string) => re.test(n) || re.test(base(n));
	for (const c of rules?.contain ?? []) {
		if (c.child_label !== null || !names(globToRegExp(c.child), lane)) continue;
		const slack = (c.slack_ms ?? 0) / 1000;
		const parent = globToRegExp(c.parent);
		// no lane for the rule to be about, in this annotation: it has nothing to say here
		if (!lanes.some((p) => p.name !== lane && names(parent, p.name))) continue;
		const held = lanes.some(
			(p) => p.name !== lane && names(parent, p.name) && p.items.some((pi) => !pi.point && pi.label.trim() !== '' && t >= pi.start - slack - 1e-6 && t <= pi.end + slack + 1e-6)
		);
		if (!held) return `A ${lane} landmark lies inside a ${c.parent} interval, and none is here.`;
	}
	return null;
}

/**
 * The last sample that is inside a file `xmaxS` seconds long: where a landmark may still go, and write back as a time
 * the file accepts. Rounding to the nearest sample could give one past the end (0.99999 s at 16 kHz is sample 15999.84,
 * which rounds up to the sample at 1.0 s), so it is the one before.
 */
export function lastSampleInside(xmaxS: number, sampleRate: number): number {
	return Math.floor(xmaxS * sampleRate + 1e-6);
}

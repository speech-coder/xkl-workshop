/**
 * What must be inside what: the schema's `contain` rules (api/annotation/contain.go), checked as edits are made.
 *
 * The same rules must say the same thing here and in Go, so both run the cases in
 * api/annotation/testdata/contain-cases.json. A rule is separate from the tolerance that decides when two
 * boundaries are one instant (links.ts): this one says a landmark lies in a phone, a phone in a word, and with a
 * label pattern that a "p_onset" lies in a "p" (`child_label` is a regular expression, `parent_label` the label
 * the parent must have, with $1..$9 for what the groups captured).
 */
import type { LinkRules } from './links';

export interface ContainRule {
	child: string;
	parent: string;
	slack_ms: number;
	child_label: string | null;
	parent_label: string | null;
}

export interface CItem {
	start: number;
	end: number;
	label: string;
	point?: boolean;
}

export interface CLane {
	name: string;
	items: CItem[];
}

export interface Violation {
	rule: number;
	lane: string;
	item: CItem;
	reason: string;
}

const lit = (c: string) => c.replace(/[.*+?^${}()|[\]\\/-]/g, '\\$&');

/** Go's path.Match for a lane pattern: * and ? do not cross a '/', [a-z] and [^a-z] are classes, \x is x (in a class too). */
export function globToRegExp(pattern: string): RegExp {
	const chars = [...pattern];
	let out = '';
	for (let i = 0; i < chars.length; i++) {
		const c = chars[i];
		if (c === '*') out += '[^/]*';
		else if (c === '?') out += '[^/]';
		else if (c === '[') {
			// The class ends at the first ] that is not escaped.
			let j = i + 1;
			let body = '';
			let neg = false;
			if (chars[j] === '^') {
				neg = true;
				j++;
			}
			let closed = false;
			for (; j < chars.length; j++) {
				if (chars[j] === ']') {
					closed = true;
					break;
				}
				if (chars[j] === '\\' && j + 1 < chars.length) body += lit(chars[++j]);
				else if (chars[j] === '-') body += '-';
				else body += lit(chars[j]);
			}
			if (closed) {
				out += '[' + (neg ? '^' : '') + body + ']';
				i = j;
			} else out += '\\[';
		} else if (c === '\\' && i + 1 < chars.length) out += lit(chars[++i]);
		else out += lit(c);
	}
	return new RegExp('^' + out + '$', 'u');
}

export const expand = (tpl: string, groups: string[]) => tpl.replace(/\$([0-9])/g, (_, n) => groups[Number(n)] ?? '');

/**
 * The containment rules over a recording's lanes, as Go's Rules.Check: a child is satisfied when SOME parent lane
 * has a labelled interval that holds it (an unlabelled one holds nothing), and with a label rule one that is also
 * called what the rule expects. An item a child_label does not match is not covered. A lane is never its own parent;
 * an overflow lane (words 2) counts as its base lane for the patterns.
 */
export function checkContain(rules: Pick<LinkRules, 'bases'> & { contain?: ContainRule[] }, lanes: CLane[]): Violation[] {
	const out: Violation[] = [];
	const base = (n: string) => rules.bases[n] ?? n;
	(rules.contain ?? []).forEach((c, i) => {
		const slack = (c.slack_ms ?? 0) / 1000;
		const childPat = globToRegExp(c.child);
		const parentPat = globToRegExp(c.parent);
		const names = (re: RegExp, n: string) => re.test(n) || re.test(base(n));
		let cre: RegExp | null;
		try {
			cre = c.child_label !== null ? new RegExp(c.child_label, 'u') : null;
		} catch {
			return; // the service has already refused a pattern that does not compile
		}
		const parents = lanes.filter((l) => names(parentPat, l.name));
		for (const lane of lanes) {
			if (!names(childPat, lane.name)) continue;
			// A rule that names a lane this annotation does not have has nothing to apply to (as in Go's Rules.Check).
			if (!parents.some((p) => p.name !== lane.name)) continue;
			for (const it of lane.items) {
				if (!it.point && it.label.trim() === '') continue;
				let want = '';
				if (cre) {
					const m = cre.exec(it.label);
					if (!m) continue;
					want = expand(c.parent_label ?? '', [...m]);
				}
				let inside = false;
				let right = cre === null;
				for (const p of parents) {
					if (p.name === lane.name) continue;
					for (const pi of p.items) {
						if (pi.point || pi.label.trim() === '') continue;
						if (it.start >= pi.start - slack && it.end <= pi.end + slack) {
							inside = true;
							if (cre && pi.label === want) right = true;
						}
					}
				}
				if (!inside) out.push({ rule: i, lane: lane.name, item: it, reason: `is not inside any interval of ${c.parent}` });
				else if (!right) out.push({ rule: i, lane: lane.name, item: it, reason: `is not inside "${want}" in ${c.parent}` });
			}
		}
	});
	return out;
}

/**
 * The rules this page cannot run: a child_label that does not compile here. The service accepts only the part of
 * regular expressions both engines read alike, so this should be empty; if it is not, it is said, not skipped.
 */
export function unreadableRules(rules: { contain?: ContainRule[] }): number[] {
	const bad: number[] = [];
	(rules.contain ?? []).forEach((c, i) => {
		try {
			if (c.child_label !== null) new RegExp(c.child_label, 'u');
			globToRegExp(c.child);
			globToRegExp(c.parent);
		} catch {
			bad.push(i);
		}
	});
	return bad;
}

/**
 * Where an item may be moved to and still satisfy the rules that cover it: the stretch of the parent interval(s)
 * that hold it now (seconds), for each rule, the narrowest the rules together allow. A rule that does not cover
 * the item (its lane or label pattern does not match), or that the item already breaks, does not limit it: a
 * landmark that is outside its phone must be free to be moved into it. Null when nothing limits it.
 *
 * Where a point sits on the edge of two parent intervals, both hold it (when the label rule lets them), and it
 * may go anywhere in either.
 */
export function allowedRange(
	rules: Pick<LinkRules, 'bases'> & { contain?: ContainRule[] },
	lanes: CLane[],
	laneName: string,
	item: number
): { lo: number; hi: number } | null {
	const lane = lanes.find((l) => l.name === laneName);
	const it = lane?.items[item];
	if (!lane || !it) return null;
	const base = (n: string) => rules.bases[n] ?? n;
	let range: { lo: number; hi: number } | null = null;
	for (const c of rules.contain ?? []) {
		const names = (re: RegExp, n: string) => re.test(n) || re.test(base(n));
		if (!names(globToRegExp(c.child), laneName)) continue;
		let want: string | null = null;
		if (c.child_label !== null) {
			let m: RegExpExecArray | null;
			try {
				m = new RegExp(c.child_label, 'u').exec(it.label);
			} catch {
				continue;
			}
			if (!m) continue;
			want = expand(c.parent_label ?? '', [...m]);
		}
		const slack = (c.slack_ms ?? 0) / 1000;
		const parentPat = globToRegExp(c.parent);
		let lo = Infinity;
		let hi = -Infinity;
		for (const p of lanes) {
			if (p.name === laneName || !names(parentPat, p.name)) continue;
			for (const pi of p.items) {
				if (pi.point || pi.label.trim() === '') continue;
				if (it.start < pi.start - slack || it.end > pi.end + slack) continue;
				if (want !== null && pi.label !== want) continue;
				lo = Math.min(lo, pi.start - slack);
				hi = Math.max(hi, pi.end + slack);
			}
		}
		if (lo > hi) continue; // not inside any: nothing to keep it inside
		range = range ? { lo: Math.max(range.lo, lo), hi: Math.min(range.hi, hi) } : { lo, hi };
	}
	return range;
}

/** The interval that holds another, and (`near`) it with the labelled ones just before and after it in its lane, in time order. */
export interface ParentOf {
	lane: string;
	label: string;
	start: number;
	end: number;
	near: { label: string; start: number; end: number }[];
}

/**
 * The interval that holds an interval, in the lane its schema rule names as the parent: the one (not empty) in a lane
 * that a rule for this lane gives as parent whose stretch holds the middle of the interval. Seconds. Null when no rule
 * covers the lane or nothing holds it. Used to offer the edges of it and of the labelled intervals next to it to snap to (design 18, Properties).
 */
export function parentOf(
	rules: Pick<LinkRules, 'bases'> & { contain?: ContainRule[] },
	lanes: CLane[],
	laneName: string,
	start: number,
	end: number,
	label = ''
): ParentOf | null {
	const base = (n: string) => rules.bases[n] ?? n;
	const names = (re: RegExp, n: string) => re.test(n) || re.test(base(n));
	let best: ParentOf | null = null;
	let most = 0;
	for (const c of rules.contain ?? []) {
		if (!names(globToRegExp(c.child), laneName)) continue;
		// a rule that goes by the label covers this interval only if its label matches, and the parent must then have the label it asks for
		let want: string | null = null;
		if (c.child_label !== null) {
			let m: RegExpExecArray | null;
			try {
				m = new RegExp(c.child_label, 'u').exec(label);
			} catch {
				continue;
			}
			if (!m) continue;
			want = expand(c.parent_label ?? '', [...m]);
		}
		const parentPat = globToRegExp(c.parent);
		for (const p of lanes) {
			if (p.name === laneName || !names(parentPat, p.name)) continue;
			for (const pi of p.items) {
				if (pi.point || pi.label.trim() === '' || (want !== null && pi.label !== want)) continue;
				// the parent is the one this interval overlaps most (an interval across two words belongs to the one it is more in)
				const overlap = Math.min(end, pi.end) - Math.max(start, pi.start);
				if (overlap > most) {
					most = overlap;
					const at = p.items.indexOf(pi);
					// the nearest labelled one before and after it in its lane (a stretch with no label is not one to snap to)
					const labelled = (x: CItem) => !x.point && x.label.trim() !== '';
					const before = p.items.slice(0, at).reverse().find(labelled);
					const after = p.items.slice(at + 1).find(labelled);
					const near = [before, pi, after].filter((x): x is CItem => !!x);
					best = { lane: p.name, label: pi.label, start: pi.start, end: pi.end, near: near.map((x) => ({ label: x.label, start: x.start, end: x.end })) };
				}
			}
		}
	}
	return best;
}

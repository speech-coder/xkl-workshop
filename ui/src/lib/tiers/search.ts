/**
 * Searching the text labels of a level: which labels match, and which one a step goes to.
 *
 * Pure, over lanes the page has already put its edits into (`labelTiers`, `pointTiers`), so a label typed over and
 * not yet saved is searched as it now reads. Intervals with no label are not in those lanes, so they are never
 * matches. Both kinds of lane are searched: an interval's label and a landmark's.
 *
 * Text is compared after Unicode normalisation (NFC), so a symbol typed as a base letter and a combining mark and
 * the same symbol as one precomposed letter find each other; IPA is full of them.
 */

export interface SearchEntry {
	label: string;
	/** Where it begins (an interval's start, a landmark's place), in samples. */
	start: number;
	/** An interval's end; null for a landmark. */
	end: number | null;
	/** What the page selects it by: an interval's id, or a landmark's number in its file's tier (1-based) as text. */
	id: string;
	/** A landmark's number in its tier (1-based); an interval's number is in its id. */
	index: number;
}

export interface SearchLane {
	name: string;
	/** The tier's number in its file. */
	item: number;
	kind: 'interval' | 'point';
	entries: SearchEntry[];
}

export interface Query {
	text: string;
	caseSensitive: boolean;
	/** The whole label (ignoring spaces at its ends) must be the text, not just contain it. */
	wholeLabel: boolean;
	/** The text is a regular expression (JavaScript's, with the `u` flag). */
	regex: boolean;
	/** Search this lane only (by name); null is every text lane. */
	lane: string | null;
}

export interface Match {
	lane: string;
	item: number;
	kind: 'interval' | 'point';
	id: string;
	index: number;
	start: number;
	end: number | null;
	label: string;
}

export const noQuery = (): Query => ({ text: '', caseSensitive: false, wholeLabel: false, regex: false, lane: null });

export type Compiled = { ok: true; test: (label: string) => boolean } | { ok: false; error: string };

const nfc = (s: string) => s.normalize('NFC');

/** The test for a query, or why it is not one. Nothing typed is `null`: no search, not "no matches". */
export function compile(q: Query): Compiled | null {
	if (q.text === '') return null;
	const text = nfc(q.text);
	if (q.regex) {
		let re: RegExp;
		try {
			re = new RegExp(q.wholeLabel ? `^(?:${text})$` : text, q.caseSensitive ? 'u' : 'iu');
		} catch (e) {
			return { ok: false, error: e instanceof Error ? e.message.replace(/^Invalid regular expression: /, '') : 'not a regular expression' };
		}
		// A regular expression keeps no position between calls (no `g` or `y` flag), so one test is as good as the next.
		return { ok: true, test: (label) => re.test(nfc(label.trim())) };
	}
	const fold = (s: string) => (q.caseSensitive ? s : s.toLowerCase());
	const want = fold(q.wholeLabel ? text.trim() : text);
	return {
		ok: true,
		test: (label) => {
			const have = fold(nfc(label));
			return q.wholeLabel ? have.trim() === want : have.includes(want);
		}
	};
}

/** The matches, in time order and, at the same instant, in the order of the lanes. */
export function findMatches(lanes: readonly SearchLane[], q: Query): Match[] {
	const c = compile(q);
	if (!c || !c.ok) return [];
	const out: Match[] = [];
	for (const lane of lanes) {
		if (q.lane !== null && lane.name !== q.lane) continue;
		for (const e of lane.entries) {
			if (!c.test(e.label)) continue;
			out.push({ lane: lane.name, item: lane.item, kind: lane.kind, id: e.id, index: e.index, start: e.start, end: e.end, label: e.label });
		}
	}
	// Lanes were added in order and the sort is stable, so at the same instant the first lane comes first.
	return out.sort((a, b) => a.start - b.start);
}

export const matchKey = (m: Pick<Match, 'kind' | 'item' | 'id'>) => `${m.kind}:${m.item}:${m.id}`;

export interface Step {
	match: Match;
	/** The step went past the last (or before the first) and came round. */
	wrapped: boolean;
}

/**
 * The match a step goes to. From the match that is selected, if it is one (the next or previous in the list);
 * otherwise from where the cursor is, to the first start strictly after it (or strictly before it, going back),
 * so that stepping from a match's own start moves. Past the end it comes round, and says so.
 */
export function stepMatch(matches: readonly Match[], from: { key: string | null; sample: number }, direction: 1 | -1): Step | null {
	if (matches.length === 0) return null;
	const n = matches.length;
	const at = from.key === null ? -1 : matches.findIndex((m) => matchKey(m) === from.key);
	if (at >= 0) {
		const i = at + direction;
		if (i >= 0 && i < n) return { match: matches[i], wrapped: false };
		return { match: matches[direction === 1 ? 0 : n - 1], wrapped: true };
	}
	if (direction === 1) {
		const m = matches.find((x) => x.start > from.sample);
		return m ? { match: m, wrapped: false } : { match: matches[0], wrapped: true };
	}
	for (let i = n - 1; i >= 0; i--) if (matches[i].start < from.sample) return { match: matches[i], wrapped: false };
	return { match: matches[n - 1], wrapped: true };
}

/** "3 of 14" for the selected match among them, or just the count when none of them is selected. */
export function position(matches: readonly Match[], key: string | null): string {
	if (matches.length === 0) return 'No matches';
	const i = key === null ? -1 : matches.findIndex((m) => matchKey(m) === key);
	return i >= 0 ? `${i + 1} of ${matches.length}` : `${matches.length} ${matches.length === 1 ? 'match' : 'matches'}`;
}

const escapeRegExp = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/**
 * The label with the query's matches replaced, or null when it has none.
 *
 * Every occurrence in the label is replaced; with "whole label" it is the label (spaces at its ends ignored) that
 * is replaced. Plain text is replaced by the text exactly as typed; a regular expression's replacement may use
 * `$1`, `$&` and `$<name>` as JavaScript does. The label is read in NFC, so the result is too.
 */
export function replaceIn(label: string, q: Query, replacement: string): string | null {
	const c = compile(q);
	if (!c || !c.ok || !c.test(label)) return null;
	const flags = q.caseSensitive ? 'gu' : 'giu';
	// The same input as `compile` tests, so that what the bar reports as a match is what is replaced: a regular
	// expression and a whole label are tried on the label without its end spaces (which a replacement then drops);
	// plain text inside a label is tried as it is, and its spaces stay.
	if (q.regex) {
		const re = new RegExp(q.wholeLabel ? `^(?:${nfc(q.text)})$` : nfc(q.text), flags);
		return nfc(label.trim()).replace(re, nfc(replacement));
	}
	const source = escapeRegExp(nfc(q.wholeLabel ? q.text.trim() : q.text));
	const re = new RegExp(q.wholeLabel ? `^(?:${source})$` : source, flags);
	return nfc(q.wholeLabel ? label.trim() : label).replace(re, () => nfc(replacement));
}

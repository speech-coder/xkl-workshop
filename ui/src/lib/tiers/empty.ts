/**
 * What an empty interval is called. An interval with no label is how a TextGrid says "nothing here": a silence, a
 * pause, a stretch nobody labelled. The schema's `empty_means` says which, per lane (a lane pattern, the first
 * match winning; an overflow lane counts as its base); a lane it does not name says "unlabeled".
 */
import { globToRegExp } from './contain';
import type { LinkRules } from './links';

export const DEFAULT_EMPTY_MEANS = 'unlabeled';

export function emptyWord(rules: Pick<LinkRules, 'bases' | 'empty_means'> | null | undefined, lane: string): string {
	const base = rules?.bases?.[lane] ?? lane;
	for (const m of rules?.empty_means ?? []) {
		const re = globToRegExp(m.lane);
		if (re.test(lane) || re.test(base)) return m.means;
	}
	return DEFAULT_EMPTY_MEANS;
}

/** How an empty interval is written wherever it is named: the word, in brackets, as a label would not be. */
export function emptyName(word: string): string {
	return `(${word})`;
}

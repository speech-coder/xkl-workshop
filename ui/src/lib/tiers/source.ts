/**
 * The Source component's list (design 20, §3.1): the recordings of a source, filtered by a pattern on the name the list shows
 * (the folder and the file name, without the extension). Three modes only: starts with, ends with, contains. Case is ignored and nothing in the pattern is special (no wildcards,
 * no regular expressions): nobody has to learn to write one.
 */
export type MatchMode = 'contains' | 'starts' | 'ends';

export const MATCH_MODES: readonly { mode: MatchMode; label: string }[] = [
	{ mode: 'contains', label: 'Contains' },
	{ mode: 'starts', label: 'Starts with' },
	{ mode: 'ends', label: 'Ends with' }
];

/** The recordings whose file name matches, in the order given. An empty pattern matches all. */
export function filterRecordings<T extends { id: string }>(items: readonly T[], pattern: string, mode: MatchMode): T[] {
	const p = pattern.trim().toLowerCase();
	if (p === '') return [...items];
	return items.filter((item) => {
		const name = item.id.toLowerCase();
		return mode === 'starts' ? name.startsWith(p) : mode === 'ends' ? name.endsWith(p) : name.includes(p);
	});
}

export function noMatchMessage(total: number, pattern: string): string {
	return total === 0 || pattern.trim() === '' ? 'No recordings here.' : 'No match. Change the pattern.';
}

/** A source of recordings, as the API lists it (design 20, §3.1a). The first has the name "". */
export interface SourceInfo {
	name: string;
	path: string;
	missing: boolean;
}

/** The source a recording's reference names: `@name/timit/sa1` is `name`; anything else, `@@…` included, is the first source's (""). */
export function sourceOfRef(ref: string | null): string {
	if (!ref || !ref.startsWith('@') || ref.startsWith('@@')) return '';
	const slash = ref.indexOf('/');
	return slash > 1 ? ref.slice(1, slash) : '';
}

/** How the menu of sources shows one: its base folder, and when the folder is not there, that. */
export function sourceLabel(s: SourceInfo): string {
	return s.missing ? `${s.path} (not there now)` : s.path;
}

/**
 * A name too long for its place, shortened in the middle: its start, an ellipsis and its end, as many characters as `fits` allows.
 * The end gets the larger share, since it is the file name that tells recordings apart and a folder's name is often the same for
 * all of them. `fits` says whether a candidate is narrow enough (it is measured in the page, so it is a function). Text that fits
 * is given back as it is; text with nothing that fits is the bare ellipsis.
 */
export function compactMiddle(text: string, fits: (candidate: string) => boolean): string {
	if (fits(text)) return text;
	const make = (kept: number) => {
		const head = Math.floor(kept / 3);
		return `${text.slice(0, head)}…${text.slice(text.length - (kept - head))}`;
	};
	let lo = 0;
	let hi = text.length - 1; // kept characters: the most that fit
	while (lo < hi) {
		const mid = Math.ceil((lo + hi) / 2);
		if (fits(make(mid))) lo = mid;
		else hi = mid - 1;
	}
	return make(lo);
}

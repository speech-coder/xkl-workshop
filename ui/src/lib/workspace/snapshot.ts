/**
 * The workspace the page keeps (design 15, §5.4): the views it has open, as a snapshot of the last state of the application. Pure
 * functions over plain objects: what is saved is made here from what the views report, and what is read is judged here before the page
 * trusts it (the file is a person's, and may have been edited, or written by another version).
 */
import type { Columns } from '../view/cards';
import { MAX_CARDS } from '../view/cards';

export const FORMAT = 'xkl.workspace/1';
export const DEFAULT_NAME = 'Workspace';

/** One view, as the page reports it and as it is put back. */
export interface CardState {
	/** The recording (the name relative to the corpus folder), or null for a view that shows none. */
	recording: string | null;
	/** The annotation (its file) that was looked at; null for the one the page chooses. */
	level: string | null;
	/** The cursor's sample; null for none yet. */
	cursor: number | null;
	/** The sample at the left edge, and samples per pixel; 0 for the whole recording, which is what a width-independent zoom is. */
	viewStart: number;
	samplesPerPixel: number;
	/** The tracks shown, by name. */
	tracks: string[];
}

export interface Snapshot {
	format: typeof FORMAT;
	name: string;
	columns: string;
	active: number;
	cards: CardState[];
}

export const columnsToText = (c: Columns): string => String(c);
export const columnsFromText = (s: string): Columns => (s === '1' ? 1 : s === '2' ? 2 : s === '3' ? 3 : s === '4' ? 4 : 'auto');

/** What is written: the server's shape (its `level` and `cursor` are left out when there is none). */
export function toWire(name: string, columns: Columns, active: number, cards: CardState[]): Record<string, unknown> {
	return {
		format: FORMAT,
		name,
		columns: columnsToText(columns),
		active: cards.length === 0 ? 0 : Math.min(Math.max(active, 0), cards.length - 1),
		cards: cards.slice(0, MAX_CARDS).map((c) => ({
			recording: c.recording ?? '',
			...(c.level ? { level: c.level } : {}),
			...(c.cursor !== null ? { cursor: Math.round(c.cursor) } : {}),
			view_start: Math.max(0, Math.round(c.viewStart)),
			samples_per_pixel: c.samplesPerPixel > 0 && Number.isFinite(c.samplesPerPixel) ? c.samplesPerPixel : 0,
			tracks: [...c.tracks]
		}))
	};
}

const isObj = (x: unknown): x is Record<string, unknown> => typeof x === 'object' && x !== null && !Array.isArray(x);
const num = (x: unknown, fallback: number): number => (typeof x === 'number' && Number.isFinite(x) ? x : fallback);

/**
 * What was read, or null when it is not a workspace this page can use (a wrong format or no list of views). A view that is not
 * understood is dropped and the rest are kept, and a number that is not one is the default: a workspace that has been through
 * another version must open as far as it can, not refuse.
 */
export function fromWire(x: unknown): Snapshot | null {
	if (!isObj(x) || x.format !== FORMAT || !Array.isArray(x.cards)) return null;
	const cards: CardState[] = [];
	for (const c of x.cards.slice(0, MAX_CARDS)) {
		if (!isObj(c) || typeof c.recording !== 'string') continue;
		cards.push({
			recording: c.recording === '' ? null : c.recording,
			level: typeof c.level === 'string' && c.level !== '' ? c.level : null,
			cursor: typeof c.cursor === 'number' && Number.isFinite(c.cursor) && c.cursor >= 0 ? c.cursor : null,
			viewStart: Math.max(0, num(c.view_start, 0)),
			samplesPerPixel: Math.max(0, num(c.samples_per_pixel, 0)),
			tracks: Array.isArray(c.tracks) ? c.tracks.filter((t): t is string => typeof t === 'string') : []
		});
	}
	const name = typeof x.name === 'string' && x.name.trim() !== '' ? x.name : DEFAULT_NAME;
	const active = Math.min(Math.max(Math.trunc(num(x.active, 0)), 0), Math.max(cards.length - 1, 0));
	return { format: FORMAT, name, columns: typeof x.columns === 'string' ? x.columns : 'auto', active, cards };
}

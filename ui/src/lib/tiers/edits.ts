/**
 * The edits made to annotation labels and boundaries and not yet saved, with undo and redo.
 *
 * Pure: the page keeps one `Edits` value and replaces it. An edit names an interval the way the file counts
 * it (the annotation file it came from, the tier's item number, the interval's number in that tier), which
 * is also what the server's save takes, so nothing here is a position in a list that filtering can shift.
 *
 * A label or a boundary is only an edit while it differs from the file's: typing the original back, or
 * dragging a boundary home, removes it, so the count of unsaved edits is the count of things that really are
 * different. A boundary is named by the interval before it: boundary `k` of a tier is the end of its interval
 * `k` and the start of interval `k + 1`, in seconds, as the file has times.
 */
export interface Ref {
	source: string;
	item: number;
	index: number;
}

export interface LabelEdit extends Ref {
	kind: 'label';
	text: string;
}

export interface BoundEdit extends Ref {
	kind: 'bound';
	/** Where the boundary is now, seconds. `index` is the interval it ends. */
	t: number;
}

export interface PointEdit extends Ref {
	kind: 'point';
	/** Where the landmark is now, seconds. `index` is its number in its point tier. */
	t: number;
}

export type Edit = LabelEdit | BoundEdit | PointEdit;

type Entries = Record<string, Edit>;

export interface Edits {
	/** The current edits, by `labelKey` and `boundKey`. */
	current: Entries;
	undone: Entries[];
	redone: Entries[];
}

export const labelKey = (r: Ref) => `L\u0000${r.source}\u0000${r.item}\u0000${r.index}`;
export const boundKey = (r: Ref) => `B\u0000${r.source}\u0000${r.item}\u0000${r.index}`;

export const pointKey = (r: Ref) => `P\u0000${r.source}\u0000${r.item}\u0000${r.index}`;

export const noEdits = (): Edits => ({ current: {}, undone: [], redone: [] });

/** The label to show: the edited one, or the file's. */
export function labelOf(e: Edits, ref: Ref, original: string): string {
	const x = e.current[labelKey(ref)];
	return x?.kind === 'label' ? x.text : original;
}

export function isEdited(e: Edits, ref: Ref): boolean {
	return labelKey(ref) in e.current;
}

/** Where a boundary is: the moved place, or the file's (`original`, seconds). */
export function boundOf(e: Edits, ref: Ref, original: number): number {
	const x = e.current[boundKey(ref)];
	return x?.kind === 'bound' ? x.t : original;
}

export function isMoved(e: Edits, ref: Ref): boolean {
	return boundKey(ref) in e.current;
}

/** Where a landmark is: the moved place, or the file's (`original`, seconds). */
export function pointOf(e: Edits, ref: Ref, original: number): number {
	const x = e.current[pointKey(ref)];
	return x?.kind === 'point' ? x.t : original;
}

export function isPointMoved(e: Edits, ref: Ref): boolean {
	return pointKey(ref) in e.current;
}

/** Moves a landmark to `t` seconds. Where it already is changes nothing; the file's own place is no edit. */
export function movePoint(e: Edits, ref: Ref, original: number, t: number): Edits {
	if (pointOf(e, ref, original) === t) return e;
	const next = { ...e.current };
	if (t === original) delete next[pointKey(ref)];
	else next[pointKey(ref)] = { kind: 'point', ...ref, t };
	return { current: next, undone: [...e.undone, e.current], redone: [] };
}

/** Sets a label. The same text as now changes nothing (and leaves no step to undo). */
export function setLabel(e: Edits, ref: Ref, original: string, text: string): Edits {
	if (labelOf(e, ref, original) === text) return e;
	const next = { ...e.current };
	if (text === original) delete next[labelKey(ref)];
	else next[labelKey(ref)] = { kind: 'label', ...ref, text };
	return { current: next, undone: [...e.undone, e.current], redone: [] };
}

/** Moves a boundary to `t` seconds. Where it already is changes nothing; the file's own place is no edit. */
export function moveBoundary(e: Edits, ref: Ref, original: number, t: number): Edits {
	if (boundOf(e, ref, original) === t) return e;
	const next = { ...e.current };
	if (t === original) delete next[boundKey(ref)];
	else next[boundKey(ref)] = { kind: 'bound', ...ref, t };
	return { current: next, undone: [...e.undone, e.current], redone: [] };
}

/**
 * Boundaries moved together, as ONE step to undo: a word's end and its last phone's end are one move to the
 * reader. Each is as in moveBoundary; the ones already there change nothing, and if none changes there is no step.
 */
export function moveBoundaries(e: Edits, moves: { ref: Ref; original: number; t: number }[]): Edits {
	const next = { ...e.current };
	let changed = false;
	for (const { ref, original, t } of moves) {
		if (boundOf({ ...e, current: next }, ref, original) === t) continue;
		changed = true;
		if (t === original) delete next[boundKey(ref)];
		else next[boundKey(ref)] = { kind: 'bound', ...ref, t };
	}
	return changed ? { current: next, undone: [...e.undone, e.current], redone: [] } : e;
}

export const canUndo = (e: Edits) => e.undone.length > 0;
export const canRedo = (e: Edits) => e.redone.length > 0;

export function undo(e: Edits): Edits {
	if (!canUndo(e)) return e;
	return { current: e.undone[e.undone.length - 1], undone: e.undone.slice(0, -1), redone: [...e.redone, e.current] };
}

export function redo(e: Edits): Edits {
	if (!canRedo(e)) return e;
	return { current: e.redone[e.redone.length - 1], undone: [...e.undone, e.current], redone: e.redone.slice(0, -1) };
}

export const editCount = (e: Edits) => Object.keys(e.current).length;

/** The annotation files that have edits, in the order they first appear. */
export function sourcesEdited(e: Edits): string[] {
	return [...new Set(Object.values(e.current).map((x) => x.source))];
}

/**
 * The edits without those of one file, which has been saved: they are in the file now, and the steps that made
 * them are no longer steps to undo. The other files' edits and their undo history stay: each earlier state is
 * kept without this file's entries, and a step that then changes nothing is dropped.
 */
export function dropSource(e: Edits, source: string): Edits {
	const without = (m: Record<string, Edit>) => Object.fromEntries(Object.entries(m).filter(([, x]) => x.source !== source));
	const same = (a: Record<string, Edit>, b: Record<string, Edit>) => JSON.stringify(a) === JSON.stringify(b);
	// A history is a list of states; after removing a file's entries, neighbours that now agree are one step.
	const tidy = (states: Record<string, Edit>[], next: Record<string, Edit>) => {
		const out: Record<string, Edit>[] = [];
		for (const st of states.map(without)) {
			if (out.length === 0 || !same(out[out.length - 1], st)) out.push(st);
		}
		// the state next to the present one is no step if it is the present
		if (out.length && same(out[out.length - 1], next)) out.pop();
		return out;
	};
	const current = without(e.current);
	const undone = tidy(e.undone, current);
	const redone = tidy(e.redone, current);
	return { current, undone, redone };
}

/** One change as the server's save takes it: an interval, named as the file counts, and what changes in it. */
export interface SaveEdit {
	item: number;
	index: number;
	text?: string;
	t0_s?: number;
	t1_s?: number;
	/** A landmark's time, seconds: for an item of a point tier, where the others have t0_s and t1_s. */
	t_s?: number;
}

/**
 * What the server's save takes for one file, in file order. A moved boundary is two changes to the same time,
 * the end of the interval it follows and the start of the one after it, because the file holds it twice.
 */
export function editsFor(e: Edits, source: string): SaveEdit[] {
	const byInterval = new Map<string, SaveEdit>();
	const at = (item: number, index: number) => {
		const k = `${item}:${index}`;
		let x = byInterval.get(k);
		if (!x) byInterval.set(k, (x = { item, index }));
		return x;
	};
	for (const x of Object.values(e.current)) {
		if (x.source !== source) continue;
		if (x.kind === 'label') at(x.item, x.index).text = x.text;
		else if (x.kind === 'point') at(x.item, x.index).t_s = x.t;
		else {
			at(x.item, x.index).t1_s = x.t;
			at(x.item, x.index + 1).t0_s = x.t;
		}
	}
	return [...byInterval.values()].sort((a, b) => a.item - b.item || a.index - b.index);
}

/** Whether a file is itself an `_edited` copy, which is saved in place, without asking where. */
export function isEditedCopy(source: string): boolean {
	return /_edited\.[^./]*$/.test(source) || /_edited$/.test(source);
}

/** The file a copy of this one is written to: `a.TextGrid` is copied to `a_edited.TextGrid`. */
export function copyName(source: string): string {
	if (isEditedCopy(source)) return source;
	const dot = source.lastIndexOf('.');
	const slash = source.lastIndexOf('/');
	return dot > slash ? `${source.slice(0, dot)}_edited${source.slice(dot)}` : `${source}_edited`;
}

/**
 * How to save one file, or null when the reader has to be asked. A file that is itself an `_edited` copy is the
 * working copy and is written in place whatever was chosen for the recording (replacing it would leave a `.bak`
 * of a copy); otherwise the choice remembered for the recording, if there is one.
 */
export function saveModeFor(source: string, remembered: 'replace' | 'copy' | null): 'replace' | 'copy' | null {
	return isEditedCopy(source) ? 'copy' : remembered;
}

/** What a label may be: not empty (an empty interval is a gap, and is not drawn), and one line. */
export function labelProblem(text: string): string | null {
	if (text.trim() === '') return 'A label cannot be empty.';
	for (const ch of text) {
		const c = ch.codePointAt(0)!;
		if (c < 0x20 || c === 0x7f || c === 0x85 || c === 0x2028 || c === 0x2029) return 'A label is one line.';
	}
	return null;
}

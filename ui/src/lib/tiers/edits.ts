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

/**
 * An interval or a landmark taken out. `index` is its number in the FILE: numbers are never moved down here, so a
 * ref means the same thing before and after, and only a save (the server) numbers the rest down.
 */
export interface DeleteEdit extends Ref {
	kind: 'delete';
}

/**
 * A landmark added to a point tier. It has no number in the file yet, so `index` is a number of its own, below zero
 * and not used by any other in its tier. Its time and label are in this entry (moving it or naming it changes this
 * entry, not a separate one), and it is saved as an insertion.
 */
export interface InsertEdit extends Ref {
	kind: 'insert';
	t: number;
	text: string;
	/**
	 * Set for an interval cut from another (the file's interval of this number is what it was cut from): `t` is where it
	 * starts, and it runs to where the next interval starts. Not set for a landmark.
	 */
	parent?: number;
}

export type Edit = LabelEdit | BoundEdit | PointEdit | DeleteEdit | InsertEdit;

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
export const insertKey = (r: Ref) => `I\u0000${r.source}\u0000${r.item}\u0000${r.index}`;
/**
 * An interval or a landmark with a number below zero was added or cut and not saved, and is only there while its entry
 * is. Once that is undone, an edit made to it (a move that was begun before, a name) is an edit of nothing and is not made.
 */
const vanished = (e: { current: Entries }, r: Ref) => r.index < 0 && !(insertKey(r) in e.current);
export const deleteKey = (r: Ref) => `D\u0000${r.source}\u0000${r.item}\u0000${r.index}`;

export const noEdits = (): Edits => ({ current: {}, undone: [], redone: [] });

/** The label to show: the edited one, or the file's. */
export function labelOf(e: Edits, ref: Ref, original: string): string {
	const added = e.current[insertKey(ref)];
	if (added?.kind === 'insert') return added.text;
	const x = e.current[labelKey(ref)];
	return x?.kind === 'label' ? x.text : original;
}

export function isEdited(e: Edits, ref: Ref): boolean {
	return labelKey(ref) in e.current || insertKey(ref) in e.current;
}

/** Where a boundary is: the moved place, or the file's (`original`, seconds). */
export function boundOf(e: Edits, ref: Ref, original: number): number {
	// the boundary an interval was cut at is where the interval it made starts
	const cut = e.current[insertKey(ref)];
	if (cut?.kind === 'insert') return cut.t;
	const x = e.current[boundKey(ref)];
	return x?.kind === 'bound' ? x.t : original;
}

export function isMoved(e: Edits, ref: Ref): boolean {
	// a boundary made by cutting an interval is not the file's: it is as unsaved as a moved one
	const cut = e.current[insertKey(ref)];
	return boundKey(ref) in e.current || (cut?.kind === 'insert' && cut.parent !== undefined);
}

/** Where a landmark is: the moved place, or the file's (`original`, seconds). */
export function pointOf(e: Edits, ref: Ref, original: number): number {
	const added = e.current[insertKey(ref)];
	if (added?.kind === 'insert') return added.t;
	const x = e.current[pointKey(ref)];
	return x?.kind === 'point' ? x.t : original;
}

export function isPointMoved(e: Edits, ref: Ref): boolean {
	return pointKey(ref) in e.current;
}

/** Moves a landmark to `t` seconds. Where it already is changes nothing; the file's own place is no edit. */
export function movePoint(e: Edits, ref: Ref, original: number, t: number): Edits {
	if (vanished(e, ref) || pointOf(e, ref, original) === t) return e;
	const next = { ...e.current };
	const added = next[insertKey(ref)];
	if (added?.kind === 'insert') {
		next[insertKey(ref)] = { ...added, t };
		return { current: next, undone: [...e.undone, e.current], redone: [] };
	}
	if (t === original) delete next[pointKey(ref)];
	else next[pointKey(ref)] = { kind: 'point', ...ref, t };
	return { current: next, undone: [...e.undone, e.current], redone: [] };
}

/** Sets a label. The same text as now changes nothing (and leaves no step to undo). */
export function setLabel(e: Edits, ref: Ref, original: string, text: string): Edits {
	if (vanished(e, ref) || labelOf(e, ref, original) === text) return e;
	const next = { ...e.current };
	const added = next[insertKey(ref)];
	if (added?.kind === 'insert') {
		next[insertKey(ref)] = { ...added, text };
		return { current: next, undone: [...e.undone, e.current], redone: [] };
	}
	if (text === original) delete next[labelKey(ref)];
	else next[labelKey(ref)] = { kind: 'label', ...ref, text };
	return { current: next, undone: [...e.undone, e.current], redone: [] };
}

/**
 * Labels set together, as ONE step to undo (a replace in many labels). Each is as in setLabel; those that already
 * read so change nothing, and if none changes there is no step.
 */
export function setLabels(e: Edits, items: { ref: Ref; original: string; text: string }[]): Edits {
	const next = { ...e.current };
	let changed = false;
	for (const { ref, original, text } of items) {
		if (vanished({ current: next }, ref) || labelOf({ ...e, current: next }, ref, original) === text) continue;
		changed = true;
		const added = next[insertKey(ref)];
		if (added?.kind === 'insert') {
			next[insertKey(ref)] = { ...added, text };
			continue;
		}
		if (text === original) delete next[labelKey(ref)];
		else next[labelKey(ref)] = { kind: 'label', ...ref, text };
	}
	return changed ? { current: next, undone: [...e.undone, e.current], redone: [] } : e;
}

/** Moves a boundary to `t` seconds. Where it already is changes nothing; the file's own place is no edit. */
export function moveBoundary(e: Edits, ref: Ref, original: number, t: number): Edits {
	// a boundary below zero is one made by cutting an interval: if the cut is gone (undone) there is nothing to move
	if (vanished(e, ref)) return e;
	if (boundOf(e, ref, original) === t) return e;
	const next = { ...e.current };
	const cut = next[insertKey(ref)];
	if (cut?.kind === 'insert') {
		next[insertKey(ref)] = { ...cut, t };
		return { current: next, undone: [...e.undone, e.current], redone: [] };
	}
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
		if (vanished({ current: next }, ref)) continue; // a cut that is gone has nothing to move
		if (boundOf({ ...e, current: next }, ref, original) === t) continue;
		changed = true;
		const cut = next[insertKey(ref)];
		if (cut?.kind === 'insert') {
			next[insertKey(ref)] = { ...cut, t };
			continue;
		}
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
	/** This interval or landmark is removed (the server numbers the rest down). */
	delete?: boolean;
	/**
	 * Something added. A landmark: `t_s` and `text`, and `index` 0 (it has no number in the file yet). An interval cut
	 * from another: `t0_s`, `t1_s` and `text`, and `index` the interval of the file it goes after.
	 */
	insert?: boolean;
}

/** The intervals of a tier as the file has them, for working out what a deletion leaves. */
export interface FileTier {
	item: number;
	intervals: { t0_s: number; t1_s: number; text: string }[];
}

/**
 * What the server's save takes for one file, in file order. A moved boundary is two changes to the same time,
 * the end of the interval it follows and the start of the one after it, because the file holds it twice.
 *
 * Where intervals are deleted, `tiers` (the file's own, before any edit) says where the ones left now meet: each
 * interval that is left is written with the start and end it has now, wherever that is not the file's own, and each
 * deleted one is written as a deletion (liveIntervals says which, and how they meet).
 */
export function editsFor(e: Edits, source: string, tiers: readonly FileTier[] = []): SaveEdit[] {
	const byInterval = new Map<string, SaveEdit>();
	const at = (item: number, index: number) => {
		const k = `${item}:${index}`;
		let x = byInterval.get(k);
		if (!x) byInterval.set(k, (x = { item, index }));
		return x;
	};
	const added: SaveEdit[] = [];
	const cuts: SaveEdit[] = [];
	const cut = new Set<number>(); // the interval tiers that have a deletion
	for (const x of Object.values(e.current)) {
		if (x.source !== source) continue;
		if (x.kind === 'delete') {
			at(x.item, x.index).delete = true;
			if (tiers.some((t) => t.item === x.item)) cut.add(x.item);
		} else if (x.kind === 'insert' && x.parent !== undefined) {
			// an interval cut from another can only be written with the tier it was cut from: without it the cut would
			// be dropped, and a save would say it had written what it had not
			if (!tiers.some((t) => t.item === x.item)) throw new Error(`cannot write the interval cut in tier ${x.item}: its tier was not given`);
			cut.add(x.item);
		}
	}
	for (const x of Object.values(e.current)) {
		if (x.source !== source) continue;
		if (x.kind === 'label') at(x.item, x.index).text = x.text;
		else if (x.kind === 'point') at(x.item, x.index).t_s = x.t;
		else if (x.kind === 'insert' && x.parent === undefined) added.push({ item: x.item, index: 0, insert: true, t_s: x.t, text: x.text });
		else if (x.kind === 'bound' && !cut.has(x.item)) {
			at(x.item, x.index).t1_s = x.t;
			at(x.item, x.index + 1).t0_s = x.t;
		}
	}
	// A tier with a deletion: every interval left says where it is now, if that is not where the file has it.
	for (const item of cut) {
		const tier = tiers.find((t) => t.item === item)!;
		for (const iv of liveIntervals(e, source, tier)) {
			if (iv.index < 0) {
				// one cut from another: written as a new interval after the one it was cut from
				const made = e.current[insertKey({ source, item, index: iv.index })] as InsertEdit;
				cuts.push({ item, index: parentIn(made.parent!, tier), insert: true, t0_s: iv.t0, t1_s: iv.t1, text: iv.text });
				continue;
			}
			const was = tier.intervals[iv.index - 1];
			if (iv.t0 !== was.t0_s) at(item, iv.index).t0_s = iv.t0;
			if (iv.t1 !== was.t1_s) at(item, iv.index).t1_s = iv.t1;
		}
	}
	for (const x of byInterval.values()) {
		if (x.delete) {
			delete x.text;
			delete x.t_s;
		}
	}
	return [...byInterval.values()]
		.sort((a, b) => a.item - b.item || a.index - b.index)
		.concat(cuts.sort((a, b) => a.item - b.item)) // within a tier they are already in the order of the file
		.concat(added.sort((a, b) => a.item - b.item || a.t_s! - b.t_s!));
}

export function isDeleted(e: Edits, ref: Ref): boolean {
	return e.current[deleteKey(ref)] !== undefined;
}

/** An interval that is still there, where it is now. `index` is its number in the file, or below zero for one cut from another. */
export interface LiveInterval {
	index: number;
	/** The boundary at its start, by the number it goes by (see `intervalAfter`), or null at the start of the tier. */
	startBound: number | null;
	t0: number;
	t1: number;
	text: string;
}

/**
 * The file's interval a cut goes after, kept inside the tier. A cut made against a tier that has since been read again
 * with fewer intervals names one that is not there: it goes after the last, where its time puts it, and is not lost.
 */
function parentIn(parent: number, tier: FileTier): number {
	return Math.min(Math.max(parent, 1), tier.intervals.length);
}

/** An interval of a tier before the deleted ones are taken out: the file's, or one cut from it. */
interface Slot {
	/** The file's number, or a number below zero for one cut from another. */
	index: number;
	/** The boundary at its start, by the number it goes by (the end of interval b), or null at the start of the tier. */
	startBound: number | null;
}

/**
 * The intervals of a tier in order, deleted ones included: each of the file's, and after each the ones cut from it
 * (those entries of `insert` that have a `parent`), in the order of their times.
 */
function slotsOf(e: Edits, source: string, tier: FileTier): Slot[] {
	const cuts: Record<number, { index: number; t: number }[]> = {};
	for (const x of Object.values(e.current)) {
		if (x.kind === 'insert' && x.source === source && x.item === tier.item && x.parent !== undefined) (cuts[parentIn(x.parent, tier)] ??= []).push({ index: x.index, t: x.t });
	}
	const out: Slot[] = [];
	for (let k = 1; k <= tier.intervals.length; k++) {
		out.push({ index: k, startBound: k > 1 ? k - 1 : null });
		for (const c of (cuts[k] ?? []).sort((a, b) => a.t - b.t)) out.push({ index: c.index, startBound: c.index });
	}
	return out;
}

/**
 * The intervals of a tier that are left, in order, as they are now: the label as edited, each boundary where it was
 * moved to, the ones cut from another among them. A deleted interval is absorbed by the one before it, which then
 * runs to where the deleted one ended; if it is the first (or the first several), the next one that is left starts
 * at the tier's start. So the boundary between two that are left is the one at the start of the second, and a
 * boundary whose interval after it is deleted, or that has no interval left before it, is gone.
 */
export function liveIntervals(e: Edits, source: string, tier: FileTier): LiveInterval[] {
	const n = tier.intervals.length;
	const ref = (index: number): Ref => ({ source, item: tier.item, index });
	const left = slotsOf(e, source, tier).filter((s) => !isDeleted(e, ref(s.index)));
	// where the boundary at the start of a slot is now, seconds
	const at = (s: Slot) => (s.startBound === null ? tier.intervals[0].t0_s : boundOf(e, ref(s.startBound), s.startBound > 0 ? tier.intervals[s.startBound - 1].t1_s : 0));
	return left.map((s, j) => ({
		index: s.index,
		startBound: j === 0 ? null : s.startBound,
		t0: j === 0 ? tier.intervals[0].t0_s : at(s),
		t1: j === left.length - 1 ? tier.intervals[n - 1].t1_s : at(left[j + 1]),
		text: s.index > 0 ? labelOf(e, ref(s.index), tier.intervals[s.index - 1].text) : labelOf(e, ref(s.index), '')
	}));
}

/** The number of the interval that starts at boundary `b`: the one after it in the file, or the one cut there. */
export const intervalAfter = (b: number) => (b > 0 ? b + 1 : b);

/** The boundaries of a tier that are left: those between two intervals that are left (see liveIntervals), by their numbers. */
export function liveBoundaries(e: Edits, source: string, tier: FileTier): number[] {
	const ref = (index: number): Ref => ({ source, item: tier.item, index });
	return slotsOf(e, source, tier)
		.filter((s) => !isDeleted(e, ref(s.index)))
		.slice(1)
		.map((s) => s.startBound as number);
}

/** Whether an interval can be deleted: it is there, and is not the only one the tier has left. */
export function canDeleteInterval(e: Edits, source: string, tier: FileTier, index: number): boolean {
	const left = liveIntervals(e, source, tier);
	return left.length > 1 && left.some((iv) => iv.index === index);
}

/**
 * The shortest part a cut may leave, in seconds: one sample. A part of exactly one sample has a length of 1/rate in
 * the numbers but a hair under it in floating point, so a hair is allowed for.
 */
export const minPieceSeconds = (sampleRate: number) => (1 - 1e-6) / sampleRate;

/**
 * Where an interval may be cut: strictly inside one that is there (a labelled one or not), and not so near either end
 * that a piece would be shorter than `minSeconds`. Returns why not, or null.
 */
export function splitProblem(e: Edits, source: string, tier: FileTier, t: number, minSeconds = 0): string | null {
	if (!Number.isFinite(t)) return 'That is not a time.';
	const live = liveIntervals(e, source, tier);
	const at = live.find((iv) => t >= iv.t0 && t < iv.t1);
	if (!at) return 'That is outside the recording.';
	if (t - at.t0 < Math.max(minSeconds, 1e-9) || at.t1 - t < Math.max(minSeconds, 1e-9)) {
		return t === at.t0 ? 'There is a boundary here already.' : 'That is too near a boundary: a piece would be too short.';
	}
	return null;
}

/**
 * Cuts the interval that holds time `t` in two there, as ONE step to undo. The first part keeps the interval's label;
 * the second is new and has none (an unlabeled stretch, to be named). In the file it goes after the interval that
 * held `t` (or the one that was cut from), so the order of the file and of the times agree. Returns null when `t` is
 * not a place an interval may be cut (see splitProblem).
 */
export function splitInterval(e: Edits, source: string, tier: FileTier, t: number, minSeconds = 0): { edits: Edits; ref: Ref } | null {
	if (splitProblem(e, source, tier, t, minSeconds) !== null) return null;
	const ref = (index: number): Ref => ({ source, item: tier.item, index });
	// It goes after the interval that holds `t` (or after the one that interval was itself cut from), which is where
	// its time puts it, even when that interval runs over ones that have been deleted.
	const holder = liveIntervals(e, source, tier).find((iv) => t >= iv.t0 && t < iv.t1)!;
	const parent = holder.index > 0 ? holder.index : (e.current[insertKey(ref(holder.index))] as InsertEdit).parent!;
	const made = ref(nextInsertIndex(e, source, tier.item));
	return { edits: { current: { ...e.current, [insertKey(made)]: { kind: 'insert', ...made, t, text: '', parent } }, undone: [...e.undone, e.current], redone: [] }, ref: made };
}

/**
 * Deletes an interval, as ONE step to undo: it goes, and so do the edits that no longer mean anything (its label,
 * and the moves of the boundaries that go with it). A deleted or missing interval, or the last one left, changes
 * nothing.
 */
export function deleteInterval(e: Edits, source: string, tier: FileTier, index: number): Edits {
	if (!canDeleteInterval(e, source, tier, index)) return e;
	const ref: Ref = { source, item: tier.item, index };
	if (index < 0) {
		// one that was cut from another and never saved is simply not cut: the interval before it runs on
		const next = { ...e.current };
		delete next[insertKey(ref)];
		return { current: next, undone: [...e.undone, e.current], redone: [] };
	}
	const next: Entries = { ...e.current, [deleteKey(ref)]: { kind: 'delete', ...ref } };
	delete next[labelKey(ref)];
	const stays = new Set(liveBoundaries({ ...e, current: next }, source, tier));
	for (let k = 1; k < tier.intervals.length; k++) {
		if (!stays.has(k)) delete next[boundKey({ source, item: tier.item, index: k })];
	}
	return { current: next, undone: [...e.undone, e.current], redone: [] };
}

/** The number a landmark added to this tier gets: below zero, and not one it already has. */
export function nextInsertIndex(e: Edits, source: string, item: number): number {
	let lowest = 0;
	for (const x of Object.values(e.current)) if (x.kind === 'insert' && x.source === source && x.item === item) lowest = Math.min(lowest, x.index);
	return lowest - 1;
}

/** Adds a landmark at `t` seconds with a label, as one step to undo. `ref.index` is from nextInsertIndex. */
export function insertPoint(e: Edits, ref: Ref, t: number, text: string): Edits {
	return { current: { ...e.current, [insertKey(ref)]: { kind: 'insert', ...ref, t, text } }, undone: [...e.undone, e.current], redone: [] };
}

/** Landmarks in the order of their times: a tier's kept ones and those added, which are put among them where they go. */
export function inTimeOrder<T extends { t_s: number }>(points: T[]): T[] {
	return [...points].sort((a, b) => a.t_s - b.t_s);
}

/** The landmarks added to a tier and not yet saved, in no order. */
export function insertedPoints(e: Edits, source: string, item: number): { index: number; t: number; text: string }[] {
	const out: { index: number; t: number; text: string }[] = [];
	for (const x of Object.values(e.current)) if (x.kind === 'insert' && x.source === source && x.item === item) out.push({ index: x.index, t: x.t, text: x.text });
	return out;
}

/**
 * Names a landmark that has just been added: if adding it was the last step, the name is part of that step (one
 * Undo takes back the landmark and its name); otherwise it is an ordinary edit of the label.
 */
export function nameInserted(e: Edits, ref: Ref, text: string): Edits {
	const added = e.current[insertKey(ref)];
	if (added?.kind !== 'insert') return e;
	if (added.text === text) return e;
	const last = e.undone[e.undone.length - 1];
	if (last && !(insertKey(ref) in last)) return { current: { ...e.current, [insertKey(ref)]: { ...added, text } }, undone: e.undone, redone: [] };
	return setLabel(e, ref, added.text, text);
}

/** Takes back a landmark that has just been added (the label was cancelled): that step is undone and not redoable. */
export function cancelInserted(e: Edits, ref: Ref): Edits {
	if (!(insertKey(ref) in e.current)) return e;
	const last = e.undone[e.undone.length - 1];
	if (last && !(insertKey(ref) in last)) return { current: last, undone: e.undone.slice(0, -1), redone: [] };
	return deletePoint(e, ref);
}

/**
 * Whatever `change` does to the edits, as ONE step to undo: the state before it is the one step back, however many
 * edits it made. Nothing changed is no step.
 */
export function inOneStep(e: Edits, change: (e: Edits) => Edits): Edits {
	const after = change(e);
	if (after === e || JSON.stringify(after.current) === JSON.stringify(e.current)) return e;
	return { current: after.current, undone: [...e.undone, e.current], redone: [] };
}

/** Deletes a landmark, as one step to undo, with its label and move. A deleted one changes nothing. */
export function deletePoint(e: Edits, ref: Ref): Edits {
	if (vanished(e, ref) || isDeleted(e, ref)) return e;
	if (insertKey(ref) in e.current) {
		// one that was added and not saved is simply not added
		const next = { ...e.current };
		delete next[insertKey(ref)];
		return { current: next, undone: [...e.undone, e.current], redone: [] };
	}
	const next: Entries = { ...e.current, [deleteKey(ref)]: { kind: 'delete', ...ref } };
	delete next[labelKey(ref)];
	delete next[pointKey(ref)];
	return { current: next, undone: [...e.undone, e.current], redone: [] };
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

/**
 * What an interval's label may be: one line, and it may be empty, which is how the file says a stretch is unlabeled
 * (a silence, a pause). A landmark's label may not be (`labelProblem`): an unlabelled landmark is nothing.
 */
export function intervalLabelProblem(text: string): string | null {
	return text.trim() === '' ? null : labelProblem(text);
}

/** What a landmark's label, or a replacement, may be: not empty, and one line (an interval's may be empty: `intervalLabelProblem`). */
export function labelProblem(text: string): string | null {
	if (text.trim() === '') return 'A label cannot be empty.';
	for (const ch of text) {
		const c = ch.codePointAt(0)!;
		if (c < 0x20 || c === 0x7f || c === 0x85 || c === 0x2028 || c === 0x2029) return 'A label is one line.';
	}
	return null;
}

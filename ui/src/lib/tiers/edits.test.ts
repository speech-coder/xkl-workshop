import { describe, it, expect } from 'vitest';
import {
	noEdits,
	setLabel,
	undo,
	redo,
	canUndo,
	canRedo,
	labelOf,
	isEdited,
	editCount,
	editsFor,
	sourcesEdited,
	isEditedCopy,
	dropSource,
	saveModeFor,
	copyName,
	moveBoundary,
	moveBoundaries,
	movePoint,
	pointOf,
	isPointMoved,
	boundOf,
	isMoved,
	boundKey,
	labelProblem,
	intervalLabelProblem,
	setLabels,
	deleteInterval,
	deletePoint,
	isDeleted,
	liveIntervals,
	liveBoundaries,
	canDeleteInterval,
	insertPoint,
	nextInsertIndex,
	insertedPoints,
	nameInserted,
	cancelInserted,
	insertKey,
	splitInterval,
	splitProblem,
	intervalAfter,
	minPieceSeconds,
	inTimeOrder,
	type FileTier,
	type Ref
} from './edits';

const a: Ref = { source: 'a_LEXI.TextGrid', item: 1, index: 2 };
const b: Ref = { source: 'a_LEXI.TextGrid', item: 3, index: 1 };

describe('label edits', () => {
	it('shows the edited label and keeps the file’s for everything else', () => {
		const e = setLabel(noEdits(), a, 'hello', 'hullo');
		expect(labelOf(e, a, 'hello')).toBe('hullo');
		expect(labelOf(e, b, 'w')).toBe('w');
		expect(isEdited(e, a)).toBe(true);
		expect(isEdited(e, b)).toBe(false);
		expect(editCount(e)).toBe(1);
	});

	it('typing the original back is no edit, and the same text leaves nothing to undo', () => {
		let e = setLabel(noEdits(), a, 'hello', 'hullo');
		e = setLabel(e, a, 'hello', 'hello');
		expect(editCount(e)).toBe(0);
		expect(canUndo(e)).toBe(true); // the step back to "hullo" is a real step
		const same = setLabel(noEdits(), a, 'hello', 'hello');
		expect(canUndo(same)).toBe(false);
		expect(same).toEqual(noEdits());
		const twice = setLabel(setLabel(noEdits(), a, 'hello', 'hullo'), a, 'hello', 'hullo');
		expect(twice.undone.length).toBe(1);
	});

	it('undoes and redoes step by step, and a new edit drops what could be redone', () => {
		let e = setLabel(noEdits(), a, 'hello', 'one');
		e = setLabel(e, b, 'w', 'two');
		e = setLabel(e, a, 'hello', 'three');
		expect(labelOf(e, a, 'hello')).toBe('three');
		e = undo(e);
		expect(labelOf(e, a, 'hello')).toBe('one');
		e = undo(e);
		expect(labelOf(e, b, 'w')).toBe('w');
		e = redo(e);
		expect(labelOf(e, b, 'w')).toBe('two');
		expect(canRedo(e)).toBe(true);
		e = setLabel(e, a, 'hello', 'four');
		expect(canRedo(e)).toBe(false);
		e = undo(undo(undo(e)));
		expect(editCount(e)).toBe(0);
		expect(undo(e)).toBe(e);
		expect(redo(noEdits())).toEqual(noEdits());
	});

	it('does not change the edits it was given', () => {
		const e = setLabel(noEdits(), a, 'hello', 'one');
		const snapshot = JSON.stringify(e);
		setLabel(e, b, 'w', 'x');
		undo(e);
		expect(JSON.stringify(e)).toBe(snapshot);
	});

	it('gives the server one file’s edits in file order', () => {
		let e = setLabel(noEdits(), b, 'w', 'two');
		e = setLabel(e, a, 'hello', 'one');
		e = setLabel(e, { source: 'other.TextGrid', item: 1, index: 1 }, 'x', 'y');
		expect(editsFor(e, 'a_LEXI.TextGrid')).toEqual([
			{ item: 1, index: 2, text: 'one' },
			{ item: 3, index: 1, text: 'two' }
		]);
		expect(sourcesEdited(e)).toEqual(['a_LEXI.TextGrid', 'other.TextGrid']);
	});

	it('forgets the edits of a file once it is saved, and keeps the other files edits and their history', () => {
		const other: Ref = { source: 'other.TextGrid', item: 1, index: 1 };
		let e = setLabel(noEdits(), a, 'hello', 'one'); // file A
		e = setLabel(e, other, 'x', 'y'); // file B
		e = setLabel(e, a, 'hello', 'two'); // file A again
		const d = dropSource(e, 'a_LEXI.TextGrid');
		expect(sourcesEdited(d)).toEqual(['other.TextGrid']);
		// B's edit can still be undone, and A's steps are not steps any more
		expect(canUndo(d)).toBe(true);
		const u = undo(d);
		expect(editCount(u)).toBe(0);
		expect(canUndo(u)).toBe(false);
		// ...and put back
		expect(sourcesEdited(redo(u))).toEqual(['other.TextGrid']);
		expect(canRedo(d)).toBe(false);
		// only A edited: nothing left to undo
		const only = dropSource(setLabel(noEdits(), a, 'hello', 'one'), 'a_LEXI.TextGrid');
		expect(canUndo(only)).toBe(false);
		expect(dropSource(noEdits(), 'x')).toEqual(noEdits());
	});

	it('keeps redo steps of the other files when a file is saved after an undo', () => {
		const other: Ref = { source: 'other.TextGrid', item: 1, index: 1 };
		let e = setLabel(noEdits(), other, 'x', 'y');
		e = setLabel(e, a, 'hello', 'one');
		e = undo(e); // A's edit undone; B's remains; redo would bring A back
		const d = dropSource(e, 'a_LEXI.TextGrid');
		expect(sourcesEdited(d)).toEqual(['other.TextGrid']);
		expect(canRedo(d)).toBe(false); // the redo was a step of A's alone
		expect(canUndo(d)).toBe(true);
	});

	it('a moved boundary is two changes to one time, merged with a label of the same interval', () => {
		let e = moveBoundary(noEdits(), a, 1.25, 1.3); // boundary 2 of item 1: end of interval 2, start of 3
		e = setLabel(e, a, 'hello', 'hullo');
		expect(editsFor(e, 'a_LEXI.TextGrid')).toEqual([
			{ item: 1, index: 2, text: 'hullo', t1_s: 1.3 },
			{ item: 1, index: 3, t0_s: 1.3 }
		]);
		// a boundary next to another one's interval merges into that interval
		e = moveBoundary(e, { ...a, index: 3 }, 2, 1.9);
		expect(editsFor(e, 'a_LEXI.TextGrid')).toEqual([
			{ item: 1, index: 2, text: 'hullo', t1_s: 1.3 },
			{ item: 1, index: 3, t0_s: 1.3, t1_s: 1.9 },
			{ item: 1, index: 4, t0_s: 1.9 }
		]);
	});

	it('moves a boundary, takes it back, and counts it only while it is away from the file', () => {
		let e = moveBoundary(noEdits(), a, 1.25, 1.3);
		expect(boundOf(e, a, 1.25)).toBe(1.3);
		expect(isMoved(e, a)).toBe(true);
		expect(isMoved(e, b)).toBe(false);
		expect(editCount(e)).toBe(1);
		expect(moveBoundary(e, a, 1.25, 1.3)).toBe(e); // nothing changed, no step
		e = moveBoundary(e, a, 1.25, 1.25); // dragged home
		expect(editCount(e)).toBe(0);
		expect(boundOf(e, a, 1.25)).toBe(1.25);
		expect(undo(e).current).not.toEqual(e.current);
		expect(boundOf(undo(e), a, 1.25)).toBe(1.3);
	});

	it('a label and a boundary of the same number are different edits', () => {
		let e = setLabel(noEdits(), a, 'hello', 'one');
		e = moveBoundary(e, a, 1.25, 1.3);
		expect(editCount(e)).toBe(2);
		expect(labelOf(e, a, 'hello')).toBe('one');
		expect(boundOf(e, a, 1.25)).toBe(1.3);
		expect(boundOf(undo(e), a, 1.25)).toBe(1.25);
		expect(labelOf(undo(e), a, 'hello')).toBe('one');
	});

	it('saving a file drops its moved boundaries too, and keeps the others', () => {
		const other: Ref = { source: 'other.TextGrid', item: 1, index: 1 };
		let e = moveBoundary(noEdits(), a, 1.25, 1.3);
		e = moveBoundary(e, other, 1, 1.1);
		const d = dropSource(e, 'a_LEXI.TextGrid');
		expect(sourcesEdited(d)).toEqual(['other.TextGrid']);
		expect(boundOf(d, a, 1.25)).toBe(1.25);
		expect(boundOf(d, other, 1)).toBe(1.1);
	});

	it('knows an _edited copy from its source', () => {
		expect(isEditedCopy('a_LEXI_edited.TextGrid')).toBe(true);
		expect(isEditedCopy('sub/a_edited.TextGrid')).toBe(true);
		expect(isEditedCopy('a_LEXI.TextGrid')).toBe(false);
		expect(isEditedCopy('a_edited_v2.TextGrid')).toBe(false);
	});

	it('names the copy as the server does, beside the file', () => {
		expect(copyName('a_LEXI.TextGrid')).toBe('a_LEXI_edited.TextGrid');
		expect(copyName('sub.dir/a.TextGrid')).toBe('sub.dir/a_edited.TextGrid');
		expect(copyName('sub.dir/noext')).toBe('sub.dir/noext_edited');
		expect(copyName('a_edited.TextGrid')).toBe('a_edited.TextGrid');
	});

	it('saves a working copy in place whatever was remembered, and asks when nothing was', () => {
		expect(saveModeFor('a_edited.TextGrid', 'replace')).toBe('copy');
		expect(saveModeFor('a_edited.TextGrid', null)).toBe('copy');
		expect(saveModeFor('a.TextGrid', 'replace')).toBe('replace');
		expect(saveModeFor('a.TextGrid', 'copy')).toBe('copy');
		expect(saveModeFor('a.TextGrid', null)).toBeNull();
	});

	it('refuses an empty label and a label of more than one line', () => {
		expect(labelProblem('')).not.toBeNull();
		expect(labelProblem('   ')).not.toBeNull();
		expect(labelProblem('a\nb')).not.toBeNull();
		expect(labelProblem('a\u2028b')).not.toBeNull();
		expect(labelProblem('ʃ ɛ "x"')).toBeNull();
	});
});

describe('boundaries moved together', () => {
	const moves = [
		{ ref: a, original: 1.25, t: 1.3 },
		{ ref: b, original: 1.251, t: 1.3 }
	];
	it('are one step: one undo puts both back, one redo moves both', () => {
		const e = moveBoundaries(noEdits(), moves);
		expect(boundOf(e, a, 1.25)).toBe(1.3);
		expect(boundOf(e, b, 1.251)).toBe(1.3);
		const u = undo(e);
		expect(editCount(u)).toBe(0);
		expect(canUndo(u)).toBe(false);
		expect(editCount(redo(u))).toBe(2);
	});
	it('put back on the file\'s own places leave no edit', () => {
		const e = moveBoundaries(noEdits(), moves);
		const back = moveBoundaries(e, [
			{ ref: a, original: 1.25, t: 1.25 },
			{ ref: b, original: 1.251, t: 1.251 }
		]);
		expect(editCount(back)).toBe(0);
		expect(undo(back).current).toEqual(e.current); // that was one more step, undone in one
	});
	it('move one that has moved before, and leave one that is already there', () => {
		const e = moveBoundary(noEdits(), a, 1.25, 1.3);
		const f = moveBoundaries(e, moves);
		expect(f.undone.length).toBe(2); // the first move, then this one
		expect(boundOf(f, b, 1.251)).toBe(1.3);
	});
	it('are no step when nothing changes', () => {
		const e = moveBoundaries(noEdits(), moves);
		expect(moveBoundaries(e, moves)).toBe(e);
		const same = moveBoundaries(noEdits(), [{ ref: a, original: 1.25, t: 1.25 }]);
		expect(canUndo(same)).toBe(false);
	});
});

describe('landmarks', () => {
	const lm: Ref = { source: 'a_LEXI.TextGrid', item: 4, index: 7 };
	it('a moved landmark is one change to one time, with its label if that was edited too', () => {
		let e = movePoint(noEdits(), lm, 1.25, 1.3);
		expect(pointOf(e, lm, 1.25)).toBe(1.3);
		expect(isPointMoved(e, lm)).toBe(true);
		e = setLabel(e, lm, 'V', 'G');
		expect(editsFor(e, 'a_LEXI.TextGrid')).toEqual([{ item: 4, index: 7, text: 'G', t_s: 1.3 }]);
		expect(editCount(e)).toBe(2);
	});
	it('put back on the file\'s own time it is no edit, and each move is a step to undo', () => {
		const e = movePoint(noEdits(), lm, 1.25, 1.3);
		const back = movePoint(e, lm, 1.25, 1.25);
		expect(editCount(back)).toBe(0);
		expect(canUndo(back)).toBe(true);
		expect(editCount(undo(back))).toBe(1);
		expect(editCount(undo(e))).toBe(0);
		expect(movePoint(e, lm, 1.25, 1.3)).toBe(e);
	});
	it('does not touch a boundary of an interval tier with the same numbers', () => {
		const e = movePoint(noEdits(), lm, 1.25, 1.3);
		expect(isMoved(e, lm)).toBe(false);
		expect(boundOf(e, lm, 9)).toBe(9);
	});
	it('is dropped with its file when that is saved', () => {
		const e = movePoint(noEdits(), lm, 1.25, 1.3);
		expect(editCount(dropSource(e, 'a_LEXI.TextGrid'))).toBe(0);
		expect(editCount(dropSource(e, 'other.TextGrid'))).toBe(1);
	});
});

describe('labels set together', () => {
	const c: Ref = { source: 'a_LEXI.TextGrid', item: 1, index: 3 };

	it('are one step to undo and redo, and all are edits', () => {
		const e = setLabels(noEdits(), [
			{ ref: a, original: 'x', text: 'X' },
			{ ref: c, original: 'y', text: 'Y' }
		]);
		expect(labelOf(e, a, 'x')).toBe('X');
		expect(labelOf(e, c, 'y')).toBe('Y');
		expect(editCount(e)).toBe(2);
		const u = undo(e);
		expect(labelOf(u, a, 'x')).toBe('x');
		expect(labelOf(u, c, 'y')).toBe('y');
		expect(canUndo(u)).toBe(false);
		const r = redo(u);
		expect(labelOf(r, a, 'x')).toBe('X');
		expect(labelOf(r, c, 'y')).toBe('Y');
	});

	it('leave no step when nothing changes, and skip the ones that read so already', () => {
		const same = setLabels(noEdits(), [{ ref: a, original: 'x', text: 'x' }]);
		expect(canUndo(same)).toBe(false);
		const once = setLabel(noEdits(), a, 'x', 'X');
		const e = setLabels(once, [
			{ ref: a, original: 'x', text: 'X' },
			{ ref: c, original: 'y', text: 'Y' }
		]);
		expect(editCount(e)).toBe(2);
		expect(undo(e).current).toEqual(once.current);
		expect(setLabels(once, [{ ref: a, original: 'x', text: 'X' }])).toBe(once);
	});

	it('a label put back to the file\'s own is no edit', () => {
		const e = setLabels(setLabel(noEdits(), a, 'x', 'X'), [{ ref: a, original: 'x', text: 'x' }]);
		expect(editCount(e)).toBe(0);
	});

	it('clears what could be redone, as any edit does', () => {
		const e = setLabel(noEdits(), a, 'x', 'X');
		const u = undo(e);
		expect(canRedo(u)).toBe(true);
		expect(canRedo(setLabels(u, [{ ref: c, original: 'y', text: 'Y' }]))).toBe(false);
	});
});

describe('deleting intervals and landmarks', () => {
	const src = 'a_LEXI.TextGrid';
	const tier: FileTier = {
		item: 1,
		intervals: [
			{ t0_s: 0, t1_s: 1, text: 'a' },
			{ t0_s: 1, t1_s: 2, text: 'b' },
			{ t0_s: 2, t1_s: 3, text: 'c' },
			{ t0_s: 3, t1_s: 4, text: 'd' }
		]
	};
	const r = (index: number, item = 1): Ref => ({ source: src, item, index });
	const del = (e: ReturnType<typeof noEdits>, index: number) => deleteInterval(e, src, tier, index);
	const live = (e: ReturnType<typeof noEdits>) => liveIntervals(e, src, tier).map((iv) => [iv.index, iv.t0, iv.t1, iv.text]);
	const wire = (e: ReturnType<typeof noEdits>) => editsFor(e, src, [tier]);

	it('an interval deleted is absorbed by the one before it, which runs to where it ended', () => {
		const e = del(noEdits(), 2);
		expect(live(e)).toEqual([[1, 0, 2, 'a'], [3, 2, 3, 'c'], [4, 3, 4, 'd']]);
		expect(liveBoundaries(e, src, tier)).toEqual([2, 3]);
		expect(wire(e)).toEqual([{ item: 1, index: 1, t1_s: 2 }, { item: 1, index: 2, delete: true }]);
	});

	it('the first is absorbed by the next, which starts at the tier\'s start', () => {
		const e = del(noEdits(), 1);
		expect(live(e)).toEqual([[2, 0, 2, 'b'], [3, 2, 3, 'c'], [4, 3, 4, 'd']]);
		expect(liveBoundaries(e, src, tier)).toEqual([2, 3]);
		expect(wire(e)).toEqual([{ item: 1, index: 1, delete: true }, { item: 1, index: 2, t0_s: 0 }]);
	});

	it('the last: the one before it runs to the tier\'s end', () => {
		const e = del(noEdits(), 4);
		expect(live(e)).toEqual([[1, 0, 1, 'a'], [2, 1, 2, 'b'], [3, 2, 4, 'c']]);
		expect(wire(e)).toEqual([{ item: 1, index: 3, t1_s: 4 }, { item: 1, index: 4, delete: true }]);
	});

	it('a run is absorbed whole, from either end', () => {
		const mid = del(del(noEdits(), 2), 3);
		expect(live(mid)).toEqual([[1, 0, 3, 'a'], [4, 3, 4, 'd']]);
		expect(wire(mid)).toEqual([{ item: 1, index: 1, t1_s: 3 }, { item: 1, index: 2, delete: true }, { item: 1, index: 3, delete: true }]);
		const lead = del(del(noEdits(), 1), 2);
		expect(live(lead)).toEqual([[3, 0, 3, 'c'], [4, 3, 4, 'd']]);
		expect(wire(lead)).toEqual([{ item: 1, index: 1, delete: true }, { item: 1, index: 2, delete: true }, { item: 1, index: 3, t0_s: 0 }]);
		const tail = del(del(noEdits(), 4), 3);
		expect(live(tail)).toEqual([[1, 0, 1, 'a'], [2, 1, 4, 'b']]);
	});

	it('the order of the deletions does not matter', () => {
		expect(live(del(del(noEdits(), 3), 2))).toEqual(live(del(del(noEdits(), 2), 3)));
		expect(wire(del(del(noEdits(), 3), 2))).toEqual(wire(del(del(noEdits(), 2), 3)));
	});

	it('the boundary where they now meet can be moved, and is written on both sides', () => {
		const moved = moveBoundary(noEdits(), r(2), 3 - 1, 2.5); // boundary 2: the end of interval 2, the start of 3
		const e = del(moved, 2);
		expect(live(e)).toEqual([[1, 0, 2.5, 'a'], [3, 2.5, 3, 'c'], [4, 3, 4, 'd']]);
		expect(wire(e)).toEqual([{ item: 1, index: 1, t1_s: 2.5 }, { item: 1, index: 2, delete: true }, { item: 1, index: 3, t0_s: 2.5 }]);
		// the same when the move comes after the deletion
		expect(wire(moveBoundary(del(noEdits(), 2), r(2), 2, 2.5))).toEqual(wire(e));
	});

	it('the moves of boundaries that go are dropped with it, the others stay', () => {
		const e = moveBoundary(moveBoundary(noEdits(), r(1), 1, 1.2), r(3), 3, 3.4);
		const d = del(e, 2); // boundary 1 (before 2) goes; boundary 2 stays; boundary 3 stays
		expect(Object.keys(d.current).filter((k) => k.startsWith('B'))).toEqual([boundKey(r(3))]);
		expect(isMoved(d, r(1))).toBe(false);
		expect(live(d)).toEqual([[1, 0, 2, 'a'], [3, 2, 3.4, 'c'], [4, 3.4, 4, 'd']]);
		// deleting the first drops boundary 1 as well
		const f = del(moveBoundary(noEdits(), r(1), 1, 1.2), 1);
		expect(editCount(f)).toBe(1);
	});

	it('what is done to a boundary or an interval that has gone is ignored, not written', () => {
		const d = del(noEdits(), 2); // boundary 1 is gone with it
		const moved = moveBoundary(d, r(1), 1, 1.4);
		expect(live(moved)).toEqual(live(d));
		expect(wire(moved)).toEqual(wire(d));
		const named = setLabel(d, r(2), 'b', 'B');
		expect(wire(named)).toEqual(wire(d));
		expect(live(named)).toEqual(live(d));
	});

	it('is one step to undo and redo, which brings the interval, its label and its boundaries back', () => {
		const e = setLabel(moveBoundary(noEdits(), r(1), 1, 1.2), r(2), 'b', 'B');
		const d = del(e, 2);
		expect(editCount(d)).toBe(1);
		const u = undo(d);
		expect(u.current).toEqual(e.current);
		expect(live(u).map((x) => x[3])).toEqual(['a', 'B', 'c', 'd']);
		expect(live(redo(u))).toEqual(live(d));
		expect(canUndo(undo(u))).toBe(true);
	});

	it('changes nothing for one that is deleted, one that is not there, or the last one left', () => {
		const d = del(noEdits(), 2);
		expect(del(d, 2)).toBe(d);
		expect(del(noEdits(), 9)).toEqual(noEdits());
		expect(canDeleteInterval(noEdits(), src, tier, 0)).toBe(false);
		const three = del(del(del(noEdits(), 1), 2), 3);
		expect(live(three)).toEqual([[4, 0, 4, 'd']]);
		expect(del(three, 4)).toBe(three);
		expect(canDeleteInterval(three, src, tier, 4)).toBe(false);
		expect(canDeleteInterval(noEdits(), src, tier, 2)).toBe(true);
	});

	it('an edited label of a deleted interval is no edit; a label of one left still is', () => {
		const e = del(setLabel(noEdits(), r(2), 'b', 'B'), 2);
		expect(editCount(e)).toBe(1);
		expect(isEdited(e, r(2))).toBe(false);
		expect(wire(setLabel(del(noEdits(), 2), r(3), 'c', 'C'))).toContainEqual({ item: 1, index: 3, text: 'C' });
	});

	it('counts as an unsaved edit of its file, and leaves with the file', () => {
		const e = del(noEdits(), 2);
		expect(sourcesEdited(e)).toEqual([src]);
		expect(editCount(dropSource(e, src))).toBe(0);
		expect(editsFor(e, 'other.TextGrid', [tier])).toEqual([]);
	});

	it('a tier with nothing deleted is written as it always was, with or without the tiers', () => {
		const e = moveBoundary(setLabel(noEdits(), r(1), 'a', 'A'), r(2), 2, 2.5);
		const plain = editsFor(e, src);
		expect(plain).toEqual([
			{ item: 1, index: 1, text: 'A' },
			{ item: 1, index: 2, t1_s: 2.5 },
			{ item: 1, index: 3, t0_s: 2.5 }
		]);
		expect(editsFor(e, src, [tier])).toEqual(plain);
	});

	it('matches what the server takes (the example of its test, with the same times)', () => {
		const grid: FileTier = { item: 1, intervals: [{ t0_s: 0, t1_s: 0.5000000000000001, text: '' }, { t0_s: 0.5, t1_s: 1.25, text: 'hello' }, { t0_s: 1.25, t1_s: 2, text: 'world' }] };
		const e = deleteInterval(noEdits(), src, grid, 2);
		// the boundary is the file's 0.5000000000000001 before interval 2 and goes; interval 1 runs to 1.25
		expect(JSON.parse(JSON.stringify(editsFor(e, src, [grid])))).toEqual([{ item: 1, index: 1, t1_s: 1.25 }, { item: 1, index: 2, delete: true }]);
	});

	it('a landmark: deleted with its label and its move, one step', () => {
		const p = r(2, 3);
		const e = deletePoint(setLabel(movePoint(noEdits(), p, 1, 1.1), p, 'V', 'W'), p);
		expect(isDeleted(e, p)).toBe(true);
		expect(editCount(e)).toBe(1);
		expect(editsFor(e, src)).toEqual([{ item: 3, index: 2, delete: true }]);
		expect(deletePoint(e, p)).toBe(e);
		// moved or named after it has gone: not written
		expect(editsFor(movePoint(setLabel(e, p, 'V', 'Z'), p, 1, 1.3), src)).toEqual([{ item: 3, index: 2, delete: true }]);
		const u = undo(e);
		expect(isDeleted(u, p)).toBe(false);
		expect(pointOf(u, p, 1)).toBe(1.1);
		expect(labelOf(u, p, 'V')).toBe('W');
	});
});

describe('inTimeOrder', () => {
	it('puts landmarks added among the others by their times, without changing what it is given', () => {
		const given = [{ t_s: 2, x: 'a' }, { t_s: 0.5, x: 'b' }, { t_s: 1, x: 'c' }];
		expect(inTimeOrder(given).map((p) => p.x)).toEqual(['b', 'c', 'a']);
		expect(given.map((p) => p.x)).toEqual(['a', 'b', 'c']);
		expect(inTimeOrder([])).toEqual([]);
	});
});

describe('landmarks added', () => {
	const src = 'a_LEXI.TextGrid';
	const add = (e: ReturnType<typeof noEdits>, t: number, text: string, item = 3) => {
		const ref: Ref = { source: src, item, index: nextInsertIndex(e, src, item) };
		return { ref, e: insertPoint(e, ref, t, text) };
	};

	it('has a number of its own, below zero, that no other in its tier has, and a time and a label', () => {
		const a = add(noEdits(), 1.5, 'V');
		const b = add(a.e, 2.5, 'W');
		expect([a.ref.index, b.ref.index]).toEqual([-1, -2]);
		expect(add(b.e, 3, 'X', 4).ref.index).toBe(-1); // another tier counts on its own
		expect(nextInsertIndex(noEdits(), 'other.TextGrid', 3)).toBe(-1);
		// another file's additions do not count
		expect(nextInsertIndex(b.e, 'other.TextGrid', 3)).toBe(-1);
		expect(pointOf(b.e, a.ref, 0)).toBe(1.5);
		expect(labelOf(b.e, b.ref, '')).toBe('W');
		expect(isEdited(b.e, a.ref)).toBe(true);
		expect(isPointMoved(b.e, a.ref)).toBe(false);
		expect(insertedPoints(b.e, src, 3).sort((x, y) => y.index - x.index)).toEqual([{ index: -1, t: 1.5, text: 'V' }, { index: -2, t: 2.5, text: 'W' }]);
		expect(insertedPoints(b.e, src, 9)).toEqual([]);
		expect(insertedPoints(b.e, 'other.TextGrid', 3)).toEqual([]);
	});

	it('is one step to undo and redo, and an unsaved edit of its file', () => {
		const a = add(noEdits(), 1.5, 'V');
		expect(editCount(a.e)).toBe(1);
		expect(sourcesEdited(a.e)).toEqual([src]);
		expect(undo(a.e).current).toEqual({});
		expect(redo(undo(a.e)).current).toEqual(a.e.current);
		expect(editCount(dropSource(a.e, src))).toBe(0);
	});

	it('moving it or naming it changes the addition, with a step each, and undo takes them back', () => {
		const a = add(noEdits(), 1.5, 'V');
		const moved = movePoint(a.e, a.ref, 0, 1.7);
		expect(pointOf(moved, a.ref, 0)).toBe(1.7);
		expect(Object.keys(moved.current)).toEqual([insertKey(a.ref)]);
		expect(movePoint(moved, a.ref, 0, 1.7)).toBe(moved);
		const named = setLabel(moved, a.ref, '', 'Vx');
		expect(labelOf(named, a.ref, '')).toBe('Vx');
		expect(Object.keys(named.current)).toEqual([insertKey(a.ref)]);
		expect(setLabel(named, a.ref, '', 'Vx')).toBe(named);
		expect(labelOf(undo(named), a.ref, '')).toBe('V');
		expect(pointOf(undo(undo(named)), a.ref, 0)).toBe(1.5);
		const all = setLabels(a.e, [{ ref: a.ref, original: '', text: 'Vall' }]);
		expect(labelOf(all, a.ref, '')).toBe('Vall');
		expect(Object.keys(all.current)).toEqual([insertKey(a.ref)]);
	});

	it('deleting one that was never saved just takes the addition back, as one step', () => {
		const a = add(noEdits(), 1.5, 'V');
		const gone = deletePoint(a.e, a.ref);
		expect(editCount(gone)).toBe(0);
		expect(isDeleted(gone, a.ref)).toBe(false);
		expect(editsFor(gone, src)).toEqual([]);
		expect(insertedPoints(undo(gone), src, 3).length).toBe(1);
	});

	it('is written as an insertion with a time and a label and no number, after the other changes, in time order', () => {
		const a = add(noEdits(), 2.5, 'W');
		const b = add(a.e, 1.5, 'V');
		const e = setLabel(b.e, { source: src, item: 3, index: 1 }, 'G', 'Gg');
		expect(editsFor(e, src)).toEqual([
			{ item: 3, index: 1, text: 'Gg' },
			{ item: 3, index: 0, insert: true, t_s: 1.5, text: 'V' },
			{ item: 3, index: 0, insert: true, t_s: 2.5, text: 'W' }
		]);
		expect(editsFor(e, 'other.TextGrid')).toEqual([]);
		// the same shape as the server's own test takes
		const one = add(noEdits(), 1.0, 'X', 2);
		expect(JSON.parse(JSON.stringify(editsFor(one.e, src)))).toEqual([{ item: 2, index: 0, insert: true, t_s: 1, text: 'X' }]);
	});

	it('naming it right after adding it is part of the same step; later, it is a step of its own', () => {
		const a = add(noEdits(), 1.5, '?');
		const named = nameInserted(a.e, a.ref, 'V');
		expect(labelOf(named, a.ref, '')).toBe('V');
		expect(undo(named).current).toEqual({});
		expect(nameInserted(named, a.ref, 'V')).toBe(named);
		expect(nameInserted(noEdits(), a.ref, 'V')).toEqual(noEdits());
		// something else was done since: its own step
		const later = nameInserted(setLabel(named, { source: src, item: 3, index: 1 }, 'G', 'Gg'), a.ref, 'Vv');
		expect(labelOf(later, a.ref, '')).toBe('Vv');
		expect(labelOf(undo(later), a.ref, '')).toBe('V');
	});

	it('cancelling the name takes the landmark back and leaves nothing to redo; not right after, it is deleted', () => {
		const a = add(noEdits(), 1.5, '?');
		const c = cancelInserted(a.e, a.ref);
		expect(c.current).toEqual({});
		expect(canRedo(c)).toBe(false);
		expect(canUndo(c)).toBe(false);
		const base = setLabel(noEdits(), { source: src, item: 3, index: 1 }, 'G', 'Gg');
		const b = add(base, 1.5, '?');
		const after = setLabel(b.e, { source: src, item: 3, index: 1 }, 'G', 'Gh');
		const d = cancelInserted(after, b.ref);
		expect(insertedPoints(d, src, 3)).toEqual([]);
		expect(labelOf(d, { source: src, item: 3, index: 1 }, 'G')).toBe('Gh');
		expect(cancelInserted(noEdits(), a.ref)).toEqual(noEdits());
	});
});

describe('intervalLabelProblem', () => {
	it('an interval may have no label: that is an unlabeled stretch; a landmark may not', () => {
		expect(intervalLabelProblem('')).toBeNull();
		expect(intervalLabelProblem('   ')).toBeNull();
		expect(labelProblem('')).toMatch(/empty/);
		expect(labelProblem('  ')).toMatch(/empty/);
	});

	it('is otherwise as a label is: one line', () => {
		expect(intervalLabelProblem('dark')).toBeNull();
		expect(intervalLabelProblem('b̥ɐ̃ʲ')).toBeNull();
		expect(intervalLabelProblem('a\nb')).toMatch(/one line/);
		expect(intervalLabelProblem('a\u2028b')).toMatch(/one line/);
		expect(intervalLabelProblem('a\u0007')).toMatch(/one line/);
	});
});

describe('intervals cut in two', () => {
	const src = 'a_LEXI.TextGrid';
	const tier: FileTier = {
		item: 1,
		intervals: [
			{ t0_s: 0, t1_s: 1, text: 'a' },
			{ t0_s: 1, t1_s: 2, text: 'b' },
			{ t0_s: 2, t1_s: 3, text: 'c' },
			{ t0_s: 3, t1_s: 4, text: 'd' }
		]
	};
	const r = (index: number): Ref => ({ source: src, item: 1, index });
	const live = (e: ReturnType<typeof noEdits>) => liveIntervals(e, src, tier).map((iv) => [iv.index, iv.t0, iv.t1, iv.text]);
	const cut = (e: ReturnType<typeof noEdits>, t: number) => splitInterval(e, src, tier, t)!;
	const wire = (e: ReturnType<typeof noEdits>) => editsFor(e, src, [tier]);

	it('keeps the label on the first part and makes a second with none, with a number below zero', () => {
		const { edits, ref } = cut(noEdits(), 1.5);
		expect(ref.index).toBe(-1);
		expect(live(edits)).toEqual([[1, 0, 1, 'a'], [2, 1, 1.5, 'b'], [-1, 1.5, 2, ''], [3, 2, 3, 'c'], [4, 3, 4, 'd']]);
		expect(liveBoundaries(edits, src, tier)).toEqual([1, -1, 2, 3]);
		expect(intervalAfter(-1)).toBe(-1);
		expect(intervalAfter(2)).toBe(3);
		expect(editCount(edits)).toBe(1);
	});

	it('says where each interval starts: by its boundary, and nowhere for the first that is left', () => {
		const starts = (e: ReturnType<typeof noEdits>) => liveIntervals(e, src, tier).map((x) => [x.index, x.startBound]);
		expect(starts(noEdits())).toEqual([[1, null], [2, 1], [3, 2], [4, 3]]);
		expect(starts(deleteInterval(noEdits(), src, tier, 1))).toEqual([[2, null], [3, 2], [4, 3]]); // b now starts the tier
		expect(starts(cut(noEdits(), 1.5).edits)).toEqual([[1, null], [2, 1], [-1, -1], [3, 2], [4, 3]]);
	});

	it('is one step to undo and redo', () => {
		const { edits } = cut(noEdits(), 1.5);
		expect(undo(edits).current).toEqual({});
		expect(live(redo(undo(edits)))).toEqual(live(edits));
		expect(sourcesEdited(edits)).toEqual([src]);
		expect(editCount(dropSource(edits, src))).toBe(0);
	});

	it('is written as a change to the first part and a new interval after the file\'s interval it was cut from', () => {
		const { edits, ref } = cut(noEdits(), 1.5);
		expect(wire(edits)).toEqual([
			{ item: 1, index: 2, t1_s: 1.5 },
			{ item: 1, index: 2, insert: true, t0_s: 1.5, t1_s: 2, text: '' }
		]);
		// named
		const named = setLabel(edits, ref, '', 'x');
		expect(wire(named)[1]).toEqual({ item: 1, index: 2, insert: true, t0_s: 1.5, t1_s: 2, text: 'x' });
		expect(live(named)[2]).toEqual([-1, 1.5, 2, 'x']);
		expect(Object.keys(named.current)).toHaveLength(1);
		expect(labelOf(named, ref, '')).toBe('x');
		// the same shape as the server's test takes
		expect(JSON.parse(JSON.stringify(wire(edits)))).toEqual([{ item: 1, index: 2, t1_s: 1.5 }, { item: 1, index: 2, insert: true, t0_s: 1.5, t1_s: 2, text: '' }]);
	});

	it('the boundary it was cut at can be moved, and then so can the one at its end', () => {
		const { edits, ref } = cut(noEdits(), 1.5);
		const moved = moveBoundary(edits, ref, 0, 1.2);
		expect(live(moved)[1]).toEqual([2, 1, 1.2, 'b']);
		expect(live(moved)[2]).toEqual([-1, 1.2, 2, '']);
		expect(Object.keys(moved.current).filter((k) => k.startsWith('B'))).toEqual([]);
		expect(isMoved(moved, ref)).toBe(true); // the boundary of a cut is unsaved, moved or not
		expect(moveBoundary(moved, ref, 0, 1.2)).toBe(moved);
		expect(live(undo(moved))[1][2]).toBe(1.5);
		const both = moveBoundaries(edits, [{ ref, original: 0, t: 1.6 }, { ref: r(2), original: 2, t: 2.2 }]);
		expect(live(both).slice(2, 4)).toEqual([[-1, 1.6, 2.2, ''], [3, 2.2, 3, 'c']]);
		expect(wire(both)).toContainEqual({ item: 1, index: 3, t0_s: 2.2 });
	});

	it('can be cut again: the pieces are written in order, each after the interval of the file that they came from', () => {
		const first = cut(noEdits(), 1.5);
		const second = cut(first.edits, 1.8);
		expect(second.ref.index).toBe(-2);
		expect(live(second.edits).slice(1, 4)).toEqual([[2, 1, 1.5, 'b'], [-1, 1.5, 1.8, ''], [-2, 1.8, 2, '']]);
		expect(wire(second.edits).filter((x) => x.insert)).toEqual([
			{ item: 1, index: 2, insert: true, t0_s: 1.5, t1_s: 1.8, text: '' },
			{ item: 1, index: 2, insert: true, t0_s: 1.8, t1_s: 2, text: '' }
		]);
		// and a cut made in one order or the other
		const rev = cut(cut(noEdits(), 1.8).edits, 1.5);
		expect(live(rev.edits).map((x) => [x[1], x[2]])).toEqual(live(second.edits).map((x) => [x[1], x[2]]));
	});

	it('is refused outside the recording, on a boundary, and too near one', () => {
		expect(splitProblem(noEdits(), src, tier, -1)).toMatch(/outside/);
		expect(splitProblem(noEdits(), src, tier, 4)).toMatch(/outside/);
		expect(splitProblem(noEdits(), src, tier, 5)).toMatch(/outside/);
		expect(splitProblem(noEdits(), src, tier, NaN)).toMatch(/not a time/);
		expect(splitProblem(noEdits(), src, tier, 2)).toMatch(/boundary here/);
		expect(splitProblem(noEdits(), src, tier, 0)).toMatch(/boundary here/);
		expect(splitProblem(noEdits(), src, tier, 2.0004, 0.001)).toMatch(/too near/);
		expect(splitProblem(noEdits(), src, tier, 1.9996, 0.001)).toMatch(/too near/);
		expect(splitProblem(noEdits(), src, tier, 2.002, 0.001)).toBeNull();
		expect(splitProblem(noEdits(), src, tier, 1.5)).toBeNull();
		expect(splitInterval(noEdits(), src, tier, 2)).toBeNull();
		expect(splitInterval(noEdits(), src, tier, 9)).toBeNull();
		// where an interval was cut there is a boundary
		expect(splitProblem(cut(noEdits(), 1.5).edits, src, tier, 1.5)).toMatch(/boundary here/);
	});

	it('cuts an interval with no label, and one that took over a deleted one, where its extent is', () => {
		const empty: FileTier = { ...tier, intervals: [tier.intervals[0], { t0_s: 1, t1_s: 2, text: '' }, ...tier.intervals.slice(2)] };
		const c = splitInterval(noEdits(), src, empty, 1.5)!;
		expect(liveIntervals(c.edits, src, empty).map((x) => [x.index, x.text])).toEqual([[1, 'a'], [2, ''], [-1, ''], [3, 'c'], [4, 'd']]);
		// 3 is deleted and b runs over it (1 to 3): a cut at 2.5 is in b's stretch, after b
		const gone = deleteInterval(noEdits(), src, tier, 3);
		const d = splitInterval(gone, src, tier, 2.5)!;
		expect(live(d.edits)).toEqual([[1, 0, 1, 'a'], [2, 1, 2.5, 'b'], [-1, 2.5, 3, ''], [4, 3, 4, 'd']]);
		expect(wire(d.edits)).toEqual([
			{ item: 1, index: 2, t1_s: 2.5 },
			{ item: 1, index: 3, delete: true },
			{ item: 1, index: 2, insert: true, t0_s: 2.5, t1_s: 3, text: '' }
		]);
		// the first interval deleted: b runs from the start of the tier, and a cut at 0.5 is in b's stretch
		const first = deleteInterval(noEdits(), src, tier, 1);
		const f = splitInterval(first, src, tier, 0.5)!;
		expect(live(f.edits).slice(0, 3)).toEqual([[2, 0, 0.5, 'b'], [-1, 0.5, 2, ''], [3, 2, 3, 'c']]);
	});

	it('deleting a piece that was cut is not cutting it, and deleting the interval it was cut from leaves the piece', () => {
		const { edits, ref } = cut(noEdits(), 1.5);
		expect(canDeleteInterval(edits, src, tier, ref.index)).toBe(true);
		const gone = deleteInterval(edits, src, tier, ref.index);
		expect(gone.current).toEqual({});
		expect(live(gone)).toEqual(live(noEdits()));
		expect(undo(gone).current).toEqual(edits.current);
		// b (the first part) deleted: a takes its stretch, the piece stays
		const b = deleteInterval(edits, src, tier, 2);
		expect(live(b)).toEqual([[1, 0, 1.5, 'a'], [-1, 1.5, 2, ''], [3, 2, 3, 'c'], [4, 3, 4, 'd']]);
		expect(wire(b)).toEqual([
			{ item: 1, index: 1, t1_s: 1.5 },
			{ item: 1, index: 2, delete: true },
			{ item: 1, index: 2, insert: true, t0_s: 1.5, t1_s: 2, text: '' }
		]);
	});

	it('cuts in two tiers are written tier by tier, whatever order they were made in', () => {
		const other: FileTier = { item: 2, intervals: [{ t0_s: 0, t1_s: 4, text: 'w' }] };
		const second = splitInterval(noEdits(), src, other, 3)!;
		const both = splitInterval(second.edits, src, tier, 1.5)!;
		expect(editsFor(both.edits, src, [tier, other]).filter((x) => x.insert).map((x) => x.item)).toEqual([1, 2]);
	});

	it('a cut is never dropped quietly: writing it without its tier is an error', () => {
		const { edits } = cut(noEdits(), 1.5);
		expect(() => editsFor(edits, src)).toThrow(/tier 1/);
		expect(() => editsFor(edits, src, [])).toThrow(/not given/);
		expect(() => editsFor(edits, src, [{ item: 9, intervals: [] }])).toThrow();
		// another file's edits are not asked for it
		expect(editsFor(edits, 'other.TextGrid')).toEqual([]);
		// a landmark added needs no tier, as before
		const lm = insertPoint(noEdits(), { source: src, item: 3, index: -1 }, 1.5, 'V');
		expect(editsFor(lm, src)).toEqual([{ item: 3, index: 0, insert: true, t_s: 1.5, text: 'V' }]);
	});

	it('a boundary made by a cut counts as moved (unsaved), and the file\'s own does not until it is', () => {
		const { edits, ref } = cut(noEdits(), 1.5);
		expect(isMoved(edits, ref)).toBe(true);
		expect(isMoved(noEdits(), ref)).toBe(false);
		expect(isMoved(edits, r(2))).toBe(false);
		expect(isMoved(moveBoundary(edits, r(2), 2, 2.5), r(2))).toBe(true);
		// an inserted landmark is not a boundary
		const lm = insertPoint(noEdits(), { source: src, item: 3, index: -1 }, 1.5, 'V');
		expect(isMoved(lm, { source: src, item: 3, index: -1 })).toBe(false);
	});

	it('a cut whose interval is no longer in the tier goes after the last one, and is not lost', () => {
		const stale: FileTier = { item: 1, intervals: tier.intervals.slice(0, 2) }; // the file was read again with two
		const { edits } = cut(noEdits(), 1.5);
		const orphan = { ...edits, current: Object.fromEntries(Object.entries(edits.current).map(([k, x]) => [k, x.kind === 'insert' ? { ...x, parent: 12, t: 1.7 } : x])) };
		const shown = liveIntervals(orphan, src, stale).map((x) => [x.index, x.t0, x.t1]);
		expect(shown).toEqual([[1, 0, 1], [2, 1, 1.7], [-1, 1.7, 2]]);
		expect(editsFor(orphan, src, [stale]).filter((x) => x.insert)).toEqual([{ item: 1, index: 2, insert: true, t0_s: 1.7, t1_s: 2, text: '' }]);
		const low = { ...orphan, current: Object.fromEntries(Object.entries(orphan.current).map(([k, x]) => [k, x.kind === 'insert' ? { ...x, parent: -3 } : x])) };
		expect(liveIntervals(low, src, stale).map((x) => x.index)).toEqual([1, -1, 2]);
	});

	it('a tier with a cut is written whole, and one without is as it was', () => {
		const other: FileTier = { item: 2, intervals: [{ t0_s: 0, t1_s: 4, text: 'w' }] };
		const { edits } = cut(setLabel(noEdits(), { source: src, item: 2, index: 1 }, 'w', 'W'), 1.5);
		expect(editsFor(edits, src, [tier, other])).toContainEqual({ item: 2, index: 1, text: 'W' });
		expect(editsFor(edits, src, [tier, other]).filter((x) => x.item === 1)).toHaveLength(2);
	});
});

describe('what was added or cut and is gone can no longer be edited', () => {
	const src = 'a_LEXI.TextGrid';
	const tier: FileTier = { item: 1, intervals: [{ t0_s: 0, t1_s: 1, text: 'a' }, { t0_s: 1, t1_s: 2, text: 'b' }] };
	const gone: Ref = { source: src, item: 1, index: -1 };
	const lmGone: Ref = { source: src, item: 3, index: -1 };

	it('a move begun on a cut that has since been undone (the drag was still going) is no move', () => {
		const { edits, ref } = splitInterval(noEdits(), src, tier, 1.5)!;
		const undone = undo(edits);
		expect(moveBoundary(undone, ref, 0, 1.2)).toBe(undone);
		expect(moveBoundaries(undone, [{ ref, original: 0, t: 1.2 }])).toBe(undone);
		expect(Object.keys(undone.current)).toEqual([]);
		// the others in the same move are made
		const mixed = moveBoundaries(undone, [{ ref, original: 0, t: 1.2 }, { ref: { source: src, item: 1, index: 1 }, original: 1, t: 1.1 }]);
		expect(Object.keys(mixed.current)).toHaveLength(1);
		expect(boundOf(mixed, { source: src, item: 1, index: 1 }, 1)).toBe(1.1);
		// while the cut is there, the same move is made
		expect(boundOf(moveBoundary(edits, ref, 0, 1.2), ref, 0)).toBe(1.2);
	});

	it('nothing is made of a move, a name or a deletion of what is not there', () => {
		const e = noEdits();
		expect(movePoint(e, lmGone, 0, 1.5)).toBe(e);
		expect(setLabel(e, lmGone, '', 'x')).toBe(e);
		expect(setLabel(e, gone, '', 'x')).toBe(e);
		expect(setLabels(e, [{ ref: gone, original: '', text: 'x' }, { ref: lmGone, original: '', text: 'y' }])).toBe(e);
		expect(deletePoint(e, lmGone)).toBe(e);
		expect(deleteInterval(e, src, tier, -1)).toBe(e);
		expect(Object.keys(e.current)).toEqual([]);
		// and what was added and then undone
		const added = insertPoint(noEdits(), lmGone, 1.5, 'V');
		const undone = undo(added);
		expect(movePoint(undone, lmGone, 0, 1.7)).toBe(undone);
		expect(setLabel(undone, lmGone, '', 'W')).toBe(undone);
		expect(deletePoint(undone, lmGone)).toBe(undone);
	});

	it('a cut may leave a part of one sample, and not less', () => {
		const rate = 16000;
		const min = minPieceSeconds(rate);
		expect(min).toBeLessThan(1 / rate);
		expect(min).toBeGreaterThan(0.99 / rate);
		// exactly one sample on the far side of the boundary at 1.0, and one before the one at 2.0
		expect(splitProblem(noEdits(), src, tier, 1 + 1 / rate, min)).toBeNull();
		expect(splitProblem(noEdits(), src, tier, 2 - 1 / rate, min)).toBeNull();
		expect(splitProblem(noEdits(), src, tier, 1 + 0.5 / rate, min)).toMatch(/too near/);
		expect(splitProblem(noEdits(), src, tier, 2 - 0.5 / rate, min)).toMatch(/too near/);
		expect(splitProblem(noEdits(), src, tier, 1, min)).toMatch(/boundary here/);
		// for any rate
		for (const r of [8000, 11025, 22050, 44100, 48000]) {
			expect(splitProblem(noEdits(), src, tier, 1 + 1 / r, minPieceSeconds(r)), String(r)).toBeNull();
			expect(splitProblem(noEdits(), src, tier, 1 + 0.4 / r, minPieceSeconds(r)), String(r)).not.toBeNull();
		}
	});
});

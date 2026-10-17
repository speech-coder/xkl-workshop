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
	labelProblem,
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

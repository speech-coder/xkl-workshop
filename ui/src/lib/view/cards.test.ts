import { describe, expect, it } from 'vitest';
import { columnsFor, editingElsewhere, MAX_CARDS, MIN_CARD_WIDTH, nextActive, viewsToReload, type ViewState } from './cards';

describe('columnsFor', () => {
	it('is one column for one view, whatever the window', () => {
		expect(columnsFor(1, 'auto', 3000)).toBe(1);
		expect(columnsFor(1, 4, 3000)).toBe(1);
	});
	it('grows with the number of views, automatically, as design 09 sketched', () => {
		expect([2, 3, 4, 5, 6, 7, 8, 12].map((n) => columnsFor(n, 'auto', 4000))).toEqual([2, 2, 2, 3, 3, 4, 4, 4]);
	});
	it('takes the number chosen, but never more columns than views', () => {
		expect(columnsFor(3, 3, 4000)).toBe(3);
		expect(columnsFor(2, 4, 4000)).toBe(2);
	});
	it('never has a column narrower than a view can be read in', () => {
		expect(columnsFor(4, 'auto', MIN_CARD_WIDTH * 2 - 1)).toBe(1);
		expect(columnsFor(4, 'auto', MIN_CARD_WIDTH * 2)).toBe(2);
		expect(columnsFor(8, 4, MIN_CARD_WIDTH * 3 + 10)).toBe(3);
		expect(columnsFor(5, 2, 200)).toBe(1);
	});
	it('is at least one, for any input', () => {
		expect(columnsFor(0, 'auto', 0)).toBe(1);
	});
	it('allows twelve views', () => {
		expect(MAX_CARDS).toBe(12);
	});
});

describe('nextActive', () => {
	it('gives the line to the view that takes the closed one\'s place', () => {
		expect(nextActive(1, 1, 3)).toBe(1);
		expect(nextActive(0, 0, 3)).toBe(0);
	});
	it('gives it to the last view when the last one was closed', () => {
		expect(nextActive(2, 2, 3)).toBe(1);
	});
	it('moves it up by one, with its view, when an earlier view is closed', () => {
		expect(nextActive(2, 0, 3)).toBe(1);
		expect(nextActive(2, 1, 4)).toBe(1);
	});
	it('leaves it where it is when a later view is closed', () => {
		expect(nextActive(0, 2, 3)).toBe(0);
		expect(nextActive(1, 2, 4)).toBe(1);
	});
});

const view = (over: Partial<ViewState> = {}): ViewState => ({ selected: 'a/001', annotation: 'a.LEXI.annot.json', editMode: false, dirty: false, unsaved: 0, ...over });

describe('one editing view per annotation', () => {
	it('is held by another view that is editing it', () => {
		const a = view();
		const b = view({ editMode: true });
		expect(editingElsewhere([a, b], a)).toBe(b);
	});
	it('is held by another view that has edits of it not saved, even when it is only viewing', () => {
		const a = view();
		const b = view({ unsaved: 2, dirty: true });
		expect(editingElsewhere([a, b], a)).toBe(b);
	});
	it('can be asked about another annotation than the view shows: the one a view is about to choose', () => {
		const a = view({ editMode: true });
		const b = view({ annotation: 'a.TIMIT.annot.json', editMode: true });
		expect(editingElsewhere([a, b], a)).toBeNull();
		expect(editingElsewhere([a, b], a, 'a.TIMIT.annot.json')).toBe(b);
	});
	it('is not held by itself, nor by a view that is only looking', () => {
		const a = view({ editMode: true });
		expect(editingElsewhere([a], a)).toBeNull();
		expect(editingElsewhere([a, view()], a)).toBeNull();
	});
	it('is not held by a view of another recording, nor of another annotation of this one', () => {
		const a = view();
		expect(editingElsewhere([a, view({ selected: 'a/002', editMode: true })], a)).toBeNull();
		expect(editingElsewhere([a, view({ annotation: 'a.TIMIT.annot.json', editMode: true })], a)).toBeNull();
	});
	it('is not held by anything when there is no annotation on show', () => {
		const a = view({ annotation: null });
		expect(editingElsewhere([a, view({ annotation: null, editMode: true })], a)).toBeNull();
	});
});

describe('which views read again after a save', () => {
	it('are the other views of that recording that have nothing of their own unsaved', () => {
		const saved = view();
		const same = view();
		const busy = view({ dirty: true, unsaved: 1 });
		const other = view({ selected: 'a/002' });
		const none = view({ selected: null });
		expect(viewsToReload([saved, same, busy, other, none], saved)).toEqual([same]);
	});
	it('are none when the saving view is alone', () => {
		const saved = view();
		expect(viewsToReload([saved], saved)).toEqual([]);
	});
});


import { describe, it, expect } from 'vitest';
import { followInterval, endMarkAfterMove, cursorOf, otherOf, type EndMark } from './endmark';

const mark: EndMark = { start: 4000, end: 9000 };

describe('endMarkAfterMove', () => {
	it('keeps the mark while the cursor is still at the start of the interval', () => {
		expect(endMarkAfterMove(mark, 4000)).toBe(mark);
	});

	it('drops it when the cursor is anywhere else, even one sample away', () => {
		for (const cursor of [0, 3999, 4001, 9000, 123456]) {
			expect(endMarkAfterMove(mark, cursor), String(cursor)).toBeNull();
		}
	});

	it('drops it when there is no cursor (another recording)', () => {
		expect(endMarkAfterMove(mark, null)).toBeNull();
	});

	it('has nothing to keep without a mark', () => {
		expect(endMarkAfterMove(null, 4000)).toBeNull();
		expect(endMarkAfterMove(null, null)).toBeNull();
	});

	it('does not bring the mark back when the cursor returns: the caller holds the result', () => {
		// The page keeps what this returns; once it is null the earlier mark is gone.
		let held: EndMark | null = mark;
		held = endMarkAfterMove(held, 5000);
		held = endMarkAfterMove(held, 4000);
		expect(held).toBeNull();
	});
});

describe('followInterval', () => {
	it('leaves everything when the interval has not moved, or nothing is selected', () => {
		expect(followInterval(mark, 4000, { start: 4000, end: 9000 })).toEqual({ mark, cursor: 4000 });
		expect(followInterval(null, 5, { start: 1, end: 2 })).toEqual({ mark: null, cursor: 5 });
		expect(followInterval(null, null, null)).toEqual({ mark: null, cursor: null });
	});

	it('moves the mark with the interval, and the cursor with it when it sat at the start', () => {
		expect(followInterval(mark, 4000, { start: 4200, end: 9000 })).toEqual({ mark: { start: 4200, end: 9000 }, cursor: 4200 });
		expect(followInterval(mark, 4000, { start: 4000, end: 8700 })).toEqual({ mark: { start: 4000, end: 8700 }, cursor: 4000 });
	});

	it('does not move a cursor that is elsewhere', () => {
		expect(followInterval(mark, 6000, { start: 4200, end: 9000 }).cursor).toBe(6000);
		expect(followInterval(mark, null, { start: 4200, end: 9000 }).cursor).toBeNull();
	});

	it('drops the mark when the interval is gone', () => {
		expect(followInterval(mark, 4000, null)).toEqual({ mark: null, cursor: 4000 });
	});
});

describe('a mark whose cursor is on the end (the end boundary is being moved)', () => {
	const endMark: EndMark = { start: 4000, end: 9000, edge: 'end' };

	it('puts the cursor at the end and draws the mark at the start', () => {
		expect(cursorOf(endMark)).toBe(9000);
		expect(otherOf(endMark)).toBe(4000);
		expect(cursorOf(mark)).toBe(4000);
		expect(otherOf(mark)).toBe(9000);
	});

	it('is kept while the cursor is on the end, dropped when it is at the start or anywhere else', () => {
		expect(endMarkAfterMove(endMark, 9000)).toBe(endMark);
		expect(endMarkAfterMove(endMark, 4000)).toBeNull();
		expect(endMarkAfterMove(endMark, 9001)).toBeNull();
	});

	it('follows the interval with the cursor on the end, and keeps the edge', () => {
		expect(followInterval(endMark, 9000, { start: 4000, end: 9300 })).toEqual({
			mark: { start: 4000, end: 9300, edge: 'end' },
			cursor: 9300
		});
		expect(followInterval(endMark, 4000, { start: 4000, end: 9300 }).cursor).toBe(4000); // a cursor elsewhere stays
	});
});

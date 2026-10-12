import { describe, it, expect } from 'vitest';
import { followInterval, endMarkAfterMove, type EndMark } from './endmark';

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

import { describe, it, expect } from 'vitest';
import { endMarkAfterMove, type EndMark } from './endmark';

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

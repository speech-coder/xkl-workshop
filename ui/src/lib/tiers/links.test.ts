import { describe, expect, it } from 'vitest';
import { linksOf, roomOf, type LaneBounds, type LinkRules } from './links';

const RATE = 10000; // 1 ms = 10 samples
const rules: LinkRules = { same_instant_ms: 2, bases: { words: 'words', 'words 2': 'words', phones: 'phones', syl: 'syl' } };
const b = (bound: number, sample: number, lo = sample - 500, hi = sample + 500) => ({ bound, sample, lo, hi });
const lanes: LaneBounds[] = [
	{ name: 'words', item: 1, bounds: [b(1, 5000), b(2, 9000)] },
	{ name: 'phones', item: 2, bounds: [b(1, 4000), b(2, 5000), b(3, 8990)] },
	{ name: 'syl', item: 3, bounds: [b(1, 5019)] },
	{ name: 'words 2', item: 4, bounds: [b(1, 5000)] }
];

describe('linksOf', () => {
	it('finds the boundary at the same instant in each other lane', () => {
		expect(linksOf(lanes, rules, 1, 1, RATE).map((l) => [l.item, l.bound])).toEqual([
			[2, 2],
			[3, 1]
		]);
	});
	it('takes one within the tolerance, and not one just outside it', () => {
		// phones' 8990 is 1 ms from 9000; syl's 5019 is 1.9 ms from 5000: both in; 2.1 ms would not be
		expect(linksOf(lanes, rules, 1, 2, RATE).map((l) => [l.item, l.bound])).toEqual([[2, 3]]);
		expect(linksOf(lanes, rules, 1, 1, RATE).map((l) => l.item)).toContain(2);
		const wide = lanes.map((l) => (l.item === 3 ? { ...l, bounds: [b(1, 5021)] } : l));
		expect(linksOf(wide, rules, 1, 1, RATE).some((l) => l.item === 3)).toBe(false);
		expect(linksOf(lanes, rules, 1, 1, RATE).some((l) => l.item === 3)).toBe(true);
	});
	it('leaves an overflow lane of the same base alone', () => {
		expect(linksOf(lanes, rules, 1, 1, RATE).some((l) => l.item === 4)).toBe(false);
		expect(linksOf(lanes, rules, 4, 1, RATE).some((l) => l.item === 1)).toBe(false);
	});
	it('takes the nearest of two in a lane, and none when two are as near', () => {
		const two: LaneBounds[] = [
			{ name: 'words', item: 1, bounds: [b(1, 5000)] },
			{ name: 'phones', item: 2, bounds: [b(1, 4990), b(2, 5005)] }
		];
		expect(linksOf(two, rules, 1, 1, RATE).map((l) => l.bound)).toEqual([2]);
		const tied = [two[0], { ...two[1], bounds: [b(1, 4990), b(2, 5010)] }];
		expect(linksOf(tied, rules, 1, 1, RATE)).toEqual([]);
	});
	it('links nothing without rules, or for a boundary that is not there', () => {
		expect(linksOf(lanes, null, 1, 1, RATE)).toEqual([]);
		expect(linksOf(lanes, rules, 1, 9, RATE)).toEqual([]);
		expect(linksOf(lanes, rules, 9, 1, RATE)).toEqual([]);
	});
	it('uses the tolerance of the rules', () => {
		const tight = { ...rules, same_instant_ms: 0 };
		expect(linksOf(lanes, tight, 1, 2, RATE)).toEqual([]);
		expect(linksOf(lanes, tight, 1, 1, RATE).map((l) => l.item)).toEqual([2]);
	});
	it('treats a lane the rules do not know as its own base', () => {
		const bare: LinkRules = { same_instant_ms: 2, bases: {} };
		expect(linksOf(lanes, bare, 1, 1, RATE).some((l) => l.item === 4)).toBe(true);
	});
});

describe('a room that cannot be shared', () => {
	it('leaves a boundary out whose room does not meet the group\'s, so the group always has a place', () => {
		// 5000 may go no lower than 5000; the one 1 sample before it may go no higher than 4999
		const two: LaneBounds[] = [
			{ name: 'words', item: 1, bounds: [b(1, 5000, 5000, 6000)] },
			{ name: 'phones', item: 2, bounds: [b(1, 4999, 4000, 4999)] },
			{ name: 'syl', item: 3, bounds: [b(1, 5001, 4500, 6500)] }
		];
		const got = linksOf(two, rules, 1, 1, RATE);
		expect(got.map((l) => l.item)).toEqual([3]);
		const r = roomOf({ lo: 5000, hi: 6000 }, got);
		expect(r.lo).toBeLessThanOrEqual(r.hi);
	});
});

describe('roomOf', () => {
	it('is what every boundary of the group has', () => {
		expect(roomOf({ lo: 10, hi: 90 }, [{ lo: 20, hi: 100 }, { lo: 0, hi: 80 }])).toEqual({ lo: 20, hi: 80 });
		expect(roomOf({ lo: 10, hi: 90 }, [])).toEqual({ lo: 10, hi: 90 });
	});
});

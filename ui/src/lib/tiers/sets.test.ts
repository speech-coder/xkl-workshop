import { describe, expect, it } from 'vitest';
import type { TierSet } from '../api/client';
import { mergeSets } from './sets';

const set = (source: string, revision: number, label = 'x'): TierSet => ({
	source,
	variant: source,
	revision,
	sample_rate: 16000,
	tiers: [{ item: 1, name: 'w', intervals: [{ t0_s: 0, t1_s: 1, text: label }] }],
	point_tiers: [],
	xmax_s: 1
});

describe('mergeSets', () => {
	it('takes the fresh sets as they are when nothing else has edits', () => {
		const fresh = [set('a', 2), set('b', 5)];
		expect(mergeSets([set('a', 1), set('b', 1)], fresh, [])).toEqual(fresh);
	});

	it('a set with unsaved edits keeps the revision and content the edits were made on', () => {
		const got = mergeSets([set('a', 1, 'old'), set('b', 1, 'old')], [set('a', 2, 'new'), set('b', 2, 'new')], ['b']);
		expect(got[0].revision).toBe(2);
		expect(got[1].revision).toBe(1);
		expect(got[1].tiers[0].intervals[0].text).toBe('old');
	});

	it('uses the fresh one for an edited set that is not there to keep', () => {
		expect(mergeSets([], [set('a', 3)], ['a'])[0].revision).toBe(3);
	});

	it('keeps the fresh order and adds a set that is new', () => {
		const got = mergeSets([set('b', 1)], [set('a', 1), set('b', 2), set('c', 1)], ['b']);
		expect(got.map((s) => [s.source, s.revision])).toEqual([['a', 1], ['b', 1], ['c', 1]]);
	});
});

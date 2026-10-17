import { describe, expect, it } from 'vitest';
import { landmarkRoom } from './landmarks';
import { allowedRange, type CLane, type ContainRule } from './contain';

const RATE = 1000; // 1 sample = 1 ms
const bases = {};
const rule = (r: Partial<ContainRule> & { child: string; parent: string }): ContainRule => ({ slack_ms: 0, child_label: null, parent_label: null, ...r });
const lanes: CLane[] = [
	{ name: 'LM', items: [
		{ start: 1.2, end: 1.2, label: 'p_onset', point: true },
		{ start: 1.5, end: 1.5, label: 'V', point: true },
		{ start: 2.4, end: 2.4, label: 'p_onset', point: true }
	] },
	{ name: 'phones', items: [
		{ start: 1, end: 2, label: 'p' },
		{ start: 2, end: 3, label: 't' }
	] },
	{ name: 'words', items: [{ start: 0.5, end: 3.5, label: 'w' }] }
];
const room = (index: number, contain: ContainRule[] | null) =>
	landmarkRoom({ rules: contain ? { bases, contain } : null, lanes, lane: 'LM', index, sampleRate: RATE, endSample: 4000 });

describe('landmarkRoom', () => {
	it('with no rules: between its neighbours, a sample off each, and inside the file', () => {
		expect(room(0, null)).toEqual({ lo: 0, hi: 1499 });
		expect(room(1, null)).toEqual({ lo: 1201, hi: 2399 });
		expect(room(2, null)).toEqual({ lo: 1501, hi: 4000 });
	});
	it('a rule keeps it in the interval that holds it (an edge belongs to the interval, and the closed end counts)', () => {
		expect(room(1, [rule({ child: 'LM', parent: 'phones' })])).toEqual({ lo: 1201, hi: 2000 });
	});
	it('and the narrowest of several rules', () => {
		const r = room(1, [rule({ child: 'LM', parent: 'phones' }), rule({ child: 'LM', parent: 'words' })]);
		expect(r).toEqual({ lo: 1201, hi: 2000 });
	});
	it('a label rule: p_onset stays in the p, wherever the other phone is', () => {
		const lm = rule({ child: 'LM', parent: 'phones', child_label: '^(.+)_onset$', parent_label: '$1' });
		expect(room(0, [lm])).toEqual({ lo: 1000, hi: 1499 }); // in p [1000..2000], below the next landmark
		// the second p_onset is at 2.4, inside t: breaks the rule, so nothing holds it there
		expect(room(2, [lm])).toEqual({ lo: 1501, hi: 4000 });
	});
	it('slack widens the parent', () => {
		expect(room(1, [rule({ child: 'LM', parent: 'phones', slack_ms: 5 })]).hi).toBe(2005);
	});
	it('a landmark that already breaks its rule is free to be moved back in', () => {
		const wide = rule({ child: 'LM', parent: 'phones', child_label: '^(.+)_onset$', parent_label: 'z' });
		expect(room(0, [wide])).toEqual({ lo: 0, hi: 1499 });
	});
	it('a room that the rules and the neighbours leave empty is the sample the landmark is on', () => {
		const tight: CLane[] = [
			{ name: 'LM', items: [{ start: 1.0, end: 1.0, label: 'a', point: true }, { start: 1.001, end: 1.001, label: 'b', point: true }] },
			{ name: 'phones', items: [{ start: 1, end: 1.001, label: 'p' }] }
		];
		const r = landmarkRoom({ rules: { bases, contain: [rule({ child: 'LM', parent: 'phones' })] }, lanes: tight, lane: 'LM', index: 0, sampleRate: RATE, endSample: 2000 });
		expect(r).toEqual({ lo: 1000, hi: 1000 });
	});
});

describe('allowedRange', () => {
	it('is null when no rule covers the item', () => {
		expect(allowedRange({ bases, contain: [] }, lanes, 'LM', 0)).toBeNull();
		expect(allowedRange({ bases, contain: [rule({ child: 'other', parent: 'phones' })] }, lanes, 'LM', 0)).toBeNull();
	});
	it('a point on the edge of two phones may go anywhere in either', () => {
		const edge: CLane[] = [
			{ name: 'LM', items: [{ start: 2, end: 2, label: 'x', point: true }] },
			{ name: 'phones', items: [{ start: 1, end: 2, label: 'a' }, { start: 2, end: 3, label: 'b' }] }
		];
		expect(allowedRange({ bases, contain: [rule({ child: 'LM', parent: 'phones' })] }, edge, 'LM', 0)).toEqual({ lo: 1, hi: 3 });
		// with a label rule that only the first satisfies, only the first
		const only = rule({ child: 'LM', parent: 'phones', child_label: '^x$', parent_label: 'a' });
		expect(allowedRange({ bases, contain: [only] }, edge, 'LM', 0)).toEqual({ lo: 1, hi: 2 });
	});
});

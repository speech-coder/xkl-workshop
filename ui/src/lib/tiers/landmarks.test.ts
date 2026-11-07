import { describe, expect, it } from 'vitest';
import { insertProblem, landmarkRoom, lastSampleInside } from './landmarks';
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

describe('insertProblem', () => {
	const ask = (sample: number, contain: ContainRule[] | null, over: Partial<Parameters<typeof insertProblem>[0]> = {}) =>
		insertProblem({ rules: contain ? { bases, contain } : null, lanes, lane: 'LM', sample, sampleRate: RATE, endSample: 4000, ...over });

	it('a rule that names a lane this annotation does not have says nothing: a landmark can go anywhere in the recording', () => {
		const onlyLandmarks: CLane[] = [lanes[0]!];
		expect(insertProblem({ rules: { bases, contain: [rule({ child: 'LM', parent: 'phones' })] }, lanes: onlyLandmarks, lane: 'LM', sample: 3000, sampleRate: RATE, endSample: 4000 })).toBeNull();
		// with the lane there, the same place is refused
		expect(insertProblem({ rules: { bases, contain: [rule({ child: 'LM', parent: 'phones' })] }, lanes, lane: 'LM', sample: 3700, sampleRate: RATE, endSample: 4000 })).toMatch(/inside a phones interval/);
	});

	it('is fine inside the file, where there is no landmark, and where the rules are met', () => {
		expect(ask(1300, [rule({ child: 'LM', parent: 'phones' })])).toBeNull();
		expect(ask(1300, null)).toBeNull();
		expect(ask(0, null)).toBeNull();
		expect(ask(4000, null)).toBeNull();
	});

	it('refuses outside the file, and a recording that is not ready', () => {
		expect(ask(-1, null)).toMatch(/outside the recording/);
		expect(ask(4001, null)).toMatch(/outside the recording/);
		expect(ask(1300, null, { sampleRate: 0 })).toMatch(/not ready/);
	});

	it('refuses where this lane has a landmark already, to the sample', () => {
		expect(ask(1500, null)).toMatch(/already/);
		expect(ask(1501, null)).toBeNull();
		expect(ask(1499, null)).toBeNull();
	});

	it('refuses outside every interval that must hold it, naming the lane', () => {
		const inPhones = [rule({ child: 'LM', parent: 'phones' })];
		expect(ask(500, inPhones)).toBe('A LM landmark lies inside a phones interval, and none is here.');
		expect(ask(3200, inPhones)).toMatch(/phones/);
		expect(ask(3200, [rule({ child: 'LM', parent: 'words' })])).toBeNull(); // words run to 3.5
		expect(ask(3600, [rule({ child: 'LM', parent: 'words' })])).toMatch(/words/);
	});

	it('every rule that covers the lane is asked, a slack widens it, and the edge counts', () => {
		const both = [rule({ child: 'LM', parent: 'phones' }), rule({ child: 'LM', parent: 'words' })];
		expect(ask(600, both)).toMatch(/phones/);
		expect(ask(980, [rule({ child: 'LM', parent: 'phones', slack_ms: 30 })])).toBeNull();
		expect(ask(950, [rule({ child: 'LM', parent: 'phones', slack_ms: 30 })])).toMatch(/phones/);
		expect(ask(1000, [rule({ child: 'LM', parent: 'phones' })])).toBeNull();
		expect(ask(3000, [rule({ child: 'LM', parent: 'phones' })])).toBeNull();
	});

	it('a rule for another lane, a rule that goes by label, and an empty parent do not apply', () => {
		expect(ask(500, [rule({ child: 'other', parent: 'phones' })])).toBeNull();
		expect(ask(500, [rule({ child: 'LM', parent: 'phones', child_label: '^p' })])).toBeNull();
		const blank: CLane[] = [...lanes.slice(0, 1), { name: 'phones', items: [{ start: 0, end: 4, label: '  ' }] }];
		expect(ask(500, [rule({ child: 'LM', parent: 'phones' })], { lanes: blank })).toMatch(/phones/);
	});

	it('a lane with a base name is covered by the rule of its base', () => {
		const overflow: CLane[] = [{ name: 'LM 2', items: [] }, lanes[1]];
		expect(
			insertProblem({ rules: { bases: { 'LM 2': 'LM' }, contain: [rule({ child: 'LM', parent: 'phones' })] }, lanes: overflow, lane: 'LM 2', sample: 500, sampleRate: RATE, endSample: 4000 })
		).toMatch(/phones/);
	});
});

describe('lastSampleInside', () => {
	it('is never past the end of the file, and not short of it when the end is a whole sample', () => {
		expect(lastSampleInside(0.99999, 16000)).toBe(15999);
		expect(lastSampleInside(4, 16000)).toBe(64000);
		expect(lastSampleInside(0.57, 100)).toBe(57); // 0.57 * 100 is 56.99999999999999
		expect(lastSampleInside(4.35, 100)).toBe(435); // 434.99999999999994
		expect(lastSampleInside(1.1, 16000)).toBe(17600);
		for (const [x, r] of [[0.99999, 16000], [3.14159, 44100], [2.925, 16000], [0.0001, 8000]] as const) {
			expect(lastSampleInside(x, r) / r).toBeLessThanOrEqual(x + 1e-12);
		}
	});
});

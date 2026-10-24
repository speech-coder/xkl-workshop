import { describe, expect, it } from 'vitest';
import { planReplace } from './replace';
import { findMatches, noQuery, type Query, type SearchLane } from './search';

const e = (id: string, label: string, start: number, index = 1) => ({ id, label, start, end: start + 10, index });
const lanes: SearchLane[] = [
	{ name: 'ipa', item: 1, kind: 'interval', entries: [e('a:1:1', 'ba', 0), e('a:1:2', 'b', 20), e('a:1:3', 'xx', 40)] },
	{ name: 'word', item: 2, kind: 'interval', entries: [e('a:2:1', 'bad', 0)] },
	{ name: 'LM', item: 3, kind: 'point', entries: [e('1', 'b+', 5, 1)] }
];
const q = (over: Partial<Query>): Query => ({ ...noQuery(), ...over });
const plan = (query: Query, rep: string, item: number | null) => planReplace(findMatches(lanes, query), query, rep, item);

describe('planReplace', () => {
	it('changes the matches in the lane being edited, and counts those in other lanes without touching them', () => {
		const p = plan(q({ text: 'b' }), 'p', 1);
		expect(p.changes.map((c) => [c.match.id, c.text])).toEqual([['a:1:1', 'pa'], ['a:1:2', 'p']]);
		expect(p.otherLanes).toBe(2);
		expect(p.invalid).toBe(0);
	});

	it('is the landmark lane when that is the one edited', () => {
		const p = plan(q({ text: 'b' }), 'p', 3);
		expect(p.changes.map((c) => [c.match.kind, c.text])).toEqual([['point', 'p+']]);
		expect(p.otherLanes).toBe(3);
	});

	it('changes nothing when no lane is being edited (View mode)', () => {
		const p = plan(q({ text: 'b' }), 'p', null);
		expect(p.changes).toEqual([]);
		expect(p.otherLanes).toBe(4);
	});

	it('does not make a label empty, and says so and why', () => {
		const p = plan(q({ text: 'b' }), '', 1);
		expect(p.changes.map((c) => c.match.id)).toEqual(['a:1:1']);
		expect(p.invalid).toBe(1);
		expect(p.invalidWhy).toMatch(/empty/);
	});

	it('does not make a label of two lines', () => {
		const p = plan(q({ text: 'a' }), 'x\ny', 1);
		expect(p.changes).toEqual([]);
		expect(p.invalid).toBe(1);
		expect(p.invalidWhy).toMatch(/one line/);
	});

	it('leaves out a replacement that changes nothing', () => {
		const p = plan(q({ text: 'b' }), 'b', 1);
		expect(p.changes).toEqual([]);
		expect(p.invalid).toBe(0);
	});

	it('is nothing for no matches', () => {
		expect(plan(q({ text: 'zzz' }), 'p', 1)).toEqual({ changes: [], otherLanes: 0, invalid: 0, invalidWhy: null });
	});
});

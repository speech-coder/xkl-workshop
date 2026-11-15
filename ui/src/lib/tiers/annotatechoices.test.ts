import { describe, it, expect } from 'vitest';
import { laneChoices, timesProblem } from './annotatechoices';

const lanes = [
	{ item: 1, name: 'word', kind: 'interval' as const },
	{ item: 2, name: 'phone', kind: 'interval' as const },
	{ item: 3, name: 'burst', kind: 'point' as const }
];
const addable = [
	{ name: 'syllable', kind: 'interval' as const },
	{ name: 'stress', kind: 'point' as const },
	{ name: 'tone', kind: 'interval' as const, modifies: 'word', role: 'x' }
];

describe('laneChoices', () => {
	it('offers the interval lanes for a span, the edited one first, then the schema’s that are missing', () => {
		const c = laneChoices('span', lanes, addable, 2);
		expect(c.map((x) => [x.name, x.schema])).toEqual([['phone', false], ['word', false], ['syllable', true], ['tone', true]]);
		expect(c[0].item).toBe(2);
		expect(c[2].item).toBeNull();
		expect(c[3].modifies).toBe('word');
	});
	it('offers the landmark lanes for a point', () => {
		expect(laneChoices('point', lanes, addable, null).map((x) => [x.name, x.schema])).toEqual([['burst', false], ['stress', true]]);
	});
	it('keeps the lanes in order when none is being edited, and is empty when nothing fits', () => {
		expect(laneChoices('span', lanes, [], null).map((x) => x.name)).toEqual(['word', 'phone']);
		expect(laneChoices('point', [], [], null)).toEqual([]);
	});
	it('offers only the schema’s lanes when the annotation has none of the kind', () => {
		expect(laneChoices('span', [lanes[2]], addable, 3).map((x) => [x.name, x.schema])).toEqual([['syllable', true], ['tone', true]]);
	});
});

describe('timesProblem', () => {
	it('accepts a span inside the recording', () => {
		expect(timesProblem('span', 100, 200, 4000)).toBeNull();
		expect(timesProblem('span', 0, 4000, 4000)).toBeNull();
	});
	it('refuses an empty or backwards span, a negative start, a time past the end, and what is not a number', () => {
		expect(timesProblem('span', 200, 200, 4000)).not.toBeNull();
		expect(timesProblem('span', 300, 200, 4000)).not.toBeNull();
		expect(timesProblem('span', -1, 200, 4000)).not.toBeNull();
		expect(timesProblem('span', 100, 4001, 4000)).not.toBeNull();
		expect(timesProblem('span', NaN, 200, 4000)).not.toBeNull();
		expect(timesProblem('span', 1, NaN, 4000)).not.toBeNull();
	});
	it('allows the end of a recording whose length shows rounded up (the dialog shows two decimals)', () => {
		expect(timesProblem('span', 100, 4000.13, 4000.125)).toBeNull();
		expect(timesProblem('span', 100, 4000.14, 4000.125)).not.toBeNull();
		expect(timesProblem('point', 4000.13, NaN, 4000.125)).toBeNull();
	});
	it('a time needs no end', () => {
		expect(timesProblem('point', 100, NaN, 4000)).toBeNull();
		expect(timesProblem('point', 4001, NaN, 4000)).not.toBeNull();
	});
});

import { describe, expect, it } from 'vitest';
import { compile, findMatches, matchKey, noQuery, position, stepMatch, type Query, type SearchLane } from './search';

const e = (id: string, label: string, start: number, end: number | null = start + 10, index = 1) => ({ id, label, start, end, index });
const lanes: SearchLane[] = [
	{ name: 'ipa', item: 1, kind: 'interval', entries: [e('a:1:1', 'b̥ɐ̃ʲ', 0), e('a:1:3', 'Ba', 100), e('a:1:5', 'ab', 300)] },
	{ name: 'word', item: 2, kind: 'interval', entries: [e('a:2:1', 'bad', 0), e('a:2:2', ' b ', 200)] },
	{ name: 'LM', item: 3, kind: 'point', entries: [e('1', 'b+', 100, null, 1), e('2', 'g-', 250, null, 2)] }
];
const q = (over: Partial<Query>): Query => ({ ...noQuery(), ...over });
const ids = (query: Query) => findMatches(lanes, query).map((m) => `${m.lane}:${m.id}`);

describe('compile', () => {
	it('is nothing for nothing typed, and says why a regular expression is not one', () => {
		expect(compile(q({}))).toBeNull();
		const bad = compile(q({ text: '(', regex: true }));
		expect(bad && !bad.ok && bad.error.length > 0).toBe(true);
	});
});

describe('findMatches', () => {
	it('finds text inside a label, any case by default, in every lane, in time order and lane order', () => {
		expect(ids(q({ text: 'b' }))).toEqual(['ipa:a:1:1', 'word:a:2:1', 'ipa:a:1:3', 'LM:1', 'word:a:2:2', 'ipa:a:1:5']);
	});

	it('case matters only when asked', () => {
		expect(ids(q({ text: 'B', caseSensitive: true }))).toEqual(['ipa:a:1:3']);
		expect(ids(q({ text: 'B' })).length).toBe(6);
	});

	it('the whole label: ignoring spaces at its ends, and not part of one', () => {
		expect(ids(q({ text: 'b', wholeLabel: true }))).toEqual(['word:a:2:2']);
		expect(ids(q({ text: ' b', wholeLabel: true }))).toEqual(['word:a:2:2']);
	});

	it('one lane only, or all of them', () => {
		expect(ids(q({ text: 'b', lane: 'word' }))).toEqual(['word:a:2:1', 'word:a:2:2']);
		expect(ids(q({ text: 'b', lane: 'LM' }))).toEqual(['LM:1']);
		expect(ids(q({ text: 'b', lane: 'nope' }))).toEqual([]);
	});

	it('regular expressions, whole or partial, with the case rule', () => {
		expect(ids(q({ text: '^b[a-z]*$', regex: true }))).toEqual(['word:a:2:1', 'ipa:a:1:3', 'word:a:2:2']);
		expect(ids(q({ text: 'b|g', regex: true, wholeLabel: true, caseSensitive: true }))).toEqual(['word:a:2:2']);
		expect(ids(q({ text: '[A-Z]', regex: true, caseSensitive: true }))).toEqual(['ipa:a:1:3']);
		expect(ids(q({ text: '(', regex: true }))).toEqual([]);
	});

	it('is not fooled by regular-expression characters in plain text', () => {
		expect(ids(q({ text: '+' }))).toEqual(['LM:1']);
		expect(ids(q({ text: '.*' }))).toEqual([]);
	});

	it('compares after normalisation: a letter typed as base plus mark finds the precomposed one, and back', () => {
		const l: SearchLane[] = [{ name: 'w', item: 1, kind: 'interval', entries: [e('x', 'café', 0), e('y', 'café', 5)] }];
		expect(findMatches(l, q({ text: 'café' })).length).toBe(2);
		expect(findMatches(l, q({ text: 'café', regex: true })).length).toBe(2);
		expect(findMatches(l, q({ text: 'café', wholeLabel: true })).length).toBe(2);
	});

	it('finds a symbol with its marks, and not the bare letter inside others', () => {
		expect(ids(q({ text: 'b̥' }))).toEqual(['ipa:a:1:1']);
	});

	it('carries what the page needs to go there', () => {
		const m = findMatches(lanes, q({ text: 'g-' }))[0];
		expect(m).toMatchObject({ lane: 'LM', item: 3, kind: 'point', index: 2, start: 250, end: null, label: 'g-' });
	});
});

describe('stepMatch', () => {
	const ms = findMatches(lanes, q({ text: 'b' })); // starts 0, 0, 100, 100, 200, 300
	const key = (i: number) => matchKey(ms[i]);

	it('is nothing without matches', () => {
		expect(stepMatch([], { key: null, sample: 0 }, 1)).toBeNull();
	});

	it('from a selected match: the next and the previous in the list', () => {
		expect(stepMatch(ms, { key: key(1), sample: 0 }, 1)).toEqual({ match: ms[2], wrapped: false });
		expect(stepMatch(ms, { key: key(2), sample: 100 }, -1)).toEqual({ match: ms[1], wrapped: false });
	});

	it('past the last it comes round to the first, and the other way, and says so', () => {
		expect(stepMatch(ms, { key: key(5), sample: 300 }, 1)).toEqual({ match: ms[0], wrapped: true });
		expect(stepMatch(ms, { key: key(0), sample: 0 }, -1)).toEqual({ match: ms[5], wrapped: true });
	});

	it('with none selected: from the cursor, strictly after it or strictly before it', () => {
		expect(stepMatch(ms, { key: null, sample: 100 }, 1)?.match).toBe(ms[4]);
		expect(stepMatch(ms, { key: null, sample: 100 }, -1)?.match).toBe(ms[1]);
		expect(stepMatch(ms, { key: null, sample: -5 }, 1)?.match).toBe(ms[0]);
	});

	it('with none selected and none beyond the cursor: round to the other end, and says so', () => {
		expect(stepMatch(ms, { key: null, sample: 999 }, 1)).toEqual({ match: ms[0], wrapped: true });
		expect(stepMatch(ms, { key: null, sample: 0 }, -1)).toEqual({ match: ms[5], wrapped: true });
	});

	it('a selection that is no longer a match is not a position: it goes by the cursor', () => {
		expect(stepMatch(ms, { key: 'interval:9:gone', sample: 150 }, 1)?.match).toBe(ms[4]);
	});

	it('a single match steps to itself, wrapped', () => {
		const one = findMatches(lanes, q({ text: 'g-' }));
		expect(stepMatch(one, { key: matchKey(one[0]), sample: 250 }, 1)).toEqual({ match: one[0], wrapped: true });
	});
});

describe('position', () => {
	const ms = findMatches(lanes, q({ text: 'b' }));
	it('says which of how many, or how many', () => {
		expect(position(ms, matchKey(ms[2]))).toBe('3 of 6');
		expect(position(ms, null)).toBe('6 matches');
		expect(position(ms.slice(0, 1), null)).toBe('1 match');
		expect(position([], null)).toBe('No matches');
	});
});

import { replaceIn } from './search';

describe('replaceIn', () => {
	const rq = (over: Partial<Query>) => q(over);

	it('is null for a label that does not match, or no query', () => {
		expect(replaceIn('abc', rq({ text: 'x' }), 'y')).toBeNull();
		expect(replaceIn('abc', rq({}), 'y')).toBeNull();
		expect(replaceIn('abc', rq({ text: '(', regex: true }), 'y')).toBeNull();
	});

	it('replaces every occurrence in the label, any case unless asked', () => {
		expect(replaceIn('Abab', rq({ text: 'ab' }), 'X')).toBe('XX');
		expect(replaceIn('Abab', rq({ text: 'ab', caseSensitive: true }), 'X')).toBe('AbX');
	});

	it('plain text is literal, on both sides: no characters of a pattern or a replacement are special', () => {
		expect(replaceIn('a.b', rq({ text: '.' }), '$&$&')).toBe('a$&$&b');
		expect(replaceIn('a+b', rq({ text: '+' }), '$1')).toBe('a$1b');
	});

	it('the whole label is replaced, not part of it, ignoring spaces at its ends', () => {
		expect(replaceIn(' b ', rq({ text: 'b', wholeLabel: true }), 'p')).toBe('p');
		expect(replaceIn('bb', rq({ text: 'b', wholeLabel: true }), 'p')).toBeNull();
	});

	it('a regular expression takes groups and the matched text in the replacement', () => {
		expect(replaceIn('ba', rq({ text: '(b)(a)', regex: true }), '$2$1')).toBe('ab');
		expect(replaceIn('ba', rq({ text: 'b', regex: true }), '[$&]')).toBe('[b]a');
		expect(replaceIn('ba', rq({ text: '(?<x>b)', regex: true }), '<$<x>>')).toBe('<b>a');
		expect(replaceIn('bat', rq({ text: 'b|t', regex: true }), '')).toBe('a');
	});

	it('works on normalised text: precomposed and base+mark both match, and the result is NFC', () => {
		expect(replaceIn('café au', rq({ text: 'café' }), 'tea')).toBe('tea au');
		expect(replaceIn('x', rq({ text: 'x' }), 'é')).toBe('é');
	});

	it('the replacement is what was typed, an IPA symbol with its marks included', () => {
		expect(replaceIn('b̥ɐ̃ʲ', rq({ text: 'ɐ̃' }), 'ɑ̃')).toBe('b̥ɑ̃ʲ'.normalize('NFC'));
	});
});

describe('replaceIn takes the same input as the search that found the label', () => {
	const r = (label: string, query: Query, rep = 'X') => replaceIn(label, query, rep);

	it('plain whole label: spaces at the ends of the query do not matter, as in the search', () => {
		expect(compile(q({ text: ' b', wholeLabel: true }))).toMatchObject({ ok: true });
		expect(r('b', q({ text: ' b', wholeLabel: true }))).toBe('X');
		expect(r(' b ', q({ text: 'b ', wholeLabel: true }))).toBe('X');
	});

	it('regular expression: a label with spaces at its ends that the search finds is replaced', () => {
		expect(r(' b ', q({ text: '^b$', regex: true }))).toBe('X');
		expect(r(' b ', q({ text: 'b', regex: true }))).toBe('X');
	});

	it('every label the search reports can be replaced, whatever the options', () => {
		const labels = ['b', ' b ', 'ab', 'B', 'a b'];
		for (const regex of [false, true])
			for (const wholeLabel of [false, true])
				for (const caseSensitive of [false, true])
					for (const text of ['b', ' b', 'b ', '^b$']) {
						const query = q({ text, regex, wholeLabel, caseSensitive });
						const c = compile(query);
						if (!c || !c.ok) continue;
						for (const l of labels) {
							if (c.test(l)) expect(r(l, query), JSON.stringify([l, query])).not.toBeNull();
						}
					}
	});

	it('plain text inside a label keeps the label\'s spaces', () => {
		expect(r(' ab ', q({ text: 'a' }))).toBe(' Xb ');
	});
});

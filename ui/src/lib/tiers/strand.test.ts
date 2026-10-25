import { describe, expect, it } from 'vitest';
import { strandRoom } from './strand';
import type { CLane, ContainRule } from './contain';

const rule = (r: Partial<ContainRule> & { child: string; parent: string }): ContainRule => ({ slack_ms: 0, child_label: null, parent_label: null, ...r });
const lm = (name: string, ...xs: [number, string][]): CLane => ({ name, items: xs.map(([start, label]) => ({ start, end: start, label, point: true })) });
const bases = { phones: 'phones', LM: 'LM', 'phones 2': 'phones' };
const room = (contain: ContainRule[] | null, landmarks: CLane[], prevLabel: string, nextLabel: string, lane = 'phones', lanes: CLane[] = []) =>
	strandRoom({
		rules: contain ? { bases, contain } : null,
		landmarks,
		lanes,
		lane,
		prev: { start: 1, end: 2, label: prevLabel },
		next: { start: 2, end: 3, label: nextLabel }
	});
const inPhones = [rule({ child: 'LM', parent: 'phones' })];

describe('strandRoom', () => {
	it('is nothing without rules, or without landmarks', () => {
		expect(room(null, [lm('LM', [1.5, 'V'])], 'a', '')).toBeNull();
		expect(room([], [lm('LM', [1.5, 'V'])], 'a', '')).toBeNull();
		expect(room(inPhones, [], 'a', '')).toBeNull();
		expect(room(inPhones, [lm('LM')], 'a', '')).toBeNull();
	});

	it('a landmark held by the interval before, with none that can take it after: the boundary may not go before it', () => {
		expect(room(inPhones, [lm('LM', [1.4, 'V'])], 'a', '')).toEqual({ lo: 1.4, hi: Infinity });
		// the latest of several
		expect(room(inPhones, [lm('LM', [1.4, 'V'], [1.7, 'W'])], 'a', '')).toEqual({ lo: 1.7, hi: Infinity });
	});

	it('and from the other side: held by the one after, none before: it may not go past it', () => {
		expect(room(inPhones, [lm('LM', [2.4, 'V'])], '', 'b')).toEqual({ lo: -Infinity, hi: 2.4 });
		expect(room(inPhones, [lm('LM', [2.4, 'V'], [2.2, 'W'])], '', 'b')).toEqual({ lo: -Infinity, hi: 2.2 });
	});

	it('is free when the other interval can take the landmark, whichever way it goes', () => {
		expect(room(inPhones, [lm('LM', [1.4, 'V'], [2.4, 'W'])], 'a', 'b')).toBeNull();
	});

	it('a landmark that nothing holds now, or that is nowhere near, does not limit it', () => {
		expect(room(inPhones, [lm('LM', [0.5, 'V'], [3.5, 'W'])], 'a', '')).toBeNull();
		// held by neither: prev has no label, so it is outside already
		expect(room(inPhones, [lm('LM', [1.4, 'V'])], '', '')).toBeNull();
		expect(room(inPhones, [lm('LM', [1.4, 'V'])], '  ', 'b')).toBeNull();
	});

	it('a landmark in the interval after that nothing can hold is limited by nothing, and a lane is never its own parent', () => {
		expect(room(inPhones, [lm('LM', [2.4, 'V'])], '', '')).toBeNull();
		expect(room(inPhones, [lm('LM', [2.4, 'V'])], '  ', '  ')).toBeNull();
		// a landmark lane named like the lane the boundary is in (a rule that names it as child and as parent)
		const same = [rule({ child: 'phones', parent: 'phones' })];
		expect(room(same, [lm('phones', [1.4, 'V'])], 'a', '')).toBeNull();
	});

	it('a landmark on the boundary is held by both, and stays held by whichever can take it', () => {
		expect(room(inPhones, [lm('LM', [2, 'V'])], 'a', 'b')).toBeNull();
		expect(room(inPhones, [lm('LM', [2, 'V'])], 'a', '')).toEqual({ lo: 2, hi: Infinity }); // only prev can: pinned there
		expect(room(inPhones, [lm('LM', [2, 'V'])], '', 'b')).toEqual({ lo: -Infinity, hi: 2 });
	});

	it('a slack widens what holds it, and the limit is that much short of the landmark', () => {
		const slack = [rule({ child: 'LM', parent: 'phones', slack_ms: 30 })];
		expect(room(slack, [lm('LM', [1.4, 'V'])], 'a', '')?.lo).toBeCloseTo(1.37, 9);
		expect(room(slack, [lm('LM', [2.4, 'V'])], '', 'b')?.hi).toBeCloseTo(2.43, 9);
		// a landmark just past the end of the interval is held through the slack
		expect(room(slack, [lm('LM', [2.02, 'V'])], 'a', '')?.lo).toBeCloseTo(1.99, 9);
		expect(room(inPhones, [lm('LM', [2.02, 'V'])], 'a', '')).toBeNull();
	});

	it('a rule that goes by label: a "p_onset" is held only by a "p", and only that one is limited', () => {
		const byLabel = [rule({ child: 'LM', parent: 'phones', child_label: '^(.+)_onset$', parent_label: '$1' })];
		const marks = [lm('LM', [1.4, 'p_onset'], [2.6, 't_onset'], [1.6, 'V'])];
		// prev "p" holds p_onset at 1.4 and next "t" cannot (it wants "p"); next "t" holds t_onset at 2.6 and prev "p"
		// cannot: the boundary may not go before the one or past the other
		expect(room(byLabel, marks, 'p', 't')).toEqual({ lo: 1.4, hi: 2.6 });
		expect(room(byLabel, [lm('LM', [1.4, 'p_onset'])], 'p', 't')).toEqual({ lo: 1.4, hi: Infinity });
		// next "p" could take it: free (and t_onset at 2.6 is held by next only if it is "t")
		expect(room(byLabel, [lm('LM', [1.4, 'p_onset'])], 'p', 'p')).toBeNull();
		// t_onset in the next "t", prev "p" cannot take it: it may not go past it
		expect(room(byLabel, [lm('LM', [2.6, 't_onset'])], 'p', 't')).toEqual({ lo: -Infinity, hi: 2.6 });
		// a landmark the pattern does not name is not covered by the rule at all
		expect(room(byLabel, [lm('LM', [1.4, 'V'])], 'p', '')).toBeNull();
	});

	it('every rule that covers the lane limits it, and the narrowest wins', () => {
		const two = [rule({ child: 'LM', parent: 'phones' }), rule({ child: 'LM2', parent: 'phones' })];
		const r = room(two, [lm('LM', [1.4, 'V']), lm('LM2', [1.8, 'W'])], 'a', '');
		expect(r).toEqual({ lo: 1.8, hi: Infinity });
	});

	it('only lanes the rule names: not another parent, not the lane itself, an overflow lane by its base', () => {
		expect(room([rule({ child: 'LM', parent: 'words' })], [lm('LM', [1.4, 'V'])], 'a', '')).toBeNull();
		expect(room(inPhones, [lm('other', [1.4, 'V'])], 'a', '')).toBeNull();
		expect(room(inPhones, [lm('LM', [1.4, 'V'])], 'a', '', 'phones 2')).toEqual({ lo: 1.4, hi: Infinity });
		// an interval lane is not a landmark lane
		expect(room(inPhones, [{ name: 'LM', items: [{ start: 1.4, end: 1.6, label: 'V' }] }], 'a', '')).toBeNull();
	});

	it('an unreadable label pattern covers nothing, rather than stopping everything', () => {
		expect(room([rule({ child: 'LM', parent: 'phones', child_label: '(', parent_label: '$1' })], [lm('LM', [1.4, 'V'])], 'a', '')).toBeNull();
	});
});

describe('strandRoom, when another lane the rule names may hold the landmark', () => {
	const star = [rule({ child: 'LM', parent: 'phones*' })];
	const lane2 = (...xs: [number, number, string][]): CLane => ({ name: 'phones 2', items: xs.map(([start, end, label]) => ({ start, end, label })) });
	const V = [lm('LM', [1.4, 'V'])];

	it('a landmark that an interval of another such lane holds is not stranded, so does not limit the boundary', () => {
		expect(room(star, V, 'a', '', 'phones', [lane2([1.2, 1.8, 'x'])])).toBeNull();
		// from the other side
		expect(room(star, [lm('LM', [2.4, 'V'])], '', 'b', 'phones', [lane2([2.2, 2.8, 'x'])])).toBeNull();
	});

	it('but only one that does hold it: labelled, and in reach (the slack counts, and so does the edge)', () => {
		expect(room(star, V, 'a', '', 'phones', [lane2([1.2, 1.8, ''])])).toEqual({ lo: 1.4, hi: Infinity }); // no label: holds nothing
		expect(room(star, V, 'a', '', 'phones', [lane2([1.5, 1.8, 'x'])])).toEqual({ lo: 1.4, hi: Infinity }); // not near
		expect(room(star, V, 'a', '', 'phones', [lane2([1.0, 1.4, 'x'])])).toBeNull(); // the landmark is on its edge
		expect(room(star, V, 'a', '', 'phones', [lane2([1.0, 1.39, 'x'])])).toEqual({ lo: 1.4, hi: Infinity });
		const slack = [rule({ child: 'LM', parent: 'phones*', slack_ms: 20 })];
		expect(room(slack, V, 'a', '', 'phones', [lane2([1.0, 1.39, 'x'])])).toBeNull();
	});

	it('a lane the rule does not name, and this lane\'s own intervals, do not hold it', () => {
		expect(room(star, V, 'a', '', 'phones', [{ name: 'words', items: [{ start: 1, end: 2, label: 'w' }] }])).toEqual({ lo: 1.4, hi: Infinity });
		expect(room(star, V, 'a', '', 'phones', [{ name: 'phones', items: [{ start: 1, end: 2, label: 'a' }] }])).toEqual({ lo: 1.4, hi: Infinity });
		// a landmark lane is not a holder
		expect(room(star, V, 'a', '', 'phones', [{ name: 'phones 2', items: [{ start: 1.4, end: 1.4, label: 'x', point: true }] }])).toEqual({ lo: 1.4, hi: Infinity });
	});

	it('with a label rule the other interval must be the one the rule asks for', () => {
		const byLabel = [rule({ child: 'LM', parent: 'phones*', child_label: '^(.+)_onset$', parent_label: '$1' })];
		const P = [lm('LM', [1.4, 'p_onset'])];
		expect(room(byLabel, P, 'p', 't', 'phones', [lane2([1.0, 1.8, 'p'])])).toBeNull();
		expect(room(byLabel, P, 'p', 't', 'phones', [lane2([1.0, 1.8, 't'])])).toEqual({ lo: 1.4, hi: Infinity });
	});
});

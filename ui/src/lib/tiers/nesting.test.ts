import { describe, expect, it } from 'vitest';
import { describe as say, disagreements, issueKey, pairsOf, type CheckLane, type NestingRules } from './nesting';

const RATE = 1000; // 1 sample = 1 ms
const TOL = 2;

/** A lane from the times (samples) of its boundaries, tier from 0 to `end`, every interval labelled. */
function lane(name: string, inner: number[], end = 1000, labels?: string[]): CheckLane {
	const cutsAt = [0, ...inner, end];
	const names = labels ?? cutsAt.slice(0, -1).map((_, i) => `${name}${i + 1}`);
	return {
		name,
		edges: [0, end],
		count: cutsAt.length - 1,
		labelled: cutsAt.slice(0, -1).map((s, i) => ({ start: s, end: cutsAt[i + 1] })).filter((_, i) => names[i].trim() !== ''),
		boundaries: inner.map((s, i) => ({ bound: i + 1, sample: s, label: `${names[i]} and ${names[i + 1]}` }))
	};
}
const bases: NestingRules['bases'] = { words: 'words', 'words 2': 'words', phones: 'phones', LM: 'LM', canonical: 'canonical', realized: 'realized' };
const none: NestingRules = { bases, nests: [], siblings: [], infer: { nesting: false, min_share: 0.8 } };
const words = lane('words', [300, 600], 1000, ['a', 'b', 'c']);
const phones = lane('phones', [100, 200, 300, 450, 600, 800]);

describe('pairsOf', () => {
	it('is nothing declared and nothing inferred when the schema says nothing and inference is off', () => {
		expect(pairsOf(none, [words, phones], TOL)).toEqual([]);
	});

	it('what is declared: parent over child, by lane pattern, an overflow lane by its base', () => {
		const lanes = [words, lane('words 2', [500]), phones];
		const r: NestingRules = { ...none, nests: [{ parent: 'words', child: 'phon*' }] };
		expect(pairsOf(r, lanes, TOL)).toEqual([
			{ parent: 'words', child: 'phones', kind: 'nests' },
			{ parent: 'words 2', child: 'phones', kind: 'nests' }
		]);
		// not the other way, and not a lane over itself or over its own overflow
		expect(pairsOf({ ...none, nests: [{ parent: 'words*', child: 'words*' }] }, lanes, TOL)).toEqual([]);
	});

	it('siblings declared: each pair of the group once, whatever the order', () => {
		const lanes = [lane('canonical', [300]), lane('realized', [300]), lane('words', [300])];
		const r: NestingRules = { ...none, siblings: [['canonical', 'realized', 'words']] };
		expect(pairsOf(r, lanes, TOL).map((p) => [p.parent, p.child, p.kind])).toEqual([
			['canonical', 'realized', 'siblings'],
			['canonical', 'words', 'siblings'],
			['realized', 'words', 'siblings']
		]);
		expect(pairsOf({ ...none, siblings: [['canonical', 'realized'], ['realized', 'canonical']] }, lanes, TOL)).toHaveLength(1);
	});

	it('infers what is not declared: P nests C when P has fewer intervals and most of its words are runs of C', () => {
		const infer = { ...none, infer: { nesting: true, min_share: 0.8 } };
		expect(pairsOf(infer, [words, phones], TOL)).toEqual([{ parent: 'words', child: 'phones', kind: 'nests' }]);
		// not the other way (the parent has the fewer)
		expect(pairsOf(infer, [phones, words], TOL)).toEqual([{ parent: 'words', child: 'phones', kind: 'nests' }]);
		// 2 ms is the tolerance, 3 ms is not
		const off = lane('phones', [100, 200, 303, 450, 600, 800]);
		expect(pairsOf({ ...infer, infer: { nesting: true, min_share: 1 } }, [words, lane('phones', [100, 200, 302, 450, 598, 800])], TOL)).toHaveLength(1);
		expect(pairsOf({ ...infer, infer: { nesting: true, min_share: 1 } }, [words, off], TOL)).toEqual([]);
	});

	it('the share asked for decides it: here one of three words is a run of phones (the 300 is 3 off)', () => {
		const lanes = [words, lane('phones', [100, 200, 303, 450, 600, 800])];
		expect(pairsOf({ ...none, infer: { nesting: true, min_share: 0.3 } }, lanes, TOL)).toHaveLength(1);
		expect(pairsOf({ ...none, infer: { nesting: true, min_share: 0.4 } }, lanes, TOL)).toEqual([]);
	});

	it('infers lanes with as many intervals and boundaries to match as siblings', () => {
		const infer = { ...none, infer: { nesting: true, min_share: 0.8 } };
		const a = lane('canonical', [100, 400, 700]);
		const b = lane('realized', [100, 401, 700]);
		expect(pairsOf(infer, [a, b], TOL)).toEqual([{ parent: 'canonical', child: 'realized', kind: 'siblings' }]);
		expect(pairsOf(infer, [a, lane('realized', [100, 400, 700, 900])], TOL).filter((p) => p.kind === 'siblings')).toEqual([]);
	});

	it('a declared kind keeps that kind from being inferred, the other kind is still inferred', () => {
		const infer = { ...none, infer: { nesting: true, min_share: 0.8 } };
		const lanes = [words, phones, lane('canonical', [300, 600], 1000, ['x', 'y', 'z'])];
		const declared = pairsOf({ ...infer, nests: [{ parent: 'words', child: 'phones' }] }, lanes, TOL);
		expect(declared.filter((p) => p.kind === 'nests')).toEqual([{ parent: 'words', child: 'phones', kind: 'nests' }]);
		expect(declared.filter((p) => p.kind === 'siblings').map((p) => [p.parent, p.child].sort())).toContainEqual(['canonical', 'words']);
	});

	it('siblings declared keep siblings from being inferred, and nests are still inferred', () => {
		const infer = { ...none, infer: { nesting: true, min_share: 0.8 } };
		const lanes = [words, phones, lane('canonical', [300, 600], 1000, ['x', 'y', 'z']), lane('realized', [300, 600], 1000, ['p', 'q', 'r'])];
		const r = pairsOf({ ...infer, siblings: [['canonical', 'words']] }, lanes, TOL);
		const sibs = r.filter((p) => p.kind === 'siblings').map((p) => [p.parent, p.child].sort());
		expect(sibs).toEqual([['canonical', 'words']]);
		expect(r.filter((p) => p.kind === 'nests').length).toBeGreaterThan(0);
	});

	it('a lane with no labelled interval is nobody\'s parent', () => {
		const empty = lane('words', [300, 600], 1000, ['', '', '']);
		expect(pairsOf({ ...none, infer: { nesting: true, min_share: 0.8 } }, [empty, phones], TOL)).toEqual([]);
	});
});

describe('disagreements', () => {
	const pair = [{ parent: 'words', child: 'phones', kind: 'nests' as const }];

	it('a boundary of the parent with no boundary of the child within the tolerance', () => {
		const ph = lane('phones', [100, 200, 303, 450, 600, 800]);
		const d = disagreements(pair, [words, ph], TOL);
		expect(d).toHaveLength(1);
		expect(d[0]).toMatchObject({ parent: 'words', child: 'phones', bound: 1, sample: 300, nearest: 303, distance: 3, label: 'a and b' });
	});

	it('the tolerance is inclusive, and the child\'s ends count', () => {
		expect(disagreements(pair, [words, lane('phones', [100, 302, 450, 598, 800])], TOL)).toEqual([]);
		expect(disagreements(pair, [words, lane('phones', [100, 303, 450, 598, 800])], TOL).map((x) => x.sample)).toEqual([300]);
		// a word boundary at the very end of a child lane that has none of its own there
		const endWords = lane('words', [995], 1000, ['a', 'b']);
		expect(disagreements(pair, [endWords, lane('phones', [100, 500], 1000)], TOL).map((x) => x.nearest)).toEqual([1000]);
		expect(disagreements(pair, [endWords, lane('phones', [100, 500], 1000)], TOL)[0].distance).toBe(5);
	});

	it('a child with no boundary at all: nothing is near', () => {
		const bare: CheckLane = { name: 'phones', edges: [0, 1000], count: 1, labelled: [], boundaries: [] };
		const d = disagreements(pair, [lane('words', [500], 1000), bare], TOL);
		expect(d).toHaveLength(1);
		expect(d[0].nearest === 0 || d[0].nearest === 1000).toBe(true); // the ends of its tier are boundaries
		const noEdges: CheckLane = { ...bare, edges: [0, 1000] };
		expect(disagreements([], [noEdges], TOL)).toEqual([]);
	});

	it('is in the order of the recording, whichever pair they come from', () => {
		const ph = lane('phones', [100, 200, 303, 450, 610, 800]);
		const w = lane('words', [300, 600], 1000, ['a', 'b', 'c']);
		expect(disagreements(pair, [w, ph], TOL).map((x) => x.sample)).toEqual([300, 600]);
	});

	it('siblings: a boundary one lane has and the other lacks, once; two that are each other\'s nearest, as one', () => {
		const sib = [{ parent: 'canonical', child: 'realized', kind: 'siblings' as const }];
		const a = lane('canonical', [100, 400, 700]);
		const b = lane('realized', [100, 405, 700]);
		const d = disagreements(sib, [a, b], TOL);
		expect(d).toHaveLength(1);
		expect(d[0]).toMatchObject({ parent: 'canonical', sample: 400, nearest: 405, distance: 5 });
		// one that has no counterpart at all, from the lane that has it
		const c = lane('realized', [100, 700]);
		expect(disagreements(sib, [a, c], TOL).map((x) => [x.parent, x.sample])).toEqual([['canonical', 400]]);
		expect(disagreements(sib, [c, a], TOL).map((x) => [x.parent, x.sample])).toEqual([['canonical', 400]]);
		// the other way round: the second lane has the extra one
		const e = lane('realized', [100, 250, 400, 700]);
		expect(disagreements(sib, [a, e], TOL).map((x) => [x.parent, x.sample])).toEqual([['realized', 250]]);
	});

	it('is in the order of the recording across pairs: an earlier disagreement found in a later pair comes first', () => {
		const two = [
			{ parent: 'words', child: 'phones', kind: 'nests' as const },
			{ parent: 'canonical', child: 'realized', kind: 'siblings' as const }
		];
		const lanes = [lane('words', [300], 1000, ['a', 'b']), lane('phones', [100, 310]), lane('canonical', [100, 500]), lane('realized', [100, 700])];
		expect(disagreements(two, lanes, TOL).map((x) => [x.parent, x.sample])).toEqual([['words', 300], ['canonical', 500]]); // 500 and 700 are each other's nearest: one
		const early = [lane('words', [300], 1000, ['a', 'b']), lane('phones', [100, 310]), lane('canonical', [100, 150]), lane('realized', [100, 900])];
		expect(disagreements(two, early, TOL).map((x) => x.sample)).toEqual([150, 300, 900]);
	});

	it('says nothing for a pair whose lane is not there', () => {
		expect(disagreements([{ parent: 'words', child: 'gone', kind: 'nests' }], [words], TOL)).toEqual([]);
		expect(disagreements([], [words, phones], TOL)).toEqual([]);
	});

	it('the real case: a word that ends 29 ms from the nearest phone boundary', () => {
		const rate = 16000;
		const w = lane('words', [Math.round(0.8974 * rate)], Math.round(2 * rate), ['resti', 'in']);
		const ph = lane('phones', [Math.round(0.868 * rate), Math.round(0.93 * rate)], Math.round(2 * rate));
		const d = disagreements([{ parent: 'words', child: 'phones', kind: 'nests' }], [w, ph], Math.round(0.002 * rate));
		expect(d).toHaveLength(1);
		expect(Math.round((d[0].distance / rate) * 1000 * 10) / 10).toBe(29.4);
		expect(say(d[0], rate)).toBe('words, resti and in, at 0.897 s: the nearest boundary of phones is 29.4 ms before.');
	});
});

describe('a tier with no intervals', () => {
	const empty: CheckLane = { name: 'empty', edges: [0, 0], labelled: [], count: 0, boundaries: [] };

	it('is paired with nobody, declared or inferred, and is nobody\'s child', () => {
		const infer: NestingRules = { bases: { ...bases, empty: 'empty' }, nests: [{ parent: 'words', child: 'empty' }], siblings: [['words', 'empty']], infer: { nesting: true, min_share: 0.8 } };
		expect(pairsOf(infer, [words, empty, phones], TOL).some((p) => p.parent === 'empty' || p.child === 'empty')).toBe(false);
		expect(disagreements([{ parent: 'words', child: 'empty', kind: 'nests' }], [words, empty], TOL)).toEqual([]);
	});

	it('leaves the others as they were', () => {
		const pairs = [{ parent: 'words', child: 'phones', kind: 'nests' as const }];
		expect(disagreements(pairs, [empty, words, phones], TOL)).toEqual(disagreements(pairs, [words, phones], TOL));
	});
});

describe('issueKey', () => {
	it('tells apart one boundary of a parent that disagrees with two child lanes', () => {
		const w = lane('words', [300, 600], 1000, ['a', 'b', 'c']);
		const p1 = lane('phones', [100, 450, 800]);
		const p2 = lane('LM', [100, 450, 800]);
		const d = disagreements(
			[
				{ parent: 'words', child: 'phones', kind: 'nests' },
				{ parent: 'words', child: 'LM', kind: 'nests' }
			],
			[w, p1, p2],
			TOL
		);
		const atFirst = d.filter((x) => x.bound === 1);
		expect(atFirst).toHaveLength(2);
		expect(new Set(atFirst.map(issueKey)).size).toBe(2);
		expect(new Set(d.map(issueKey)).size).toBe(d.length);
	});
});

describe('say', () => {
	it('says where, what it divides, and how far; or that the other lane has none', () => {
		const d = { parent: 'words', child: 'phones', kind: 'nests' as const, bound: 2, sample: 1500, label: 'b and c', nearest: 1520, distance: 20 };
		expect(say(d, RATE)).toBe('words, b and c, at 1.500 s: the nearest boundary of phones is 20.0 ms after.');
		expect(say({ ...d, nearest: null, distance: Infinity }, RATE)).toBe('words, b and c, at 1.500 s: phones has no boundary.');
	});
});

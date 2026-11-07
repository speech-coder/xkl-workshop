import { describe, expect, it } from 'vitest';
import { canUndo, editCount, inOneStep, liveIntervals, noEdits, undo, type Edits, type FileTier } from './edits';
import { applyDelete, planDelete, type DeleteContext } from './remove';

const src = 'a_LEXI.TextGrid';
const words: FileTier & { name: string } = {
	item: 1,
	name: 'words',
	intervals: [
		{ t0_s: 0, t1_s: 1, text: 'a' },
		{ t0_s: 1, t1_s: 2, text: 'b' },
		{ t0_s: 2, t1_s: 3, text: 'c' }
	]
};
const phones: FileTier & { name: string } = {
	item: 2,
	name: 'phones',
	intervals: [
		{ t0_s: 0, t1_s: 1, text: 'a1' },
		{ t0_s: 1, t1_s: 1.5, text: 'b1' },
		{ t0_s: 1.5, t1_s: 2, text: 'b2' },
		{ t0_s: 2, t1_s: 3, text: 'c1' }
	]
};
const landmarks = [
	{
		item: 3,
		name: 'LM',
		points: [
			{ index: 1, t_s: 0.5, text: 'V' },
			{ index: 2, t_s: 1.2, text: 'W' },
			{ index: 3, t_s: 1.8, text: 'X' }
		]
	}
];
// words boundary 1 (t=1) goes with phones boundary 1; words boundary 2 (t=2) with phones boundary 3
const pairs: Record<string, { item: number; bound: number }[]> = {
	'1:1': [{ item: 2, bound: 1 }],
	'1:2': [{ item: 2, bound: 3 }],
	'2:1': [{ item: 1, bound: 1 }],
	'2:3': [{ item: 1, bound: 2 }]
};
const ctx = (edits: Edits = noEdits(), linked = (item: number, bound: number) => pairs[`${item}:${bound}`] ?? []): DeleteContext => ({
	source: src,
	edits,
	tiers: [words, phones],
	landmarks,
	linked
});
const live = (c: DeleteContext, tier: FileTier) => liveIntervals(c.edits, src, tier).map((iv) => [iv.index, iv.t0, iv.t1, iv.text]);

describe('planDelete', () => {
	it('an interval: what goes, what takes its place, the other lanes\' boundaries at the same instant, and the landmarks inside', () => {
		const p = planDelete(ctx(), [{ item: 1, kind: 'interval', index: 2 }]);
		expect(p.targets).toEqual([{ item: 1, kind: 'interval', index: 2, lane: 'words', label: 'b', start: 1, end: 2, absorbedBy: { label: 'a', index: 1 } }]);
		expect(p.refused).toBe(0);
		expect(p.linked.map((t) => [t.lane, t.label])).toEqual([['phones', 'b1']]);
		expect(p.landmarks.map((l) => [l.lane, l.text])).toEqual([['LM', 'W'], ['LM', 'X']]);
	});

	it('the first interval is taken over by the next, and the boundary that goes is the one after it', () => {
		const p = planDelete(ctx(), [{ item: 1, kind: 'interval', index: 1 }]);
		expect(p.targets[0].absorbedBy).toEqual({ label: 'b', index: 2 });
		expect(p.linked.map((t) => t.label)).toEqual(['b1']); // the boundary at t=1, as the interval after it
		expect(p.landmarks.map((l) => l.text)).toEqual(['V']);
	});

	it('no rules, no linked lanes', () => {
		const p = planDelete(ctx(noEdits(), () => []), [{ item: 1, kind: 'interval', index: 2 }]);
		expect(p.linked).toEqual([]);
	});

	it('a landmark at the very start of the deleted interval is inside it; one at its end belongs to the next', () => {
		const c = { ...ctx(), landmarks: [{ item: 3, name: 'LM', points: [{ index: 1, t_s: 1, text: 'AT_START' }, { index: 2, t_s: 2, text: 'AT_END' }] }] };
		const p = planDelete(c, [{ item: 1, kind: 'interval', index: 2 }]);
		expect(p.landmarks.map((l) => l.text)).toEqual(['AT_START']);
	});

	it('a landmark: it goes, with nothing linked and nothing stranded', () => {
		const p = planDelete(ctx(), [{ item: 3, kind: 'point', index: 2 }]);
		expect(p.targets).toEqual([{ item: 3, kind: 'point', index: 2, lane: 'LM', label: 'W', start: 1.2, end: 1.2, absorbedBy: null }]);
		expect(p.linked).toEqual([]);
		expect(p.landmarks).toEqual([]);
	});

	it('a landmark that is itself deleted is not one that is left behind', () => {
		const p = planDelete(ctx(), [
			{ item: 1, kind: 'interval', index: 2 },
			{ item: 3, kind: 'point', index: 2 }
		]);
		expect(p.landmarks.map((l) => l.text)).toEqual(['X']);
	});

	it('what cannot be done is counted, not planned: missing, deleted already, the last one a lane has', () => {
		const p = planDelete(ctx(), [
			{ item: 1, kind: 'interval', index: 9 },
			{ item: 3, kind: 'point', index: 9 },
			{ item: 8, kind: 'interval', index: 1 }
		]);
		expect(p.targets).toEqual([]);
		expect(p.refused).toBe(3);
		const one: FileTier & { name: string } = { item: 5, name: 'solo', intervals: [{ t0_s: 0, t1_s: 3, text: 'x' }] };
		expect(planDelete({ ...ctx(), tiers: [one] }, [{ item: 5, kind: 'interval', index: 1 }]).refused).toBe(1);
		const gone = applyDelete(ctx(), planDelete(ctx(), [{ item: 1, kind: 'interval', index: 2 }]), false);
		expect(planDelete(ctx(gone), [{ item: 1, kind: 'interval', index: 2 }]).refused).toBe(1);
	});

	it('the same pick twice is one; several picks give each lane\'s linked once', () => {
		const p = planDelete(ctx(), [
			{ item: 1, kind: 'interval', index: 2 },
			{ item: 1, kind: 'interval', index: 2 },
			{ item: 1, kind: 'interval', index: 3 }
		]);
		expect(p.targets.map((t) => t.index)).toEqual([2, 3]);
		expect(p.linked.map((t) => t.label)).toEqual(['b1', 'c1']);
	});

	it('an interval already among the picks is not also linked', () => {
		const p = planDelete(ctx(), [
			{ item: 1, kind: 'interval', index: 2 },
			{ item: 2, kind: 'interval', index: 2 }
		]);
		expect(p.linked).toEqual([]);
	});

	it('a linked interval that cannot go (the last of its lane) is left out', () => {
		const solo: FileTier & { name: string } = { item: 2, name: 'phones', intervals: [{ t0_s: 0, t1_s: 3, text: 'only' }] };
		const p = planDelete({ ...ctx(), tiers: [words, solo] }, [{ item: 1, kind: 'interval', index: 2 }]);
		expect(p.linked).toEqual([]);
	});

	it('goes by the lanes as they are now, after earlier deletions', () => {
		const first = ctx();
		const after = ctx(applyDelete(first, planDelete(first, [{ item: 1, kind: 'interval', index: 2 }]), false));
		// words are now a [0,2], c: deleting c is absorbed by a, which then runs to 3
		const p = planDelete(after, [{ item: 1, kind: 'interval', index: 3 }]);
		expect(p.targets[0].absorbedBy).toEqual({ label: 'a', index: 1 });
		expect(p.targets[0].start).toBe(2);
	});
});

describe('planDelete, what is planned is what is done', () => {
	it('a run takes every boundary it removes, so each instant\'s linked interval is offered', () => {
		// words 1 and 2: boundaries 1 (t=1) and 2 (t=2) go; phones b1 (after bound 1) and c1 (after bound 3) are the linked ones
		const p = planDelete(ctx(), [{ item: 1, kind: 'interval', index: 1 }, { item: 1, kind: 'interval', index: 2 }]);
		expect(p.linked.map((t) => t.label)).toEqual(['b1', 'c1']);
		const both = applyDelete(ctx(), p, true);
		expect(live({ ...ctx(), edits: both }, phones).map((x) => x[3])).toEqual(['a1', 'b2']);
		// from the other end: 2 and 3 take boundaries 1 and 2 as well
		const q = planDelete(ctx(), [{ item: 1, kind: 'interval', index: 2 }, { item: 1, kind: 'interval', index: 3 }]);
		expect(q.linked.map((t) => t.label)).toEqual(['b1', 'c1']);
		// a single one in the middle takes one
		expect(planDelete(ctx(), [{ item: 1, kind: 'interval', index: 2 }]).linked.map((t) => t.label)).toEqual(['b1']);
	});

	it('the last interval of a lane is refused in the plan, not only when it is done', () => {
		const picks = [1, 2, 3].map((index) => ({ item: 1, kind: 'interval' as const, index }));
		const p = planDelete(ctx(), picks);
		expect(p.targets.map((t) => t.index)).toEqual([1, 2]);
		expect(p.refused).toBe(1);
		const done = applyDelete(ctx(), p, false);
		expect(live({ ...ctx(), edits: done }, words).map((x) => x[3])).toEqual(['c']);
		expect(promptFor(p).body).toContain('1 other cannot be deleted');
	});

	it('what each is taken over by is what it will be when its turn comes', () => {
		const p = planDelete(ctx(), [{ item: 1, kind: 'interval', index: 2 }, { item: 1, kind: 'interval', index: 3 }]);
		expect(p.targets.map((t) => [t.label, t.absorbedBy?.label, t.start, t.end])).toEqual([['b', 'a', 1, 2], ['c', 'a', 2, 3]]);
	});

	it('linked intervals of one lane are planned one after another: each is taken over by what is before it by then', () => {
		const three: FileTier & { name: string } = {
			item: 2,
			name: 'phones',
			intervals: [{ t0_s: 0, t1_s: 1, text: 'p1' }, { t0_s: 1, t1_s: 2, text: 'p2' }, { t0_s: 2, t1_s: 3, text: 'p3' }]
		};
		const c = { ...ctx(noEdits(), (item, bound) => (item === 1 ? [{ item: 2, bound }] : [])), tiers: [words, three] };
		const p = planDelete(c, [{ item: 1, kind: 'interval', index: 2 }, { item: 1, kind: 'interval', index: 3 }]);
		expect(p.linked.map((t) => [t.label, t.absorbedBy?.label])).toEqual([['p2', 'p1'], ['p3', 'p1']]);
	});

	it('landmarks inside the linked intervals are told apart: they matter only if those go too', () => {
		// words 1 = [0,1] holds V; its linked phones interval b1 = [1,1.5] holds W (not in the words span)
		const p = planDelete(ctx(), [{ item: 1, kind: 'interval', index: 1 }]);
		expect(p.landmarks.map((l) => l.text)).toEqual(['V']);
		expect(p.linkedLandmarks.map((l) => l.text)).toEqual(['W']);
		const c = linkedChoices(p);
		expect(c.withLinked.hint).toContain('1 landmark lies inside it (W at 1.200 s) and stays where it is.');
		// one that is already named for the picked interval is not named twice
		const q = planDelete(ctx(), [{ item: 1, kind: 'interval', index: 2 }]);
		expect(q.linkedLandmarks).toEqual([]);
		expect(linkedChoices(q).withLinked.hint).not.toContain('landmark');
	});
});

describe('inOneStep', () => {
	it('is no step when what it did changed nothing, even if it built new objects', () => {
		const e = noEdits();
		expect(inOneStep(e, (x) => ({ ...x, current: { ...x.current } }))).toBe(e);
		expect(inOneStep(e, (x) => x)).toBe(e);
	});
});

describe('applyDelete', () => {
	it('this lane only, or with the linked intervals; one step to undo either way', () => {
		const c = ctx();
		const plan = planDelete(c, [{ item: 1, kind: 'interval', index: 2 }]);
		const here = applyDelete(c, plan, false);
		expect(live({ ...c, edits: here }, words)).toEqual([[1, 0, 2, 'a'], [3, 2, 3, 'c']]);
		expect(live({ ...c, edits: here }, phones).length).toBe(4);
		const both = applyDelete(c, plan, true);
		expect(live({ ...c, edits: both }, phones)).toEqual([[1, 0, 1.5, 'a1'], [3, 1.5, 2, 'b2'], [4, 2, 3, 'c1']].map((x) => x));
		expect(editCount(both)).toBe(2);
		expect(canUndo(both)).toBe(true);
		expect(undo(both).current).toEqual({});
		expect(canUndo(undo(both))).toBe(false);
	});

	it('landmarks go with a plan that names them, and the ones inside stay', () => {
		const c = ctx();
		const plan = planDelete(c, [
			{ item: 1, kind: 'interval', index: 2 },
			{ item: 3, kind: 'point', index: 2 }
		]);
		const e = applyDelete(c, plan, false);
		expect(editCount(e)).toBe(2);
		expect(undo(e).current).toEqual({});
	});

	it('an empty plan changes nothing, and is no step', () => {
		const c = ctx();
		const e = applyDelete(c, planDelete(c, []), true);
		expect(e).toBe(c.edits);
	});
});

import { linkedChoices, promptFor } from './remove';

describe('promptFor', () => {
	const plan = (picks: Parameters<typeof planDelete>[1], c = ctx()) => planDelete(c, picks);

	it('one interval: names it, where it is, what is lost, who is made longer and the landmarks inside', () => {
		const p = promptFor(plan([{ item: 1, kind: 'interval', index: 2 }]));
		expect(p.title).toBe('Delete "b" from words?');
		expect(p.body).toContain('the interval "b" (words, 1.000 s to 2.000 s)');
		expect(p.body).toContain('Its label is lost and "a" is made longer, to 2.000 s.');
		expect(p.body).toContain('2 landmarks lie inside (W at 1.200 s, X at 1.800 s) and stay where they are; they will fall under "a".');
	});

	it('the first interval: the next is made longer, from where it began', () => {
		const p = promptFor(plan([{ item: 1, kind: 'interval', index: 1 }]));
		expect(p.body).toContain('"b" is made longer, from 0.000 s.');
		expect(p.body).toContain('1 landmark lies inside (V at 0.500 s) and stays where it is; it will fall under "b".');
	});

	it('a landmark', () => {
		const p = promptFor(plan([{ item: 3, kind: 'point', index: 2 }]));
		expect(p.title).toBe('Delete the landmark "W" from LM?');
		expect(p.body).toBe('Takes the landmark "W" (LM, 1.200 s) out of its lane.');
	});

	it('several: counts them by kind, names the lanes, and says what was left out', () => {
		const p = promptFor(plan([{ item: 1, kind: 'interval', index: 2 }, { item: 1, kind: 'interval', index: 3 }, { item: 3, kind: 'point', index: 1 }, { item: 1, kind: 'interval', index: 9 }]), 3);
		expect(p.title).toBe('Delete 2 intervals and 1 landmark?');
		expect(p.body).toContain('of words, LM out.');
		expect(p.body).toContain('the interval before it is made longer');
		expect(p.body).toContain('1 other cannot be deleted');
		expect(p.body).toContain('3 more matches are in other lanes and are not deleted');
		expect(p.body).not.toContain('fall under "');
	});

	it('does not run on when many landmarks are inside', () => {
		const many = { ...ctx(), landmarks: [{ item: 3, name: 'LM', points: Array.from({ length: 7 }, (_, i) => ({ index: i + 1, t_s: 1.1 + i * 0.1, text: `L${i}` })) }] };
		const p = promptFor(planDelete(many, [{ item: 1, kind: 'interval', index: 2 }]));
		expect(p.body).toContain('7 landmarks lie inside (L0 at 1.100 s, L1 at 1.200 s, L2 at 1.300 s, L3 at 1.400 s and 3 more)');
	});
});

describe('linkedChoices', () => {
	it('says what each answer does', () => {
		const c = linkedChoices(planDelete(ctx(), [{ item: 1, kind: 'interval', index: 2 }]));
		expect(c.withLinked.label).toBe('Delete here and 1 linked interval');
		expect(c.withLinked.hint).toBe('Also takes out "b1" (phones), which begins at the same instant.');
		expect(c.here.label).toBe('This lane only');
		expect(c.here.hint).toMatch(/no longer agree/);
		const two = linkedChoices(planDelete(ctx(), [{ item: 1, kind: 'interval', index: 2 }, { item: 1, kind: 'interval', index: 3 }]));
		expect(two.withLinked.label).toBe('Delete here and 2 linked intervals');
		expect(two.withLinked.hint).toContain('begin at the same instant');
	});
});

describe('an interval with no label in the question', () => {
	const quiet: FileTier & { name: string } = {
		item: 1,
		name: 'words',
		intervals: [
			{ t0_s: 0, t1_s: 1, text: 'a' },
			{ t0_s: 1, t1_s: 2, text: '' },
			{ t0_s: 2, t1_s: 3, text: '  ' },
			{ t0_s: 3, t1_s: 4, text: 'd' }
		]
	};
	const c = (emptyWord?: (lane: string) => string): DeleteContext => ({ ...ctx(), tiers: [quiet], emptyWord });

	it('is named by what it is, in brackets, where it is deleted and where it is the one that takes its place', () => {
		const p = planDelete(c((lane) => (lane === 'words' ? 'silence' : 'unlabeled')), [{ item: 1, kind: 'interval', index: 2 }, { item: 1, kind: 'interval', index: 4 }]);
		expect(p.targets.map((t) => [t.label, t.absorbedBy?.label])).toEqual([['(silence)', 'a'], ['d', '(silence)']]);
		expect(promptFor(planDelete(c((l) => (l === 'words' ? 'silence' : 'x')), [{ item: 1, kind: 'interval', index: 2 }])).title).toBe('Delete "(silence)" from words?');
	});

	it('the question says it is the stretch that goes, and does not speak of a label it has not got', () => {
		const e = (index: number) => promptFor(planDelete(c(() => 'silence'), [{ item: 1, kind: 'interval', index }]));
		const mid = e(2);
		expect(mid.title).toBe('Delete "(silence)" from words?');
		expect(mid.body.startsWith('Takes the silence stretch (words, 1.000 s to 2.000 s) out of its lane. "a" is made longer, to 2.000 s. ')).toBe(true);
		expect(mid.body).not.toContain('label is lost');
		// the first: the next one is made longer, from where it began
		const first = promptFor(planDelete({ ...c(() => 'silence'), tiers: [{ ...quiet, intervals: [{ t0_s: 0, t1_s: 1, text: '' }, ...quiet.intervals.slice(1)] }] }, [{ item: 1, kind: 'interval', index: 1 }]));
		expect(first.body.startsWith('Takes the silence stretch (words, 0.000 s to 1.000 s) out of its lane. "(silence)" is made longer, from 0.000 s.')).toBe(true);
		// one with a label still loses it
		expect(promptFor(planDelete(c(() => 'silence'), [{ item: 1, kind: 'interval', index: 1 }])).body).toContain('Its label is lost');
		// the word for it is in the target, and a labelled one has none
		const p = planDelete(c(() => 'pause'), [{ item: 1, kind: 'interval', index: 2 }, { item: 1, kind: 'interval', index: 4 }]);
		expect(p.targets.map((t) => t.empty)).toEqual(['pause', undefined]);
	});

	it('is "unlabeled" when nothing says otherwise', () => {
		const p = planDelete(c(), [{ item: 1, kind: 'interval', index: 3 }]);
		expect(p.targets[0].label).toBe('(unlabeled)');
		expect(p.targets[0].absorbedBy?.label).toBe('(unlabeled)'); // the one before it is empty too
	});

	it('is taken out like any other: the one before is made longer', () => {
		const ctx1 = c();
		const e = applyDelete(ctx1, planDelete(ctx1, [{ item: 1, kind: 'interval', index: 2 }]), false);
		expect(liveIntervals(e, src, quiet).map((iv) => [iv.index, iv.t0, iv.t1])).toEqual([[1, 0, 2], [3, 2, 3], [4, 3, 4]]);
	});
});

import { describe, expect, it } from 'vitest';
import { canUndo, liveBoundaries, liveIntervals, noEdits, setLabel, splitInterval, undo, type Edits, type FileTier, type Ref } from './edits';
import { mergedLabel, mergeIntervals, mergedRunLabel, mergeRun, needsChoice, needsRunChoice, pairAfter, pairAt, pairBefore, runAt, runLabels } from './merge';
import { tiersToSave } from './document';

const src = 'a_LEXI.TextGrid';
const tier: FileTier = {
	item: 1,
	intervals: [
		{ t0_s: 0, t1_s: 1, text: 'a' },
		{ t0_s: 1, t1_s: 2, text: 'b' },
		{ t0_s: 2, t1_s: 3, text: '' },
		{ t0_s: 3, t1_s: 4, text: 'a' }
	]
};
const r = (index: number): Ref => ({ source: src, item: 1, index });
const live = (e: Edits) => liveIntervals(e, src, tier).map((iv) => [iv.index, iv.t0, iv.t1, iv.text]);

describe('which label is kept', () => {
	const pair = (a: string, b: string) => ({ first: { index: 1, startBound: null, t0: 0, t1: 1, text: a }, second: { index: 2, startBound: 1, t0: 1, t1: 2, text: b } });

	it('asks only when both are labelled and they differ', () => {
		expect(needsChoice(pair('a', 'b'))).toBe(true);
		expect(needsChoice(pair('a', 'a'))).toBe(false);
		expect(needsChoice(pair('a', ' a '))).toBe(false);
		expect(needsChoice(pair('a', ''))).toBe(false);
		expect(needsChoice(pair(' ', 'b'))).toBe(false);
	});

	it('takes the one that is there, or the one they share', () => {
		expect(mergedLabel(pair('', 'b'))).toBe('b');
		expect(mergedLabel(pair('a', ''))).toBe('a');
		expect(mergedLabel(pair('a', 'a'), 'second')).toBe('a');
	});

	it('follows the reader\'s choice when they differ', () => {
		expect(mergedLabel(pair('a', 'b'), 'first')).toBe('a');
		expect(mergedLabel(pair('a', 'b'), 'second')).toBe('b');
		expect(mergedLabel(pair('a', 'b'), 'join')).toBe('a b');
	});
});

describe('mergeIntervals', () => {
	it('joins an interval with the one after it, which is gone with its boundary', () => {
		const e = mergeIntervals(noEdits(), src, tier, 1, 'join')!;
		expect(live(e)).toEqual([[1, 0, 2, 'a b'], [3, 2, 3, ''], [4, 3, 4, 'a']]);
		expect(liveBoundaries(e, src, tier)).toEqual([2, 3]);
	});

	it('is one step to undo, label and boundary together', () => {
		const e = mergeIntervals(noEdits(), src, tier, 1, 'second')!;
		expect(live(e)[0]).toEqual([1, 0, 2, 'b']);
		const back = undo(e);
		expect(live(back)).toEqual(live(noEdits()));
		expect(canUndo(back)).toBe(false);
	});

	it('keeps the label that is there when the other is empty, and leaves no label edit when it is the first\'s own', () => {
		const e = mergeIntervals(noEdits(), src, tier, 2)!;
		expect(live(e)[1]).toEqual([2, 1, 3, 'b']);
		// what is saved for the tier is exactly the merged lane: the empty one is gone, the first's own label is as it was
		const saved = (x: typeof e) => tiersToSave(x, src, [tier], [], 1000)[0].intervals!.map((i) => [i.start_sample, i.end_sample, i.label]);
		expect(saved(e)).toEqual([[0, 1000, 'a'], [1000, 3000, 'b'], [3000, 4000, 'a']]);
		const f = mergeIntervals(noEdits(), src, tier, 3)!; // empty + "a": the empty one is first, so it takes "a"
		expect(live(f)[2]).toEqual([3, 2, 4, 'a']);
		expect(saved(f)).toEqual([[0, 1000, 'a'], [1000, 2000, 'b'], [2000, 4000, 'a']]);
	});

	it('merges the last interval with nothing: there is none after it', () => {
		expect(mergeIntervals(noEdits(), src, tier, 4)).toBeNull();
		expect(pairAfter(noEdits(), src, tier, 4)).toBeNull();
		expect(pairAfter(noEdits(), src, tier, 99)).toBeNull();
	});

	it('goes by the lane as it is now: an interval that was edited, one that was cut, one whose neighbour was deleted', () => {
		const edited = setLabel(noEdits(), r(2), 'b', 'bb');
		expect(live(mergeIntervals(edited, src, tier, 1, 'join')!)[0]).toEqual([1, 0, 2, 'a bb']);
		const { edits, ref } = splitInterval(noEdits(), src, tier, 1.5)!; // b is cut: b (1-1.5) and a new, unlabeled part
		expect(ref.index).toBe(-1);
		const named = setLabel(edits, ref, '', 'c');
		const m = mergeIntervals(named, src, tier, 2, 'second')!; // b (1-1.5) with the cut part (1.5-2)
		expect(live(m).filter((x) => x[0] === 2 || x[0] === -1)).toEqual([[2, 1, 2, 'c']]);
		const both = mergeIntervals(named, src, tier, -1)!; // the cut part with the empty interval after it
		expect(live(both).find((x) => x[0] === -1)).toEqual([-1, 1.5, 3, 'c']);
	});

	it('changes only this lane\'s numbers: the saved edits name this tier\'s intervals', () => {
		const e = mergeIntervals(noEdits(), src, tier, 1, 'join')!;
		expect(tiersToSave(e, src, [tier], [], 1000).map((x) => x.item)).toEqual([1]);
	});
});

describe('pairBefore and pairAt', () => {
	const e = noEdits();
	it('pairBefore gives the interval before as the first of the pair, and none for the first interval', () => {
		const p = pairBefore(e, src, tier, 2); // the intervals are numbered from 1
		expect(p?.first.text).toBe('a');
		expect(p?.second.text).toBe('b');
		expect(pairBefore(e, src, tier, 1)).toBeNull();
	});
	it('pairAt finds the two intervals a boundary divides, by the sample it is drawn at, and none where there is none', () => {
		expect(pairAt(e, src, tier, 16000, 16000)?.first.text).toBe('a');
		expect(pairAt(e, src, tier, 32000, 16000)?.second.text).toBe('');
		expect(pairAt(e, src, tier, 24000, 16000)).toBeNull();
		expect(pairAt(e, src, tier, 0, 16000)).toBeNull(); // the start of the lane divides nothing
	});
	it('pairAt agrees with the rounding that draws a boundary: a boundary half a sample off a whole one is where Math.round puts it', () => {
		const t: FileTier = { item: 1, intervals: [{ t0_s: 0, t1_s: 100.5 / 16000, text: 'x' }, { t0_s: 100.5 / 16000, t1_s: 1, text: 'y' }] };
		const drawn = Math.round((100.5 / 16000) * 16000);
		expect(pairAt(noEdits(), src, t, drawn, 16000)?.first.text).toBe('x');
	});
});

describe('a run merged into one (design 18, T6)', () => {
	it('is found where it starts, with as many labels as asked, and not past the end of the lane', () => {
		expect(runAt(noEdits(), src, tier, 1, 3)?.map((x) => x.index)).toEqual([1, 2, 3]);
		expect(runAt(noEdits(), src, tier, 2, 4)).toBeNull();
		expect(runAt(noEdits(), src, tier, 1, 1)).toBeNull();
		expect(runAt(noEdits(), src, tier, 9, 2)).toBeNull();
	});
	it('asks only when the labels that are there differ: blank ones and repeats are no reason', () => {
		const run = runAt(noEdits(), src, tier, 1, 4)!; // a, b, (blank), a
		expect(runLabels(run)).toEqual(['a', 'b']);
		expect(needsRunChoice(run)).toBe(true);
		expect(needsRunChoice(runAt(noEdits(), src, tier, 3, 2)!)).toBe(false); // blank, a
		expect(mergedRunLabel(runAt(noEdits(), src, tier, 3, 2)!)).toBe('a');
		expect(mergedRunLabel(run, 'first')).toBe('a');
		expect(mergedRunLabel(run, 'last')).toBe('b');
		expect(mergedRunLabel(run, 'join')).toBe('a b');
	});
	it('makes one interval from the first start to the last end, with the label chosen, in ONE step', () => {
		const e = mergeRun(noEdits(), src, tier, 1, 3, 'join')!;
		expect(live(e)).toEqual([[1, 0, 3, 'a b'], [4, 3, 4, 'a']]);
		expect(e.undone.length).toBe(1);
		expect(live(undo(e))).toEqual([[1, 0, 1, 'a'], [2, 1, 2, 'b'], [3, 2, 3, ''], [4, 3, 4, 'a']]);
	});
	it('keeps no label when none has one, and is nothing when the run is not there', () => {
		const blank: FileTier = { item: 1, intervals: [{ t0_s: 0, t1_s: 1, text: '' }, { t0_s: 1, t1_s: 2, text: ' ' }, { t0_s: 2, t1_s: 3, text: '' }] };
		const e = mergeRun(noEdits(), src, blank, 1, 3)!;
		expect(liveIntervals(e, src, blank).map((x) => [x.t0, x.t1, x.text.trim()])).toEqual([[0, 3, '']]);
		expect(mergeRun(noEdits(), src, tier, 3, 3)).toBeNull();
	});
	it('works on a lane that has been cut and moved before', () => {
		const cut = splitInterval(noEdits(), src, tier, 1.5, 0.001)!;
		const run = liveIntervals(cut.edits, src, tier);
		expect(run.length).toBe(5);
		const e = mergeRun(cut.edits, src, tier, run[0].index, 3, 'first')!;
		expect(liveIntervals(e, src, tier).map((x) => [x.t0, x.t1])).toEqual([[0, 2], [2, 3], [3, 4]]);
	});
});

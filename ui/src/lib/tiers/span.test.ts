import { describe, it, expect } from 'vitest';
import { annotateLabelProblem, gestureOf, planAnnotate, planLandmark, spanOf, SPAN_CLICK_PX } from './span';
import { canUndo, deleteInterval, editCount, liveIntervals, minPieceSeconds, noEdits, undo, insertedPoints, type FileTier } from './edits';

const SRC = 'a.json';
const RATE = 16000;
const MIN = minPieceSeconds(RATE);
// a lane of three stretches: silence, a word, silence
const tier: FileTier = {
	item: 1,
	intervals: [
		{ t0_s: 0, t1_s: 1, text: '' },
		{ t0_s: 1, t1_s: 2, text: 'she' },
		{ t0_s: 2, t1_s: 4, text: '' }
	]
};
const empty: FileTier = { item: 2, intervals: [{ t0_s: 0, t1_s: 3, text: '' }] };
const shape = (e = noEdits(), t = tier) => liveIntervals(e, SRC, t).map((i) => [i.t0, i.t1, i.text]);

describe('spanOf', () => {
	it('orders the ends whichever way it was dragged and keeps them in the recording', () => {
		expect(spanOf(500, 100, 1000)).toEqual({ begin: 100, end: 500 });
		expect(spanOf(-5, 2000, 1000)).toEqual({ begin: 0, end: 1000 });
		expect(spanOf(10.4, 20.6, 1000)).toEqual({ begin: 10, end: 21 });
	});
	it('ends at the recording’s end when it runs to the last sample or past it, and a drag on the last sample is a point', () => {
		expect(spanOf(500, 999, 1000)).toEqual({ begin: 500, end: 1000 });
		expect(spanOf(999, 5000, 1000)).toEqual({ begin: 999, end: 999 });
	});
	it('leaves no sliver at the end of a lane when a drag runs to the edge', () => {
		const total = 1000;
		const lane: FileTier = { item: 1, intervals: [{ t0_s: 0, t1_s: total / RATE, text: '' }] };
		const s = spanOf(500, 5000, total);
		const p = planAnnotate(noEdits(), SRC, lane, s.begin / RATE, s.end / RATE, 'x', MIN);
		if (!p.ok) throw new Error(p.problem);
		expect(liveIntervals(p.edits, SRC, lane).length).toBe(2);
	});
});

describe('gestureOf', () => {
	it('is a click inside the click distance, however the samples fall', () => {
		expect(gestureOf(100, 100 + SPAN_CLICK_PX - 1, { begin: 5, end: 5 })).toBe('click');
		expect(gestureOf(100, 100 - SPAN_CLICK_PX + 1, { begin: 5, end: 9 })).toBe('click');
	});
	it('is a span when it goes further, in either direction', () => {
		expect(gestureOf(100, 100 + SPAN_CLICK_PX, { begin: 5, end: 9 })).toBe('span');
		expect(gestureOf(100, 100 - SPAN_CLICK_PX, { begin: 5, end: 9 })).toBe('span');
	});
	it('is a point when both ends are one sample (zoomed far in)', () => {
		expect(gestureOf(100, 110, { begin: 7, end: 7 })).toBe('point');
	});
	it('is not a point when the ends only came to one sample by being kept inside the recording', () => {
		expect(gestureOf(100, 130, { begin: 999, end: 999 }, false)).toBe('click');
	});
	it('is a click for what is not a number', () => {
		expect(gestureOf(NaN, 130, { begin: 1, end: 9 })).toBe('click');
		expect(spanOf(NaN, 5, 100)).toEqual({ begin: 0, end: 0 });
	});
});

describe('annotateLabelProblem', () => {
	it('wants a label of one line, after the spaces and line ends at its ends are taken off', () => {
		expect(annotateLabelProblem('ɪt\n'.trim())).toBeNull();
		expect(annotateLabelProblem('')).not.toBeNull();
		expect(annotateLabelProblem('  ')).not.toBeNull();
		expect(annotateLabelProblem('a\nb')).not.toBeNull();
		expect(annotateLabelProblem('ʃ')).toBeNull();
	});
});

describe('planAnnotate', () => {
	it('inside a silence makes two cuts and names the middle piece, as one step', () => {
		const p = planAnnotate(noEdits(), SRC, tier, 2.5, 3, 'ɪt', MIN);
		if (!p.ok) throw new Error(p.problem);
		expect(shape(p.edits)).toEqual([[0, 1, ''], [1, 2, 'she'], [2, 2.5, ''], [2.5, 3, 'ɪt'], [3, 4, '']]);
		expect(p.edits.undone.length).toBe(1);
		expect(shape(undo(p.edits))).toEqual(shape());
		expect(liveIntervals(p.edits, SRC, tier).find((i) => i.index === p.ref.index)?.text).toBe('ɪt');
	});

	it('at the start of a silence needs only the cut at the end, and the stretch itself is named', () => {
		const p = planAnnotate(noEdits(), SRC, tier, 2, 3, 'x', MIN);
		if (!p.ok) throw new Error(p.problem);
		expect(shape(p.edits)).toEqual([[0, 1, ''], [1, 2, 'she'], [2, 3, 'x'], [3, 4, '']]);
		expect(editCount(p.edits)).toBe(2); // one cut, one label
	});

	it('at the end of a silence, and at the tier’s edges, needs only the cut at the start', () => {
		const p = planAnnotate(noEdits(), SRC, tier, 3, 4, 'x', MIN);
		if (!p.ok) throw new Error(p.problem);
		expect(shape(p.edits)).toEqual([[0, 1, ''], [1, 2, 'she'], [2, 3, ''], [3, 4, 'x']]);
		const q = planAnnotate(noEdits(), SRC, tier, 0, 0.5, 'x', MIN);
		if (!q.ok) throw new Error(q.problem);
		expect(shape(q.edits)[0]).toEqual([0, 0.5, 'x']);
	});

	it('the whole of a silence is only named', () => {
		const p = planAnnotate(noEdits(), SRC, tier, 0, 1, 'x', MIN);
		if (!p.ok) throw new Error(p.problem);
		expect(shape(p.edits).length).toBe(3);
		expect(shape(p.edits)[0]).toEqual([0, 1, 'x']);
	});

	it('a lane just made (one empty stretch) takes an annotation in its middle', () => {
		const p = planAnnotate(noEdits(), SRC, empty, 1, 2, 'w', MIN);
		if (!p.ok) throw new Error(p.problem);
		expect(shape(p.edits, empty)).toEqual([[0, 1, ''], [1, 2, 'w'], [2, 3, '']]);
	});

	it('a second annotation goes beside the first, in what is left of the silence', () => {
		const one = planAnnotate(noEdits(), SRC, empty, 1, 2, 'a', MIN);
		if (!one.ok) throw new Error(one.problem);
		const two = planAnnotate(one.edits, SRC, empty, 2.25, 2.75, 'b', MIN);
		if (!two.ok) throw new Error(two.problem);
		expect(shape(two.edits, empty)).toEqual([[0, 1, ''], [1, 2, 'a'], [2, 2.25, ''], [2.25, 2.75, 'b'], [2.75, 3, '']]);
		expect(two.edits.undone.length).toBe(2);
	});

	it('refuses a span that crosses a boundary of the lane, and changes nothing', () => {
		const p = planAnnotate(noEdits(), SRC, tier, 0.5, 1.5, 'x', MIN);
		expect(p.ok).toBe(false);
		if (!p.ok) expect(p.problem).toMatch(/crosses the boundary/);
		const q = planAnnotate(noEdits(), SRC, tier, 3, 5, 'x', MIN);
		expect(q.ok).toBe(true); // 5 s is past the recording: an end beyond the tier is the tier's end, not a crossing
	});

	it('refuses a stretch that is labelled (it would cut a name in two)', () => {
		const p = planAnnotate(noEdits(), SRC, tier, 1.2, 1.6, 'x', MIN);
		expect(p.ok).toBe(false);
		if (!p.ok) expect(p.problem).toMatch(/already labelled "she"/);
		expect(planAnnotate(noEdits(), SRC, tier, 1, 2, 'x', MIN).ok).toBe(false);
	});

	it('refuses an empty span, a backwards one, a time outside the recording, and a bad label', () => {
		expect(planAnnotate(noEdits(), SRC, tier, 2.5, 2.5, 'x', MIN).ok).toBe(false);
		expect(planAnnotate(noEdits(), SRC, tier, 3, 2.5, 'x', MIN).ok).toBe(false);
		expect(planAnnotate(noEdits(), SRC, tier, 4.5, 5, 'x', MIN).ok).toBe(false);
		expect(planAnnotate(noEdits(), SRC, tier, -2, -1, 'x', MIN).ok).toBe(false);
		expect(planAnnotate(noEdits(), SRC, tier, 2.5, 3, '', MIN).ok).toBe(false);
		expect(planAnnotate(noEdits(), SRC, tier, 2.5, 3, 'a\nb', MIN).ok).toBe(false);
		expect(planAnnotate(noEdits(), SRC, tier, NaN, 3, 'x', MIN).ok).toBe(false);
	});

	it('never makes a piece shorter than a sample', () => {
		const one = 1 / RATE;
		const p = planAnnotate(noEdits(), SRC, tier, 2 + one, 2 + 2 * one, 'x', MIN);
		if (!p.ok) throw new Error(p.problem);
		for (const iv of liveIntervals(p.edits, SRC, tier)) expect(iv.t1 - iv.t0).toBeGreaterThan(one * 0.99);
		expect(planAnnotate(noEdits(), SRC, tier, 2 + one / 4, 3, 'x', MIN).ok).toBe(true); // within a sample of the boundary: it is the boundary
	});

	it('takes a line end or tab at the ends of the label off, not refuses it', () => {
		const p = planAnnotate(noEdits(), SRC, tier, 2.5, 3, 'ɪt\n', MIN);
		expect(p.ok).toBe(true);
		expect(planLandmark(noEdits(), SRC, 5, 1, 'burst\t', 4).ok).toBe(true);
		expect(planLandmark(noEdits(), SRC, 5, 1, 'bu\nrst', 4).ok).toBe(false);
	});

	it('keeps the label without the spaces at its ends', () => {
		const p = planAnnotate(noEdits(), SRC, tier, 2.5, 3, '  ɪt ', MIN);
		if (!p.ok) throw new Error(p.problem);
		expect(shape(p.edits)[3][2]).toBe('ɪt');
	});

	it('does not move an end that is a whole sample from a boundary (only less than a sample is the boundary)', () => {
		const one = 1 / RATE;
		// one sample before the end of the word: inside the word, so refused, not slipped into the silence after it
		expect(planAnnotate(noEdits(), SRC, tier, 2 - one, 3, 'x', MIN).ok).toBe(false);
		// one sample into the silence: a cut one sample in
		const p = planAnnotate(noEdits(), SRC, tier, 2 + one, 3, 'x', MIN);
		if (!p.ok) throw new Error(p.problem);
		expect(shape(p.edits)[2][1]).toBeCloseTo(2 + one, 9);
	});

	it('does not touch the edits it was given', () => {
		const before = noEdits();
		planAnnotate(before, SRC, tier, 2.5, 3, 'x', MIN);
		expect(before).toEqual(noEdits());
		expect(canUndo(before)).toBe(false);
	});

	it('works over a stretch that deleting an interval made longer', () => {
		// the word is deleted, so the first silence runs on to 2 s, over where the word's boundary was
		const gone = deleteInterval(noEdits(), SRC, tier, 2);
		expect(shape(gone)[0]).toEqual([0, 2, '']);
		const p = planAnnotate(gone, SRC, tier, 0.8, 1.5, 'x', MIN);
		if (!p.ok) throw new Error(p.problem);
		expect(shape(p.edits)).toEqual([[0, 0.8, ''], [0.8, 1.5, 'x'], [1.5, 2, ''], [2, 4, '']]);
	});
});

describe('planLandmark', () => {
	it('adds one landmark with its label as one step', () => {
		const p = planLandmark(noEdits(), SRC, 5, 1.25, ' burst ', 4);
		if (!p.ok) throw new Error(p.problem);
		expect(insertedPoints(p.edits, SRC, 5)).toEqual([{ index: p.ref.index, t: 1.25, text: 'burst' }]); // trimmed
		expect(p.edits.undone.length).toBe(1);
		expect(p.ref.index).toBeLessThan(0);
	});
	it('numbers a second one apart from the first', () => {
		const a = planLandmark(noEdits(), SRC, 5, 1, 'a', 4);
		if (!a.ok) throw new Error(a.problem);
		const b = planLandmark(a.edits, SRC, 5, 2, 'b', 4);
		if (!b.ok) throw new Error(b.problem);
		expect(b.ref.index).not.toBe(a.ref.index);
	});
	it('refuses an empty label and a time outside the recording', () => {
		expect(planLandmark(noEdits(), SRC, 5, 1, '', 4).ok).toBe(false);
		expect(planLandmark(noEdits(), SRC, 5, -1, 'x', 4).ok).toBe(false);
		expect(planLandmark(noEdits(), SRC, 5, NaN, 'x', 4).ok).toBe(false);
		expect(planLandmark(noEdits(), SRC, 5, 4.5, 'x', 4).ok).toBe(false);
		expect(planLandmark(noEdits(), SRC, 5, 4, 'x', 4).ok).toBe(true);
	});
});

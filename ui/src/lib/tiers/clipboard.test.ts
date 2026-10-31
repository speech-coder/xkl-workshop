import { describe, expect, it } from 'vitest';
import { canUndo, labelOf, liveIntervals, noEdits, setLabel, undo, type Edits, type FileTier, type Ref } from './edits';
import { copyInterval, copyPoint, cutInterval, cutPoint, pasteInterval } from './clipboard';

const src = 'a_LEXI.TextGrid';
const tier: FileTier = {
	item: 1,
	intervals: [
		{ t0_s: 0, t1_s: 0.5, text: 'a' },
		{ t0_s: 0.5, t1_s: 1, text: 'b' },
		{ t0_s: 1, t1_s: 2, text: '' },
		{ t0_s: 2, t1_s: 2.2, text: '' },
		{ t0_s: 2.2, t1_s: 3, text: 'c' }
	]
};
const live = (e: Edits) => liveIntervals(e, src, tier).map((iv) => [iv.index, iv.t0, iv.t1, iv.text]);
const RATE = 1000;
const a = { kind: 'interval' as const, label: 'a', duration: 0.5 };
const r = (index: number): Ref => ({ source: src, item: 1, index });

describe('copying', () => {
	it('keeps the label and, for an interval, how long it was', () => {
		expect(copyInterval({ t0: 1, t1: 1.35, text: 'a' })).toMatchObject({ kind: 'interval', label: 'a' });
		expect((copyInterval({ t0: 1, t1: 1.35, text: 'a' }) as { duration: number }).duration).toBeCloseTo(0.35, 9);
		expect(copyPoint('V')).toEqual({ kind: 'point', label: 'V' });
	});
	it('has nothing to copy from an interval or a landmark with no label', () => {
		expect(copyInterval({ t0: 0, t1: 1, text: ' ' })).toHaveProperty('problem');
		expect(copyPoint('')).toHaveProperty('problem');
	});
});

describe('pasting an interval', () => {
	it('into one with a label replaces the label and leaves the length', () => {
		const p = pasteInterval(noEdits(), src, tier, 2, a, RATE) as { edits: Edits; how: string };
		expect(p.how).toBe('label');
		expect(live(p.edits)[1]).toEqual([2, 0.5, 1, 'a']);
		expect(live(p.edits)).toHaveLength(5);
	});

	it('into one with none gives it the label and the copied length, the rest left unlabeled', () => {
		const p = pasteInterval(noEdits(), src, tier, 3, a, RATE) as { edits: Edits; how: string };
		expect(p.how).toBe('label and length');
		expect(live(p.edits).slice(2, 5)).toEqual([[3, 1, 1.5, 'a'], [-1, 1.5, 2, ''], [4, 2, 2.2, '']]);
	});

	it('into one with none that is no longer than the copy, labels the whole interval', () => {
		const p = pasteInterval(noEdits(), src, tier, 4, a, RATE) as { edits: Edits; how: string };
		expect(p.how).toBe('label, whole interval');
		expect(live(p.edits)[3]).toEqual([4, 2, 2.2, 'a']);
		expect(live(p.edits)).toHaveLength(5);
		const exact = pasteInterval(noEdits(), src, tier, 3, { ...a, duration: 1 }, RATE) as { edits: Edits; how: string };
		expect(exact.how).toBe('label, whole interval');
	});

	it('does not leave a part shorter than a sample', () => {
		const p = pasteInterval(noEdits(), src, tier, 3, { ...a, duration: 1 - 1e-4 }, RATE) as { edits: Edits; how: string };
		expect(p.how).toBe('label, whole interval');
		const tiny = pasteInterval(noEdits(), src, tier, 3, { ...a, duration: 1e-5 }, RATE) as { edits: Edits; how: string };
		expect(tiny.how).toBe('label, whole interval');
	});

	it('is one step to undo, and never moves another interval', () => {
		const p = pasteInterval(noEdits(), src, tier, 3, a, RATE) as { edits: Edits };
		expect(live(undo(p.edits))).toEqual(live(noEdits()));
		expect(canUndo(undo(p.edits))).toBe(false);
		expect(live(p.edits).filter((x) => x[0] === 1 || x[0] === 2 || x[0] === 5)).toEqual(live(noEdits()).filter((x) => x[0] === 1 || x[0] === 2 || x[0] === 5));
	});

	it('goes by the lane as it is now: into an interval cut earlier, or one already renamed', () => {
		const named = setLabel(noEdits(), r(3), '', 'x');
		const p = pasteInterval(named, src, tier, 3, a, RATE) as { edits: Edits; how: string };
		expect(p.how).toBe('label'); // it has a label now: only the label is replaced
		expect(labelOf(p.edits, r(3), '')).toBe('a');
	});

	it('refuses an interval that is not there, or a label that is not one', () => {
		expect(pasteInterval(noEdits(), src, tier, 99, a, RATE)).toHaveProperty('problem');
		expect(pasteInterval(noEdits(), src, tier, 3, { ...a, label: 'a\nb' }, RATE)).toHaveProperty('problem');
	});
});

describe('cutting', () => {
	it('an interval keeps its place and loses its label, which is on the clipboard with its length', () => {
		const c = cutInterval(noEdits(), src, tier, 2) as { edits: Edits; clip: { label: string; duration: number } };
		expect(c.clip).toMatchObject({ kind: 'interval', label: 'b' });
		expect(c.clip.duration).toBeCloseTo(0.5, 9);
		expect(live(c.edits)).toHaveLength(5);
		expect(live(c.edits)[1]).toEqual([2, 0.5, 1, '']);
		expect(live(c.edits)[0]).toEqual([1, 0, 0.5, 'a']);
	});

	it('is one step: Undo gives the label back', () => {
		const c = cutInterval(noEdits(), src, tier, 2) as { edits: Edits };
		expect(canUndo(c.edits)).toBe(true);
		expect(live(undo(c.edits))[1]).toEqual([2, 0.5, 1, 'b']);
	});

	it('pasting what was cut gives the label back, with the length when the place is unlabeled', () => {
		const c = cutInterval(noEdits(), src, tier, 2) as { edits: Edits; clip: Extract<import('./clipboard').Clip, { kind: 'interval' }> };
		const p = pasteInterval(c.edits, src, tier, 2, c.clip, RATE) as { edits: Edits; how: string };
		expect(p.how).toBe('label, whole interval');
		expect(live(p.edits)[1]).toEqual([2, 0.5, 1, 'b']);
	});

	it('has nothing to cut from an interval with no label, or one that is gone', () => {
		expect(cutInterval(noEdits(), src, tier, 3)).toEqual({ problem: 'An interval with no label has nothing to cut.' });
		expect(cutInterval(noEdits(), src, tier, 9)).toHaveProperty('problem');
	});

	it('a landmark is deleted and its label copied, in one step', () => {
		const ref = { source: src, item: 5, index: 1 };
		const c = cutPoint(noEdits(), ref, 'V') as { edits: Edits; clip: unknown };
		expect(c.clip).toEqual({ kind: 'point', label: 'V' });
		expect(c.edits.current).not.toEqual(noEdits().current);
		expect(undo(c.edits).current).toEqual(noEdits().current);
		expect(cutPoint(c.edits, ref, 'V')).toHaveProperty('problem');
		expect(cutPoint(noEdits(), ref, '')).toEqual({ problem: 'A landmark with no label has nothing to cut (Delete removes it).' });
	});
});

import { describe, expect, it } from 'vitest';
import { deleteInterval, deletePoint, insertPoint, moveBoundary, movePoint, noEdits, setLabel, splitInterval, undo, type Ref } from './edits';
import { tiersToSave, type DocIntervalTier, type DocPointTier } from './document';

const src = 'a.x.annot.json';
const RATE = 1000;
const words: DocIntervalTier = {
	item: 1,
	intervals: [
		{ id: 'w1', t0_s: 0, t1_s: 0.5, text: 'il' },
		{ id: 'w2', t0_s: 0.5, t1_s: 0.8, text: '' },
		{ id: 'w3', t0_s: 0.8, t1_s: 1, text: 'gatto' }
	]
};
const phones: DocIntervalTier = {
	item: 2,
	intervals: [
		{ id: 'p1', t0_s: 0, t1_s: 0.5, text: 'i' },
		{ id: 'p2', t0_s: 0.5, t1_s: 1, text: 'g' }
	]
};
const lm: DocPointTier = {
	item: 3,
	points: [
		{ id: 'm1', t_s: 0.2, text: 'G' },
		{ id: 'm2', t_s: 0.6, text: 'V' }
	]
};
const other: DocPointTier = { item: 4, points: [{ id: 'o1', t_s: 0.1, text: 'x' }] };
const r = (item: number, index: number): Ref => ({ source: src, item, index });
const save = (e: ReturnType<typeof noEdits>) => tiersToSave(e, src, [words, phones], [lm, other], RATE);

describe('what a save sends', () => {
	it('is nothing without edits, and only the tiers that were touched', () => {
		expect(save(noEdits())).toEqual([]);
		const e = setLabel(noEdits(), r(1, 3), 'gatto', 'cane');
		const got = save(e);
		expect(got.map((t) => t.item)).toEqual([1]);
	});

	it('sends an edited label with every interval of the tier, in samples, and their ids', () => {
		const got = save(setLabel(noEdits(), r(1, 3), 'gatto', 'cane'));
		expect(got).toEqual([
			{
				item: 1,
				intervals: [
					{ id: 'w1', start_sample: 0, end_sample: 500, label: 'il' },
					{ id: 'w2', start_sample: 500, end_sample: 800, label: '' }, // unlabeled is a value
					{ id: 'w3', start_sample: 800, end_sample: 1000, label: 'cane' }
				]
			}
		]);
	});

	it('a moved boundary moves both intervals it joins, and they still meet', () => {
		const got = save(moveBoundary(noEdits(), r(1, 1), 0.5, 0.4234));
		const iv = got[0].intervals!;
		expect(iv[0].end_sample).toBe(423);
		expect(iv[1].start_sample).toBe(423);
		expect(iv.map((x) => x.id)).toEqual(['w1', 'w2', 'w3']);
	});

	it('an interval cut from another is new: no id, and the one it was cut from keeps its own', () => {
		const cut = splitInterval(noEdits(), src, words, 0.25)!;
		const iv = save(cut.edits)[0].intervals!;
		expect(iv.map((x) => [x.start_sample, x.end_sample, x.id ?? null])).toEqual([
			[0, 250, 'w1'],
			[250, 500, null],
			[500, 800, 'w2'],
			[800, 1000, 'w3']
		]);
		expect(iv[1].label).toBe('');
	});

	it('a deleted interval is gone and the one before takes its time; the rest keep their ids', () => {
		const iv = save(deleteInterval(noEdits(), src, words, 2))[0].intervals!;
		expect(iv.map((x) => [x.id, x.start_sample, x.end_sample])).toEqual([
			['w1', 0, 800],
			['w3', 800, 1000]
		]);
	});

	it('landmarks: moved, relabelled, added and deleted, in time order, with ids kept', () => {
		let e = movePoint(noEdits(), r(3, 1), 0.2, 0.7); // G moves past V
		e = setLabel(e, r(3, 2), 'V', 'Vc');
		e = insertPoint(e, r(3, -1), 0.05, 'Nc');
		const pts = save(e).find((t) => t.item === 3)!.points!;
		expect(pts).toEqual([
			{ sample: 50, label: 'Nc' }, // new: no id
			{ id: 'm2', sample: 600, label: 'Vc' },
			{ id: 'm1', sample: 700, label: 'G' }
		]);
		const gone = save(deletePoint(noEdits(), r(3, 1))).find((t) => t.item === 3)!.points!;
		expect(gone).toEqual([{ id: 'm2', sample: 600, label: 'V' }]);
	});

	it('only a tier with an edit is sent, whichever kind', () => {
		const e = setLabel(setLabel(noEdits(), r(2, 1), 'i', 'e'), r(4, 1), 'x', 'y');
		expect(save(e).map((t) => t.item)).toEqual([2, 4]);
	});

	it('edits of another annotation are not this one’s', () => {
		const e = setLabel(noEdits(), { source: 'other.json', item: 1, index: 1 }, 'il', 'x');
		expect(save(e)).toEqual([]);
	});

	it('rounds to the nearest sample at the rate it is given', () => {
		const iv = tiersToSave(moveBoundary(noEdits(), r(1, 1), 0.5, 0.12348), src, [words], [], 16000)[0].intervals!;
		expect(iv[0].end_sample).toBe(1976); // 1975.68: the nearest, not the one below
	});

	it('refuses to save with no sample rate', () => {
		expect(() => tiersToSave(setLabel(noEdits(), r(1, 1), 'il', 'x'), src, [words], [], 0)).toThrow(/sample rate/);
	});

	it('a boundary moved and a label of an interval next to it are one change to that tier, not two', () => {
		let e = moveBoundary(noEdits(), r(1, 1), 0.5, 0.45);
		e = setLabel(e, r(1, 2), '', 'x');
		const iv = save(e)[0].intervals!;
		expect(iv.map((x) => [x.start_sample, x.end_sample, x.label])).toEqual([
			[0, 450, 'il'],
			[450, 800, 'x'],
			[800, 1000, 'gatto']
		]);
	});

	it('an undone edit sends nothing', () => {
		expect(save(undo(setLabel(noEdits(), r(1, 3), 'gatto', 'cane')))).toEqual([]);
	});

	it('cuts in two tiers are each sent, tier by tier, whatever order they were made in', () => {
		const second = splitInterval(noEdits(), src, phones, 0.25)!;
		const both = splitInterval(second.edits, src, words, 0.25)!;
		const got = save(both.edits);
		expect(got.map((t) => [t.item, t.intervals!.length])).toEqual([
			[1, 4],
			[2, 3]
		]);
	});

	it('a cut made against a tier that has since lost intervals goes after the last, and is not lost', () => {
		const cut = splitInterval(noEdits(), src, words, 0.9)!; // after interval 3
		const stale: DocIntervalTier = { item: 1, intervals: [words.intervals[0]] }; // the tier as read again with one interval
		const iv = tiersToSave(cut.edits, src, [stale], [], RATE)[0].intervals!;
		expect(iv.length).toBe(2);
		expect(iv[1].id).toBeUndefined(); // the cut piece is new
	});

	it('an edit to a tier that was not given is an error, not dropped', () => {
		const e = setLabel(noEdits(), r(7, 1), 'x', 'y');
		expect(() => tiersToSave(e, src, [words], [lm], RATE)).toThrow(/tier 7/);
	});

	it('a landmark added and then deleted is nothing to send', () => {
		const added = insertPoint(noEdits(), r(3, -1), 0.3, 'Nc');
		const gone = save(deletePoint(added, r(3, -1)));
		expect(gone).toEqual([]);
	});
});

import { describe, expect, it } from 'vitest';
import type { TierSet } from '../api/client';
import { deleteInterval, insertPoint, noEdits, setLabel, setLabels } from './edits';
import { planWide, wideSummary } from './replacewide';
import { noQuery, type Query } from './search';

const iv = (a: number, b: number, text: string) => ({ t0_s: a, t1_s: b, text });
function set(variant: string, over: Partial<TierSet> = {}): TierSet {
	return {
		source: `r.${variant}.annot.json`,
		variant,
		revision: 1,
		sample_rate: 1000,
		xmax_s: 3,
		tiers: [
			{ item: 1, name: 'words', intervals: [iv(0, 1, 'bad'), iv(1, 2, 'bed'), iv(2, 3, 'xx')] },
			{ item: 2, name: 'phones', intervals: [iv(0, 3, 'b')] }
		],
		point_tiers: [{ item: 3, name: 'LM', points: [{ t_s: 0.5, text: 'b+' }, { t_s: 1.5, text: 'g' }] }],
		...over
	};
}
const q = (over: Partial<Query>): Query => ({ ...noQuery(), ...over });
const sets = [set('A'), set('B')];

describe('planWide', () => {
	it('annotation scope: every lane of the annotation on screen, landmarks too, and no other annotation', () => {
		const p = planWide(sets, 0, noEdits(), q({ text: 'b' }), 'p', 'annotation');
		expect(p.changes.map((c) => [c.name, c.lane, c.before, c.text])).toEqual([
			['A', 'words', 'bad', 'pad'],
			['A', 'words', 'bed', 'ped'],
			['A', 'phones', 'b', 'p'],
			['A', 'LM', 'b+', 'p+']
		]);
	});

	it('recording scope: every annotation of the recording, in the order they are', () => {
		const p = planWide(sets, 0, noEdits(), q({ text: 'b' }), 'p', 'recording');
		expect(wideSummary(p).map((s) => [s.name, s.n, s.lanes.map((l) => `${l.lane}:${l.n}`).join(',')])).toEqual([
			['A', 4, 'words:2,phones:1,LM:1'],
			['B', 4, 'words:2,phones:1,LM:1']
		]);
	});

	it('a lane chosen in the search bar narrows it by name in every annotation', () => {
		const p = planWide(sets, 0, noEdits(), q({ text: 'b', lane: 'words' }), 'p', 'recording');
		expect(p.changes.map((c) => `${c.name}:${c.lane}`)).toEqual(['A:words', 'A:words', 'B:words', 'B:words']);
	});

	it('reads the labels as they now stand: an unsaved edit is what is searched, one deleted is not, one cut or added is', () => {
		let e = setLabel(noEdits(), { source: sets[0].source, item: 1, index: 3 }, 'xx', 'bix');
		e = deleteInterval(e, sets[0].source, sets[0].tiers[0], 1);
		e = insertPoint(e, { source: sets[1].source, item: 3, index: -1 }, 2, 'b-');
		const p = planWide(sets, 0, e, q({ text: 'b' }), 'p', 'recording');
		expect(p.changes.filter((c) => c.name === 'A' && c.lane === 'words').map((c) => [c.before, c.text])).toEqual([['bed', 'ped'], ['bix', 'pix']]);
		expect(p.changes.find((c) => c.before === 'b-')?.ref).toEqual({ source: sets[1].source, item: 3, index: -1 });
		// what the file has there is kept: the original is the file's, not the edited label
		expect(p.changes.find((c) => c.before === 'bix')?.original).toBe('xx');
	});

	it('leaves a read-only annotation alone and says how many it would have changed and why', () => {
		const p = planWide([set('A'), set('B', { read_only: 'the folder cannot be written to' })], 0, noEdits(), q({ text: 'b' }), 'p', 'recording');
		expect(p.changes.every((c) => c.name === 'A')).toBe(true);
		expect(p.readOnly).toEqual([{ name: 'B', why: 'the folder cannot be written to', matches: 4 }]);
	});

	it('does not make a label empty, and says why; and does not touch an unlabeled interval', () => {
		const p = planWide(sets, 0, noEdits(), q({ text: 'b' }), '', 'annotation');
		expect(p.invalid).toBe(1); // "b" and "b+"... "b" only: "b+" becomes "+"
		expect(p.invalidWhy).toMatch(/empty/);
		const empty = planWide([set('A', { tiers: [{ item: 1, name: 'words', intervals: [iv(0, 1, '')] }], point_tiers: [] })], 0, noEdits(), q({ text: '', regex: true }), 'x', 'annotation');
		expect(empty.changes).toEqual([]);
	});

	it('names an annotation with no variant by its file, and keeps two of them apart', () => {
		const two = [set('', { source: 'r.textgrid.annot.json' }), set('', { source: 'r.other.annot.json' })];
		const sum = wideSummary(planWide(two, 0, noEdits(), q({ text: 'b' }), 'p', 'recording'));
		expect(sum.map((s) => s.name)).toEqual(['r.textgrid.annot.json', 'r.other.annot.json']);
	});

	it('changes are one step to undo, whatever the number of annotations', () => {
		const p = planWide(sets, 0, noEdits(), q({ text: 'b' }), 'p', 'recording');
		const e = setLabels(noEdits(), p.changes.map((c) => ({ ref: c.ref, original: c.original, text: c.text })));
		expect(e.undone.length).toBe(1);
		expect(Object.keys(e.current).length).toBe(8);
	});
});

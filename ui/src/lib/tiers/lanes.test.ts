import { describe, expect, it } from 'vitest';
import type { AnnotationSchema } from '../api/client';
import { deleteLaneQuestion, renameLaneQuestion, laneNameProblem, laneTools, moveTarget, noRelations, relationEdits, relationsOf, rulesNaming, suggestions } from './lanes';

const schema: AnnotationSchema = {
	id: 'x',
	revision: 1,
	name: 'LaMIT',
	short_name: 'lamit',
	lanes: [
		{ name: 'words', kind: 'interval' },
		{ name: 'LM', kind: 'point' },
		{ name: 'LmMods', kind: 'point', role: 'modification', modifies: 'LM' },
		{ name: 'comments', kind: 'point' }
	]
};

describe('the name of a lane', () => {
	it('is there, short enough and not another lane’s', () => {
		expect(laneNameProblem('notes', ['words'])).toBeNull();
		expect(laneNameProblem('', ['words'])).toMatch(/needs a name/);
		expect(laneNameProblem('  ', ['words'])).toMatch(/needs a name/);
		expect(laneNameProblem('x'.repeat(201), [])).toMatch(/at most 200/);
		expect(laneNameProblem('x'.repeat(200), [])).toBeNull();
		expect(laneNameProblem('words', ['words'])).toMatch(/already/);
	});
	it('may stay what it is when it is being renamed', () => {
		expect(laneNameProblem('words', ['words', 'LM'], 'words')).toBeNull();
		expect(laneNameProblem('LM', ['words', 'LM'], 'words')).toMatch(/already/);
	});
});

describe('the lanes of the schema that can be added', () => {
	it('are those the annotation lacks, and a modification lane only where its lane is', () => {
		expect(suggestions(schema, ['words']).map((l) => l.name)).toEqual(['LM', 'comments']);
		expect(suggestions(schema, ['words', 'LM']).map((l) => l.name)).toEqual(['LmMods', 'comments']);
		expect(suggestions(schema, schema.lanes.map((l) => l.name))).toEqual([]);
		expect(suggestions(undefined, ['words'])).toEqual([]);
	});
});

describe('moving a lane', () => {
	it('goes one place, and not past the ends', () => {
		const names = ['a', 'b', 'c'];
		expect(moveTarget(names, 'b', -1)).toBe(0);
		expect(moveTarget(names, 'b', 1)).toBe(2);
		expect(moveTarget(names, 'a', -1)).toBeNull();
		expect(moveTarget(names, 'c', 1)).toBeNull();
		expect(moveTarget(names, 'nope', 1)).toBeNull();
	});
});

describe('the commands of a lane’s menu', () => {
	const base = { names: ['words', 'LM', 'LmMods'], lane: 'LM', modifiedBy: { LM: ['LmMods'] }, blocked: null };
	it('say what they do', () => {
		const t = laneTools({ ...base, lane: 'words', modifiedBy: {} });
		expect([t.add.enabled, t.properties.enabled, t.up.enabled, t.down.enabled, t.delete.enabled]).toEqual([true, true, false, true, true]);
		expect(t.up.title).toBe('words is the first lane');
		expect(t.down.title).toBe('Move words down one place');
		expect(t.delete.title).toBe('Delete words and everything in it: you are asked first');
	});
	it('the ends cannot move past them', () => {
		expect(laneTools({ ...base, lane: 'LmMods', modifiedBy: {} }).down).toEqual({ enabled: false, title: 'LmMods is the last lane' });
	});
	it('a lane that another modifies cannot be deleted from under it', () => {
		const t = laneTools(base).delete;
		expect(t.enabled).toBe(false);
		expect(t.title).toBe('LmMods modifies LM: delete it first');
		expect(laneTools({ ...base, modifiedBy: { LM: ['A', 'B'] } }).delete.title).toBe('A, B modify LM: delete them first');
	});
	it('the last lane stays', () => {
		const t = laneTools({ names: ['words'], lane: 'words', modifiedBy: {}, blocked: null });
		expect(t.delete.enabled).toBe(false);
		expect(t.delete.title).toMatch(/last lane/);
	});
	it('are all dimmed with one reason when the annotation cannot be changed now', () => {
		const t = laneTools({ ...base, blocked: 'Save or undo your edits to this annotation first: lane changes are saved at once' });
		for (const x of [t.add, t.properties, t.up, t.down, t.delete]) {
			expect(x.enabled).toBe(false);
			expect(x.title).toMatch(/Save or undo/);
		}
	});
});

describe('the question before a lane is deleted', () => {
	it('names the lane and what goes with it, and says it is kept in the history', () => {
		const q = deleteLaneQuestion('words', 'interval', 30, 12);
		expect(q.title).toBe('Delete the lane words?');
		expect(q.body).toContain('12 labels');
		expect(q.body).toContain('history');
		expect(deleteLaneQuestion('words', 'interval', 1, 0).body).toContain('no labels');
		expect(deleteLaneQuestion('words', 'interval', 3, 1).body).toContain('1 label ');
		expect(deleteLaneQuestion('LM', 'point', 67, 0).body).toContain('67 landmarks');
		expect(deleteLaneQuestion('LM', 'point', 1, 0).body).toContain('1 landmark ');
	});
});

describe('the rules that name a lane (what a rename leaves behind)', () => {
	const rules = {
		same_instant_ms: 2,
		bases: { words: 'words', 'words 2': 'words', LM: 'LM' },
		nests: [{ parent: 'words', child: 'phones' }],
		siblings: [['ipa', 'xsampa']],
		contain: [{ child: 'LM', parent: 'ph*', slack_ms: 0, child_label: null, parent_label: null }],
		empty_means: [{ lane: 'words', means: 'silence' }]
	};
	it('are listed in words, by name, by pattern, and for an overflow lane by its base', () => {
		expect(rulesNaming(rules, 'words')).toEqual(['nesting of words and phones', 'what an empty interval is called in words']);
		expect(rulesNaming(rules, 'phones')).toEqual(['nesting of words and phones', 'containment of LM in ph*']);
		expect(rulesNaming(rules, 'words 2')).toEqual(['nesting of words and phones', 'what an empty interval is called in words']);
		expect(rulesNaming(rules, 'xsampa')).toEqual(['siblings ipa, xsampa']);
		expect(rulesNaming(rules, 'LM')).toEqual(['containment of LM in ph*']);
	});
	it('are none for a lane no rule names, or when there are no rules', () => {
		expect(rulesNaming(rules, 'comments')).toEqual([]);
		expect(rulesNaming(null, 'words')).toEqual([]);
		expect(rulesNaming(undefined, 'words')).toEqual([]);
	});
});

describe('how a lane relates to the others, as the schema’s file says', () => {
	const sch: AnnotationSchema = {
		...schema,
		nests: [{ parent: 'words', child: 'phones' }],
		siblings: [['words', 'canonical', 'realized']],
		contain: [
			{ child: 'LM', parent: 'phones' },
			{ child: 'LM', parent: 'words' },
			{ child: 'phones', parent: 'words' }
		]
	};
	it('are read by the lane’s exact name', () => {
		expect(relationsOf(sch, 'phones')).toEqual({ parent: 'words', siblings: [], inside: ['words'] });
		expect(relationsOf(sch, 'canonical')).toEqual({ parent: '', siblings: ['words', 'realized'], inside: [] });
		expect(relationsOf(sch, 'LM')).toEqual({ parent: '', siblings: [], inside: ['phones', 'words'] });
		expect(relationsOf(sch, 'comments')).toEqual(noRelations());
		expect(relationsOf(undefined, 'x')).toEqual(noRelations());
	});
	it('give only the changes: none when nothing differs, one edit for each relation that does', () => {
		const same = relationsOf(sch, 'LM');
		expect(relationEdits('LM', same, { ...same })).toEqual([]);
		expect(relationEdits('LM', same, { ...same, inside: ['phones', 'words'].reverse() })).toEqual([]); // the order is not a change
		expect(relationEdits('LM', same, { ...same, parent: 'phones' })).toEqual([{ op: 'set_parent', lane: 'LM', parent: 'phones' }]);
		expect(relationEdits('LM', same, { parent: '', siblings: ['words'], inside: ['phones'] })).toEqual([
			{ op: 'set_siblings', lane: 'LM', others: ['words'] },
			{ op: 'set_inside', lane: 'LM', others: ['phones'] }
		]);
		expect(relationEdits('phones', relationsOf(sch, 'phones'), noRelations())).toEqual([
			{ op: 'set_parent', lane: 'phones', parent: '' },
			{ op: 'set_inside', lane: 'phones', others: [] }
		]);
	});
});

describe('the questions before a lane is deleted or renamed', () => {
	it('say that it may break any existing annotation', () => {
		expect(deleteLaneQuestion('words', 'interval', 3, 1).body).toMatch(/may break any existing annotation/);
		expect(renameLaneQuestion('words', 'tokens', null).body).toMatch(/may break any existing annotation/);
	});
	it('name both names, and the schema only when it is renamed too', () => {
		const q = renameLaneQuestion('words', 'tokens', null);
		expect(q.title).toBe('Rename the lane words to tokens?');
		expect(q.body).not.toContain('file of the schema');
		expect(renameLaneQuestion('words', 'tokens', 'TIMIT').body).toContain('file of the schema TIMIT too');
	});
});

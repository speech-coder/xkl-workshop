import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { DEFAULT_EMPTY_MEANS, emptyName, emptyWord } from './empty';

const rules = {
	bases: { words: 'words', 'words 2': 'words', phones: 'phones', other: 'other' },
	empty_means: [
		{ lane: 'words*', means: 'silence' },
		{ lane: 'phones', means: 'pause' },
		{ lane: '*', means: 'nothing' }
	]
};

describe('emptyWord', () => {
	it('is unlabeled where nothing is said', () => {
		expect(DEFAULT_EMPTY_MEANS).toBe('unlabeled');
		expect(emptyWord(null, 'words')).toBe('unlabeled');
		expect(emptyWord(undefined, 'words')).toBe('unlabeled');
		expect(emptyWord({ bases: {} }, 'words')).toBe('unlabeled');
		expect(emptyWord({ bases: {}, empty_means: [] }, 'words')).toBe('unlabeled');
	});

	it('is the first rule whose lane pattern matches, as the server has it', () => {
		expect(emptyWord(rules, 'words')).toBe('silence');
		expect(emptyWord(rules, 'phones')).toBe('pause');
		expect(emptyWord(rules, 'other')).toBe('nothing');
		expect(emptyWord({ ...rules, empty_means: [{ lane: 'phones', means: 'pause' }] }, 'words')).toBe('unlabeled');
	});

	it('an overflow lane has its base\'s, by the base the server names', () => {
		expect(emptyWord({ bases: { 'phones 2': 'phones' }, empty_means: [{ lane: 'phones', means: 'pause' }] }, 'phones 2')).toBe('pause');
		expect(emptyWord({ bases: {}, empty_means: [{ lane: 'phones', means: 'pause' }] }, 'phones 2')).toBe('unlabeled');
	});

	it('patterns are lane patterns: ? and [] and a / that * does not cross', () => {
		const r = { bases: {}, empty_means: [{ lane: 'w?rds', means: 'q' }, { lane: 'a/*', means: 'slash' }] };
		expect(emptyWord(r, 'words')).toBe('q');
		expect(emptyWord(r, 'a/b')).toBe('slash');
		expect(emptyWord(r, 'a/b/c')).toBe('unlabeled');
	});
});

interface Case {
	name: string;
	rules: { lane: string; means: string }[];
	lanes: string[];
	want: Record<string, string>;
}
const here = dirname(fileURLToPath(import.meta.url));
const cases: Case[] = JSON.parse(readFileSync(join(here, '../../../../api/annotation/testdata/empty-cases.json'), 'utf8'));

describe('emptyWord, on the cases Go runs too', () => {
	it('has the cases', () => expect(cases.length).toBeGreaterThanOrEqual(5));
	for (const c of cases) {
		it(c.name, () => {
			// the service sends each lane's base; "words 2" is of "words" under the default pattern
			const bases = Object.fromEntries(c.lanes.map((l) => [l, l.replace(/^(.*) [0-9]+$/, '$1')]));
			for (const lane of c.lanes) expect(emptyWord({ bases, empty_means: c.rules }, lane), lane).toBe(c.want[lane]);
		});
	}
});

describe('emptyName', () => {
	it('is the word in brackets', () => {
		expect(emptyName('silence')).toBe('(silence)');
		expect(emptyName(DEFAULT_EMPTY_MEANS)).toBe('(unlabeled)');
	});
});

import { describe, it, expect } from 'vitest';
import { isWordTier, sliceCaption, type CaptionTier } from './caption';

const iv = (a: number, b: number, label: string) => ({ start_sample: a, end_sample: b, label });

// LaMIT: words and a phoneme tier. "volentieri" 0-100 ending in phones ... "r" 60-80, "iy" 80-100;
// "a" 100-190 with its single phone "aa".
const lamit: CaptionTier[] = [
	{ name: 'words', intervals: [iv(0, 100, 'volentieri'), iv(100, 190, 'a')] },
	{ name: 'LEXI phoneme', intervals: [iv(60, 80, 'r'), iv(80, 100, 'iy'), iv(100, 190, 'aa')] }
];

describe('isWordTier', () => {
	it('knows the spellings of a word tier', () => {
		for (const n of ['words', 'word', 'Words', 'words 2', 'WORDS']) expect(isWordTier(n), n).toBe(true);
		for (const n of ['LEXI phoneme', 'phones', 'text', 'canonical', 'pos']) expect(isWordTier(n), n).toBe(false);
	});
});

describe('sliceCaption', () => {
	it('names the word and the smallest label that contains the instant', () => {
		expect(sliceCaption(lamit, 90)).toEqual([
			{ tier: 'words', text: 'volentieri' },
			{ tier: 'LEXI phoneme', text: 'iy' }
		]);
	});

	it('shows a word with a single phone as both, though they are the same length', () => {
		expect(sliceCaption(lamit, 150)).toEqual([
			{ tier: 'words', text: 'a' },
			{ tier: 'LEXI phoneme', text: 'aa' }
		]);
	});

	it('is the word alone where no finer tier has a label', () => {
		// 0-60 is in "volentieri" and in no phone.
		expect(sliceCaption(lamit, 10)).toEqual([{ tier: 'words', text: 'volentieri' }]);
	});

	it('is the smallest label alone where there is no word', () => {
		expect(sliceCaption([lamit[1]], 90)).toEqual([{ tier: 'LEXI phoneme', text: 'iy' }]);
	});

	it('is nothing outside every interval', () => {
		expect(sliceCaption(lamit, 500)).toEqual([]);
		expect(sliceCaption([], 5)).toEqual([]);
	});

	it('picks the smallest among several tiers, whatever they are called (Buckeye)', () => {
		const buckeye: CaptionTier[] = [
			{ name: 'words', intervals: [iv(0, 100, 'okay')] },
			{ name: 'canonical', intervals: [iv(0, 100, 'ow k ey')] },
			{ name: 'realized', intervals: [iv(0, 100, 'k ay')] },
			{ name: 'pos', intervals: [iv(0, 100, 'NN')] },
			{ name: 'phones', intervals: [iv(0, 40, 'k'), iv(40, 100, 'ay')] }
		];
		expect(sliceCaption(buckeye, 70)).toEqual([
			{ tier: 'words', text: 'okay' },
			{ tier: 'phones', text: 'ay' }
		]);
	});

	it('uses the shorter of two overlapping words (TIMIT: words and words 2)', () => {
		const timit: CaptionTier[] = [
			{ name: 'text', intervals: [iv(0, 1000, 'She had your dark suit.')] },
			{ name: 'words', intervals: [iv(100, 300, 'had')] },
			{ name: 'words 2', intervals: [iv(200, 260, 'your')] }
		];
		// at 220 both words contain the instant; the sentence is never the smallest.
		expect(sliceCaption(timit, 220)).toEqual([{ tier: 'words 2', text: 'your' }]);
		expect(sliceCaption(timit, 150)).toEqual([{ tier: 'words', text: 'had' }]);
		// the sentence tier alone is a label for the whole recording and still the only one there.
		expect(sliceCaption(timit, 800)).toEqual([{ tier: 'text', text: 'She had your dark suit.' }]);
	});

	it('adds the active tier when it is a third thing, and not when it is already named', () => {
		const lm = { tier: 'LM', text: 'V' };
		expect(sliceCaption(lamit, 90, lm)).toEqual([
			{ tier: 'words', text: 'volentieri' },
			{ tier: 'LEXI phoneme', text: 'iy' },
			lm
		]);
		expect(sliceCaption(lamit, 90, { tier: 'words', text: 'volentieri' })).toHaveLength(2);
		expect(sliceCaption(lamit, 90, { tier: 'LEXI phoneme', text: 'iy' })).toHaveLength(2);
	});

	it('never reads an empty label', () => {
		const tiers: CaptionTier[] = [
			{ name: 'words', intervals: [iv(0, 100, 'x')] },
			{ name: 'phones', intervals: [iv(0, 50, '  ')] }
		];
		expect(sliceCaption(tiers, 10)).toEqual([{ tier: 'words', text: 'x' }]);
	});
});

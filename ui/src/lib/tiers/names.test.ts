import { describe, it, expect } from 'vitest';
import { canonicalTierName, resolveTierName } from './names';

describe('canonicalTierName', () => {
	it('makes the LaMIT spellings of one tier equal', () => {
		for (const group of [
			['LMMods', 'LMmods', 'LmMods', 'Lmmods'],
			['VG Mods', 'VGMods', 'VGmods'],
			['VG Place', 'VGPlace', 'VGplace'],
			['comments', 'Comments']
		]) {
			expect(new Set(group.map(canonicalTierName)).size).toBe(1);
		}
	});

	it('keeps different tiers different', () => {
		// A prediction and a modification of it, or a tier and its prediction.
		expect(canonicalTierName('LM')).not.toBe(canonicalTierName('predLM'));
		expect(canonicalTierName('pred_vgplace')).not.toBe(canonicalTierName('VGplace'));
		expect(canonicalTierName('LMmods')).not.toBe(canonicalTierName('LM'));
		expect(canonicalTierName('word')).not.toBe(canonicalTierName('words'));
	});
});

describe('resolveTierName', () => {
	const level = ['words', 'LEXI phoneme', 'LM', 'LMMods', 'VG Place'];

	it('finds the tier the reader was on under another spelling', () => {
		expect(resolveTierName(level, 'LmMods')).toBe('LMMods');
		expect(resolveTierName(level, 'VGPlace')).toBe('VG Place');
	});

	it('prefers the exact name', () => {
		expect(resolveTierName(['LMmods', 'LMMods'], 'LMMods')).toBe('LMMods');
	});

	it('is null when the level has no such tier, so the caller falls back', () => {
		expect(resolveTierName(level, 'predLM')).toBeNull();
		expect(resolveTierName([], 'LM')).toBeNull();
	});

	it('does not match an unnamed tier to another unnamed tier by sloppy equality', () => {
		expect(resolveTierName(['', 'words'], '')).toBe('');
		expect(resolveTierName(['words', ' '], '')).toBeNull();
		expect(resolveTierName(['words'], '--')).toBeNull();
	});
});

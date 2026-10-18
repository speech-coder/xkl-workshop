import { describe, expect, it } from 'vitest';
import { autosaveTarget } from './autosave';

describe('autosaveTarget', () => {
	const loaded = ['a.TextGrid'];
	it('has nothing to save when nothing is edited', () => {
		expect(autosaveTarget([], 'replace', loaded)).toBeNull();
	});
	it('does not decide for the reader: no earlier choice, no autosave', () => {
		expect(autosaveTarget(['a.TextGrid'], null, loaded)).toBeNull();
	});
	it('follows the choice made earlier for the recording', () => {
		expect(autosaveTarget(['a.TextGrid'], 'replace', loaded)).toEqual({ source: 'a.TextGrid', mode: 'replace' });
		expect(autosaveTarget(['a.TextGrid'], 'copy', loaded)).toEqual({ source: 'a.TextGrid', mode: 'copy' });
	});
	it('writes a working copy in place whatever was chosen, and with no choice at all', () => {
		const l = ['a.TextGrid', 'a_edited.TextGrid'];
		expect(autosaveTarget(['a_edited.TextGrid'], 'replace', l)).toEqual({ source: 'a_edited.TextGrid', mode: 'copy' });
		expect(autosaveTarget(['a_edited.TextGrid'], null, l)).toEqual({ source: 'a_edited.TextGrid', mode: 'copy' });
	});
	it('does not write a copy over an earlier copy: that is a question', () => {
		expect(autosaveTarget(['a.TextGrid'], 'copy', ['a.TextGrid', 'a_edited.TextGrid'])).toBeNull();
	});
	it('replacing is not held back by an earlier copy', () => {
		expect(autosaveTarget(['a.TextGrid'], 'replace', ['a.TextGrid', 'a_edited.TextGrid'])).toEqual({
			source: 'a.TextGrid',
			mode: 'replace'
		});
	});
	it('takes the first edited file', () => {
		expect(autosaveTarget(['b.TextGrid', 'a.TextGrid'], 'replace', loaded)?.source).toBe('b.TextGrid');
	});
	it('goes past a file that would have to ask to one that would not', () => {
		const l = ['a.TextGrid', 'a_edited.TextGrid'];
		// the original has an earlier copy beside it (a question); the working copy is settled
		expect(autosaveTarget(['a.TextGrid', 'a_edited.TextGrid'], 'copy', l)).toEqual({ source: 'a_edited.TextGrid', mode: 'copy' });
		expect(autosaveTarget(['a.TextGrid'], null, l)).toBeNull();
		// and one with no choice made yet does not hold up the working copy behind it
		expect(autosaveTarget(['a.TextGrid', 'a_edited.TextGrid'], null, l)).toEqual({ source: 'a_edited.TextGrid', mode: 'copy' });
	});
});

import { describe, expect, it } from 'vitest';
import { autosaveTarget } from './autosave';

describe('autosaveTarget', () => {
	it('has nothing to save when nothing is edited', () => {
		expect(autosaveTarget([])).toBeNull();
	});
	it('is the first annotation with edits', () => {
		expect(autosaveTarget(['b.x.annot.json', 'a.x.annot.json'])).toBe('b.x.annot.json');
	});
	it('goes past one that cannot be saved, and has nothing if none can', () => {
		expect(autosaveTarget(['a.x.annot.json', 'b.x.annot.json'], ['a.x.annot.json'])).toBe('b.x.annot.json');
		expect(autosaveTarget(['a.x.annot.json'], ['a.x.annot.json'])).toBeNull();
	});
});

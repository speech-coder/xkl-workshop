import { describe, it, expect } from 'vitest';
import { DOCUMENT_TYPES, fixtureFiles, manifest } from './support';

describe('the fixtures', () => {
	it('are all listed in the manifest, and the manifest lists only files that exist', () => {
		expect(manifest.map((m) => m.file).sort()).toEqual(fixtureFiles().sort());
	});

	it('keep valid and invalid in their own folders', () => {
		for (const m of manifest) expect(m.file.startsWith(m.valid ? 'valid/' : 'invalid/')).toBe(true);
	});

	it.each(DOCUMENT_TYPES.map((t) => t.id))('%s has at least one valid and one invalid document', (id) => {
		expect(manifest.filter((m) => m.schema === id && m.valid).length).toBeGreaterThan(0);
		expect(manifest.filter((m) => m.schema === id && !m.valid).length).toBeGreaterThan(0);
	});

	it('say why every invalid document is invalid, and where', () => {
		for (const m of manifest.filter((x) => !x.valid)) {
			expect(m.why.length, m.file).toBeGreaterThan(10);
			expect(typeof m.pointer, m.file).toBe('string');
		}
	});
});

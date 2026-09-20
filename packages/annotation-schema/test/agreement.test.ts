import { describe, it, expect } from 'vitest';
import { ajvFor, ajvLocations, flagged, manifest, readFixture, typeOf, zodLocations } from './support';

/**
 * The equivalence gate (design 07, Q61). Zod is the source; the gateway
 * validates the JSON Schema generated from it. If the two ever disagree about
 * a document, the server would accept what the client refuses or refuse what
 * the client accepts, and nothing else would notice.
 *
 * The same fixtures are what the Go validator is run against when the gateway
 * exists, which is the other half of this gate.
 */
describe.each(manifest.map((m) => [m.file, m] as const))('%s', (_file, entry) => {
	const type = typeOf(entry.schema);
	const doc = readFixture(entry.file);
	const zod = type.zod.safeParse(doc);
	const validate = ajvFor(type);
	const ajvOk = validate(doc);

	it(`is ${entry.valid ? 'valid' : 'invalid'} to Zod`, () => {
		expect(zod.success).toBe(entry.valid);
	});

	it(`is ${entry.valid ? 'valid' : 'invalid'} to the generated JSON Schema`, () => {
		expect(ajvOk, JSON.stringify(validate.errors)).toBe(entry.valid);
	});

	if (!entry.valid) {
		it('is flagged exactly where the manifest says, by both', () => {
			const where = entry.pointer ?? '';
			const zodAt = zod.success ? [] : zodLocations(zod.error.issues);
			const ajvAt = ajvLocations(validate.errors);
			expect(flagged(zodAt, where), `Zod said ${zodAt.join(', ')}`).toBe(true);
			expect(flagged(ajvAt, where), `JSON Schema said ${ajvAt.join(', ')}`).toBe(true);
		});
	}
});

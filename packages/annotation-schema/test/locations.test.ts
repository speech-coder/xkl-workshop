import { describe, it, expect } from 'vitest';
import { ajvFor, ajvLocations, escapeToken, flagged, pointer, readFixture, typeOf, zodLocations } from './support';

/**
 * The location gate must not be satisfiable by a generic error. These pin the
 * two cases a reviewer found: a union reports one error at the union node on
 * top of its branches' real ones, and a missing property is reported on its
 * parent. Neither may count as the place a document is wrong.
 */
function locationsOf(file: string, schema: string): { zod: string[]; ajv: string[] } {
	const type = typeOf(schema);
	const doc = readFixture(file);
	const zod = type.zod.safeParse(doc);
	const validate = ajvFor(type);
	validate(doc);
	return { zod: zod.success ? [] : zodLocations(zod.error.issues), ajv: ajvLocations(validate.errors) };
}

describe('the matcher', () => {
	it('is exact in both directions', () => {
		expect(flagged(['/a/b'], '/a/b')).toBe(true);
		expect(flagged(['/a/b'], '/a')).toBe(false); // a descendant is not the place
		expect(flagged(['/a'], '/a/b')).toBe(false); // nor is an ancestor
		expect(flagged([''], '/a')).toBe(false); // a root error is not every place
	});
});

describe('a union error is not a location', () => {
	const { zod, ajv } = locationsOf('invalid/annotation-schema.bad-severity.json', 'xkl.annotation-schema/1');

	it('names the severity, and not the union node or the root', () => {
		for (const at of [zod, ajv]) {
			expect(at).toContain('/rules/0/severity');
			expect(at).not.toContain('/rules/0');
			expect(at).not.toContain('');
		}
	});

	it('does not flag a valid sibling field', () => {
		// Changing the expected pointer to a field that is fine must fail.
		expect(flagged(zod, '/rules/0/id')).toBe(false);
		expect(flagged(ajv, '/rules/0/id')).toBe(false);
	});
});

describe('a missing property is located at the property', () => {
	const { zod, ajv } = locationsOf('invalid/annotation.no-schema.json', 'xkl.annotation/1');

	it('says /schema, not the root that holds it', () => {
		for (const at of [zod, ajv]) {
			expect(at).toContain('/schema');
			expect(flagged(at, '')).toBe(false);
		}
	});
});

describe('a field error is not reported on its ancestors', () => {
	const { zod, ajv } = locationsOf('invalid/annotation.negative-sample.json', 'xkl.annotation/1');

	it('flags the sample and neither the item, the tier, nor the root', () => {
		for (const at of [zod, ajv]) {
			expect(flagged(at, '/tiers/2/items/0/sample')).toBe(true);
			for (const ancestor of ['/tiers/2/items/0', '/tiers/2', '/tiers', '']) {
				expect(flagged(at, ancestor), ancestor).toBe(false);
			}
		}
	});
});

describe('pointer tokens are escaped (RFC 6901)', () => {
	it('writes ~ as ~0 and / as ~1, tilde first', () => {
		expect(escapeToken('a/b')).toBe('a~1b');
		expect(escapeToken('a~b')).toBe('a~0b');
		// Escaping / first would turn the ~ it introduces into ~0 again.
		expect(escapeToken('~/')).toBe('~0~1');
		expect(pointer(['tiers', 0, 'a/b', 'c~d'])).toBe('/tiers/0/a~1b/c~0d');
	});

	describe('an unknown root key named recording/name', () => {
		const { zod, ajv } = locationsOf('invalid/annotation.slash-in-unknown-key.json', 'xkl.annotation/1');

		it('is located at /recording~1name', () => {
			for (const at of [zod, ajv]) expect(flagged(at, '/recording~1name')).toBe(true);
		});

		it('is not mistaken for the valid nested field /recording/name', () => {
			for (const at of [zod, ajv]) expect(flagged(at, '/recording/name')).toBe(false);
		});
	});

	it('writes a tilde in an unknown key as ~0', () => {
		const { zod, ajv } = locationsOf('invalid/annotation.tilde-in-unknown-key.json', 'xkl.annotation/1');
		for (const at of [zod, ajv]) {
			expect(flagged(at, '/a~0b')).toBe(true);
			expect(flagged(at, '/a~b')).toBe(false);
		}
	});
});

describe('only the closest branch of a union is located', () => {
	// A rule is one of three kinds. A document written for the first naturally
	// lacks the second's fields and has the third's unknown, so the other
	// branches complain about fields that are perfectly good. Those complaints
	// are not where the document is wrong.
	const severity = locationsOf('invalid/annotation-schema.bad-severity.json', 'xkl.annotation-schema/1');

	it('flags the one field that is wrong', () => {
		for (const at of [severity.zod, severity.ajv]) expect(flagged(at, '/rules/0/severity')).toBe(true);
	});

	it.each(['child_template_id', 'parent_template_id', 'template_id', 'params', 'type'])(
		'does not flag /rules/0/%s, which the closest branch accepts or does not have',
		(field) => {
			for (const at of [severity.zod, severity.ajv]) expect(flagged(at, `/rules/0/${field}`), field).toBe(false);
		}
	);

	it('keeps the type, not the severity, when the type is what is wrong', () => {
		const t = locationsOf('invalid/annotation-schema.unknown-rule-type.json', 'xkl.annotation-schema/1');
		for (const at of [t.zod, t.ajv]) {
			expect(flagged(at, '/rules/0/type')).toBe(true);
			expect(flagged(at, '/rules/0/severity')).toBe(false);
		}
	});

	it('picks the point branch of a tier, not the interval branch', () => {
		const t = locationsOf('invalid/annotation.negative-sample.json', 'xkl.annotation/1');
		for (const at of [t.zod, t.ajv]) {
			expect(flagged(at, '/tiers/2/items/0/sample')).toBe(true);
			// The interval branch would call the point tier's kind wrong.
			expect(flagged(at, '/tiers/2/kind')).toBe(false);
		}
	});
});

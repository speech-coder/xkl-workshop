import { describe, it, expect } from 'vitest';
import { z } from 'zod';
import Ajv2020 from 'ajv/dist/2020.js';

/**
 * JSON Schema counts string length in code points; JavaScript's `.length`
 * counts UTF-16 code units, so a character outside the BMP is two. Zod 4 makes
 * its string bounds count code points to match (it calls util.codePointLength),
 * and the fixtures with 200 and 201 emoji depend on that. This pins the
 * behaviour directly, so a Zod release that changed it fails here with the
 * reason in the name rather than as an unexplained fixture failure.
 */
describe('string length bounds mean the same in Zod and in the generated JSON Schema', () => {
	const schema = z.string().min(2).max(4);
	const validate = new Ajv2020({ strict: true, validateFormats: false }).compile(
		z.toJSONSchema(schema, { target: 'draft-2020-12' })
	);
	const e = '\u{1F600}'; // one code point, two UTF-16 code units

	it.each([
		['one emoji, one code point (below the minimum)', e, false],
		['two emoji, two code points', e + e, true],
		['three emoji, three code points, six UTF-16 units', e + e + e, true],
		['five emoji, five code points (over the maximum)', e.repeat(5), false],
		['ab', 'ab', true],
		['abcde', 'abcde', false],
		['e and a combining accent: two code points', 'é', true]
	])('%s', (_label, value, expected) => {
		expect(schema.safeParse(value).success).toBe(expected);
		expect(validate(value)).toBe(expected);
	});
});

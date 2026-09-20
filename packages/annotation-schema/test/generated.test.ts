import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { DOCUMENT_TYPES, jsonSchemaFor, schemaFileName } from '../src/registry';
import { SCHEMAS } from './support';

describe('the committed JSON Schema files', () => {
	// The Go gateway embeds these files and is built without Node, so they are
	// committed. A change to a Zod definition without `bun run generate` would
	// leave the gateway validating against yesterday's schema, in silence.
	it.each(DOCUMENT_TYPES.map((t) => [t.id, t] as const))('%s is what generate would write', (_id, type) => {
		const committed = readFileSync(join(SCHEMAS, schemaFileName(type.id)), 'utf8');
		expect(committed).toBe(JSON.stringify(jsonSchemaFor(type), null, 2) + '\n');
	});

	it('has no file for a document type that no longer exists', () => {
		const expected = DOCUMENT_TYPES.map((t) => schemaFileName(t.id)).sort();
		expect(readdirSync(SCHEMAS).sort()).toEqual(expected);
	});
});

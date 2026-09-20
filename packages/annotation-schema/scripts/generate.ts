/**
 * Writes the JSON Schema files into schemas/.
 *
 * They are committed, not built on demand, because the Go gateway embeds them
 * and must not need Node to be built. test/generated.test.ts fails if what is
 * committed differs from what this would write, so a change to a Zod
 * definition without a regenerate is a red test, not a stale schema.
 */
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { DOCUMENT_TYPES, jsonSchemaFor, schemaFileName } from '../src/registry';

const OUT = join(dirname(fileURLToPath(import.meta.url)), '..', 'schemas');
mkdirSync(OUT, { recursive: true });

for (const type of DOCUMENT_TYPES) {
	const file = join(OUT, schemaFileName(type.id));
	// Two-space indent, one key per line, trailing newline: stable diffs.
	writeFileSync(file, JSON.stringify(jsonSchemaFor(type), null, 2) + '\n');
	console.log('wrote', file);
}

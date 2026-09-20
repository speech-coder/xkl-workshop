import { describe, it, expect } from 'vitest';
import { DOCUMENT_TYPES, SCHEMA_BASE, jsonSchemaFor, schemaFileName } from '../src/registry';

describe('the registry', () => {
	it('has a unique id for every document type, in the form name/version', () => {
		const ids = DOCUMENT_TYPES.map((t) => t.id);
		expect(new Set(ids).size).toBe(ids.length);
		for (const id of ids) expect(id).toMatch(/^[a-z][a-z0-9.-]*\/[1-9][0-9]*$/);
	});

	it.each(DOCUMENT_TYPES.map((t) => [t.id, t] as const))(
		'%s: the schema field is that id, and the $id is derived from it',
		(id, type) => {
			const json = jsonSchemaFor(type) as {
				$id: string;
				$schema: string;
				properties: { schema: { const: string } };
			};
			// A document that carries its own type name is only useful if the name
			// in the schema and the key in the registry cannot differ.
			expect(json.properties.schema.const).toBe(id);
			expect(json.$id).toBe(SCHEMA_BASE + id);
			expect(json.$schema).toBe('https://json-schema.org/draft/2020-12/schema');
		}
	);

	it('gives each id its own file name', () => {
		const names = DOCUMENT_TYPES.map((t) => schemaFileName(t.id));
		expect(new Set(names).size).toBe(names.length);
		expect(schemaFileName('xkl.annotation/1')).toBe('xkl.annotation-1.schema.json');
	});
});

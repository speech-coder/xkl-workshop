import { describe, it, expect } from 'vitest';
import { DOCUMENT_TYPES, jsonSchemaFor } from '../src/registry';

type Node = Record<string, unknown>;

/** Every schema node in a JSON Schema, with the path to it. */
function nodes(value: unknown, path = '#'): Array<[string, Node]> {
	if (Array.isArray(value)) return value.flatMap((v, i) => nodes(v, `${path}/${i}`));
	if (value && typeof value === 'object') {
		const here: Array<[string, Node]> = [[path, value as Node]];
		return here.concat(
			Object.entries(value).flatMap(([k, v]) => nodes(v, `${path}/${k}`))
		);
	}
	return [];
}

describe.each(DOCUMENT_TYPES.map((t) => [t.id, t] as const))('%s', (_id, type) => {
	const all = nodes(jsonSchemaFor(type));

	it('closes every object, so a misspelt key is an error', () => {
		const open = all
			.filter(([, n]) => n.type === 'object' && n.properties !== undefined)
			.filter(([, n]) => n.additionalProperties !== false)
			.map(([p]) => p);
		expect(open).toEqual([]);
	});

	it('has no map with data-dependent keys', () => {
		// tiny-finder-ws addresses text by path (design 06). A key that is data,
		// like a tier's name, is not a legal path segment and cannot be searched.
		const maps = all
			.filter(([, n]) => typeof n.additionalProperties === 'object' || n.patternProperties !== undefined)
			.map(([p]) => p);
		expect(maps).toEqual([]);
	});

	it('refers to nothing outside itself', () => {
		// The gateway validates one document against one schema file.
		const external = all
			.filter(([, n]) => typeof n.$ref === 'string' && !(n.$ref as string).startsWith('#'))
			.map(([p]) => p);
		expect(external).toEqual([]);
	});

	it('uses only the keys of the schema field and fixed names for properties', () => {
		const bad = all
			.flatMap(([, n]) => Object.keys((n.properties as Node | undefined) ?? {}))
			.filter((k) => !/^[A-Za-z0-9_-]+$/.test(k));
		expect(bad).toEqual([]);
	});
});

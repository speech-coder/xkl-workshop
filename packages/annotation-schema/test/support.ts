import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import Ajv2020 from 'ajv/dist/2020.js';
import type { ValidateFunction } from 'ajv/dist/2020.js';
import { DOCUMENT_TYPES, documentType, jsonSchemaFor, type DocumentType } from '../src/registry';

export const ROOT = join(dirname(fileURLToPath(import.meta.url)), '..');
export const FIXTURES = join(ROOT, 'fixtures');
export const SCHEMAS = join(ROOT, 'schemas');

export interface ManifestEntry {
	file: string;
	schema: string;
	valid: boolean;
	why: string;
	/** For an invalid document: a JSON Pointer to where it goes wrong. */
	pointer?: string;
}

export const manifest: ManifestEntry[] = JSON.parse(
	readFileSync(join(FIXTURES, 'manifest.json'), 'utf8')
);

export const readFixture = (file: string): unknown =>
	JSON.parse(readFileSync(join(FIXTURES, file), 'utf8'));

export function fixtureFiles(): string[] {
	return ['valid', 'invalid'].flatMap((d) => readdirSync(join(FIXTURES, d)).map((f) => `${d}/${f}`));
}

/**
 * Ajv configured the way the Go validator will be by default: draft 2020-12,
 * strict about the schema itself, and `format` treated as an annotation. Zod
 * emits a `pattern` next to every `format` it cares about, so the pattern is
 * what decides on both sides; asserting formats on one side only would make
 * the two disagree for no reason that matters.
 */
export function ajvFor(type: DocumentType): ValidateFunction {
	const ajv = new Ajv2020({ strict: true, allErrors: true, validateFormats: false });
	return ajv.compile(jsonSchemaFor(type));
}

export function typeOf(id: string): DocumentType {
	const t = documentType(id);
	if (!t) throw new Error(`no document type ${id}`);
	return t;
}

export { DOCUMENT_TYPES };

/**
 * One token of a JSON Pointer (RFC 6901): `~` is written `~0` and `/` is
 * written `~1`, in that order. Without it a root key named `recording/name`
 * and the nested field `recording` -> `name` have the same location, and the
 * gate cannot tell the wrong field from the right one.
 */
export const escapeToken = (token: string): string => token.replace(/~/g, '~0').replace(/\//g, '~1');

/** A path as a JSON Pointer; the root is the empty string. */
export const pointer = (path: readonly PropertyKey[]): string =>
	path.length ? '/' + path.map((t) => escapeToken(String(t))).join('/') : '';

interface ZodIssueLike {
	code: string;
	path: readonly PropertyKey[];
	keys?: string[];
	errors?: ZodIssueLike[][];
}

/**
 * Where Zod says a document is wrong, as JSON Pointers.
 *
 * A union reports one generic issue at the union and keeps what each branch
 * said in `errors`, with paths relative to the union. The generic issue is
 * dropped, because "no branch matched" is not a place. Of the branches, only
 * the closest one is kept, the one with the fewest problems: the others
 * complain about fields that are fine, since a document written for one rule
 * type naturally lacks the fields of the other two. An unrecognised key is
 * reported on its object, so each key becomes its own location.
 */
export function zodLocations(issues: readonly ZodIssueLike[], prefix: readonly PropertyKey[] = []): string[] {
	return issues.flatMap((issue) => {
		const at = [...prefix, ...issue.path];
		if (issue.code === 'invalid_union' && issue.errors?.length) {
			return closest(issue.errors.map((branch) => zodLocations(branch, at)));
		}
		if (issue.code === 'unrecognized_keys') return (issue.keys ?? []).map((k) => pointer([...at, k]));
		return [pointer(at)];
	});
}

/** The branch or branches with the fewest locations; all of them on a tie. */
function closest(branches: string[][]): string[] {
	const fewest = Math.min(...branches.map((b) => b.length));
	return branches.filter((b) => b.length === fewest).flat();
}

interface AjvErrorLike {
	keyword: string;
	instancePath: string;
	schemaPath: string;
	params: Record<string, unknown>;
}

const isUnion = (e: AjvErrorLike) => e.keyword === 'oneOf' || e.keyword === 'anyOf';

/**
 * The same for Ajv.
 *
 * `oneOf` and `anyOf` add a generic error at the union on top of the real ones
 * from each branch; it is dropped. Ajv does not say which branch applies, but
 * each branch error's schema path runs through `<union>/<branch index>/`, so
 * errors are grouped by branch and only the closest branch is kept, as for
 * Zod. A missing or unknown property is reported on its parent; it becomes the
 * property's own location, with the name escaped (Ajv's `instancePath` is
 * already escaped, the raw property names are not).
 */
export function ajvLocations(errors: readonly AjvErrorLike[] | null | undefined): string[] {
	const all = errors ?? [];
	const dropped = new Set<AjvErrorLike>();
	for (const union of all.filter(isUnion)) {
		const prefix = union.schemaPath + '/';
		const within = all.filter(
			(e) =>
				!isUnion(e) &&
				e.schemaPath.startsWith(prefix) &&
				(e.instancePath === union.instancePath || e.instancePath.startsWith(union.instancePath + '/'))
		);
		const byBranch = new Map<string, AjvErrorLike[]>();
		for (const e of within) {
			const branch = e.schemaPath.slice(prefix.length).split('/')[0] ?? '';
			byBranch.set(branch, [...(byBranch.get(branch) ?? []), e]);
		}
		const fewest = Math.min(...[...byBranch.values()].map((b) => b.length));
		for (const branch of byBranch.values()) if (branch.length > fewest) branch.forEach((e) => dropped.add(e));
	}
	return all
		.filter((e) => !isUnion(e) && !dropped.has(e))
		.map((e) => {
			if (e.keyword === 'required') return `${e.instancePath}/${escapeToken(String(e.params.missingProperty))}`;
			if (e.keyword === 'additionalProperties') {
				return `${e.instancePath}/${escapeToken(String(e.params.additionalProperty))}`;
			}
			return e.instancePath;
		});
}

/**
 * Whether a validator flagged exactly this location. Exactly, not "somewhere
 * above or below it": a generic error at the root or at a union would
 * otherwise satisfy every expectation, and the check would pass for a
 * validator that had found the wrong problem.
 */
export const flagged = (locations: readonly string[], expected: string): boolean =>
	locations.includes(expected);

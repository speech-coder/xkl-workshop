/**
 * The document types this package defines, and the JSON Schema generated for
 * each.
 *
 * A document names its type in its top-level `schema` field, in the form W8
 * already used (`xkl.tiers/1`). The gateway rejects an object that names none
 * or an unknown one, and validates the rest against the JSON Schema published
 * for that id (design 04). The set generated here is the starting set built
 * into the binary; the operator can publish others (Q47).
 */
import { z } from 'zod';
import { Annotation, ANNOTATION_ID } from './annotation';
import { AnnotationSchema, ANNOTATION_SCHEMA_ID } from './annotation-schema';
import { RecordingMeta, RECORDING_META_ID } from './recording-meta';

export interface DocumentType {
	/** The value of the document's `schema` field, `name/version`. */
	readonly id: string;
	readonly title: string;
	readonly zod: z.ZodType;
}

export const DOCUMENT_TYPES: readonly DocumentType[] = [
	{ id: ANNOTATION_ID, title: 'Annotation of one recording', zod: Annotation },
	{ id: ANNOTATION_SCHEMA_ID, title: 'Alphabets, tier templates and rules of a corpus', zod: AnnotationSchema },
	{ id: RECORDING_META_ID, title: 'Speaker, licence, consent and retention of a recording', zod: RecordingMeta }
];

/** The base of every generated `$id`. */
export const SCHEMA_BASE = 'https://schemas.officinavoce.it/';

/** `xkl.annotation/1` becomes `xkl.annotation-1.schema.json`. */
export function schemaFileName(id: string): string {
	return id.replace('/', '-') + '.schema.json';
}

/**
 * The JSON Schema for a document type, draft 2020-12.
 *
 * `io: 'input'` because what is validated is a document as it arrives. The
 * default `unrepresentable: 'throw'` is kept on purpose: if someone writes a
 * constraint JSON Schema cannot hold, generation fails instead of quietly
 * producing a schema that is looser than the Zod it came from.
 */
export function jsonSchemaFor(type: DocumentType): Record<string, unknown> {
	const generated = z.toJSONSchema(type.zod, { target: 'draft-2020-12', io: 'input' });
	const { $schema, ...rest } = generated as Record<string, unknown>;
	return { $schema, $id: SCHEMA_BASE + type.id, title: type.title, ...rest };
}

export function documentType(id: string): DocumentType | undefined {
	return DOCUMENT_TYPES.find((t) => t.id === id);
}

/**
 * `xkl.annotation-schema/1`: the alphabets, tier templates and rules of one
 * corpus (design 07). Stored as `annotation-schema.json` in the corpus folder.
 *
 * The name is confusing but earned: this is "a schema for annotations" as the
 * annotator means it, not a JSON Schema. The JSON Schemas are the files this
 * package generates, and this document is data they validate.
 */
import { z } from 'zod';
import { Id, Name, Provenance, Slug } from './common';
import { TierRole } from './annotation';

export const ANNOTATION_SCHEMA_ID = 'xkl.annotation-schema/1';

/**
 * A corpus uses IPA or X-SAMPA, never both (Q39), so it is stated once here
 * and phonetic alphabets inherit it. X-SAMPA is case-sensitive and IPA has
 * case pairs, which is why `case_sensitive` exists on an alphabet.
 */
export const SymbolEncoding = z.enum(['ipa', 'xsampa']);

export const AlphabetSymbol = z.strictObject({
	symbol: z.string().min(1),
	name: z.string().optional(),
	category: z.string().optional()
});

export const Alphabet = z.strictObject({
	id: Slug,
	name: Name,
	/** `phonetic` alphabets are written in the corpus's symbol encoding. */
	kind: z.enum(['phonetic', 'words', 'landmark', 'free']),
	case_sensitive: z.boolean(),
	/**
	 * Closed: only these symbols. Open: others are allowed but reported. The
	 * LaMIT modification tiers hold free notes (`double burst?`, `Sc+x`), so an
	 * alphabet need not be closed and a rule on it is `warn`, not `enforce`.
	 */
	closed: z.boolean(),
	symbols: z.array(AlphabetSymbol)
});

export const TierTemplate = z.strictObject({
	id: Slug,
	name: Name,
	kind: z.enum(['interval', 'point']),
	alphabet_id: Slug.optional(),
	/** The template this one nests inside: landmark in phoneme in word. */
	parent_template_id: Slug.optional(),
	role: TierRole.optional(),
	modifies_template_id: Slug.optional()
});

export const Severity = z.enum(['off', 'warn', 'enforce']);

const ruleBase = { id: Slug, severity: Severity };

/** Items of the child template lie inside items of the parent. Exact (Q35). */
export const ContainmentRule = z.strictObject({
	...ruleBase,
	type: z.literal('containment'),
	child_template_id: Slug,
	parent_template_id: Slug
});

/** Labels of the template come from its alphabet. */
export const AlphabetRule = z.strictObject({
	...ruleBase,
	type: z.literal('alphabet'),
	template_id: Slug
});

/**
 * The extension point (Q64): a rule type this package does not know, named
 * `x-...`, with its parameters as pairs. Tiling is not here because it is not
 * optional: an interval tier always tiles the recording.
 */
export const ExtensionRule = z.strictObject({
	...ruleBase,
	type: z.string().regex(/^x-[a-z0-9-]{1,60}$/),
	params: z.array(z.strictObject({ key: z.string().min(1), value: z.string() }))
});

export const Rule = z.union([ContainmentRule, AlphabetRule, ExtensionRule]);

export const AnnotationSchema = z.strictObject({
	schema: z.literal(ANNOTATION_SCHEMA_ID),
	id: Id,
	name: Name,
	symbol_encoding: SymbolEncoding,
	alphabets: z.array(Alphabet),
	tier_templates: z.array(TierTemplate),
	rules: z.array(Rule),
	_provenance: Provenance.optional()
});

export type AnnotationSchema = z.infer<typeof AnnotationSchema>;
export type Alphabet = z.infer<typeof Alphabet>;
export type TierTemplate = z.infer<typeof TierTemplate>;
export type Rule = z.infer<typeof Rule>;

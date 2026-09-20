/**
 * `xkl.annotation/1`: the annotation of one recording (design 07, W34).
 *
 * This is the file of record, `<name>.annot.json`. TextGrid and other formats
 * are import and export only.
 */
import { z } from 'zod';
import { Attribute, Id, Name, Provenance, RecordingRef, Sample, Slug } from './common';

export const ANNOTATION_ID = 'xkl.annotation/1';

/**
 * Where a tier comes from. The LaMIT corpus pairs a prediction tier with a
 * tier of manual modifications to it (`LM` and `LMmods`), so a tool can show
 * a prediction beside its corrections.
 */
export const TierRole = z.enum(['manual', 'predicted', 'modification']);

/** A span of the recording. `start_sample < end_sample` is a rule, not schema. */
export const IntervalItem = z.strictObject({
	id: Id,
	start_sample: Sample,
	end_sample: Sample,
	label: z.string(),
	attributes: z.array(Attribute).optional()
});

/** An instant: a landmark. A tick, not a zero-length span (W33). */
export const PointItem = z.strictObject({
	id: Id,
	sample: Sample,
	label: z.string(),
	attributes: z.array(Attribute).optional()
});

const tierBase = {
	id: Id,
	name: Name,
	/** The tier this one nests inside, for containment (W41). */
	parent_tier_id: Id.optional(),
	/** An alphabet declared in the corpus's annotation schema. */
	alphabet_id: Slug.optional(),
	role: TierRole.optional(),
	/** For role `modification`: the tier being modified. */
	modifies_tier_id: Id.optional()
};

export const IntervalTier = z.strictObject({
	...tierBase,
	kind: z.literal('interval'),
	items: z.array(IntervalItem)
});

export const PointTier = z.strictObject({
	...tierBase,
	kind: z.literal('point'),
	items: z.array(PointItem)
});

/** The kind decides what an item looks like, so it is a discriminated union. */
export const Tier = z.discriminatedUnion('kind', [IntervalTier, PointTier]);

/**
 * Several annotation documents may exist for one recording: two annotators, a
 * forced alignment and a manual one (Q79). The label tells them apart and one
 * is primary for display and search. That exactly one is primary is a corpus
 * rule, not something a single document can state.
 */
export const Variant = z.strictObject({
	label: z.string().regex(/^[A-Za-z0-9_-]{1,64}$/),
	primary: z.boolean()
});

/** The corpus's annotation schema this was last checked against (design 07). */
export const AnnotationSchemaRef = z.strictObject({
	id: Id,
	revision: z.int().min(1)
});

export const Annotation = z.strictObject({
	schema: z.literal(ANNOTATION_ID),
	id: Id,
	recording: RecordingRef,
	annotation_schema: AnnotationSchemaRef.optional(),
	variant: Variant.optional(),
	language: z.string().min(2).max(35).optional(),
	notes: z.string().optional(),
	tiers: z.array(Tier),
	_provenance: Provenance.optional()
});

export type Annotation = z.infer<typeof Annotation>;
export type Tier = z.infer<typeof Tier>;
export type IntervalItem = z.infer<typeof IntervalItem>;
export type PointItem = z.infer<typeof PointItem>;

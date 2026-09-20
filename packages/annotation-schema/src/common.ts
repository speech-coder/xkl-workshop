/**
 * Building blocks shared by every document type.
 *
 * The rule for everything in this package (design 07, W41): a constraint may
 * appear here only if it can be written in BOTH Zod and JSON Schema, because
 * the Go gateway validates the generated JSON Schema, not this code. So there
 * are no `.refine()` calls, no transforms, no `z.custom()`. Rules that need
 * two fields at once (an interval's start before its end, a child inside its
 * parent) are not structure; they belong to the rules engine in
 * annotation-core, which runs in the client.
 *
 * Every object is strict. A misspelt key is a validation error naming the key,
 * not data that is silently kept or silently dropped.
 *
 * Keys are fixed identifiers, never data. `tiers[*].items[*].label` can be
 * searched by path (design 06); a map keyed by a tier name or an attribute
 * name could not be. That is why attributes are a list of key/value pairs.
 */
import { z } from 'zod';

/** A UUIDv7. Never v4: ids must sort by creation time (W8, 00 section 2.0). */
export const Id = z.uuidv7();

/** An integer sample index at the recording's own rate (W7). */
export const Sample = z.int().nonnegative();

/** Hertz. */
export const SampleRate = z.int().positive();

export const Sha256 = z.string().regex(/^[0-9a-f]{64}$/, 'a lowercase hex SHA-256');

/** UTC only, `...Z`. Offsets are refused so one instant has one spelling. */
export const UtcTime = z.iso.datetime();

/**
 * A short identifier used inside a document: alphabet ids, tier-template ids,
 * rule ids. Lowercase, so two spellings of one id cannot coexist.
 */
export const Slug = z.string().regex(/^[a-z0-9][a-z0-9_-]{0,63}$/, 'a lowercase slug');

/** A name a person gave: a tier, a recording, a speaker. */
export const Name = z.string().min(1).max(200);

/** One free attribute. A list of pairs, not a map: see the note above. */
export const Attribute = z.strictObject({
	key: z.string().regex(/^[A-Za-z0-9_-]{1,64}$/),
	value: z.string()
});

/**
 * The recording a document belongs to. `sample_rate` and `total_samples` are
 * the canonical grid every time in the document is counted on (W7).
 */
export const RecordingRef = z.strictObject({
	name: Name,
	sha256: Sha256.optional(),
	sample_rate: SampleRate,
	total_samples: Sample
});

/**
 * Written by the server on every save and never trusted from a client (design
 * 04). The gateway strips whatever block arrives, validates the rest, then
 * adds this one, so it is declared here only so that a stored document, which
 * does carry it, still validates when it is read back.
 *
 * `_provenance` is the reserved name: the underscore marks it as the server's,
 * and it is a legal search path segment (design 06).
 */
export const Provenance = z.strictObject({
	saved_by: z.string().min(1),
	saved_at: UtcTime,
	rev: z.int().min(1),
	base_rev: z.int().min(0).nullable(),
	content_sha256: Sha256,
	device_id: z.string().min(1).optional(),
	client: z.strictObject({ name: z.string().min(1), version: z.string().min(1) }).optional(),
	/** For an import: what it came from, for example the TextGrid file name. */
	source: z.string().min(1).optional()
});

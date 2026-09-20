/**
 * `xkl.recording-meta/1`: speaker, licence, consent and retention of one
 * recording (W8). JSON now; W8 had it as YAML (W34, Q44).
 *
 * v1 stores and shows these and enforces nothing, but a corpus recorded
 * without them cannot later be shared with confidence, because nobody will
 * know what was agreed. The recorded person's consent lives here; the account
 * holder's consent to the service is a different thing and lives in
 * tiny-auth-ws (design 11).
 */
import { z } from 'zod';
import { Name, Provenance, Sha256, UtcTime } from './common';

export const RECORDING_META_ID = 'xkl.recording-meta/1';

export const Speaker = z.strictObject({
	/** A code, not a name: corpora are shared and speakers are not identified. */
	id: z.string().min(1).max(64).optional(),
	sex: z.enum(['female', 'male', 'other', 'unknown']).optional(),
	age: z.int().min(0).max(130).optional(),
	language: z.string().min(2).max(35).optional()
});

export const RecordingMeta = z.strictObject({
	schema: z.literal(RECORDING_META_ID),
	recording: z.strictObject({ name: Name, sha256: Sha256.optional() }),
	speaker: Speaker.optional(),
	recorded_at: UtcTime.optional(),
	/** An SPDX identifier or free text. */
	licence: z.string().optional(),
	/** What was agreed, in words: "research use, derived-data only". */
	consent: z.string().optional(),
	/** When the consent expires, or null for no expiry. */
	retention: UtcTime.nullable().optional(),
	notes: z.string().optional(),
	_provenance: Provenance.optional()
});

export type RecordingMeta = z.infer<typeof RecordingMeta>;

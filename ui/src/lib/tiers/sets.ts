import type { TierSet } from '../api/client';

/**
 * The annotation sets after one of them was saved or reloaded and the recording's sets were read again. A set with
 * unsaved edits keeps the content and the revision the page had when the edits were made: the edits are to that, and
 * a save of them must be on that revision, so that a change made to it meanwhile (another program, a hand edit) is
 * a conflict the reader is asked about, not something the edits quietly overwrite.
 */
export function mergeSets(old: readonly TierSet[], fresh: readonly TierSet[], editedSources: readonly string[]): TierSet[] {
	return fresh.map((f) => (editedSources.includes(f.source) ? (old.find((o) => o.source === f.source) ?? f) : f));
}

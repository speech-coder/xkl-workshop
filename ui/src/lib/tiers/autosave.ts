import { copyName, isEditedCopy, saveModeFor } from './edits';

/** The user's autosave preference (the settings file, `api/settings`). */
export interface AutosaveSetting {
	enabled: boolean;
	seconds: number;
}

export const NO_AUTOSAVE: AutosaveSetting = { enabled: false, seconds: 5 };

/**
 * What an autosave would write, or null when it must not: autosave never opens a question the reader cannot
 * see, so it saves only where the destination is already settled.
 *
 * - A file that is itself an `_edited` copy is written in place (edits.ts saveModeFor).
 * - Otherwise the choice made earlier for the recording: replace, or copy. Nothing chosen yet means the first
 *   save is the reader's (the Save button asks, and remembers).
 * - A copy that would be written over an earlier copy the reader has not seen is a question too: not autosaved.
 */
export function autosaveTarget(
	sourcesEdited: string[],
	remembered: 'replace' | 'copy' | null,
	loadedSources: string[]
): { source: string; mode: 'replace' | 'copy' } | null {
	// The first file whose destination is settled: one that is not waits for the reader, and does not hold up the rest.
	for (const source of sourcesEdited) {
		const mode = saveModeFor(source, remembered);
		if (!mode) continue;
		if (mode === 'copy' && !isEditedCopy(source) && loadedSources.includes(copyName(source))) continue;
		return { source, mode };
	}
	return null;
}

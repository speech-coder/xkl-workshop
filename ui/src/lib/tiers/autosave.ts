/** The user's autosave preference (the settings file, `api/settings`). */
export interface AutosaveSetting {
	enabled: boolean;
	seconds: number;
}

export const NO_AUTOSAVE: AutosaveSetting = { enabled: false, seconds: 5 };

/**
 * What an autosave would write: the first annotation with unsaved edits that can be saved, or null. An annotation is
 * always saved to itself (a new revision of its document), so there is no question of where, and nothing for an
 * autosave to wait on; one that cannot be saved (read-only) is not tried and does not hold up the rest.
 */
export function autosaveTarget(sourcesEdited: readonly string[], cannotSave: readonly string[] = []): string | null {
	return sourcesEdited.find((s) => !cannotSave.includes(s)) ?? null;
}

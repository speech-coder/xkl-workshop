/**
 * Telling that two tier names mean one tier.
 *
 * The LaMIT files do not spell a tier the same way twice: `LMMods`, `LMmods`, `LmMods` and
 * `Lmmods` are one tier; `VG Mods`, `VGMods` and `VGmods`; `VG Place`, `VGPlace` and `VGplace`;
 * `comments` and `Comments` (docs/lamit-corpus-notes.md). The tier the reader is stepping is
 * kept by name when they change level or recording, so with exact names a level that spells
 * it differently silently drops it and the keys move another tier.
 *
 * Case, spaces, underscores and hyphens are ignored, and nothing else: `LM` and `predLM`, and
 * `pred_vgplace` and `VGplace`, are different tiers (a prediction and a modification of it),
 * and stay different. Nothing is renamed on screen; this only decides which tier is meant.
 */
export function canonicalTierName(name: string): string {
	return name.toLowerCase().replace(/[\s_-]+/g, '');
}

/**
 * The name, among `names`, that `wanted` means: the exact one if there is one, else the first
 * with the same canonical name, else null. An empty or all-punctuation name matches only
 * itself exactly (some files have tiers with no name at all, and those are not one tier).
 */
export function resolveTierName(names: readonly string[], wanted: string): string | null {
	if (names.includes(wanted)) return wanted;
	const key = canonicalTierName(wanted);
	if (key === '') return null;
	return names.find((n) => canonicalTierName(n) === key) ?? null;
}

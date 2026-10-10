/**
 * Which annotation level a recording opens on.
 *
 * A recording can have several annotation files, one per level of work, named by suffix and
 * returned in name order: in the LaMIT corpus `..._LEXI`, `..._LEXI_LM`, `..._LEXI_LMm`,
 * `..._LEXI_LMm_VG_C_N_G`, `..._LEXI_LMm_VGm_C_N_G`. The suffixes are tags for tiers (the
 * paper, Data in Brief 42 (2022) 108275, Table 1): `LM` the predicted landmarks, `LMm` their
 * modifications from the waveform, `VG`/`VGm` the same for vowel properties, and so on. A
 * modification tier never comes without its prediction, so a longer tag list is a file with
 * more tiers, and the LAST level is the one to open on (W54).
 */
export function defaultSetIndex(sets: readonly unknown[]): number {
	return Math.max(0, sets.length - 1);
}

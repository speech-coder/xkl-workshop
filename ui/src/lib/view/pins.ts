/**
 * The values pinned in the f0 / formants lane (design 21), as they are in the frame now at the cursor.
 *
 * A pin is a label, `F0` or `F1`…`Fn`, and not a time or a frequency: it follows the cursor, so it is the label's peak in whatever frame
 * the cursor is on. A label with no such peak in this frame (or F0 when the frame is unvoiced) is not here; it stays pinned, and the lane
 * shows it as absent. The numbering is the lane's: peaks in ascending frequency from F1, which can be a different resonance in the next frame.
 */
export interface Pin {
	label: string;
	freq_hz: number;
	/** The level in dB; null for F0, which is a rate and not a peak. */
	amp: number | null;
	/** A peak the analysis inferred rather than located (the `*`). */
	hidden: boolean;
}

export function pinsOf(pinned: ReadonlySet<string>, slice: { f0_hz: number; peaks: { freq_hz: number; amp: number; hidden: boolean }[] } | null): Pin[] {
	if (!slice || pinned.size === 0) return [];
	const out: Pin[] = [];
	if (pinned.has('F0') && slice.f0_hz > 0) out.push({ label: 'F0', freq_hz: slice.f0_hz, amp: null, hidden: false });
	slice.peaks.forEach((p, i) => {
		if (pinned.has(`F${i + 1}`)) out.push({ label: `F${i + 1}`, freq_hz: p.freq_hz, amp: p.amp, hidden: p.hidden });
	});
	return out;
}

/** The pin colour a label is drawn in: the second shade for every other formant (F2, F4, F6), so two neighbours can be told apart. The lane's chips and the plot agree through this. */
export function pinIsAlt(label: string): boolean {
	const n = Number(label.slice(1));
	return label !== 'F0' && n % 2 === 0;
}

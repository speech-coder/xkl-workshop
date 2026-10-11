/**
 * The end of the interval the reader last selected, drawn as a thin line in the waveform and the
 * spectrogram beside the cursor, which sits at its start.
 *
 * It belongs to that one placement of the cursor: it is dropped the moment the cursor is anywhere
 * else (a click, a key, a step, a time typed, another recording), and does not come back if the
 * cursor later returns to the same sample. Pure, so the page only has to ask.
 */
export interface EndMark {
	/** Where the cursor was put, the interval's start, in samples. */
	start: number;
	/** The interval's end, in samples. */
	end: number;
}

/** The mark after the cursor is where it is now: the same mark while the cursor is still at its start, else none. */
export function endMarkAfterMove(mark: EndMark | null, cursorSample: number | null): EndMark | null {
	return mark !== null && cursorSample === mark.start ? mark : null;
}

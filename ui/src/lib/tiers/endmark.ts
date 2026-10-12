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

/**
 * The mark and the cursor after the selected interval has moved (a boundary dragged, a move undone): the mark
 * goes to where the interval is now, and the cursor goes with it if it sat at its start, as a selection leaves
 * it. `now` is null when the interval is no longer there, and the mark is dropped. A cursor that is somewhere
 * else stays, and the mark is already gone by then (endMarkAfterMove).
 */
export function followInterval(
	mark: EndMark | null,
	cursor: number | null,
	now: EndMark | null
): { mark: EndMark | null; cursor: number | null } {
	if (mark === null) return { mark, cursor };
	if (now === null) return { mark: null, cursor };
	if (now.start === mark.start && now.end === mark.end) return { mark, cursor };
	return { mark: { start: now.start, end: now.end }, cursor: cursor === mark.start ? now.start : cursor };
}

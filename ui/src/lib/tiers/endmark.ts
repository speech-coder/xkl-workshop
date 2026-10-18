/**
 * The end of the interval the reader last selected, drawn as a thin line in the waveform and the
 * spectrogram beside the cursor, which sits at its start.
 *
 * It belongs to that one placement of the cursor: it is dropped the moment the cursor is anywhere
 * else (a click, a key, a step, a time typed, another recording), and does not come back if the
 * cursor later returns to the same sample. Pure, so the page only has to ask.
 */
export interface EndMark {
	/** The interval's start, in samples. */
	start: number;
	/** The interval's end, in samples. */
	end: number;
	/**
	 * Which edge the cursor is on: 'start' (the default: a selection puts it there), or 'end' while the reader is
	 * moving the interval's end, when the cursor goes with the boundary held and the mark shows the other edge.
	 */
	edge?: 'start' | 'end';
}

/** Where the cursor is for this mark. */
export function cursorOf(mark: EndMark): number {
	return mark.edge === 'end' ? mark.end : mark.start;
}

/** Where the mark itself is drawn: the interval's other edge. */
export function otherOf(mark: EndMark): number {
	return mark.edge === 'end' ? mark.start : mark.end;
}

/** The mark after the cursor is where it is now: the same mark while the cursor is still on its edge, else none. */
export function endMarkAfterMove(mark: EndMark | null, cursorSample: number | null): EndMark | null {
	return mark !== null && cursorSample === cursorOf(mark) ? mark : null;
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
	const next: EndMark = mark.edge === 'end' ? { start: now.start, end: now.end, edge: 'end' } : { start: now.start, end: now.end };
	return { mark: next, cursor: cursor === cursorOf(mark) ? cursorOf(next) : cursor };
}

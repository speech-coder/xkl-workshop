/**
 * The page's own clipboard for annotations (W82): a label, and for an interval how long it was. It is the page's, not
 * the system's: copying a label out of the app and pasting it somewhere else is not what this is for.
 *
 * Pasting never moves a boundary that something labelled depends on:
 *  - into an interval that has a label, only the label is replaced (the length stays: changing it would take time
 *    from, or give it to, the interval next to it);
 *  - into one that has none, the label goes in and the interval is made as long as the copied one was, from its start,
 *    by cutting it there (W77): what is left over stays an unlabeled stretch. If the copied length is as much as the
 *    interval has, it keeps the length it has. A cut makes a boundary in this lane only (W78).
 * Either is ONE step to undo.
 */
import { deletePoint, inOneStep, intervalLabelProblem, minPieceSeconds, setLabel, splitInterval, splitProblem, type Edits, type FileTier, type LiveInterval, liveIntervals, type Ref } from './edits';

export type Clip = { kind: 'interval'; label: string; duration: number } | { kind: 'point'; label: string };

/** What copying an interval keeps; null with the reason when there is nothing to copy (an interval with no label). */
export function copyInterval(iv: Pick<LiveInterval, 't0' | 't1' | 'text'>): Clip | { problem: string } {
	if (iv.text.trim() === '') return { problem: 'An interval with no label has nothing to copy.' };
	return { kind: 'interval', label: iv.text, duration: iv.t1 - iv.t0 };
}

export function copyPoint(label: string): Clip | { problem: string } {
	return label.trim() === '' ? { problem: 'A landmark with no label has nothing to copy.' } : { kind: 'point', label };
}

export type PasteHow = 'label' | 'label and length' | 'label, whole interval';

/**
 * Pastes an interval clip into interval `index` of a tier, as ONE step. Returns what was done, or why nothing was:
 * the interval is not there, or the label is not one an interval may have.
 */
export function pasteInterval(
	e: Edits,
	source: string,
	tier: FileTier,
	index: number,
	clip: Extract<Clip, { kind: 'interval' }>,
	sampleRate: number
): { edits: Edits; how: PasteHow } | { problem: string } {
	const why = intervalLabelProblem(clip.label);
	if (why) return { problem: why };
	const target = liveIntervals(e, source, tier).find((iv) => iv.index === index);
	if (!target) return { problem: 'That interval is not there any more.' };
	const ref: Ref = { source, item: tier.item, index };
	const original = index > 0 ? tier.intervals[index - 1].text : '';
	const empty = target.text.trim() === '';
	const minSeconds = minPieceSeconds(sampleRate);
	// where the copied length ends, on a whole sample
	const at = Math.round((target.t0 + clip.duration) * sampleRate) / sampleRate;
	// the interval is cut there if the place is inside THIS interval (not in the next one, when the copy is longer) and
	// both parts can be a sample long
	const cuts = empty && clip.duration > 0 && at < target.t1 && splitProblem(e, source, tier, at, minSeconds) === null;
	let how: PasteHow = empty ? 'label, whole interval' : 'label';
	const after = inOneStep(e, (start) => {
		let x = start;
		if (cuts) {
			// the first part keeps the interval's number: the cut goes after it, and the new part is the leftover
			const cut = splitInterval(x, source, tier, at, minSeconds);
			if (cut) {
				x = cut.edits;
				how = 'label and length';
			}
		}
		return setLabel(x, ref, original, clip.label);
	});
	return { edits: after, how };
}

/**
 * Cuts an interval's label (W83): the label and length are copied and the label is cleared, as ONE step. The interval
 * stays, unlabeled (W75): its boundaries are other lanes' business too. One with no label has nothing to cut.
 */
export function cutInterval(e: Edits, source: string, tier: FileTier, index: number): { edits: Edits; clip: Extract<Clip, { kind: 'interval' }> } | { problem: string } {
	const target = liveIntervals(e, source, tier).find((iv) => iv.index === index);
	if (!target) return { problem: 'That interval is not there any more.' };
	const clip = copyInterval(target);
	if ('problem' in clip || clip.kind !== 'interval') return { problem: 'An interval with no label has nothing to cut.' };
	const original = index > 0 ? tier.intervals[index - 1].text : '';
	return { edits: setLabel(e, { source, item: tier.item, index }, original, ''), clip };
}

/** Cuts a landmark: its label is copied and the landmark is deleted, as one step. */
export function cutPoint(e: Edits, ref: Ref, label: string): { edits: Edits; clip: Extract<Clip, { kind: 'point' }> } | { problem: string } {
	const clip = copyPoint(label);
	if ('problem' in clip || clip.kind !== 'point') return { problem: 'A landmark with no label has nothing to cut (Delete removes it).' };
	const edits = deletePoint(e, ref);
	return edits === e ? { problem: 'That landmark is not there any more.' } : { edits, clip };
}

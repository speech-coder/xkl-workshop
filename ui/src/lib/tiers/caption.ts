import { canonicalTierName } from './names';
import { spanAt } from './step';

/** An interval as the page holds it: samples, and the label (never empty: empty ones are gaps). */
export interface CaptionInterval {
	start_sample: number;
	end_sample: number;
	label: string;
}

export interface CaptionTier {
	name: string;
	intervals: readonly CaptionInterval[];
}

/** One line of the caption beside the spectrum: the tier it comes from, and its label. */
export interface CaptionLine {
	tier: string;
	text: string;
}

/** A tier that holds words: `words`, `word`, `words 2` (TIMIT's overlap tier), any spelling. */
export function isWordTier(name: string): boolean {
	return canonicalTierName(name).startsWith('word');
}

/**
 * What to say beside the spectrum about the instant at `sample`, so the reader never has to look
 * back up the stack to find out what they are looking at:
 *
 *  1. the WORD that contains it (the shortest, where an overlap tier has two);
 *  2. the SMALLEST label of any interval tier that contains it: the phone, where there is a phone
 *     tier, whatever it is called (LEXI phoneme, phones, ...). Left out when it is the word itself;
 *  3. the active tier's label, when the reader stepped onto a tier that is neither (a landmark
 *     tier, `LM`), because stepping re-analyses the slice and "of what?" is the next question.
 *
 * "Smallest" is the shortest interval in time; of two the same length a non-word tier wins, so a
 * one-phone word still shows both its word and its phone. A tier with nothing at the instant adds
 * no line.
 */
export function sliceCaption(
	tiers: readonly CaptionTier[],
	sample: number,
	active: CaptionLine | null = null
): CaptionLine[] {
	interface Hit extends CaptionLine {
		length: number;
		word: boolean;
	}
	const hits: Hit[] = [];
	for (const tier of tiers) {
		const iv = spanAt(tier.intervals, sample);
		if (!iv || iv.label.trim() === '') continue;
		hits.push({
			tier: tier.name,
			text: iv.label,
			length: iv.end_sample - iv.start_sample,
			word: isWordTier(tier.name)
		});
	}
	const shortest = (list: Hit[]): Hit | null =>
		list.reduce<Hit | null>((best, h) => (best === null || h.length < best.length ? h : best), null);

	const word = shortest(hits.filter((h) => h.word));
	const finest = shortest([...hits].sort((a, b) => Number(a.word) - Number(b.word)));

	const lines: CaptionLine[] = [];
	if (word) lines.push({ tier: word.tier, text: word.text });
	if (finest && !(word && finest.tier === word.tier && finest.text === word.text)) {
		lines.push({ tier: finest.tier, text: finest.text });
	}
	if (active && !lines.some((l) => l.tier === active.tier)) lines.push(active);
	return lines;
}

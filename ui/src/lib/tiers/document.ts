/**
 * What a save sends (design 14 §3): the tiers that changed, each as it now is, in samples. The page already knows every
 * lane as it is with the edits (liveIntervals, and the landmarks a tier has left), so it says that, whole, on top of the
 * revision it read; the server holds no idea of what a boundary move or a cut is.
 *
 * Identity is kept by carrying it: an interval or landmark that was in the annotation is sent with its id (a moved
 * boundary, an edited label), one that is new (cut from another, added) with none, and the server gives it one.
 */
import type { SaveInterval, SavePoint, SaveTier } from '../api/client';
import { insertedPoints, isDeleted, labelOf, liveIntervals, pointOf, type Edits } from './edits';

/** An interval tier as the annotation has it (the server's set, before any edit). */
export interface DocIntervalTier {
	item: number;
	intervals: { id?: string; t0_s: number; t1_s: number; text: string }[];
}

export interface DocPointTier {
	item: number;
	points: { id?: string; t_s: number; text: string }[];
}

/** The tiers of one annotation with edits, whole, in order. Tiers nothing was done to are not sent. */
export function tiersToSave(e: Edits, source: string, intervalTiers: readonly DocIntervalTier[], pointTiers: readonly DocPointTier[], sampleRate: number): SaveTier[] {
	if (!(sampleRate > 0)) throw new Error('the annotation has no sample rate, so its times cannot be saved');
	const touched = new Set(Object.values(e.current).filter((x) => x.source === source).map((x) => x.item));
	const at = (t: number) => Math.round(t * sampleRate);
	const out: SaveTier[] = [];
	for (const tier of intervalTiers) {
		if (!touched.has(tier.item)) continue;
		const intervals: SaveInterval[] = liveIntervals(e, source, tier).map((iv) => {
			const id = iv.index > 0 ? tier.intervals[iv.index - 1]?.id : undefined; // one cut from another is new
			return { ...(id ? { id } : {}), start_sample: at(iv.t0), end_sample: at(iv.t1), label: iv.text };
		});
		out.push({ item: tier.item, intervals });
	}
	for (const tier of pointTiers) {
		if (!touched.has(tier.item)) continue;
		const kept = tier.points.flatMap((p, k) => {
			const ref = { source, item: tier.item, index: k + 1 };
			if (isDeleted(e, ref)) return [];
			return [{ t: pointOf(e, ref, p.t_s), label: labelOf(e, ref, p.text), id: p.id }];
		});
		const added = insertedPoints(e, source, tier.item).map((a) => ({ t: a.t, label: a.text, id: undefined as string | undefined }));
		// in time order; at one instant the annotation's own order stays (the sort is stable) and the new ones come after
		const points: SavePoint[] = [...kept, ...added]
			.map((p) => ({ ...p, sample: at(p.t) }))
			.sort((a, b) => a.sample - b.sample)
			.map((p) => ({ ...(p.id ? { id: p.id } : {}), sample: p.sample, label: p.label }));
		out.push({ item: tier.item, points });
	}
	// an edit to a tier the page did not give is not to be dropped quietly: a save would say it had written what it had not
	const given = new Set([...intervalTiers.map((t) => t.item), ...pointTiers.map((t) => t.item)]);
	for (const item of touched) if (!given.has(item)) throw new Error(`cannot save the edit to tier ${item}: the tier was not given`);
	return out.sort((a, b) => a.item - b.item);
}

/**
 * What deleting would do, worked out before anything is changed, so that the reader is told first (W71, W72).
 *
 * Deleting an interval takes it out of its lane: the one before it is made longer to where it ended (the first, the
 * next one), and its label is lost. Deleting a landmark takes it out. Two things can follow that the reader should
 * know before they say yes, and this finds both:
 *  - boundaries of OTHER lanes at the same instant (the schema's same-instant rule): the file then says two things
 *    about where something ends. The reader chooses: delete those intervals too, or this lane only.
 *  - landmarks lying inside a deleted interval: they stay where they are, and now fall under the interval that took
 *    its place.
 */
import { DEFAULT_EMPTY_MEANS, emptyName } from './empty';
import { canDeleteInterval, deleteInterval, deletePoint, inOneStep, intervalAfter, liveBoundaries, liveIntervals, type Edits, type FileTier } from './edits';

export interface DeletePick {
	item: number;
	kind: 'interval' | 'point';
	/** The file's number of the interval or landmark. */
	index: number;
}

export interface DeleteTarget extends DeletePick {
	lane: string;
	label: string;
	/** Seconds: an interval's span as it is now; a landmark's place in both. */
	start: number;
	end: number;
	/** An interval with no label: what it is called ("silence"). */
	empty?: string;
	/** What takes an interval's place: the interval before it, else the one after (a landmark has none). */
	absorbedBy: { label: string; index: number } | null;
}

export interface LandmarkLane {
	item: number;
	name: string;
	points: { index: number; t_s: number; text: string }[];
}

export interface DeleteContext {
	source: string;
	edits: Edits;
	/** The file's own interval tiers, with their names. */
	tiers: (FileTier & { name: string })[];
	/** The landmarks that are left, per lane, where they are now. */
	landmarks: LandmarkLane[];
	/** What an empty interval of a lane is called ("silence", "unlabeled"): how one with no label is named in the question. */
	emptyWord?: (lane: string) => string;
	/** The boundaries of other lanes at the same instant as boundary `bound` of lane `item` (tiers/links.ts), by their numbers in the file. */
	linked: (item: number, bound: number) => { item: number; bound: number }[];
}

export interface DeletePlan {
	/** What was asked for, and can be done. */
	targets: DeleteTarget[];
	/** Asked for and cannot be done (not there, or the last interval a lane has). */
	refused: number;
	/** The intervals of other lanes that go if the reader says to delete the linked boundaries too. */
	linked: DeleteTarget[];
	/** Landmarks inside the deleted intervals (not themselves being deleted): they stay. */
	landmarks: { lane: string; item: number; index: number; text: string; t_s: number }[];
	/** Landmarks inside the linked intervals (and not in `landmarks`): they stay too, if those are deleted. */
	linkedLandmarks: { lane: string; item: number; index: number; text: string; t_s: number }[];
}

const hasEdge = (live: ReturnType<typeof liveIntervals>, j: number) => j >= 0 && j < live.length;

/** An interval of a tier as a target, against the edits as they now are: what takes its place, and its span. */
function intervalTarget(ctx: DeleteContext, edits: Edits, tier: FileTier & { name: string }, index: number): DeleteTarget | null {
	const source = ctx.source;
	// an interval with no label is named by what it is: "(silence)"
	const word = ctx.emptyWord?.(tier.name) ?? DEFAULT_EMPTY_MEANS;
	const named = (text: string) => (text.trim() === '' ? emptyName(word) : text);
	if (!canDeleteInterval(edits, source, tier, index)) return null;
	const live = liveIntervals(edits, source, tier);
	const j = live.findIndex((iv) => iv.index === index);
	const iv = live[j];
	const by = hasEdge(live, j - 1) ? live[j - 1] : live[j + 1];
	return {
		item: tier.item,
		kind: 'interval',
		index,
		lane: tier.name,
		label: named(iv.text),
		// the word for what it is, when it has no label
		empty: iv.text.trim() === '' ? word : undefined,
		start: iv.t0,
		end: iv.t1,
		absorbedBy: by ? { label: named(by.text), index: by.index } : null
	};
}

/**
 * Plans the picks one after another against the lanes as each deletion leaves them, in the order `applyDelete` does
 * them, so that what is planned is what is done: the last interval of a lane is not deletable however many were
 * asked for, and an interval is taken over by whatever is before it by then.
 */
export function planDelete(ctx: DeleteContext, picks: readonly DeletePick[]): DeletePlan {
	const plan: DeletePlan = { targets: [], refused: 0, linked: [], landmarks: [], linkedLandmarks: [] };
	const seen = new Set<string>();
	const key = (p: DeletePick) => `${p.kind}:${p.item}:${p.index}`;
	let scratch = ctx.edits;
	for (const pick of picks) {
		if (seen.has(key(pick))) continue;
		seen.add(key(pick));
		if (pick.kind === 'point') {
			const lane = ctx.landmarks.find((l) => l.item === pick.item);
			const p = lane?.points.find((x) => x.index === pick.index);
			if (!lane || !p) {
				plan.refused++;
				continue;
			}
			plan.targets.push({ item: pick.item, kind: 'point', index: pick.index, lane: lane.name, label: p.text, start: p.t_s, end: p.t_s, absorbedBy: null });
			continue;
		}
		const tier = ctx.tiers.find((t) => t.item === pick.item);
		const target = tier && intervalTarget(ctx, scratch, tier, pick.index);
		if (!tier || !target) {
			plan.refused++;
			continue;
		}
		plan.targets.push(target);
		scratch = deleteInterval(scratch, ctx.source, tier, pick.index);
	}

	// The boundaries that are gone, taking the picks of a lane together (a run takes several, not one for each): other
	// lanes' boundaries at the same instant, as the lanes are now, before any of this.
	const inPlan = new Set(plan.targets.map(key));
	let afterLinked = scratch;
	for (const tier of ctx.tiers) {
		const stays = new Set(liveBoundaries(scratch, ctx.source, tier));
		for (const bound of liveBoundaries(ctx.edits, ctx.source, tier)) {
			if (stays.has(bound)) continue;
			for (const l of ctx.linked(tier.item, bound)) {
				const other = ctx.tiers.find((t) => t.item === l.item);
				// the interval after a boundary goes (the one before it takes its place)
				const made = other && intervalTarget(ctx, afterLinked, other, intervalAfter(l.bound));
				if (!other || !made || inPlan.has(key(made)) || plan.linked.some((x) => key(x) === key(made))) continue;
				plan.linked.push(made);
				afterLinked = deleteInterval(afterLinked, ctx.source, other, made.index);
			}
		}
	}

	// Landmarks inside what goes: each stays unless it is itself picked. Those inside the linked intervals are told
	// apart, since they only matter if the reader chooses to delete those too.
	const gone = new Set(plan.targets.filter((t) => t.kind === 'point').map(key));
	const inside = (targets: DeleteTarget[], into: DeletePlan['landmarks'], skip: DeletePlan['landmarks']) => {
		for (const t of targets) {
			if (t.kind !== 'interval') continue;
			for (const lane of ctx.landmarks) {
				for (const p of lane.points) {
					const same = (x: { item: number; index: number }) => x.item === lane.item && x.index === p.index;
					if (p.t_s >= t.start && p.t_s < t.end && !gone.has(`point:${lane.item}:${p.index}`) && !into.some(same) && !skip.some(same)) {
						into.push({ lane: lane.name, item: lane.item, index: p.index, text: p.text, t_s: p.t_s });
					}
				}
			}
		}
	};
	inside(plan.targets, plan.landmarks, []);
	inside(plan.linked, plan.linkedLandmarks, plan.landmarks);
	return plan;
}

/** The edits with the plan done, as one step to undo; the linked ones too when `withLinked`. */
export function applyDelete(ctx: DeleteContext, plan: DeletePlan, withLinked: boolean): Edits {
	return inOneStep(ctx.edits, (start) => {
		let e = start;
		for (const t of [...plan.targets, ...(withLinked ? plan.linked : [])]) {
			if (t.kind === 'point') {
				e = deletePoint(e, { source: ctx.source, item: t.item, index: t.index });
			} else {
				const tier = ctx.tiers.find((x) => x.item === t.item);
				if (tier) e = deleteInterval(e, ctx.source, tier, t.index);
			}
		}
		return e;
	});
}

export interface Prompt {
	title: string;
	body: string;
}

const secs = (t: number) => `${t.toFixed(3)} s`;
const quoted = (s: string) => `"${s}"`;
const few = (xs: string[], n = 4) => (xs.length > n ? `${xs.slice(0, n).join(', ')} and ${xs.length - n} more` : xs.join(', '));
const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

/**
 * The question the reader is asked: a title, and a short explanation of what will happen, in words (the answers are
 * the dialog's). `otherLanes` is how many matches of a search are in lanes that are not being edited and so are left.
 */
export function promptFor(plan: DeletePlan, otherLanes = 0): Prompt {
	const [only] = plan.targets;
	const lines: string[] = [];
	let title: string;
	if (plan.targets.length === 1 && only.kind === 'interval') {
		title = `Delete ${quoted(only.label)} from ${only.lane}?`;
		const by = only.absorbedBy;
		// an interval with no label has none to lose: it is the stretch that goes
		const what = only.empty !== undefined ? `the ${only.empty} stretch` : `the interval ${quoted(only.label)}`;
		lines.push(`Takes ${what} (${only.lane}, ${secs(only.start)} to ${secs(only.end)}) out of its lane.${only.empty !== undefined ? '' : ' Its label is lost'}`);
		const longer = by ? (by.index < only.index ? `${quoted(by.label)} is made longer, to ${secs(only.end)}.` : `${quoted(by.label)} is made longer, from ${secs(only.start)}.`) : '';
		lines[0] += only.empty !== undefined ? (longer ? ` ${longer}` : '') : longer ? ` and ${longer}` : '.';
	} else if (plan.targets.length === 1) {
		title = `Delete the landmark ${quoted(only.label)} from ${only.lane}?`;
		lines.push(`Takes the landmark ${quoted(only.label)} (${only.lane}, ${secs(only.start)}) out of its lane.`);
	} else {
		const iv = plan.targets.filter((t) => t.kind === 'interval').length;
		const pt = plan.targets.length - iv;
		const lanes = [...new Set(plan.targets.map((t) => t.lane))];
		const what = [iv ? plural(iv, 'interval', 'intervals') : '', pt ? plural(pt, 'landmark', 'landmarks') : ''].filter(Boolean).join(' and ');
		title = `Delete ${what}?`;
		lines.push(`Takes ${what} of ${few(lanes)} out.${iv ? ' Each interval\'s label is lost and the interval before it is made longer (for the first, the one after it).' : ''}`);
	}
	if (plan.landmarks.length > 0) {
		const where =
			plan.targets.length === 1 && only.absorbedBy ? quoted(only.absorbedBy.label) : 'the interval that takes its place';
		lines.push(
			`${plural(plan.landmarks.length, 'landmark lies', 'landmarks lie')} inside (${few(plan.landmarks.map((l) => `${l.text} at ${secs(l.t_s)}`))}) and ${plan.landmarks.length === 1 ? 'stays' : 'stay'} where ${plan.landmarks.length === 1 ? 'it is' : 'they are'}; ${plan.landmarks.length === 1 ? 'it' : 'they'} will fall under ${where}.`
		);
	}
	if (plan.refused > 0) lines.push(`${plural(plan.refused, 'other cannot', 'others cannot')} be deleted (the last interval of a lane, or already gone).`);
	if (otherLanes > 0) lines.push(`${plural(otherLanes, 'more match is', 'more matches are')} in other lanes and ${otherLanes === 1 ? 'is' : 'are'} not deleted: only the lane being edited can be changed.`);
	return { title, body: lines.join(' ') };
}

/** The two answers when other lanes have boundaries at the same instant, in the dialog's words. */
export function linkedChoices(plan: DeletePlan): { withLinked: { label: string; hint: string }; here: { label: string; hint: string } } {
	const n = plan.linked.length;
	return {
		withLinked: {
			label: `Delete here and ${plural(n, 'linked interval', 'linked intervals')}`,
			hint:
				`Also takes out ${few(plan.linked.map((t) => `${quoted(t.label)} (${t.lane})`), 3)}, which begin${n === 1 ? 's' : ''} at the same instant.` +
				(plan.linkedLandmarks.length > 0
					? ` ${plural(plan.linkedLandmarks.length, 'landmark lies', 'landmarks lie')} inside ${n === 1 ? 'it' : 'them'} (${few(plan.linkedLandmarks.map((l) => `${l.text} at ${secs(l.t_s)}`))}) and stay${plan.linkedLandmarks.length === 1 ? 's' : ''} where ${plan.linkedLandmarks.length === 1 ? 'it is' : 'they are'}.`
					: '')
		},
		here: {
			label: 'This lane only',
			hint: 'The other lanes keep their boundaries, so they will no longer agree with this one.'
		}
	};
}

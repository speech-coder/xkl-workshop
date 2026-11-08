/**
 * What the lane commands decide, apart from drawing them (design 13 §7): whether a name will do, which lanes of the
 * annotation's schema could be added, where a lane can move to, and what each command of a lane's menu can do and why not.
 * The server checks all of it again; saying it here is so a command is dimmed, with the reason, before it is asked.
 */
import type { AnnotationSchema, SchemaEdit, SchemaLane } from '../api/client';
import type { LinkRules } from './links';
import { globToRegExp } from './contain';
import type { Tool } from './toolbar';

export const MAX_LANE_NAME = 200;

/** Why this name cannot be a lane's, or null. `own` is the lane's present name when it is being renamed. */
export function laneNameProblem(name: string, lanes: readonly string[], own: string | null = null): string | null {
	if (name.trim() === '') return 'A lane needs a name.';
	if ([...name].length > MAX_LANE_NAME) return `A lane's name is at most ${MAX_LANE_NAME} characters.`;
	if (name !== own && lanes.includes(name)) return `There is a lane called ${name} already.`;
	return null;
}

/**
 * The lanes of the annotation's schema that the annotation does not have, which can be added: one that modifies another lane
 * can only be added where that lane is. Empty when the annotation has no schema, or the schema is not known.
 */
export function suggestions(schema: AnnotationSchema | undefined, present: readonly string[]): SchemaLane[] {
	if (!schema) return [];
	return schema.lanes.filter((l) => !present.includes(l.name) && (!l.modifies || present.includes(l.modifies)));
}

/** The place a lane has after moving one step (-1 up, +1 down) among `names`, or null at the end it cannot go past. */
export function moveTarget(names: readonly string[], name: string, step: -1 | 1): number | null {
	const i = names.indexOf(name);
	const to = i + step;
	return i < 0 || to < 0 || to >= names.length ? null : to;
}

export interface LaneToolsState {
	/** The lanes of the annotation, in order, and the one the menu is for. */
	names: readonly string[];
	lane: string;
	/** Which lane modifies which (lane name to the names of the lanes that modify it). */
	modifiedBy: Readonly<Record<string, readonly string[]>>;
	/** Why no lane of this annotation can be changed now (read-only, unsaved edits), or null. */
	blocked: string | null;
}

export interface LaneTools {
	add: Tool;
	properties: Tool;
	up: Tool;
	down: Tool;
	delete: Tool;
}

/** The commands of a lane's menu: on, or dimmed with the reason. */
export function laneTools(s: LaneToolsState): LaneTools {
	const off = (title: string): Tool => ({ enabled: false, title });
	const on = (title: string): Tool => ({ enabled: true, title });
	if (s.blocked) {
		const t = off(s.blocked);
		return { add: t, properties: t, up: t, down: t, delete: t };
	}
	const mods = s.modifiedBy[s.lane] ?? [];
	return {
		add: on('Add a lane to this annotation'),
		properties: on(`The name of ${s.lane}`),
		up: moveTarget(s.names, s.lane, -1) === null ? off(`${s.lane} is the first lane`) : on(`Move ${s.lane} up one place`),
		down: moveTarget(s.names, s.lane, 1) === null ? off(`${s.lane} is the last lane`) : on(`Move ${s.lane} down one place`),
		delete:
			s.names.length <= 1
				? off(`${s.lane} is the last lane: an annotation keeps at least one`)
				: mods.length > 0
					? off(`${mods.join(', ')} ${mods.length === 1 ? 'modifies' : 'modify'} ${s.lane}: delete ${mods.length === 1 ? 'it' : 'them'} first`)
					: on(`Delete ${s.lane} and everything in it: you are asked first`)
	};
}

/** The sentence that asks before a lane is deleted: what goes, and that it can be got back. */
export function deleteLaneQuestion(lane: string, kind: 'interval' | 'point', items: number, labelled: number): { title: string; body: string } {
	const what =
		kind === 'point'
			? `${items} ${items === 1 ? 'landmark' : 'landmarks'}`
			: labelled === 0
				? 'no labels (one unlabeled interval)'
				: `${labelled} ${labelled === 1 ? 'label' : 'labels'}`;
	return {
		title: `Delete the lane ${lane}?`,
		body: `It takes ${what} with it. ${BREAKS} The change is saved at once, and the annotation as it was is kept in its history.`
	};
}

/** Said whenever a lane is deleted or renamed: lanes are found by their names, by rules, by schemas and by other annotations. */
export const BREAKS = 'Rules, schemas and other annotations find a lane by its name, so this may break any existing annotation that has a lane of this name.';

/** The question asked before a lane is renamed, naming both names, and the schema when its file is renamed with it. */
export function renameLaneQuestion(from: string, to: string, schemaName: string | null): { title: string; body: string } {
	return {
		title: `Rename the lane ${from} to ${to}?`,
		body: `${BREAKS}${schemaName ? ` The lane is renamed in the file of the schema ${schemaName} too, so annotations made from it earlier will have a lane that the schema no longer names.` : ''} The change is saved at once, and the annotation as it was is kept in its history.`
	};
}

/**
 * The rules of the schema that name this lane (by its name, or as the lane it overflows from): what a rename would leave
 * behind, since rules find lanes by name and a lane with a new name matches none of them. Said in words, none when there are no
 * rules or none names it.
 */
export function rulesNaming(rules: LinkRules | null | undefined, lane: string): string[] {
	if (!rules) return [];
	const base = rules.bases?.[lane] ?? lane;
	const hits = (pattern: string) => {
		const re = globToRegExp(pattern);
		return re.test(lane) || re.test(base);
	};
	const out: string[] = [];
	for (const n of rules.nests ?? []) if (hits(n.parent) || hits(n.child)) out.push(`nesting of ${n.parent} and ${n.child}`);
	for (const g of rules.siblings ?? []) if (g.some(hits)) out.push(`siblings ${g.join(', ')}`);
	for (const c of rules.contain ?? []) if (hits(c.child) || hits(c.parent)) out.push(`containment of ${c.child} in ${c.parent}`);
	for (const m of rules.empty_means ?? []) if (hits(m.lane)) out.push(`what an empty interval is called in ${m.lane}`);
	return out;
}

/** How a lane relates to the others, as the schema's own file says it: what the Properties dialog shows and changes. */
export interface Relations {
	/** The lane it nests in ('' for none). */
	parent: string;
	/** The lanes it is one segmentation with. */
	siblings: string[];
	/** The lanes it lies inside. */
	inside: string[];
}

export const noRelations = (): Relations => ({ parent: '', siblings: [], inside: [] });

/** The relations the schema's file gives a lane, by its exact name (a rule that names lanes by a pattern is not shown). */
export function relationsOf(schema: AnnotationSchema | undefined, lane: string): Relations {
	if (!schema) return noRelations();
	const group = (schema.siblings ?? []).find((g) => g.includes(lane));
	return {
		parent: (schema.nests ?? []).find((n) => n.child === lane)?.parent ?? '',
		siblings: group ? group.filter((x) => x !== lane) : [],
		inside: (schema.contain ?? []).filter((c) => c.child === lane).map((c) => c.parent)
	};
}

const sameSet = (a: readonly string[], b: readonly string[]) => a.length === b.length && a.every((x) => b.includes(x));

/** The changes to the schema's file that take a lane's relations from `before` to `after`: only what differs. */
export function relationEdits(lane: string, before: Relations, after: Relations): SchemaEdit[] {
	const out: SchemaEdit[] = [];
	if (before.parent !== after.parent) out.push({ op: 'set_parent', lane, parent: after.parent });
	if (!sameSet(before.siblings, after.siblings)) out.push({ op: 'set_siblings', lane, others: after.siblings });
	if (!sameSet(before.inside, after.inside)) out.push({ op: 'set_inside', lane, others: after.inside });
	return out;
}

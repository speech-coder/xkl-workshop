/**
 * What the "new annotation" form decides, apart from drawing it (design 13 §4): the name of the file it will write, whether
 * the variant is a legal and a free one, and whether the lanes ticked can be made. The server checks all of these again;
 * saying them here is so the button is off, and the reason is on the screen, before anything is asked of the server.
 */
import type { AnnotationSchema, SchemaLane } from '../api/client';

/** A variant is part of a file name: letters, digits, `_` and `-`, 1 to 64. */
export const VARIANT = /^[A-Za-z0-9_-]{1,64}$/;

/** The file an annotation of `recording` (its name, no folder, no extension) with `variant` is stored as. */
export function fileNameOf(recording: string, variant: string): string {
	return `${recording}.${variant}.annot.json`;
}

/** The name of a recording from its item id (`003/MGDB_003_v1` is `MGDB_003_v1`). */
export function recordingName(id: string): string {
	return id.slice(id.lastIndexOf('/') + 1);
}

/** Why this variant cannot be used, or null. `taken` are the variants the recording already has. */
export function variantProblem(variant: string, taken: readonly string[]): string | null {
	if (variant === '') return 'Give the annotation a name for its file.';
	if (!VARIANT.test(variant)) return 'Use letters, digits, _ and - only, up to 64 of them: the name is part of a file name.';
	// compared without case: on Windows and macOS a file called Lamit is the file called lamit
	if (taken.some((t) => t.toLowerCase() === variant.toLowerCase())) return `This recording already has an annotation called ${variant}: give another name.`;
	return null;
}

/** Why the lanes ticked cannot be made, or null: at least one, and a modification lane with the lane it modifies. */
export function lanesProblem(schema: AnnotationSchema, ticked: ReadonlySet<string>): string | null {
	if (ticked.size === 0) return 'Tick at least one lane.';
	for (const l of schema.lanes) {
		if (ticked.has(l.name) && l.modifies && !ticked.has(l.modifies)) return `${l.name} modifies ${l.modifies}: tick ${l.modifies} too, or leave ${l.name} out.`;
	}
	return null;
}

/** The lanes to send: those ticked, or none named when every lane is (the server makes all of them, in the schema's order). */
export function lanesToSend(schema: AnnotationSchema, ticked: ReadonlySet<string>): string[] | undefined {
	return schema.lanes.every((l) => ticked.has(l.name)) ? undefined : schema.lanes.filter((l) => ticked.has(l.name)).map((l) => l.name);
}

export const allLanes = (schema: AnnotationSchema): Set<string> => new Set(schema.lanes.map((l: SchemaLane) => l.name));

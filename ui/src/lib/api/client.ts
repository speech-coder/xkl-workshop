/**
 * The workshop API.
 *
 * Every URL is RELATIVE. In development Vite proxies /api to the Go binary; in
 * production the Go binary serves both. An absolute base would bypass the
 * proxy and produce CORS failures that look like server errors — the mistake
 * in the original sketch, which set an absolute base and configured a proxy it
 * could then never use.
 */

import { apiFetch } from './http';
import { Memo } from './memo';
import type { LinkRules } from '../tiers/links';

export interface CorpusItem {
	id: string;
	size_bytes: number;
	has_tiers: boolean;
	has_meta: boolean;
}

export interface Layer {
	layer_id: string;
	type: string;
	frames: number;
	hop_samples: number;
	window_samples: number;
	t0: number[];
	values: number[];
}

export interface AnalyzeResult {
	_manifest: {
		pcm_sample_rate: number;
		pcm_duration_samples: number;
		container: string;
		resampler: string;
		range_from_samples: number;
		range_to_samples: number;
	};
	layers: Layer[];
}

/**
 * The frame of a layer whose grid point is nearest a sample, or null if the
 * sample falls outside the analysed range.
 *
 * Needed because a lane may draw a decimated view of a layer - the energy lane
 * shows every twenty-fifth frame - while a readout must answer for the instant
 * the cursor is actually on. Reading the drawn box's label instead would be
 * wrong by up to the decimation, a quarter of a second at a 10 ms hop.
 *
 * Indexes by arithmetic on the hop rather than searching t0, since the frames
 * sit on an absolute grid (C9), and anchors on t0[0] so a layer that starts
 * part-way into the signal still resolves correctly.
 */
export function frameIndexAt(
	layer: Pick<Layer, 't0' | 'hop_samples'>,
	sample: number
): number | null {
	const n = layer.t0.length;
	if (n === 0 || layer.hop_samples <= 0) return null;
	const i = Math.round((sample - layer.t0[0]) / layer.hop_samples);
	return i >= 0 && i < n ? i : null;
}

/** An error that kept its status, so a caller can tell 400 from 503. */
export class ApiError extends Error {
	constructor(
		readonly status: number,
		message: string
	) {
		super(message);
		this.name = 'ApiError';
	}
}

/**
 * Whether a slice can be analysed at this sample at all.
 *
 * Mirrors the service's own rule in xkl_spectrum.cpp AnalyseSlice(): the
 * analysis window must lie entirely inside the signal, so a cursor within half
 * a window of either end has no spectrum. That is an ordinary fact about the
 * ends of a recording, not a failure - the Motif xkl declined the same way -
 * and asking anyway just spends a round trip to be told so.
 *
 * The service remains the authority: a 400 is still handled if these two ever
 * disagree. This only avoids the pointless request.
 */
export function sliceWindowFits(
	centreSample: number,
	windowMs: number,
	sampleRate: number,
	totalSamples: number
): boolean {
	const sizwin = Math.round((windowMs * sampleRate) / 1000);
	if (sizwin < 16) return false;
	const first = centreSample - Math.floor(sizwin / 2);
	return first >= 0 && first + sizwin <= totalSamples;
}

async function json<T>(res: Response): Promise<T> {
	if (!res.ok) {
		// The service's own message, not a generic one: a 400 from xkl-ws
		// names which parameter it refused, and that is the useful part.
		let detail = res.statusText;
		try {
			const body = await res.json();
			detail = [body.error, body.detail].filter(Boolean).join(' — ') || detail;
		} catch {
			/* not JSON; the status line will have to do */
		}
		throw new ApiError(res.status, `${res.status}: ${detail}`);
	}
	return res.json() as Promise<T>;
}

/** The recordings of a source (design 20): the first, or one named by `listSources`. Each id is the reference that opens it. */
export async function listCorpus(source = ''): Promise<CorpusItem[]> {
	const res = await apiFetch(source ? `/api/corpus?source=${encodeURIComponent(source)}` : '/api/corpus');
	const body = await json<{ items: CorpusItem[] }>(res);
	return body.items ?? [];
}

export interface SourceList {
	sources: { name: string; path: string; missing: boolean }[];
	can_add: boolean;
}

export async function listSources(): Promise<SourceList> {
	const body = await json<SourceList>(await apiFetch('/api/sources'));
	return { sources: body.sources ?? [], can_add: body.can_add === true };
}

/** Makes a folder a source (the desktop's); resolves to the source it is, which may be one it already was. */
export async function addSource(path: string): Promise<{ name: string; path: string }> {
	const res = await apiFetch('/api/sources', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ path })
	});
	return json<{ name: string; path: string }>(res);
}

export function audioUrl(id: string): string {
	return `/api/audio/${id.split('/').map(encodeURIComponent).join('/')}`;
}

export async function analyze(
	item: string,
	analyses: { type: string; params?: Record<string, unknown> }[],
	range?: { t0_ms: number; t1_ms?: number }
): Promise<AnalyzeResult> {
	const res = await apiFetch('/api/analyze', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ item, analyses, ...(range ? { range } : {}) })
	});
	return json<AnalyzeResult>(res);
}

export interface Peak {
	freq_hz: number;
	amp: number;
	/** Inferred from the derivative rather than located as a peak; "*" in the
	 *  Motif UI. The frequency is the estimate either way. */
	hidden: boolean;
}

export interface SliceResult {
	_manifest: { pcm_sample_rate: number; t0_samples: number; representation: string };
	/** 0 is a real reading — unvoiced — not a missing value. */
	f0_hz: number;
	rms_db: number;
	peaks: Peak[];
	spectrum: number[];
}

/**
 * Slices already asked for. A slice (and with it the formants, which are its peaks) is a pure function of the
 * recording, the time, the window, the representation and the LPC order, so one that has been had is not asked for
 * again: stepping back over a place, nudging a boundary and back, undo and redo, scrubbing over what was seen.
 * About a hundred positions' worth (three curves each) at some kilobytes a slice. Emptied by `clearSliceCache`.
 *
 * The audio of a recording is not changed by anything the page does (only its annotations are), so nothing it
 * does makes an entry stale; a file replaced on disk while the page is open is seen again on reload.
 */
const SLICE_MEMORY = 300;
const slices = new Memo<SliceResult>(SLICE_MEMORY);

export function clearSliceCache(): void {
	slices.clear();
}

export function sliceKey(
	item: string,
	t0_ms: number,
	opts: { window_ms?: number; representation?: string; lpc_coefficients?: number } = {}
): string {
	// Every option the request carries, by name and in a fixed order: none left out (a different window or order
	// is a different slice) and none added (an option the caller did not give is not one it gave as undefined).
	return JSON.stringify([item, t0_ms, opts.window_ms ?? null, opts.representation ?? null, opts.lpc_coefficients ?? null]);
}

export function spectralSlice(
	item: string,
	t0_ms: number,
	opts: { window_ms?: number; representation?: string; lpc_coefficients?: number } = {}
): Promise<SliceResult> {
	return slices.get(sliceKey(item, t0_ms, opts), async () => {
		const res = await apiFetch('/api/spectral-slice', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ item, t0_ms, ...opts })
		});
		return json<SliceResult>(res);
	});
}

export interface GramResult {
	layer_id: string;
	frames: number;
	channels: number;
	hop_samples: number;
	window_samples: number;
	/** Frame centres, in canonical samples: the absolute grid (C9). */
	t0: number[];
	/** frames * channels values, dB times ten, frame-major. */
	values: number[];
	sampleRate: number;
}

/**
 * A spectrogram over a sample range.
 *
 * Range-scoped on purpose: the grid is absolute, so asking for a window of the
 * signal selects grid points rather than defining them, and the frames line up
 * with the same analysis run over the whole file (1.9). That is what makes it
 * safe to re-request on every zoom and scroll.
 */
export async function spectrogram(
	item: string,
	t0Ms: number,
	t1Ms: number,
	params: { window_ms: number; hop_ms: number; sizfft: number },
	signal?: AbortSignal
): Promise<GramResult> {
	const res = await apiFetch('/api/analyze', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({
			item,
			range: { t0_ms: t0Ms, t1_ms: t1Ms },
			analyses: [{ type: 'spectrogram', params }]
		}),
		signal
	});
	const body = await json<{ _manifest: { pcm_sample_rate: number }; layers: Layer[] }>(res);
	const layer = body.layers[0];
	if (!layer || layer.frames <= 0) throw new ApiError(502, 'no spectrogram in the response');
	return {
		layer_id: layer.layer_id,
		frames: layer.frames,
		// Not assumed: the channel count follows sizfft, and reading it from
		// the data is what keeps the image from shearing if it ever changes.
		channels: layer.values.length / layer.frames,
		hop_samples: layer.hop_samples,
		window_samples: layer.window_samples,
		t0: layer.t0,
		values: layer.values,
		sampleRate: body._manifest.pcm_sample_rate
	};
}

export interface TierInterval {
	/** The interval's identity in the annotation document (W8); absent for one that is not stored. */
	id?: string;
	t0_s: number;
	t1_s: number;
	text: string;
}

export interface TierPoint {
	id?: string;
	t_s: number;
	text: string;
}

export interface TierSet {
	/** The annotation it is, e.g. "MGDB_001_v1.LEXI_LM.annot.json": what a save names it by. */
	source: string;
	/** Which of the recording's annotations it is (the label in its file name): "LEXI_LM". */
	variant: string;
	/** The revision the page read: a save is made on top of it, and refused if the file has moved on (409). */
	revision: number;
	/** The annotation schema it was made under, if one (its lanes are what a new lane can be taken from). */
	schema_id?: string;
	schema_revision?: number;
	/** The rate its times are counted on, samples per second: what a save converts to. */
	sample_rate: number;
	/** Why the page may not edit it ("" or absent when it may): a folder that cannot be written to, the hosted corpus. */
	read_only?: string;
	/** What the import of this annotation had to change, in words. */
	notes?: string;
	/** `item` is the tier's number among ALL the file's tiers, counted from 1: what a save names it by. */
	tiers: { id?: string; item: number; name: string; role?: string; modifies?: string; intervals: TierInterval[] }[];
	/** Landmark lanes: annotations at an instant. In this corpus they carry the Klatt/Stevens
	 *  landmark alphabet, and the richest LaMIT level has EIGHT of them against two interval tiers. */
	point_tiers: { id?: string; item: number; name: string; role?: string; modifies?: string; points: TierPoint[] }[];
	xmax_s: number;
	/** How boundaries link across lanes, from the schema (null when the schema files did not load). */
	rules?: LinkRules | null;
	/** Why they did not load: which file, and what is wrong in it. */
	rules_error?: string;
}

/** A file that could not be imported as an annotation, and why. */
export interface SkippedImport {
	source: string;
	reason: string;
}

/**
 * The annotations of an item. A recording's Praat TextGrids are imported the first time it is opened (the server
 * writes `<recording>.<variant>.annot.json` and never touches the TextGrid again); what could not be imported is in
 * `skipped`, with the reason, so it is never just missing. Times come back in SECONDS and are the page's to convert.
 */
export async function tiersFor(item: string): Promise<{ sets: TierSet[]; skipped: SkippedImport[] }> {
	const res = await apiFetch(`/api/tiers/${itemPath(item)}`);
	const body = await json<{ sets: TierSet[]; skipped?: SkippedImport[] }>(res);
	// The rules are each annotation's own (the schema it was made under, then the user's file and the corpus's): the set has them.
	return {
		sets: (body.sets ?? []).map((s) => withLists({ ...s, rules: s.rules ?? null })),
		skipped: body.skipped ?? []
	};
}

/** A change to the lanes of an annotation (design 13 §7). Each is stored at once as the annotation's next revision. */
export type LaneOp =
	| { op: 'add'; name: string; kind: 'interval' | 'point'; before?: string; role?: string; modifies?: string }
	| { op: 'move'; name: string; to: number }
	| { op: 'rename'; name: string; new_name: string }
	| { op: 'delete'; name: string };

/**
 * Adds, moves, renames or deletes a lane of one annotation, on top of the revision the page read. The server refuses, with its
 * reason, a name that is taken, a lane that another modifies, the last lane, and a revision that is no longer current (a
 * `ConflictError`).
 */
export async function changeLanes(item: string, source: string, baseRevision: number, change: LaneOp): Promise<{ saved: string; revision: number; lanes: string[] }> {
	const res = await apiFetch(`/api/lanes/${itemPath(item)}`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ source, base_revision: baseRevision, ...change })
	});
	if (res.status === 409) {
		let current = 0;
		let detail = 'the annotation was changed since it was read';
		try {
			const body = await res.json();
			current = Number(body.current_revision) || 0;
			detail = [body.error, body.detail].filter(Boolean).join(' — ') || detail;
		} catch {
			/* not JSON */
		}
		throw new ConflictError(`409: ${detail}`, current);
	}
	return json(res);
}

/** One lane of an annotation schema: what an annotation made from it may have. */
export interface SchemaLane {
	name: string;
	kind: 'interval' | 'point';
	role?: string;
	/** For a modification lane: the lane it corrects, which an annotation that has this lane must have too. */
	modifies?: string;
	description?: string;
}

/** An annotation schema a new annotation can be made from (`GET /api/annotation-schemas`). */
export interface AnnotationSchema {
	id: string;
	revision: number;
	name: string;
	description?: string;
	/** The variant an annotation made from it is given, unless the person chooses another. */
	short_name: string;
	export_tag?: string;
	lanes: SchemaLane[];
	/** "shipped" (part of the program, never written) or "user" (a file in the person's schemas folder). */
	source?: 'shipped' | 'user';
	/** The user's file. */
	path?: string;
	/** Hash of the file as read: an edit is made on it. */
	hash?: string;
	/** What the schema's own file says of how its lanes relate (the plain forms). */
	nests?: { parent: string; child: string }[];
	siblings?: string[][];
	contain?: { child: string; parent: string }[];
	/** Every name the file gives a lane exactly, in its lanes or any rule. */
	mentioned?: string[];
}

export async function annotationSchemas(): Promise<{ schemas: AnnotationSchema[]; canCreate: boolean; problems: string[] }> {
	const res = await apiFetch('/api/annotation-schemas');
	const body = await json<{ schemas: AnnotationSchema[]; can_create?: boolean; problems?: string[] }>(res);
	return { schemas: (body.schemas ?? []).map((s) => ({ ...s, lanes: s.lanes ?? [], nests: s.nests ?? [], siblings: s.siblings ?? [], contain: s.contain ?? [] })), canCreate: body.can_create !== false, problems: body.problems ?? [] };
}

/** A change to how a lane relates to the others, written to the schema's file (W85). */
export interface SchemaEdit {
	op: 'set_parent' | 'set_siblings' | 'set_inside' | 'add_lane' | 'rename_lane';
	lane: string;
	/** add_lane: the kind of the new lane, and the schema's lane it goes before (the end if none, or the schema lacks it). */
	kind?: 'interval' | 'point';
	before?: string;
	/** rename_lane: the new name, written wherever the file names the lane. */
	new_name?: string;
	/** set_parent: the lane it nests in, none for none. */
	parent?: string;
	/** set_siblings: the lanes it is one segmentation with; set_inside: the lanes it lies inside. */
	others?: string[];
}

/**
 * Changes a schema's rules for a lane. A shipped schema is copied to the person's schemas folder first (`copied`), and that copy
 * is the schema afterwards. The change is made to the file's text and keeps its comments; it is refused, with a
 * `ConflictError`, if the file is not as the page read it (`baseHash`).
 */
export async function editSchema(schema: string, edit: SchemaEdit, baseHash?: string): Promise<{ schema: AnnotationSchema; copied: boolean; path: string }> {
	const res = await apiFetch(`/api/annotation-schemas/${encodeURIComponent(schema)}/edit`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ ...edit, ...(baseHash ? { base_hash: baseHash } : {}) })
	});
	if (res.status === 409) {
		let detail = 'the schema file was changed since it was read';
		try {
			const body = await res.json();
			detail = [body.error, body.detail].filter(Boolean).join(' — ') || detail;
		} catch {
			/* not JSON */
		}
		throw new ConflictError(`409: ${detail}`, 0);
	}
	return json(res);
}

/**
 * Opens the schema's file in the person's editor (desktop only; MXKLAB_EDITOR, VISUAL, EDITOR, else the system's). A shipped
 * schema is copied to the person's folder first, and `copied` says so. The server says why when it could not start one.
 */
export async function openSchemaFile(schema: string): Promise<{ path: string; copied: boolean; editor: string }> {
	const res = await apiFetch(`/api/annotation-schemas/${encodeURIComponent(schema)}/open`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: '{}'
	});
	return json(res);
}

/** An item id as a URL path: each segment encoded, the slashes kept (a recording called `take#2` must not end the path). */
export const itemPath = (item: string): string => item.split('/').map(encodeURIComponent).join('/');

export interface NewAnnotation {
	/** The schema's short name or id. */
	schema: string;
	/** The lanes to make, by name; none named is every lane of the schema. */
	lanes?: string[];
	variant?: string;
	annotator?: string;
}

/**
 * Makes the annotation of an item that has none, from a schema: the lanes asked for, in the schema's order, over the whole
 * recording, stored as `<recording>.<variant>.annot.json`. The server refuses, with its reason, a variant that exists, a
 * lane the schema lacks, a modification lane without the lane it modifies, and audio whose length it cannot read.
 */
export async function createAnnotation(item: string, req: NewAnnotation): Promise<{ source: string; variant: string; revision: number }> {
	const res = await apiFetch(`/api/annotations/${itemPath(item)}`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(req)
	});
	return json(res);
}

/** The user's preferences (the settings file); `error` says why a file that is wrong was not used. */
export interface UserSettings {
	autosave: { enabled: boolean; seconds: number };
	/** 0 is not chosen: the shell's automatic zoom, the page's own font size. */
	ui?: { zoom: number; font_size: number; /** Which tracks a new view shows; absent (an older server) is all of them. */ tracks?: string[];
		/** design 20: the Source component. Absent (an older server) is the defaults. */
		source?: { max_record_minutes?: number };
		/** design 19: the F0 lane. Absent (an older server) is the defaults. */
		annotation?: { hover?: { duration_unit: 'auto' | 'ms' | 's'; over_signal?: boolean; shade_span?: boolean }; boundary_lines?: { enabled: boolean; alpha: number; alpha_near: number; min_spacing_px: number; thickness_px: number }; f0?: { height_factor: number; max_height_factor: number; range: 'auto' | 'low' | 'mid' | 'high' | [number, number]; floor_hz: number; ceiling_hz: number } };
	};
}

/** The preferences, or null when the server cannot say (an older server, or none: the defaults then). */
export async function userSettings(): Promise<{ settings: UserSettings; error?: string } | null> {
	try {
		const res = await apiFetch('/api/settings');
		if (!res.ok) return null;
		const body = (await res.json()) as { settings?: UserSettings; error?: string };
		return body.settings ? { settings: body.settings, error: body.error } : null;
	} catch {
		return null;
	}
}

/**
 * The page's workspace (design 15, §5.4): what the server kept, and whether it keeps one at all (the desktop does; elsewhere `enabled` is
 * false and the page goes on without). A workspace that cannot be read is no workspace: the page starts as it always did.
 */
export async function getWorkspace(): Promise<{ enabled: boolean; workspace: unknown } | null> {
	try {
		const res = await apiFetch('/api/workspace');
		// the server keeps one but cannot read it (a file edited by hand, one from another version): the page starts without it, and
		// its next save replaces it, so this is "kept here, nothing in it" and not "kept nowhere"
		if (res.status === 500) return { enabled: true, workspace: null };
		if (!res.ok) return null;
		const body = (await res.json()) as { enabled?: boolean; workspace?: unknown };
		return { enabled: body.enabled === true, workspace: body.workspace ?? null };
	} catch {
		return null;
	}
}

/** Replaces the kept workspace; false when it was not kept. `keepalive` lets it finish as the page goes away. */
export async function putWorkspace(json: string, keepalive = false): Promise<{ kept: boolean; refused: boolean }> {
	try {
		const res = await apiFetch('/api/workspace', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: json, keepalive });
		// 501: nothing is kept here (not a fault to try again at); the rest are
		return { kept: res.ok, refused: res.status === 501 };
	} catch {
		return { kept: false, refused: false };
	}
}

/** One interval of a saved tier, in samples at the set's rate. No `id` is a new interval: the server gives it one. */
export interface SaveInterval {
	id?: string;
	start_sample: number;
	end_sample: number;
	label: string;
}

export interface SavePoint {
	id?: string;
	sample: number;
	label: string;
}

/** A tier as it now is, whole: an interval tier sends `intervals`, a landmark tier `points`. */
export interface SaveTier {
	item: number;
	intervals?: SaveInterval[];
	points?: SavePoint[];
}

export interface SavedTiers {
	/** The annotation written. */
	saved: string;
	/** Its new revision. */
	revision: number;
}

/** The annotation changed since the page read it (409): `current` is the revision it is at now. */
export class ConflictError extends ApiError {
	constructor(
		message: string,
		readonly current: number
	) {
		super(409, message);
		this.name = 'ConflictError';
	}
}

/**
 * Saves the tiers that changed of one annotation, each whole, on top of the revision the page read. The server
 * checks the result (no gap or overlap in an interval lane, nothing past the audio, the document's schema) and
 * changes nothing if it is not right; a revision that is no longer current is a `ConflictError`.
 */
export async function saveTiers(item: string, source: string, baseRevision: number, tiers: SaveTier[]): Promise<SavedTiers> {
	const res = await apiFetch(`/api/tiers/${itemPath(item)}`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ source, base_revision: baseRevision, tiers })
	});
	if (res.status === 409) {
		let current = 0;
		let detail = 'the annotation was changed since it was read';
		try {
			const body = await res.json();
			current = Number(body.current_revision) || 0;
			detail = [body.error, body.detail].filter(Boolean).join(' — ') || detail;
		} catch {
			/* not JSON */
		}
		throw new ConflictError(`409: ${detail}`, current);
	}
	return json<SavedTiers>(res);
}

/**
 * Every list a tier has is a list, whatever the server sent for an empty one.
 *
 * A Go server that never appended to a slice sends `null`, not `[]`, and the page reads
 * `.length` of each tier: one empty tier (a level nobody used on that recording) made the
 * whole page throw and draw nothing. The server now sends `[]`; this keeps an older one, or
 * a service that does not, from doing the same.
 */
export function withLists(set: TierSet): TierSet {
	return {
		...set,
		tiers: (set.tiers ?? []).map((t) => ({ ...t, intervals: t.intervals ?? [] })),
		point_tiers: (set.point_tiers ?? []).map((t) => ({ ...t, points: t.points ?? [] }))
	};
}

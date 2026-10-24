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

export async function listCorpus(): Promise<CorpusItem[]> {
	const res = await apiFetch('/api/corpus');
	const body = await json<{ items: CorpusItem[] }>(res);
	return body.items ?? [];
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
	t0_s: number;
	t1_s: number;
	text: string;
}

export interface TierPoint {
	t_s: number;
	text: string;
}

export interface TierSet {
	/** The sidecar it came from, e.g. "MGDB_001_v1_LEXI.TextGrid". */
	source: string;
	/** `item` is the tier's number among ALL the file's tiers, counted from 1: what a save names it by. */
	tiers: { item: number; name: string; intervals: TierInterval[] }[];
	/** Praat TextTiers: annotations at an instant. In this corpus they carry
	 *  the Klatt/Stevens landmark alphabet, and the richest LaMIT level has
	 *  EIGHT of them against two interval tiers - so a reader that skipped
	 *  them saw two annotations out of ten. */
	point_tiers: { item: number; name: string; points: TierPoint[] }[];
	xmax_s: number;
	/** How boundaries link across lanes, from the schema (null when the schema files did not load). */
	rules?: LinkRules | null;
	/** Why they did not load: which file, and what is wrong in it. */
	rules_error?: string;
}

/**
 * Annotation tiers beside an item, read from its Praat sidecars.
 *
 * PROVISIONAL, and the times come back in SECONDS - the TextGrid's own unit.
 * Converting to samples is the caller's, because the caller has the manifest
 * rate and this does not. It is also where identity will eventually matter:
 * the real importer (O1) has to decide stable per-annotation ids, and nothing
 * here mints one.
 */
export async function tiersFor(item: string): Promise<TierSet[]> {
	const res = await apiFetch(`/api/tiers/${item}`);
	const body = await json<{ sets: TierSet[]; rules?: LinkRules | null; rules_error?: string }>(res);
	// The rules are the recording's, one for all its files; each set carries them to where it is used.
	return (body.sets ?? []).map((s) => withLists({ ...s, rules: body.rules ?? null, rules_error: body.rules_error }));
}

/** The user's preferences (the settings file); `error` says why a file that is wrong was not used. */
export interface UserSettings {
	autosave: { enabled: boolean; seconds: number };
	/** 0 is not chosen: the shell's automatic zoom, the page's own font size. */
	ui?: { zoom: number; font_size: number };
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

export type SaveMode = 'replace' | 'copy';

/**
 * One change to the annotation file, to the interval named by tier item and interval number (1-based): its
 * label, or where it starts or ends, in seconds. A moved boundary is two of these to the same time.
 */
export interface SaveEdit {
	item: number;
	index: number;
	text?: string;
	t0_s?: number;
	t1_s?: number;
	/** A landmark's time: for an item of a point tier. */
	t_s?: number;
}

/** Paths are relative to the recording's folder, as `TierSet.source` is. */
export interface SavedTiers {
	/** The file written. */
	saved: string;
	/** The `.bak` made when replacing, or ''. */
	backup: string;
	/** An existing `.bak` that was left as it was, or ''. */
	kept: string;
}

/**
 * Writes edits to one of the item's annotation files: interval labels, and where intervals start and end
 * (a moved boundary is two edits to the same time). Over the file (keeping the original as `.bak`) or as a
 * `_edited` copy beside it. The server refuses what would not leave a valid file and changes nothing then.
 */
export async function saveTiers(item: string, source: string, mode: SaveMode, edits: SaveEdit[]): Promise<SavedTiers> {
	const res = await apiFetch(`/api/tiers/${item}`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ source, mode, edits })
	});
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

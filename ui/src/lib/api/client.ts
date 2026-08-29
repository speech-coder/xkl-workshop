/**
 * The workshop API.
 *
 * Every URL is RELATIVE. In development Vite proxies /api to the Go binary; in
 * production the Go binary serves both. An absolute base would bypass the
 * proxy and produce CORS failures that look like server errors — the mistake
 * in the original sketch, which set an absolute base and configured a proxy it
 * could then never use.
 */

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
	const res = await fetch('/api/corpus');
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
	const res = await fetch('/api/analyze', {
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

export async function spectralSlice(
	item: string,
	t0_ms: number,
	opts: { window_ms?: number; representation?: string } = {}
): Promise<SliceResult> {
	const res = await fetch('/api/spectral-slice', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ item, t0_ms, ...opts })
	});
	return json<SliceResult>(res);
}

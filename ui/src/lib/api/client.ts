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
		throw new Error(`${res.status}: ${detail}`);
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

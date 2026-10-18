import { describe, it, expect, vi, afterEach } from 'vitest';
import { frameIndexAt, sliceWindowFits, withLists, saveTiers, spectralSlice, sliceKey, clearSliceCache, type TierSet } from './client';

const RATE = 16000;
const TOTAL = RATE * 6;
const WIN = 25.6; // the default slice window: 410 samples at 16 kHz

describe('sliceWindowFits', () => {
	it('refuses the exact samples the service refuses', () => {
		// 25.6 ms at 16 kHz rounds to 410 samples, so the first analysable
		// sample is 205 and the last is TOTAL - 205.
		expect(sliceWindowFits(0, WIN, RATE, TOTAL)).toBe(false);
		expect(sliceWindowFits(204, WIN, RATE, TOTAL)).toBe(false);
		expect(sliceWindowFits(205, WIN, RATE, TOTAL)).toBe(true);
		expect(sliceWindowFits(TOTAL - 205, WIN, RATE, TOTAL)).toBe(true);
		expect(sliceWindowFits(TOTAL - 204, WIN, RATE, TOTAL)).toBe(false);
		expect(sliceWindowFits(TOTAL - 1, WIN, RATE, TOTAL)).toBe(false);
	});

	it('is what makes the ends of a file quiet rather than noisy', () => {
		// The arrow keys step by a whole window and land exactly on the ends,
		// which is how this surfaced: every such step produced a red 400.
		expect(sliceWindowFits(0, WIN, RATE, TOTAL)).toBe(false);
		expect(sliceWindowFits(TOTAL - 1, WIN, RATE, TOTAL)).toBe(false);
	});

	it('rejects a window too small to analyse', () => {
		expect(sliceWindowFits(RATE, 0.5, RATE, TOTAL)).toBe(false);
	});

	it('a longer window excludes more of each end', () => {
		expect(sliceWindowFits(300, WIN, RATE, TOTAL)).toBe(true);
		expect(sliceWindowFits(300, 50, RATE, TOTAL)).toBe(false);
	});
});

describe('frameIndexAt', () => {
	// A 10 ms hop at 16 kHz: 160 samples between frame grid points.
	const layer = { hop_samples: 160, t0: Array.from({ length: 100 }, (_, i) => i * 160) };

	it('lands on the frame whose grid point is nearest', () => {
		expect(frameIndexAt(layer, 0)).toBe(0);
		expect(frameIndexAt(layer, 160)).toBe(1);
		expect(frameIndexAt(layer, 239)).toBe(1); // nearer 160 than 320
		expect(frameIndexAt(layer, 241)).toBe(2);
	});

	it('answers for the instant, not for the drawn box', () => {
		// The energy lane draws every 25th frame, so box 0 spans frames 0..24.
		// A cursor at frame 24 must read frame 24, not frame 0 - that is a
		// quarter of a second of staleness at this hop.
		expect(frameIndexAt(layer, 24 * 160)).toBe(24);
	});

	it('returns null outside the analysed range', () => {
		expect(frameIndexAt(layer, -500)).toBeNull();
		expect(frameIndexAt(layer, 100 * 160)).toBeNull();
	});

	it('anchors on the first frame, not on zero', () => {
		const offset = { hop_samples: 160, t0: [8000, 8160, 8320] };
		expect(frameIndexAt(offset, 8160)).toBe(1);
		expect(frameIndexAt(offset, 0)).toBeNull();
	});

	it('refuses a degenerate layer instead of dividing by zero', () => {
		expect(frameIndexAt({ hop_samples: 0, t0: [0, 1] }, 0)).toBeNull();
		expect(frameIndexAt({ hop_samples: 160, t0: [] }, 0)).toBeNull();
	});
});

describe('withLists', () => {
	it('turns the nulls a Go server sends for empty tiers into empty lists', () => {
		// What 041 v1 of the MGDB corpus really sent: two empty TextTiers as "points": null,
		// and a level with no point tiers at all as "point_tiers": null.
		const sent = {
			source: 'MGDB_041_v1_LEXI_LMm_VG_C_N_G.TextGrid',
			tiers: [{ name: 'words', intervals: null }],
			point_tiers: [
				{ name: 'LM', points: [{ t_s: 1, text: 'V' }] },
				{ name: 'comments', points: null }
			],
			xmax_s: 4
		} as unknown as TierSet;
		const got = withLists(sent);
		expect(got.tiers[0].intervals).toEqual([]);
		expect(got.point_tiers.map((t) => t.points.length)).toEqual([1, 0]);
		expect(withLists({ source: 'x', tiers: [], point_tiers: null, xmax_s: 1 } as unknown as TierSet).point_tiers).toEqual([]);
	});

	it('leaves a full tier as it was', () => {
		const set: TierSet = {
			source: 'a',
			tiers: [{ item: 1, name: 'w', intervals: [{ t0_s: 0, t1_s: 1, text: 'a' }] }],
			point_tiers: [{ item: 2, name: 'LM', points: [{ t_s: 1, text: 'V' }] }],
			xmax_s: 1
		};
		expect(withLists(set)).toEqual(set);
	});
});

describe('saveTiers', () => {
	afterEach(() => vi.unstubAllGlobals());

	it('posts the source, the mode and the edits to the item, and returns what was written', async () => {
		const fetchMock = vi.fn().mockResolvedValue(
			new Response(JSON.stringify({ saved: 'a_edited.TextGrid', backup: '', kept: '' }), { status: 200 })
		);
		vi.stubGlobal('fetch', fetchMock);
		const got = await saveTiers('spk/a', 'a.TextGrid', 'copy', [{ item: 1, index: 2, text: 'hullo' }]);
		expect(got.saved).toBe('a_edited.TextGrid');
		const [url, init] = fetchMock.mock.calls[0];
		expect(url).toBe('/api/tiers/spk/a');
		expect(init.method).toBe('POST');
		expect(JSON.parse(init.body)).toEqual({
			source: 'a.TextGrid',
			mode: 'copy',
			edits: [{ item: 1, index: 2, text: 'hullo' }]
		});
	});

	it('says why the server refused, in its words', async () => {
		vi.stubGlobal(
			'fetch',
			vi.fn().mockResolvedValue(
				new Response(JSON.stringify({ error: 'the edits were not saved', detail: 'there is no interval 9' }), { status: 422 })
			)
		);
		await expect(saveTiers('a', 'a.TextGrid', 'replace', [{ item: 1, index: 9, text: 'x' }])).rejects.toThrow(
			/422.*not saved.*no interval 9/
		);
	});
});

describe('spectralSlice memory', () => {
	const answer = (n: number) =>
		new Response(JSON.stringify({ _manifest: { pcm_sample_rate: 16000, t0_samples: n, representation: 'smoothed' }, f0_hz: 0, rms_db: 0, peaks: [], spectrum: [n] }), {
			status: 200
		});
	function serve() {
		let n = 0;
		const fetchMock = vi.fn().mockImplementation(() => Promise.resolve(answer(++n)));
		vi.stubGlobal('fetch', fetchMock);
		return fetchMock;
	}
	afterEach(() => {
		vi.unstubAllGlobals();
		clearSliceCache();
	});

	it('asks the service once for the same slice, and sends what it always sent', async () => {
		const f = serve();
		const a = await spectralSlice('spk/a', 1400.25, { window_ms: 25.6, representation: 'smoothed' });
		const b = await spectralSlice('spk/a', 1400.25, { window_ms: 25.6, representation: 'smoothed' });
		expect(f).toHaveBeenCalledTimes(1);
		expect(b).toBe(a);
		const [url, init] = f.mock.calls[0];
		expect(url).toBe('/api/spectral-slice');
		expect(JSON.parse(init.body)).toEqual({ item: 'spk/a', t0_ms: 1400.25, window_ms: 25.6, representation: 'smoothed' });
	});

	it('asks again when anything the slice depends on differs', async () => {
		const f = serve();
		const base = { window_ms: 25.6, representation: 'lpc', lpc_coefficients: 14 };
		await spectralSlice('spk/a', 100, base);
		for (const [item, t, o] of [
			['spk/b', 100, base],
			['spk/a', 100.001, base],
			['spk/a', 100, { ...base, window_ms: 12.8 }],
			['spk/a', 100, { ...base, representation: 'dft' }],
			['spk/a', 100, { ...base, lpc_coefficients: 12 }]
		] as const) {
			const before = f.mock.calls.length;
			await spectralSlice(item, t, o);
			expect(f.mock.calls.length, JSON.stringify([item, t, o])).toBe(before + 1);
		}
	});

	it('does not keep a refusal: the same ask is made again', async () => {
		const f = vi
			.fn()
			.mockResolvedValueOnce(new Response(JSON.stringify({ error: 'window runs off the signal' }), { status: 400 }))
			.mockResolvedValue(answer(1));
		vi.stubGlobal('fetch', f);
		await expect(spectralSlice('a', 5)).rejects.toThrow(/400/);
		await Promise.resolve();
		await expect(spectralSlice('a', 5)).resolves.toBeTruthy();
		expect(f).toHaveBeenCalledTimes(2);
	});

	it('can be emptied', async () => {
		const f = serve();
		await spectralSlice('a', 5);
		clearSliceCache();
		await spectralSlice('a', 5);
		expect(f).toHaveBeenCalledTimes(2);
	});

	it('keys on every option, in a fixed order, and a missing one is not a given one', () => {
		expect(sliceKey('a', 1, { representation: 'x', window_ms: 2 })).toBe(sliceKey('a', 1, { window_ms: 2, representation: 'x' }));
		expect(sliceKey('a', 1, {})).toBe(sliceKey('a', 1, { window_ms: undefined }));
		expect(sliceKey('a', 1, {})).not.toBe(sliceKey('a', 1, { window_ms: 0 }));
	});
});

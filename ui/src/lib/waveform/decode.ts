/**
 * Decoding audio into the SAME sample domain the analysis speaks.
 *
 * The browser normally decodes at the AudioContext's own rate - commonly
 * 48 kHz whatever the file is - and that mismatch has already caused one bug
 * here: a click converted through `decodedData.length` landed nowhere near
 * where it was clicked, because the number was in a different domain from the
 * timeline, the manifest and every lane.
 *
 * Decoding into an OfflineAudioContext constructed at the canonical rate makes
 * decodeAudioData resample to that rate, so index i of the returned array IS
 * sample i of the analysis. No conversion, so no conversion to get wrong.
 */

import { apiFetch } from '$lib/api/http';

export interface DecodedAudio {
	samples: Float32Array;
	sampleRate: number;
	/** Largest |sample|, for scaling the amplitude axis to the signal. */
	peak: number;
}

export async function decodeAtRate(url: string, sampleRate: number, signal?: AbortSignal): Promise<DecodedAudio> {
	const res = await apiFetch(url, { signal });
	if (!res.ok) throw new Error(`${res.status} fetching audio`);
	const bytes = await res.arrayBuffer();

	// Length 1 is a placeholder: decodeAudioData sizes its own output. The
	// rate is the part that matters, and it is what forces the resample.
	const ctx = new OfflineAudioContext(1, 1, sampleRate);
	const buffer = await ctx.decodeAudioData(bytes);

	const samples = buffer.getChannelData(0);
	let peak = 0;
	for (let i = 0; i < samples.length; i++) {
		const a = Math.abs(samples[i]);
		if (a > peak) peak = a;
	}
	return { samples, sampleRate: buffer.sampleRate, peak };
}

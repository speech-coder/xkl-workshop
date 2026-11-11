/**
 * The legend printed under a view (design 15, WX2): what the figure above it is, in words, so that a printed page can be read without the
 * window it came from. Pure: it is given plain data and returns the lines, so it is tested without a page.
 */

export interface LegendData {
	recording: string;
	sampleRate: number;
	totalSamples: number;
	/** The span in view, in samples, and how many samples a pixel is. */
	from: number;
	to: number;
	samplesPerPixel: number;
	/** The cursor, in samples; null when there is none. */
	cursor: number | null;
	/** What the annotation says at the cursor: `words: gatto`. */
	captions: { tier: string; text: string }[];
	/** The annotation on show, and how many tiers it has (null when there is none, or it is not shown). */
	annotation: { name: string; tiers: number } | null;
	/** The spectrum at the cursor, when it is shown and has been read. */
	spectrum: { windowMs: number; mode: 'none' | 'smoothed' | 'lpc' | 'both'; lpcOrder: number; f0Hz: number; peaksHz: number[] } | null;
}

export interface LegendKey {
	/** Which colour of the page it is drawn in: the theme's own tokens, so the key matches the figure. */
	swatch: 'wave' | 'cursor' | 'smoothed' | 'lpc';
	text: string;
}

export interface Legend {
	title: string;
	lines: string[];
	key: LegendKey[];
}

const ms = (sample: number, rate: number) => (sample * 1000) / rate;
const fixed = (x: number, digits = 0) => x.toLocaleString('en-US', { minimumFractionDigits: digits, maximumFractionDigits: digits });

export function legendOf(d: LegendData): Legend {
	const rate = d.sampleRate;
	const span = ms(d.to - d.from, rate);
	const lines: string[] = [
		`${fixed(rate)} Hz, ${fixed(ms(d.totalSamples, rate) / 1000, 2)} s in all. Shown: ${fixed(ms(d.from, rate))} to ${fixed(ms(d.to, rate))} ms (${fixed(span)} ms, ${fixed(d.samplesPerPixel, 1)} samples per pixel).`
	];
	if (d.cursor !== null) {
		const here = d.captions.map((c) => `${c.tier} ${c.text}`).join(', ');
		lines.push(`Cursor at ${fixed(ms(d.cursor, rate), 2)} ms${here ? `: ${here}` : ''}.`);
	}
	if (d.annotation) lines.push(`Annotation ${d.annotation.name}, ${d.annotation.tiers} ${d.annotation.tiers === 1 ? 'tier' : 'tiers'}.`);
	const key: LegendKey[] = [{ swatch: 'wave', text: 'Waveform (amplitude, in sample units)' }];
	if (d.cursor !== null) key.push({ swatch: 'cursor', text: 'Cursor' });
	if (d.spectrum) {
		const s = d.spectrum;
		const how =
			s.mode === 'both' ? `DFT smoothed and LPC order ${s.lpcOrder}` : s.mode === 'lpc' ? `LPC order ${s.lpcOrder}` : s.mode === 'smoothed' ? 'DFT smoothed' : 'the raw DFT';
		const peaks = s.peaksHz.map((hz, i) => `F${i + 1} ${fixed(hz)} Hz`).join(', ');
		lines.push(`Spectrum at the cursor: ${fixed(s.windowMs, 1)} ms window, ${how}, in dB against kHz. F0 ${s.f0Hz > 0 ? fixed(s.f0Hz) + ' Hz' : 'unvoiced'}${peaks ? `. Peaks: ${peaks}` : ''}.`);
		if (s.mode === 'smoothed' || s.mode === 'both') key.push({ swatch: 'smoothed', text: 'Smoothed DFT spectrum' });
		if (s.mode === 'lpc' || s.mode === 'both') key.push({ swatch: 'lpc', text: `LPC envelope (order ${s.lpcOrder})` });
	}
	return { title: d.recording, lines, key };
}

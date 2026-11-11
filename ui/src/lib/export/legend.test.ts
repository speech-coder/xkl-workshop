import { describe, expect, it } from 'vitest';
import { legendOf, type LegendData } from './legend';

const data = (over: Partial<LegendData> = {}): LegendData => ({
	recording: '001/MGDB_001_v1',
	sampleRate: 44100,
	totalSamples: 199260,
	from: 22050,
	to: 31752,
	samplesPerPixel: 22.1,
	cursor: 25600,
	captions: [{ tier: 'words', text: 'gatto' }],
	annotation: { name: 'LEXI', tiers: 10 },
	spectrum: { windowMs: 25.6, mode: 'both', lpcOrder: 14, f0Hz: 262, peaksHz: [612, 1820] },
	...over
});

describe('the legend', () => {
	it('names the recording, the rate, the whole length and the span shown', () => {
		const l = legendOf(data());
		expect(l.title).toBe('001/MGDB_001_v1');
		expect(l.lines[0]).toBe('44,100 Hz, 4.52 s in all. Shown: 500 to 720 ms (220 ms, 22.1 samples per pixel).');
	});
	it('says where the cursor is and what the annotation says there', () => {
		expect(legendOf(data()).lines).toContain('Cursor at 580.50 ms: words gatto.');
	});
	it('names the annotation and its tiers', () => {
		expect(legendOf(data()).lines).toContain('Annotation LEXI, 10 tiers.');
		expect(legendOf(data({ annotation: { name: 'X', tiers: 1 } })).lines).toContain('Annotation X, 1 tier.');
	});
	it('describes the spectrum at the cursor: window, how it is drawn, F0 and the peaks', () => {
		expect(legendOf(data()).lines).toContain('Spectrum at the cursor: 25.6 ms window, DFT smoothed and LPC order 14, in dB against kHz. F0 262 Hz. Peaks: F1 612 Hz, F2 1,820 Hz.');
	});
	it('says unvoiced for an F0 of zero', () => {
		expect(legendOf(data({ spectrum: { windowMs: 25.6, mode: 'smoothed', lpcOrder: 14, f0Hz: 0, peaksHz: [] } })).lines.join(' ')).toContain('F0 unvoiced.');
	});
	it('keys only what is drawn: the LPC envelope only when it is on, the cursor only when there is one', () => {
		expect(legendOf(data()).key.map((k) => k.swatch)).toEqual(['wave', 'cursor', 'smoothed', 'lpc']);
		expect(legendOf(data({ spectrum: { windowMs: 25.6, mode: 'smoothed', lpcOrder: 14, f0Hz: 1, peaksHz: [] }, cursor: null })).key.map((k) => k.swatch)).toEqual(['wave', 'smoothed']);
	});
	it('has no cursor, annotation or spectrum line when there is none of them', () => {
		const l = legendOf(data({ cursor: null, annotation: null, spectrum: null }));
		expect(l.lines).toHaveLength(1);
		expect(l.key.map((k) => k.swatch)).toEqual(['wave']);
	});
});

import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { checkRecordingName, DEFAULT_MAX_RECORD_MINUTES, encodeWav, MAX_MAX_RECORD_MINUTES, maxRecordMinutesFrom, maxTakeSamples, recordingName, toInt16, wavFileName, wavParts } from './recording';

const text = (b: Uint8Array, at: number, n: number) => String.fromCharCode(...b.slice(at, at + n));

describe('encodeWav', () => {
	it('writes the 44-byte header of a mono 16-bit PCM file, and the samples after it', () => {
		const wav = encodeWav([Float32Array.of(0, 1), Float32Array.of(-1)], 48000);
		const v = new DataView(wav.buffer, wav.byteOffset, wav.byteLength);
		expect(wav.length).toBe(44 + 6);
		expect(text(wav, 0, 4)).toBe('RIFF');
		expect(v.getUint32(4, true)).toBe(36 + 6);
		expect(text(wav, 8, 8)).toBe('WAVEfmt ');
		expect(v.getUint32(16, true)).toBe(16);
		expect(v.getUint16(20, true)).toBe(1); // PCM
		expect(v.getUint16(22, true)).toBe(1); // mono
		expect(v.getUint32(24, true)).toBe(48000);
		expect(v.getUint32(28, true)).toBe(96000); // bytes a second
		expect(v.getUint16(32, true)).toBe(2); // bytes a frame
		expect(v.getUint16(34, true)).toBe(16);
		expect(text(wav, 36, 4)).toBe('data');
		expect(v.getUint32(40, true)).toBe(6);
	});
	it('turns known samples into the 16-bit values they are, across the chunks', () => {
		const wav = encodeWav([Float32Array.of(0, 0.5), Float32Array.of(-0.5, 1, -1)], 16000);
		const v = new DataView(wav.buffer, wav.byteOffset, wav.byteLength);
		const got = [0, 1, 2, 3, 4].map((i) => v.getInt16(44 + 2 * i, true));
		expect(got).toEqual([0, 16384, -16384, 32767, -32768]);
	});
	it('holds what is out of range and what is not a number, instead of wrapping', () => {
		const wav = encodeWav([Float32Array.of(2, -2, NaN, Infinity, -Infinity)], 8000);
		const v = new DataView(wav.buffer, wav.byteOffset, wav.byteLength);
		expect([0, 1, 2, 3, 4].map((i) => v.getInt16(44 + 2 * i, true))).toEqual([32767, -32768, 0, 32767, -32768]);
	});
	it('is a valid, empty file for a take with no sound', () => {
		const wav = encodeWav([], 44100);
		expect(wav.length).toBe(44);
		expect(new DataView(wav.buffer).getUint32(40, true)).toBe(0);
	});
	it('refuses a rate that is not a whole number above zero', () => {
		for (const r of [0, -1, 44100.5, NaN]) expect(() => encodeWav([], r)).toThrow(/rate/);
	});
});

describe('recordingName', () => {
	it('is recording-, the local date and the time with the seconds', () => {
		expect(recordingName(new Date(2026, 11, 5, 9, 4, 7))).toBe('recording-2026-12-05-090407');
	});
});

describe('checkRecordingName', () => {
	it('accepts a name that is a legal file name everywhere', () => {
		for (const n of ['take 1', 'Écoute-3', 'a.b', 'recording-2026-12-05-090407', 'x'.repeat(251)]) expect(checkRecordingName(n)).toBeNull();
	});
	for (const [what, n] of [
		['empty', ''],
		['blank', '   '],
		['a slash', 'a/b'],
		['a backslash', 'a\\b'],
		['a colon', 'a:b'],
		['a star', 'a*'],
		['a question mark', 'a?'],
		['angle brackets', '<a>'],
		['a quote', 'a"b'],
		['a bar', 'a|b'],
		['a control character', 'a\u0007b'],
		['a lone surrogate (not valid Unicode, which the store refuses)', 'a\ud800b'],
		['a dot at the end', 'take.'],
		['dots only', '..'],
		['a Windows device name', 'con'],
		['a Windows device name with an extension', 'NUL.txt'],
		['the reserved temporary prefix', '.tmp-x'],
		['more than 255 bytes with .wav', 'x'.repeat(252)],
		['more than 255 bytes in multi-byte letters', 'é'.repeat(126)]
	] as const) {
		it(`refuses ${what}, saying why`, () => {
			const why = checkRecordingName(n);
			expect(why).not.toBeNull();
			expect(why!.length).toBeGreaterThan(5);
		});
	}
	it('does not count the spaces around it', () => {
		expect(checkRecordingName('  take 1  ')).toBeNull();
		expect(checkRecordingName('take.  ')).not.toBeNull();
	});
});

describe('wavFileName', () => {
	it('adds .wav, once, and trims the spaces around the name', () => {
		expect(wavFileName(' take 1 ')).toBe('take 1.wav');
		expect(wavFileName('take 1.wav')).toBe('take 1.wav');
		expect(wavFileName('take 1.WAV')).toBe('take 1.WAV');
		expect(wavFileName('a.b')).toBe('a.b.wav');
	});
});

describe('the longest take', () => {
	it('is the minutes at the rate, in samples', () => {
		expect(maxTakeSamples(48000, 30)).toBe(86_400_000);
		expect(maxTakeSamples(44100, 1)).toBe(2_646_000);
	});
	it('is 30 minutes unless the settings give whole minutes from 1 to 60', () => {
		expect(DEFAULT_MAX_RECORD_MINUTES).toBe(30);
		expect(maxRecordMinutesFrom(undefined)).toBe(30);
		expect(maxRecordMinutesFrom({ max_record_minutes: 10 })).toBe(10);
		for (const bad of [0, -3, 61, 1.5, NaN, '5', null]) expect(maxRecordMinutesFrom({ max_record_minutes: bad as unknown as number })).toBe(30);
	});
});

describe('the take held as 16-bit samples', () => {
	it('toInt16 is the same conversion as the encoder, sample for sample', () => {
		const f = Float32Array.of(0, 0.5, -0.5, 1, -1, 2, -2, NaN);
		const i = toInt16(f);
		expect(i).toBeInstanceOf(Int16Array);
		expect([...i]).toEqual([0, 16384, -16384, 32767, -32768, 32767, -32768, 0]);
		expect(encodeWav([i], 8000)).toEqual(encodeWav([f], 8000));
	});
	it('wavParts is the header and then the chunks themselves, with no second copy of the samples', async () => {
		const a = Int16Array.of(1, 2, 3);
		const b = Int16Array.of(4);
		const parts = wavParts([a, b], 16000);
		expect(parts).toHaveLength(3);
		expect(parts[1]).toBe(a);
		expect(parts[2]).toBe(b);
		expect(parts[0].length).toBe(44);
		const all = new Uint8Array(await new Blob(parts as BlobPart[]).arrayBuffer());
		expect(all).toEqual(encodeWav([a, b], 16000));
	});
});

describe('maxTakeSamples with a rate that cannot be', () => {
	it('refuses it, as the encoder does', () => {
		for (const r of [0, -1, 44100.5, NaN]) expect(() => maxTakeSamples(r, 30)).toThrow(/rate/);
	});
});

describe('the limits are the server\'s', () => {
	it('the default and the most are the ones in api/settings/settings.go', () => {
		const go = readFileSync(new URL('../../../../api/settings/settings.go', import.meta.url), 'utf8');
		expect(Number(/DefaultMaxRecordMinutes\s*=\s*(\d+)/.exec(go)?.[1])).toBe(DEFAULT_MAX_RECORD_MINUTES);
		expect(Number(/MaxMaxRecordMinutes\s*=\s*(\d+)/.exec(go)?.[1])).toBe(MAX_MAX_RECORD_MINUTES);
	});
});

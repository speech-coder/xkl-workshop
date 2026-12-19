import { describe, expect, it } from 'vitest';
import { amplitudeText, energyText, f0Text, gramText, msText, signalTrackFrom, timeText, type GramCells } from './readout';

describe('the time under the pointer (W137)', () => {
	it('is whole milliseconds from samples', () => {
		expect(timeText(13856, 16000)).toBe('time: 866 ms');
		expect(msText(8000, 16000)).toBe('500 ms');
		// past a second it stays in milliseconds: the person asked for ms, and the lanes' time axis gives the seconds
		expect(timeText(16000 * 125.3, 16000)).toBe('time: 125300 ms');
	});
	it('is nothing with no rate', () => {
		expect(timeText(100, 0)).toBe('');
	});
});

describe('the track a pointer is over', () => {
	it('is one of the four signal tracks, or none', () => {
		expect(signalTrackFrom('f0')).toBe('f0');
		expect(signalTrackFrom('spectrogram')).toBe('spectrogram');
		expect(signalTrackFrom('')).toBeNull();
		expect(signalTrackFrom(null)).toBeNull();
		expect(signalTrackFrom('slice')).toBeNull();
	});
});

// frames centred at 100, 260, 420 ... (hop 160)
const layer = (values: number[]) => ({ t0: values.map((_, i) => 100 + i * 160), values, hop_samples: 160 });

describe('F0 and energy at a time', () => {
	it('read the frame nearest the time, as the lane\'s own readout does', () => {
		const f0 = layer([0, 118.6, 121.4]);
		expect(f0Text(f0, 260)).toBe('F0: 119 Hz');
		expect(f0Text(f0, 339)).toBe('F0: 119 Hz');
		expect(f0Text(f0, 341)).toBe('F0: 121 Hz');
	});
	it('say unvoiced where the F0 layer has a frame with no pitch, and nothing off the layer', () => {
		const f0 = layer([0, 118.6, NaN]);
		expect(f0Text(f0, 100)).toBe('F0: unvoiced');
		expect(f0Text(f0, 420)).toBe('F0: unvoiced');
		expect(f0Text(f0, 100 + 3 * 160)).toBeNull();
		expect(f0Text(f0, 100 - 81)).toBeNull();
		expect(f0Text(null, 100)).toBeNull();
	});
	it('give energy in dB, negative included, and nothing where the frame holds no number', () => {
		const e = layer([-29.4, -30.6, NaN]);
		expect(energyText(e, 100)).toBe('energy: -29 dB');
		expect(energyText(e, 260)).toBe('energy: -31 dB');
		expect(energyText(e, 420)).toBeNull();
		expect(energyText(e, 10000)).toBeNull();
	});
});

describe('the spectrogram under the pointer', () => {
	// 2 frames from sample 1000, hop 100; 4 channels over 0..8000 Hz; value = frame * 100 + channel, in dB times ten
	const gram: GramCells = {
		frames: 2,
		channels: 4,
		hop_samples: 100,
		t0: [1000, 1100],
		values: [-400, -410, -420, -430, -500, -510, -520, -530],
		sampleRate: 16000
	};
	it('is the pointer\'s frequency on the linear axis and the level of the cell drawn there', () => {
		// top quarter of a 100 px lane is channel 3; y = 10 is 7200 Hz
		expect(gramText(gram, 1000, 10, 100)).toBe('7200 Hz, -43 dB');
		// bottom row is channel 0
		expect(gramText(gram, 1050, 99, 100)).toBe('80 Hz, -40 dB');
		// the second frame starts at its t0 and lasts a hop, as the picture paints it
		expect(gramText(gram, 1100, 60, 100)).toBe('3200 Hz, -51 dB');
		expect(gramText(gram, 1199, 60, 100)).toBe('3200 Hz, -51 dB');
	});
	it('is nothing outside the frames the reply covers, off the lane, or with no reply', () => {
		expect(gramText(gram, 999, 50, 100)).toBeNull();
		expect(gramText(gram, 1200, 50, 100)).toBeNull();
		expect(gramText(gram, 1050, -1, 100)).toBeNull();
		expect(gramText(gram, 1050, 100, 100)).toBeNull();
		expect(gramText(gram, 1050, 50, 0)).toBeNull();
		expect(gramText(null, 1050, 50, 100)).toBeNull();
	});
});

describe('the waveform under the pointer, as the lane draws it', () => {
	// full scale is 9997.56 xkl units
	const data = new Float32Array([0, 0.1, -0.2, 0.3, -0.05, 0.5, 0, 0]);
	it('is the nearest sample when the samples themselves are drawn', () => {
		// 4 pixels per sample: sample i is drawn at x = 4 i
		const t = { sampleRate: 16000, totalSamples: 8, viewStartSample: 0, samplesPerPixel: 0.25 };
		expect(amplitudeText(data, t, 4)).toBe('amplitude: 1000');
		expect(amplitudeText(data, t, 9.9)).toBe('amplitude: -2000');
		expect(amplitudeText(data, t, 10.1)).toBe('amplitude: 2999');
		expect(amplitudeText(data, t, -3)).toBeNull();
		expect(amplitudeText(data, t, 40)).toBeNull();
	});
	it('is the extent of the pixel column when a column holds several samples, as the lane draws it', () => {
		// 2 samples per pixel: column 1 holds samples 2 and 3, column 2 samples 4 and 5
		const t = { sampleRate: 16000, totalSamples: 8, viewStartSample: 0, samplesPerPixel: 2 };
		expect(amplitudeText(data, t, 1.7)).toBe('amplitude: -2000 … 2999');
		expect(amplitudeText(data, t, 2)).toBe('amplitude: -500 … 4999');
		// one value when the column is flat
		expect(amplitudeText(data, t, 3.2)).toBe('amplitude: 0');
		// past the end of the signal
		expect(amplitudeText(data, t, 4)).toBeNull();
		expect(amplitudeText(null, t, 1)).toBeNull();
	});
});

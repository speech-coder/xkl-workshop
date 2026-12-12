import { describe, expect, it } from 'vitest';
import { Take, formatClock } from './take';

const ramp = (n: number, v = 0.5) => new Float32Array(n).fill(v);

describe('Take', () => {
	it('keeps what it is given as 16-bit samples, in order, and counts them', () => {
		const t = new Take(1000, 1);
		t.add(Float32Array.of(0, 0.5));
		t.add(Float32Array.of(-0.5));
		expect(t.samples).toBe(3);
		expect(t.chunks.map((c) => [...c])).toEqual([[0, 16384], [-16384]]);
		expect(t.chunks.every((c) => c instanceof Int16Array)).toBe(true);
	});
	it('says how long it is, at its rate', () => {
		const t = new Take(8000, 1);
		t.add(ramp(4000));
		expect(t.seconds).toBe(0.5);
	});
	it('takes the peak of what it was just given as the level, from 0 to 1', () => {
		const t = new Take(1000, 1);
		t.add(Float32Array.of(0.1, -0.7, 0.3));
		expect(t.level).toBeCloseTo(0.7);
		t.add(Float32Array.of(0, 0));
		expect(t.level).toBe(0);
		t.add(Float32Array.of(3));
		expect(t.level).toBe(1);
	});
	it('stops at its limit, keeping the samples up to it and not one more', () => {
		// 1 minute at 100 Hz is 6000 samples
		const t = new Take(100, 1);
		expect(t.limit).toBe(6000);
		expect(t.add(ramp(5000))).toBe(false);
		expect(t.full).toBe(false);
		expect(t.add(ramp(2000))).toBe(true);
		expect(t.samples).toBe(6000);
		expect(t.full).toBe(true);
		expect(t.add(ramp(10))).toBe(true);
		expect(t.samples).toBe(6000);
	});
	it('counts down the last minute only', () => {
		const t = new Take(100, 2); // 12000 samples
		t.add(ramp(5999)); // 59.99 s: 60.01 s left
		expect(t.countdown).toBeNull();
		t.add(ramp(2)); // 60.01 s taken: 59.99 s left
		expect(t.countdown).toBe(60);
		t.add(ramp(5000));
		expect(t.countdown).toBe(10);
		t.add(ramp(5000));
		expect(t.countdown).toBe(0);
	});
	it('counts down from the start when the whole limit is a minute', () => {
		const t = new Take(100, 1);
		expect(t.countdown).toBe(60);
	});
	it('is the WAV the encoder makes of it, at its rate', () => {
		const t = new Take(16000, 1);
		t.add(Float32Array.of(0, 1));
		const parts = t.wavParts();
		expect(parts).toHaveLength(2); // the header, and the one chunk
		expect(parts[0].length).toBe(44);
	});
	it('refuses a rate that cannot be, or a limit that is not minutes', () => {
		expect(() => new Take(0, 1)).toThrow(/rate/);
		expect(() => new Take(48000, 0)).toThrow(/minutes/);
	});
});

describe('formatClock', () => {
	it('is minutes, seconds and tenths', () => {
		expect(formatClock(0)).toBe('0:00.0');
		expect(formatClock(5.26)).toBe('0:05.2');
		expect(formatClock(65.9)).toBe('1:05.9');
		expect(formatClock(1800)).toBe('30:00.0');
		expect(formatClock(-1)).toBe('0:00.0');
	});
});

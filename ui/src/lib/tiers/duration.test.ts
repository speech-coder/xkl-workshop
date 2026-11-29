import { describe, expect, it } from 'vitest';
import { durationUnitFrom, formatDuration } from './duration';

const R = 16000;
describe('formatDuration', () => {
	it('is whole milliseconds below a second and seconds with two decimals from there', () => {
		expect(formatDuration(1920, R)).toBe('120 ms');
		expect(formatDuration(15984, R)).toBe('999 ms');
		expect(formatDuration(20000, R)).toBe('1.25 s');
		expect(formatDuration(16000, R)).toBe('1.00 s');
	});
	it('rounds the samples, not a rounded number: 999.6 ms is 1.00 s, never 1000 ms', () => {
		expect(formatDuration(15994, R)).toBe('1.00 s');
	});
	it('can be fixed to a unit', () => {
		expect(formatDuration(20000, R, 'ms')).toBe('1250 ms');
		expect(formatDuration(1920, R, 's')).toBe('0.12 s');
	});
	it('is empty for a rate that is not known', () => {
		expect(formatDuration(100, 0)).toBe('');
	});
});

describe('formatDuration, the edges', () => {
	it('writes nothing for a length of nothing or less', () => {
		expect(formatDuration(0, R)).toBe('');
		expect(formatDuration(-5, R)).toBe('');
	});
	it('uses one rounding for both units: 1.005 s is 1005 ms and 1.01 s', () => {
		expect(formatDuration(16080, R, 'ms')).toBe('1005 ms');
		expect(formatDuration(16080, R, 's')).toBe('1.01 s');
	});
});

describe('durationUnitFrom', () => {
	it('takes the three units and makes anything else auto', () => {
		expect(durationUnitFrom('ms')).toBe('ms');
		expect(durationUnitFrom('s')).toBe('s');
		expect(durationUnitFrom('auto')).toBe('auto');
		expect(durationUnitFrom('minutes')).toBe('auto');
		expect(durationUnitFrom(undefined)).toBe('auto');
	});
});

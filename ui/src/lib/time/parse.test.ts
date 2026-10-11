import { describe, it, expect } from 'vitest';
import { formatSeconds, parseTimeMs } from './parse';

describe('parseTimeMs', () => {
	it('reads a bare number as seconds: 10.500 is 10 s 500 ms', () => {
		expect(parseTimeMs('10.500')).toBe(10500);
		expect(parseTimeMs('10.5')).toBe(10500);
		expect(parseTimeMs('2')).toBe(2000);
		expect(parseTimeMs('0')).toBe(0);
		expect(parseTimeMs('  32.4 ')).toBe(32400);
		expect(parseTimeMs('.5')).toBe(500);
		expect(parseTimeMs('12.')).toBe(12000);
	});

	it('keeps millisecond resolution exactly, and sub-millisecond when asked', () => {
		expect(parseTimeMs('1.657')).toBe(1657);
		expect(parseTimeMs('1.1')).toBe(1100); // not 1100.0000000000002
		expect(parseTimeMs('0.001')).toBe(1);
		expect(parseTimeMs('1.65785')).toBe(1657.85);
	});

	it('takes an explicit unit, with or without a space, in either case', () => {
		expect(parseTimeMs('10500 ms')).toBe(10500);
		expect(parseTimeMs('10500ms')).toBe(10500);
		expect(parseTimeMs('1657.85 MS')).toBe(1657.85);
		expect(parseTimeMs('10.5 s')).toBe(10500);
		expect(parseTimeMs('10.5s')).toBe(10500);
		expect(parseTimeMs('1e3 ms')).toBe(1000);
		expect(parseTimeMs('1e3')).toBe(1_000_000);
	});

	it('takes a unit in either direction: 5 s is 5000 ms, as 5000 ms is', () => {
		for (const text of ['5 s', '5s', '5 S', '5.000 s', '5,0 s', '5000 ms', '5000ms', '5000 MS', '5']) {
			expect(parseTimeMs(text), text).toBe(5000);
		}
		expect(parseTimeMs('0.5 s')).toBe(parseTimeMs('500 ms'));
		expect(parseTimeMs('10.500 s')).toBe(parseTimeMs('10500 ms'));
	});

	it('takes a decimal comma, as Italian writes it', () => {
		expect(parseTimeMs('10,500')).toBe(10500);
		expect(parseTimeMs(',5')).toBe(500);
		expect(parseTimeMs('1657,85 ms')).toBe(1657.85);
	});

	it('refuses a number that could be read two ways', () => {
		expect(parseTimeMs('1,234.5')).toBeNull();
		expect(parseTimeMs('1.234,5')).toBeNull();
		expect(parseTimeMs('1,2,3')).toBeNull();
	});

	it('refuses what Number() would take without being asked, and unknown units', () => {
		for (const bad of ['', '   ', '0x10', 'Infinity', '-Infinity', 'NaN', 'abc', '12 min', '10 sec', '1 2', '--1', '1e', '.', 'ms', 's', '5 m s']) {
			expect(parseTimeMs(bad), JSON.stringify(bad)).toBeNull();
		}
	});

	it('keeps a sign, for the caller to refuse', () => {
		expect(parseTimeMs('-5')).toBe(-5000);
		expect(parseTimeMs('+5')).toBe(5000);
		expect(parseTimeMs('-5 ms')).toBe(-5);
	});
});

describe('formatSeconds', () => {
	it('is seconds with three decimals', () => {
		expect(formatSeconds(2924.8125)).toBe('2.925 s');
		expect(formatSeconds(623115.875)).toBe('623.116 s');
		expect(formatSeconds(0)).toBe('0.000 s');
		expect(formatSeconds(10500)).toBe('10.500 s');
	});
});

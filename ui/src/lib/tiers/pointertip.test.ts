import { describe, expect, it } from 'vitest';
import { intervalAt, landmarkAt } from './pointertip';

const ivs = [
	{ start_sample: 0, end_sample: 100, label: 'a' },
	{ start_sample: 100, end_sample: 250, label: 'b' },
	{ start_sample: 300, end_sample: 400, label: 'c' } // a gap before it: a lane that shows only its labelled intervals
];

describe('intervalAt', () => {
	it('is the interval that contains the time', () => {
		expect(intervalAt(ivs, 50)).toMatchObject({ label: 'a' });
		expect(intervalAt(ivs, 249)).toMatchObject({ label: 'b', start: 100, end: 250 });
	});
	it('gives a time exactly on a shared boundary to the interval that starts there', () => {
		expect(intervalAt(ivs, 100)).toMatchObject({ label: 'b' });
	});
	it('is nothing in a gap, past the end and before the start; it never guesses the nearest', () => {
		expect(intervalAt(ivs, 250)).toBeNull();
		expect(intervalAt(ivs, 280)).toBeNull();
		expect(intervalAt(ivs, 400)).toBeNull();
		expect(intervalAt(ivs, -5)).toBeNull();
		expect(intervalAt([], 5)).toBeNull();
	});
});

describe('landmarkAt', () => {
	const pts = [{ sample: 1000, label: 'p' }, { sample: 1050, label: 'q' }, { sample: 5000, label: 'r' }];
	it('is the landmark within the hit area', () => {
		expect(landmarkAt(pts, 1003, 10)).toMatchObject({ label: 'p' });
		expect(landmarkAt(pts, 1048, 10)).toMatchObject({ label: 'q' });
	});
	it('takes the nearer of two in reach', () => {
		expect(landmarkAt(pts, 1030, 40)).toMatchObject({ label: 'q' });
	});
	it('is nothing outside the hit area', () => {
		expect(landmarkAt(pts, 2000, 10)).toBeNull();
		expect(landmarkAt([], 5, 10)).toBeNull();
	});
});

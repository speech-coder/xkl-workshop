import { describe, it, expect } from 'vitest';
import { labelInset } from './inset';

describe('labelInset', () => {
	it('is 0 for an interval that starts on screen', () => {
		expect(labelInset(0)).toBe(0);
		expect(labelInset(120)).toBe(0);
	});

	it('moves the label in by exactly how far the start is off the left edge', () => {
		expect(labelInset(-1)).toBe(1);
		expect(labelInset(-4512.5)).toBe(4512.5);
	});
});

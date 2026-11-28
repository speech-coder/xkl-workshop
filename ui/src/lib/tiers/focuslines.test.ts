import { describe, expect, it } from 'vitest';
import { focusLines } from './focuslines';
import type { TimelineState } from '../timeline/timeline';

const tl = (over: Partial<TimelineState> = {}): TimelineState => ({ sampleRate: 16000, totalSamples: 160000, viewStartSample: 0, samplesPerPixel: 10, ...over });
const O = { minSpacingPx: 4, nearSample: null };

describe('focusLines', () => {
	it('puts a line at the x the timeline gives the boundary, one per boundary', () => {
		const l = focusLines([1000, 2000, 3000], tl(), 400, O);
		expect(l.map((x) => x.x)).toEqual([100, 200, 300]);
	});
	it('draws only what is in view', () => {
		const l = focusLines([500, 1500, 9000], tl({ viewStartSample: 1000 }), 400, O);
		expect(l.map((x) => x.sample)).toEqual([1500]);
	});
	it('thins boundaries closer than the minimum spacing, and keeps the count bounded by the width', () => {
		const dense = Array.from({ length: 5000 }, (_, i) => i * 10); // one per pixel
		const l = focusLines(dense, tl(), 400, O);
		expect(l.length).toBeLessThanOrEqual(400 / 4 + 1);
		expect(l.length).toBeGreaterThan(50);
	});
	it('does not change what is drawn when the view is panned by a pixel', () => {
		const dense = Array.from({ length: 5000 }, (_, i) => i * 7);
		const a = focusLines(dense, tl({ viewStartSample: 4000 }), 400, O).map((x) => x.sample);
		const b = focusLines(dense, tl({ viewStartSample: 4010 }), 400, O).map((x) => x.sample);
		// away from the edge cell, which is cut by the view
		const inner = (xs: number[]) => xs.filter((s) => s >= 4050 && s <= 8000);
		expect(inner(b)).toEqual(inner(a));
	});
	it('emphasises the boundary at the cursor, only within reach, and always keeps it', () => {
		const dense = Array.from({ length: 200 }, (_, i) => i * 10);
		const near = focusLines(dense, tl(), 400, { minSpacingPx: 4, nearSample: 503 }).filter((x) => x.near);
		expect(near.map((x) => x.sample)).toEqual([500]);
		const far = focusLines([1000], tl(), 400, { minSpacingPx: 4, nearSample: 1000 + 7 * 10 });
		expect(far.some((x) => x.near)).toBe(false);
	});
	it('has nothing for no boundaries or no width', () => {
		expect(focusLines([], tl(), 400, O)).toEqual([]);
		expect(focusLines([1], tl(), 0, O)).toEqual([]);
	});
});

import { describe, it, expect } from 'vitest';
import { visibleBox } from './visible';

describe('visibleBox', () => {
	it('leaves an interval that starts in the lane exactly as it is', () => {
		expect(visibleBox(0, 100)).toEqual({ left: 0, width: 100, clippedLeft: false });
		expect(visibleBox(120, 40)).toEqual({ left: 120, width: 40, clippedLeft: false });
	});

	it('cuts one that starts off the left edge to the lane, and says its own boundary is off screen', () => {
		expect(visibleBox(-30, 100)).toEqual({ left: 0, width: 70, clippedLeft: true });
		expect(visibleBox(-4512.5, 5000)).toEqual({ left: 0, width: 487.5, clippedLeft: true });
	});

	it('draws nothing for an interval that ends at or before the left edge', () => {
		expect(visibleBox(-187, 150)).toBeNull();
		expect(visibleBox(-100, 100)).toBeNull(); // ends exactly at the edge: nothing of it is in the lane
		expect(visibleBox(-1, 0.5)).toBeNull();
	});

	it('keeps a sliver, however thin, that is in the lane', () => {
		expect(visibleBox(-99.5, 100)).toEqual({ left: 0, width: 0.5, clippedLeft: true });
	});

	it('gives neighbours that straddle the left edge boxes that do not overlap', () => {
		// Real neighbours abut, and so do their visible parts. "il" ends before the lane, "gatto" runs across
		// its left edge, "della" starts inside it.
		const il = visibleBox(-187, 179); // -187..-8
		const gatto = visibleBox(-8, 69); // -8..61
		const della = visibleBox(61, 112); // 61..173
		expect(il).toBeNull();
		expect(gatto).toEqual({ left: 0, width: 61, clippedLeft: true });
		expect(della!.left).toBe(gatto!.left + gatto!.width);
	});
});

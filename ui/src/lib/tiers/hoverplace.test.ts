import { describe, it, expect } from 'vitest';
import { placeLabel } from './hoverplace';

const VIEW = { width: 1200, height: 800 };
const SIZE = { width: 100, height: 30 };
const box = (left: number, top: number, right: number, bottom: number) => ({ left, top, right, bottom });
// a lane's track: 200 px of name column on the left, 40 px high
const TRACK = box(200, 400, 1200, 440);

describe('placeLabel', () => {
	it("centres the label on the interval, in the interval's own lane", () => {
		const p = placeLabel(box(500, 400, 700, 440), TRACK, SIZE, VIEW);
		expect(p).toEqual({ left: 550, top: 405 });
		// it lies within the lane, so it covers no other lane
		expect(p.top).toBeGreaterThanOrEqual(TRACK.top);
		expect(p.top + SIZE.height).toBeLessThanOrEqual(TRACK.bottom);
	});

	it("stays inside the lane's track on the left, so the name column is not covered", () => {
		expect(placeLabel(box(200, 400, 220, 440), TRACK, SIZE, VIEW).left).toBe(200);
	});

	it('stays inside the track and the window on the right', () => {
		expect(placeLabel(box(1190, 400, 1200, 440), TRACK, SIZE, VIEW).left).toBe(1200 - 100);
	});

	it('centres on the part of a wide interval that is in the track, not on its whole width', () => {
		// from far off the left to x=500: visible 200..500, centre 350
		expect(placeLabel(box(-4000, 400, 500, 440), TRACK, SIZE, VIEW).left).toBe(300);
		// running off the right: visible 900..1200, centre 1050
		expect(placeLabel(box(900, 400, 6000, 440), TRACK, SIZE, VIEW).left).toBe(1000);
	});

	it("starts at the track's left edge when the label is wider than the track", () => {
		expect(placeLabel(box(500, 400, 700, 440), TRACK, { width: 2000, height: 30 }, VIEW).left).toBe(200);
	});

	it('keeps a tall label inside the window vertically', () => {
		const top = box(200, 0, 1200, 20);
		expect(placeLabel(box(500, 0, 700, 20), top, { width: 100, height: 60 }, VIEW).top).toBe(0);
		const bottom = box(200, 790, 1200, 800);
		const p = placeLabel(box(500, 790, 700, 800), bottom, { width: 100, height: 60 }, VIEW);
		expect(p.top + 60).toBeLessThanOrEqual(VIEW.height);
	});
});

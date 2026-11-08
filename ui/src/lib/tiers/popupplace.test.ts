import { describe, expect, it } from 'vitest';
import { placePopup, POPUP_GAP, POPUP_MARGIN } from './popupplace';

const size = { width: 300, height: 80 };
const viewport = { width: 1200 };

describe('placePopup', () => {
	it('sits above the lane, centred on the cursor, with its arrow on the cursor', () => {
		const p = placePopup({ x: 600, laneTop: 400, laneBottom: 440 }, size, viewport);
		expect(p.above).toBe(true);
		expect(p.left).toBe(450);
		expect(p.top).toBe(400 - 80 - POPUP_GAP);
		expect(p.left + p.arrow).toBe(600);
	});
	it('never covers the lane: its bottom edge is above the lane by the gap', () => {
		const p = placePopup({ x: 600, laneTop: 300, laneBottom: 340 }, size, viewport);
		expect(p.top + size.height).toBe(300 - POPUP_GAP);
	});
	it('is kept inside the window at the left, and its arrow still points at the cursor', () => {
		const p = placePopup({ x: 20, laneTop: 400, laneBottom: 440 }, size, viewport);
		expect(p.left).toBe(POPUP_MARGIN);
		expect(p.left + p.arrow).toBe(Math.max(20, POPUP_MARGIN + 14));
	});
	it('is kept inside the window at the right', () => {
		const p = placePopup({ x: 1195, laneTop: 400, laneBottom: 440 }, size, viewport);
		expect(p.left + size.width).toBe(1200 - POPUP_MARGIN);
		expect(p.left + p.arrow).toBeLessThanOrEqual(1195);
		expect(p.arrow).toBeLessThanOrEqual(size.width - 14);
	});
	it('goes below the lane when there is no room above it, and does not cover the lane', () => {
		const p = placePopup({ x: 600, laneTop: 60, laneBottom: 100 }, size, viewport);
		expect(p.above).toBe(false);
		expect(p.top).toBe(100 + POPUP_GAP);
	});
	it('goes above when it just fits', () => {
		const laneTop = POPUP_MARGIN + size.height + POPUP_GAP;
		expect(placePopup({ x: 600, laneTop, laneBottom: laneTop + 40 }, size, viewport).above).toBe(true);
		expect(placePopup({ x: 600, laneTop: laneTop - 1, laneBottom: laneTop + 39 }, size, viewport).above).toBe(false);
	});
	it('fits a window narrower than the popup by keeping to the margin', () => {
		const p = placePopup({ x: 100, laneTop: 400, laneBottom: 440 }, size, { width: 200 });
		expect(p.left).toBe(POPUP_MARGIN);
	});
	it('is kept inside the window when it goes below the lane and does not fit there', () => {
		const p = placePopup({ x: 600, laneTop: 60, laneBottom: 700 }, size, { width: 1200, height: 740 });
		expect(p.above).toBe(false);
		expect(p.top + size.height).toBeLessThanOrEqual(740 - POPUP_MARGIN);
		expect(p.top).toBeGreaterThanOrEqual(POPUP_MARGIN);
	});
	it('does not move a popup that fits below', () => {
		const p = placePopup({ x: 600, laneTop: 60, laneBottom: 100 }, size, { width: 1200, height: 740 });
		expect(p.top).toBe(100 + POPUP_GAP);
	});
});

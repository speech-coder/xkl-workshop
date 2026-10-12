import { describe, it, expect } from 'vitest';
import { dragSample, nudgeSample, clampTo, SNAP_PX } from './bounds';
import type { TimelineState } from '../timeline/timeline';

const T: TimelineState = { sampleRate: 16000, totalSamples: 64000, viewStartSample: 1000, samplesPerPixel: 10 };
const room = { lo: 1500, hi: 3000 };

describe('dragSample', () => {
	it('is the sample under the pointer', () => {
		expect(dragSample(T, 100, null, room)).toBe(2000); // 1000 + 100 px * 10
		expect(dragSample(T, 123.4, null, room)).toBe(2234);
	});

	it('stays inside the room, one sample from each neighbour at most', () => {
		expect(dragSample(T, 0, null, room)).toBe(1500);
		expect(dragSample(T, 500, null, room)).toBe(3000);
		expect(dragSample(T, -50, null, room)).toBe(1500);
		expect(clampTo(1499, room)).toBe(1500);
		expect(clampTo(3001, room)).toBe(3000);
		expect(clampTo(2000, room)).toBe(2000);
	});

	it('snaps onto the cursor within a few pixels, and not beyond', () => {
		const cursor = 2000;
		expect(dragSample(T, 100 + SNAP_PX, cursor, room)).toBe(cursor); // 6 px away
		expect(dragSample(T, 100 - SNAP_PX, cursor, room)).toBe(cursor);
		expect(dragSample(T, 100 + SNAP_PX + 1, cursor, room)).toBe(2070);
	});

	it('the snap is in pixels, so it is as near at any zoom', () => {
		const zoomed = { ...T, samplesPerPixel: 1 };
		expect(dragSample(zoomed, 1000 + SNAP_PX, 2000, room)).toBe(2000); // 6 samples away is 6 px
		expect(dragSample(zoomed, 1000 + SNAP_PX + 2, 2000, room)).toBe(2008);
	});

	it('does not snap to a cursor outside the room', () => {
		expect(dragSample(T, 100, 3500, room)).toBe(2000);
		expect(dragSample(T, 250, 3200, room)).toBe(3000); // snapped to 3200, then held at the room's end
	});
});

describe('nudgeSample', () => {
	it('moves by milliseconds, as samples, in either direction', () => {
		expect(nudgeSample(2000, 1, 16000, room)).toBe(2016);
		expect(nudgeSample(2000, -1, 16000, room)).toBe(1984);
		expect(nudgeSample(2000, 10, 16000, room)).toBe(2160);
	});

	it('moves at least one sample whatever the rate', () => {
		expect(nudgeSample(2000, 1, 100, room)).toBe(2001); // 1 ms of 100 Hz is a tenth of a sample
		expect(nudgeSample(2000, -1, 100, room)).toBe(1999);
	});

	it('stops at the room', () => {
		expect(nudgeSample(1510, -10, 16000, room)).toBe(1500);
		expect(nudgeSample(2990, 10, 16000, room)).toBe(3000);
		expect(nudgeSample(3000, 1, 16000, room)).toBe(3000);
	});
});

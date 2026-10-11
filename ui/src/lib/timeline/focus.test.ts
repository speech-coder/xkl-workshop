import { describe, it, expect } from 'vitest';
import { zoomAroundPoint, zoomToInterval } from './focus';
import { createTimeline, visibleRange } from './timeline';

const RATE = 16000;
const TOTAL = RATE * 10; // ten seconds
const WIDTH = 800;
const whole = () => createTimeline(RATE, TOTAL, WIDTH);

describe('zoomToInterval', () => {
	it('shows the interval and half its length either side', () => {
		// a word of 400 ms at 3.0-3.4 s: the view is 2.8-3.6 s
		const v = zoomToInterval(whole(), 3.0 * RATE, 3.4 * RATE, WIDTH);
		const r = visibleRange(v, WIDTH);
		expect(r.from).toBe(Math.round(2.8 * RATE));
		expect(r.to).toBe(Math.round(3.6 * RATE));
	});

	it('is proportional: a phone of 60 ms shows 120 ms, a word of 400 ms shows 800 ms', () => {
		const phone = zoomToInterval(whole(), 5 * RATE, 5 * RATE + 0.06 * RATE, WIDTH);
		const word = zoomToInterval(whole(), 5 * RATE, 5 * RATE + 0.4 * RATE, WIDTH);
		expect(phone.samplesPerPixel * WIDTH).toBeCloseTo(0.12 * RATE, 0);
		expect(word.samplesPerPixel * WIDTH).toBeCloseTo(0.8 * RATE, 0);
	});

	it('puts the interval in the middle half of the lane', () => {
		const v = zoomToInterval(whole(), 4 * RATE, 4.4 * RATE, WIDTH);
		const left = (4 * RATE - v.viewStartSample) / v.samplesPerPixel;
		const right = (4.4 * RATE - v.viewStartSample) / v.samplesPerPixel;
		expect(left).toBeCloseTo(WIDTH * 0.25, 0);
		expect(right).toBeCloseTo(WIDTH * 0.75, 0);
	});

	it('moves in rather than showing empty space past the start or the end', () => {
		const start = zoomToInterval(whole(), 0, 0.4 * RATE, WIDTH);
		expect(start.viewStartSample).toBe(0);
		const end = zoomToInterval(whole(), TOTAL - 0.4 * RATE, TOTAL, WIDTH);
		expect(visibleRange(end, WIDTH).to).toBe(TOTAL);
		// the interval is still in view in both
		expect(visibleRange(start, WIDTH).to).toBeGreaterThan(0.4 * RATE);
		expect(visibleRange(end, WIDTH).from).toBeLessThan(TOTAL - 0.4 * RATE);
	});

	it('shows the whole recording for an interval as long as the recording (a sentence tier)', () => {
		const v = zoomToInterval(whole(), 0, TOTAL, WIDTH);
		expect(v.viewStartSample).toBe(0);
		expect(v.samplesPerPixel).toBeCloseTo(TOTAL / WIDTH, 6);
	});

	it('stops at the closest zoom the lanes allow, for a one-sample interval', () => {
		const v = zoomToInterval(whole(), 1000, 1001, WIDTH);
		expect(v.samplesPerPixel).toBeCloseTo(1 / 32, 6);
		expect(visibleRange(v, WIDTH).from).toBeLessThanOrEqual(1000);
	});

	it('does not change anything but the view', () => {
		const t = whole();
		const v = zoomToInterval(t, 3 * RATE, 3.4 * RATE, WIDTH);
		expect(v.sampleRate).toBe(t.sampleRate);
		expect(v.totalSamples).toBe(t.totalSamples);
	});

	it('takes another margin when asked', () => {
		const v = zoomToInterval(whole(), 3 * RATE, 3.4 * RATE, WIDTH, 0);
		expect(v.samplesPerPixel * WIDTH).toBeCloseTo(0.4 * RATE, 0);
	});
});

describe('zoomAroundPoint', () => {
	it('shows half a second either side of a landmark: one second in all', () => {
		const v = zoomAroundPoint(whole(), 5 * RATE, WIDTH);
		const r = visibleRange(v, WIDTH);
		expect(r.from).toBe(Math.round(4.5 * RATE));
		expect(r.to).toBe(Math.round(5.5 * RATE));
	});

	it('has the landmark in the middle of the lane', () => {
		const v = zoomAroundPoint(whole(), 5 * RATE, WIDTH);
		expect((5 * RATE - v.viewStartSample) / v.samplesPerPixel).toBeCloseTo(WIDTH / 2, 0);
	});

	it('moves in near the start and the end of the recording, still showing a second', () => {
		const a = zoomAroundPoint(whole(), 0.1 * RATE, WIDTH);
		expect(a.viewStartSample).toBe(0);
		expect(a.samplesPerPixel * WIDTH).toBeCloseTo(RATE, 0);
		const b = zoomAroundPoint(whole(), TOTAL - 0.1 * RATE, WIDTH);
		expect(visibleRange(b, WIDTH).to).toBe(TOTAL);
		expect(b.samplesPerPixel * WIDTH).toBeCloseTo(RATE, 0);
	});

	it('shows the whole recording when it is shorter than a second', () => {
		const short = createTimeline(RATE, 0.6 * RATE, WIDTH);
		const v = zoomAroundPoint(short, 0.3 * RATE, WIDTH);
		expect(v.viewStartSample).toBe(0);
		expect(v.samplesPerPixel).toBeCloseTo((0.6 * RATE) / WIDTH, 6);
	});

	it('takes another half-span when asked', () => {
		const v = zoomAroundPoint(whole(), 5 * RATE, WIDTH, 0.25);
		expect(v.samplesPerPixel * WIDTH).toBeCloseTo(0.5 * RATE, 0);
	});
});

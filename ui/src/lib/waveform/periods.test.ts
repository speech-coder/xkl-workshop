import { describe, expect, it } from 'vitest';
import type { TimelineState } from '../timeline/timeline';
import { periodMarks, plotLabel } from './periods';

// a 40 ms panel across 800 px at 16 kHz: 640 samples, 0.8 sample per px, 20 px per ms; the cursor is in the middle, as the detail panel centres it
const CURSOR = 8000;
const timeline = (cursorX: number, width = 800): TimelineState => ({ sampleRate: 16000, totalSamples: 160000, viewStartSample: CURSOR - cursorX * 0.8, samplesPerPixel: 0.8 * (800 / width) });
const at = (cursorX: number, width = 800) => ({ view: timeline(cursorX, width), cursorSample: CURSOR, width });
const area = at(400);
const f0 = { label: 'F0', freq_hz: 250, amp: null, hidden: false }; // 4 ms: 80 px
const f2 = { label: 'F2', freq_hz: 1000, amp: 40, hidden: false }; // 1 ms: 20 px
const f4 = { label: 'F4', freq_hz: 4000, amp: 30, hidden: false }; // 0.25 ms: 5 px, under the floor
const f3 = { label: 'F3', freq_hz: 3000, amp: 30, hidden: false }; // 0.333 ms: 6.67 px

describe('periodMarks: lines at the cursor plus or minus whole periods (design 21)', () => {
	it('puts a line every period either side of the cursor, and none on the cursor', () => {
		const [m] = periodMarks([f0], area);
		expect(m.dense).toBe(false);
		expect(m.xs).toEqual([80, 160, 240, 320, 480, 560, 640, 720]);
		expect(m.xs).not.toContain(400);
	});
	it('every line is inside the panel, and an uneven cursor still anchors at it', () => {
		const m = periodMarks([f0], at(130))[0];
		expect(m.xs.every((x) => x >= 0 && x <= 800)).toBe(true);
		expect(m.xs).toContain(50);
		expect(m.xs).toContain(210);
		expect(m.xs).not.toContain(130);
	});
	it('a cursor far outside the panel gives only the lines inside it, and quickly', () => {
		const m = periodMarks([f0], at(1e9))[0];
		expect(m.xs).toEqual([80, 160, 240, 320, 400, 480, 560, 640, 720]);
		expect(periodMarks([f0], at(-1e9 + 40))[0].xs.every((x) => x > 0 && x < 800)).toBe(true);
	});
	it('draws no lines below 6 px apart, and says how many there are instead', () => {
		const [m] = periodMarks([f4], area);
		expect(m.dense).toBe(true);
		expect(m.xs).toEqual([]);
		expect(m.periodMs).toBeCloseTo(0.25, 6);
		expect(m.text).toBe('F4 period 0.25 ms: 160 in view, too close to draw');
	});
	it('draws at 6 px and more', () => {
		expect(periodMarks([f3], area)[0].dense).toBe(false);
		expect(periodMarks([{ ...f3, freq_hz: 3333.3333 }], at(300, 600))[0].dense).toBe(true); // 4.5 px
	});
	it('says what it is: the period, from the cursor, and for a formant it is the same ruler', () => {
		expect(periodMarks([f0], area)[0].text).toBe('F0 period 4.00 ms from the cursor');
		expect(periodMarks([f2], area)[0].text).toBe('F2 period 1.00 ms from the cursor');
	});
	it('carries the shade (F2 the second), and leaves out a value with no period', () => {
		expect(periodMarks([f0, f2], area).map((m) => m.alt)).toEqual([false, true]);
		expect(periodMarks([{ ...f2, freq_hz: 0 }], area)).toEqual([]);
	});
	it('with no width, or no cursor, nothing', () => {
		expect(periodMarks([f0], { ...area, width: 0 })).toEqual([]);
		expect(periodMarks([f0], { ...area, cursorSample: null })).toEqual([]);
	});
	it('takes its scale from the panel\'s timeline: a wider span in the same width puts the lines closer', () => {
		// 80 ms in 800 px: 10 px per ms, so a 4 ms period is 40 px
		const wide: TimelineState = { ...timeline(400), samplesPerPixel: 1.6, viewStartSample: CURSOR - 400 * 1.6 };
		expect(periodMarks([f0], { view: wide, cursorSample: CURSOR, width: 800 })[0].xs.slice(0, 3)).toEqual([40, 80, 120]);
	});
	it('carries the inferred flag, which the panel draws dashed', () => {
		expect(periodMarks([{ ...f2, hidden: true }], area)[0].hidden).toBe(true);
		expect(periodMarks([f2], area)[0].hidden).toBe(false);
	});
});

describe('plotLabel: the accessible name of the panel says what the tags say', () => {
	it('is the name alone with no pins', () => {
		expect(plotLabel('detail', [])).toBe('detail plot');
	});
	it('adds each pin\'s period, from the cursor, and a dense one\'s count', () => {
		expect(plotLabel('detail', periodMarks([f0, f4], area))).toBe('detail plot. F0 period 4.00 ms from the cursor. F4 period 0.25 ms: 160 in view, too close to draw.');
	});
});

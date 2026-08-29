import { describe, it, expect } from 'vitest';
import { createTimeline, zoomAt, type TimelineState } from './timeline';
import { chooseTickMs, ticks, formatMs } from './ticks';

const RATE = 16000;
const TOTAL = RATE * 60;
const WIDTH = 1000;
// The overlap property is checked against the width the module itself says a
// label needs, not a number this test invents. OPTS is passed through so the
// test and the implementation cannot disagree about what "fits" means.
const OPTS = { unit: 'ms' as const, pxPerChar: 6.2, minGapPx: 18, minPxPerLabel: 40 };

function needPx(t: TimelineState, width: number): number {
	// Widest label that will actually be drawn, measured the same way.
	const got = ticks(t, width, OPTS);
	const chars = Math.max(0, ...got.map((x) => x.label.length));
	return Math.max(OPTS.minPxPerLabel, chars * OPTS.pxPerChar + OPTS.minGapPx);
}

function at(samplesPerPixel: number, viewStartSample = 0): TimelineState {
	return { sampleRate: RATE, totalSamples: TOTAL, viewStartSample, samplesPerPixel };
}

describe('labels never overlap', () => {
	it('holds across seven orders of magnitude of zoom', () => {
		// The property the whole module exists for. A fixed interval is wrong
		// at one end or the other: at 0.05 samples/px a 10 ms grid is 3200 px
		// apart, at 900 samples/px it is 0.18 px apart.
		for (const spp of [0.05, 0.5, 1, 5, 20, 100, 500, 900, 5000]) {
			const t = at(spp);
			const got = ticks(t, WIDTH, OPTS);
			for (let i = 1; i < got.length; i++) {
				const gap = got[i].x - got[i - 1].x;
				expect(gap).toBeGreaterThanOrEqual(needPx(t, WIDTH) - 1e-9);
			}
		}
	});

	it('holds while zooming continuously, not just at round steps', () => {
		// Zooming is a smooth gesture; a rule that only holds at the values a
		// test happened to pick is not a rule.
		let t = createTimeline(RATE, TOTAL, WIDTH);
		for (let i = 0; i < 40; i++) {
			t = zoomAt(t, WIDTH / 2, 1.35, WIDTH);
			const got = ticks(t, WIDTH, OPTS);
			for (let k = 1; k < got.length; k++) {
				expect(got[k].x - got[k - 1].x).toBeGreaterThanOrEqual(needPx(t, WIDTH) - 1e-9);
			}
		}
	});

	it('respects a wider label requirement', () => {
		const t = at(20);
		const wide = ticks(t, WIDTH, { ...OPTS, minPxPerLabel: 160 });
		for (let i = 1; i < wide.length; i++) {
			expect(wide[i].x - wide[i - 1].x).toBeGreaterThanOrEqual(160 - 1e-9);
		}
	});
});

describe('the grid is absolute', () => {
	it('a tick stays at the same time while scrolling', () => {
		// C9's rule applied to the axis: scrolling moves the viewport over the
		// ruler, it does not drag the ruler along.
		const a = ticks(at(20, 0), WIDTH, OPTS);
		const b = ticks(at(20, 3333), WIDTH, OPTS);
		const shared = b.filter((tick) => a.some((x) => x.sample === tick.sample));
		expect(shared.length).toBeGreaterThan(0);
		for (const tick of shared) {
			const other = a.find((x) => x.sample === tick.sample)!;
			expect(tick.ms).toBe(other.ms);
		}
	});

	it('ticks land on whole multiples of the interval', () => {
		const t = at(20, 12345);
		const stepMs = chooseTickMs(t, WIDTH, OPTS);
		for (const tick of ticks(t, WIDTH, OPTS)) {
			expect(Math.abs(tick.ms % stepMs)).toBeLessThan(1e-6);
		}
	});
});

describe('bounds', () => {
	it('never reports past the end of the signal', () => {
		const t = at(1, TOTAL - 100);
		for (const tick of ticks(t, WIDTH, OPTS)) {
			expect(tick.sample).toBeLessThanOrEqual(TOTAL);
		}
	});

	it('never reports before the viewport', () => {
		const t = at(20, 5000);
		for (const tick of ticks(t, WIDTH, OPTS)) {
			expect(tick.sample).toBeGreaterThanOrEqual(5000);
		}
	});

	it('returns nothing for a lane with no width', () => {
		expect(ticks(at(20), 0, OPTS)).toEqual([]);
	});
});

describe('chooseTickMs', () => {
	it('picks from a 1-2-5 sequence, not arbitrary numbers', () => {
		// 200 ms is a quantity a phonetician thinks in; 256 ms is not.
		const allowed = new Set([
			1, 2, 5, 10, 20, 50, 100, 200, 500, 1000, 2000, 5000, 10000, 20000,
			30000, 60000, 120000, 300000, 600000
		]);
		for (const spp of [0.05, 0.3, 1, 7, 60, 400, 3000]) {
			expect(allowed.has(chooseTickMs(at(spp), WIDTH, OPTS))).toBe(true);
		}
	});

	it('is monotonic in zoom: coarser zoom never gives a finer grid', () => {
		let previous = 0;
		for (const spp of [0.05, 0.5, 5, 50, 500, 5000]) {
			const ms = chooseTickMs(at(spp), WIDTH, OPTS);
			expect(ms).toBeGreaterThanOrEqual(previous);
			previous = ms;
		}
	});
});

describe('formatMs', () => {
	it('labels in milliseconds by default', () => {
		// The unit the analysis works in: the slice route takes a t_ms and the
		// golden Motif readings are quoted at 847.19 ms.
		expect(formatMs(0)).toBe('0 ms');
		expect(formatMs(250)).toBe('250 ms');
		expect(formatMs(1000)).toBe('1000 ms');
		expect(formatMs(2840)).toBe('2840 ms');
	});

	it('reads naturally at each scale when asked to adapt', () => {
		expect(formatMs(0, 'auto')).toBe('0 ms');
		expect(formatMs(250, 'auto')).toBe('250 ms');
		expect(formatMs(1000, 'auto')).toBe('1 s');
		expect(formatMs(1500, 'auto')).toBe('1.5 s');
		expect(formatMs(90_000, 'auto')).toBe('1:30');
	});

	it('rounds to whole milliseconds when asked, for the cursor readout', () => {
		// sample 29683 at 16 kHz is 1855.1875 ms; the readout wants 1855.
		expect(formatMs(1855.1875, 'ms', 0)).toBe('1855 ms');
		expect(formatMs(1855.6, 'ms', 0)).toBe('1856 ms');
		expect(formatMs(0.4, 'ms', 0)).toBe('0 ms');
		// and the default is unchanged, because a tick can fall anywhere
		expect(formatMs(1855.1875)).toBe('1855.188 ms');
	});

	it('drops trailing zeros so a 500 ms grid is not "0.500 s"', () => {
		expect(formatMs(500, 'auto')).toBe('500 ms');
		expect(formatMs(2000, 'auto')).toBe('2 s');
	});
});

describe('the label width actually drives the choice', () => {
	it('a long recording gets a coarser grid than a short one at the same zoom', () => {
		// Same samples/pixel, same lane width, but 90 minutes in the labels
		// read "5400000 ms" against "2000 ms" near the start. The wider label
		// must buy more room, or it overlaps its neighbour.
		const near: TimelineState = { sampleRate: RATE, totalSamples: RATE * 5400, viewStartSample: 0, samplesPerPixel: 20 };
		const far: TimelineState = { ...near, viewStartSample: RATE * 5300 };
		expect(chooseTickMs(far, WIDTH, OPTS)).toBeGreaterThanOrEqual(chooseTickMs(near, WIDTH, OPTS));
	});

	it('never lets a rendered label run into the next one', () => {
		// The end-to-end statement, in the units the lane draws in: label width
		// plus the demanded gap must fit in the space before the next tick.
		for (const start of [0, RATE * 60, RATE * 3000]) {
			for (const spp of [0.05, 1, 20, 300, 4000]) {
				const t: TimelineState = { sampleRate: RATE, totalSamples: RATE * 5400, viewStartSample: start, samplesPerPixel: spp };
				const got = ticks(t, WIDTH, OPTS);
				for (let i = 1; i < got.length; i++) {
					const drawn = got[i - 1].label.length * OPTS.pxPerChar;
					expect(got[i].x - got[i - 1].x).toBeGreaterThanOrEqual(drawn + OPTS.minGapPx - 1e-9);
				}
			}
		}
	});
});

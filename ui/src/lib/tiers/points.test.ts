import { describe, it, expect } from 'vitest';
import { createTimeline, type TimelineState } from '../timeline/timeline';
import { marks, nearest, at, type TierPoint } from './points';

const RATE = 10000;

/** A fixed-width font, so the thinning arithmetic is exact in the test. */
const mono = (text: string) => text.length * 6;

function whole(totalSamples: number, widthPx: number): TimelineState {
	return createTimeline(RATE, totalSamples, widthPx);
}

function pts(...spec: [number, string][]): TierPoint[] {
	return spec.map(([t_s, text]) => ({ t_s, text }));
}

describe('marks', () => {
	it('places every visible mark through the timeline', () => {
		// W6: no lane computes its own ratio. A point tier drifting from the
		// waveform puts a landmark where nobody placed it.
		const t = whole(10000, 1000); // 1 s across 1000 px
		const m = marks(pts([0, 'a'], [0.5, 'b'], [0.999, 'c']), t, 1000, mono);
		expect(m.map((x) => x.x)).toEqual([0, 500, 999]);
	});

	it('excludes a mark at the very end, which is past the last sample', () => {
		// visibleRange is half-open. A 1.0 s file at 10 kHz ends at sample
		// 9999, so a landmark at exactly 1.0 s is not in it.
		const t = whole(10000, 1000);
		expect(marks(pts([1.0, 'past']), t, 1000, mono)).toEqual([]);
	});

	it('draws a tick for every mark, labelled or not', () => {
		// The density IS information: 195 marks in four seconds is a fact
		// about the annotation, and a lane that dropped the crowded ones
		// would show a sparser corpus than the one on disk.
		const crowded = pts(
			[0.249, '<m_back>'],
			[0.25, '<m_low>'],
			[0.251, '<p_high>'],
			[0.252, '<m_dist>']
		);
		const t = whole(10000, 1000);
		const m = marks(crowded, t, 1000, mono);
		expect(m.length).toBe(4);
		expect(m.filter((x) => x.labelled).length).toBeLessThan(4);
	});

	it('keeps the first label of a cluster, not the last', () => {
		// So the label you can read belongs to the tick you are looking at.
		const t = whole(10000, 1000);
		const m = marks(pts([0.249, 'first'], [0.25, 'second']), t, 1000, mono);
		expect(m[0].labelled).toBe(true);
		expect(m[1].labelled).toBe(false);
	});

	it('labels marks that are far enough apart', () => {
		const t = whole(10000, 1000);
		const m = marks(pts([0.1, 'G'], [0.5, 'V'], [0.9, 'Nc']), t, 1000, mono);
		expect(m.every((x) => x.labelled)).toBe(true);
	});

	it('thins more as the view zooms out', () => {
		// The same annotation, two zooms: the number of readable labels falls
		// while the number of ticks does not.
		const points = Array.from({ length: 60 }, (_, i) => ({
			t_s: i * 0.05,
			text: `<m_${i}>`
		}));
		const near: TimelineState = {
			sampleRate: RATE,
			totalSamples: 30000,
			viewStartSample: 0,
			samplesPerPixel: 5
		};
		const far: TimelineState = { ...near, samplesPerPixel: 40 };
		// The FRACTION labelled, not the count: a wider view shows more marks
		// as well as thinning them, so the raw counts are not comparable.
		const labelledFraction = (t: TimelineState) => {
			const m = marks(points, t, 600, mono);
			return m.filter((x) => x.labelled).length / m.length;
		};
		expect(labelledFraction(far)).toBeLessThan(labelledFraction(near));
		expect(labelledFraction(near)).toBe(1);
	});

	it('never labels an empty mark', () => {
		// "Something happens here and it is not yet named" is a real
		// annotation - it earns a tick - but there is nothing to write.
		const t = whole(10000, 1000);
		const m = marks(pts([0.2, ''], [0.6, 'x']), t, 1000, mono);
		expect(m[0].labelled).toBe(false);
		expect(m[0].text).toBe('');
		expect(m[1].labelled).toBe(true);
	});

	it('an empty mark does not consume the space of a label', () => {
		// If it did, a tier of unnamed marks would silently suppress the
		// labels of the named ones beside them.
		const t = whole(10000, 1000);
		const m = marks(pts([0.2, ''], [0.205, 'G']), t, 1000, mono);
		expect(m[1].labelled).toBe(true);
	});

	it('shows only what is on screen', () => {
		// Scrolled to the tail, a mark from the head would land at negative x
		// and paint over the gutter.
		const t: TimelineState = {
			sampleRate: RATE,
			totalSamples: 10000,
			viewStartSample: 5000,
			samplesPerPixel: 5
		};
		const m = marks(pts([0.1, 'early'], [0.6, 'late']), t, 1000, mono);
		expect(m.map((x) => x.text)).toEqual(['late']);
		expect(m[0].x).toBeGreaterThanOrEqual(0);
	});

	it('draws nothing rather than throwing on an empty tier', () => {
		expect(marks([], whole(10000, 500), 500, mono)).toEqual([]);
		expect(marks(pts([0.1, 'a']), whole(10000, 500), 0, mono)).toEqual([]);
	});

	it('carries the sample, so a click can seek to the landmark itself', () => {
		const t = whole(10000, 1000);
		const m = marks(pts([0.25, 'G']), t, 1000, mono);
		expect(m[0].sample).toBe(2500);
	});
});

describe('at', () => {
	const t = whole(10000, 1000); // 10 samples per pixel

	it('names the landmark under the cursor', () => {
		expect(at(pts([0.25, 'G'], [0.6, 'V']), t, 2500)?.text).toBe('G');
	});

	it('says nothing rather than naming a distant one', () => {
		// A readout that always shows something is a readout nobody can
		// trust: at this zoom 0.6 s is 350 pixels away.
		expect(at(pts([0.6, 'V']), t, 2500)).toBeNull();
	});

	it('measures the tolerance in pixels, not in samples', () => {
		// Zoomed in, the same sample distance is further away on screen.
		const zoomed: TimelineState = { ...t, samplesPerPixel: 1 };
		// 10 samples: 1 px away at 10 samples/px, 10 px away at 1.
		expect(at(pts([0.251, 'G']), t, 2500)).not.toBeNull();
		expect(at(pts([0.251, 'G']), zoomed, 2500)).toBeNull();
	});

	it('is null for an empty tier', () => {
		expect(at([], t, 2500)).toBeNull();
		expect(nearest([], RATE, 2500)).toBeNull();
	});
});

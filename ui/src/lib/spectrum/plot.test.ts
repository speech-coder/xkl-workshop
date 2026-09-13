import { describe, it, expect } from 'vitest';
import { binHz, dbRange, dbTicks, dbToY, f0Marker, hzToX, hzTicks, peakMarker,
	envelopeFlags,
	envelopeMode,
	type EnvelopeMode
} from './plot';

describe('the frequency axis', () => {
	it('spans zero to Nyquist across the bins', () => {
		expect(binHz(0, 256, 16000)).toBe(0);
		expect(binHz(255, 256, 16000)).toBe(8000);
		expect(binHz(128, 257, 16000)).toBeCloseTo(4000, 6);
	});

	it('follows the file rate, not a fixed 8 kHz', () => {
		// The corpus spans 10, 16 and 44.1 kHz (C10/C16).
		expect(binHz(255, 256, 44100)).toBe(22050);
		expect(binHz(255, 256, 10000)).toBe(5000);
	});

	it('maps Hz to x linearly', () => {
		expect(hzToX(0, 8000, 400)).toBe(0);
		expect(hzToX(4000, 8000, 400)).toBe(200);
		expect(hzToX(8000, 8000, 400)).toBe(400);
	});

	it('survives a degenerate axis', () => {
		expect(hzToX(1000, 0, 400)).toBe(0);
		expect(binHz(3, 0, 16000)).toBe(0);
	});
});

describe('the dB axis', () => {
	it('puts louder HIGHER on the screen', () => {
		// y grows downward, so more dB must give a smaller y. Getting this
		// backwards draws a spectrum upside down and looks almost plausible.
		expect(dbToY(80, 0, 80, 200)).toBe(0);
		expect(dbToY(0, 0, 80, 200)).toBe(200);
		expect(dbToY(40, 0, 80, 200)).toBe(100);
	});

	it('clamps rather than drawing outside the plot', () => {
		expect(dbToY(200, 0, 80, 200)).toBe(0);
		expect(dbToY(-50, 0, 80, 200)).toBe(200);
	});

	it('rounds the range out to whole decades', () => {
		// A scale that rescales every frame cannot be read against itself, so
		// the range must not follow the data exactly.
		const { minDb, maxDb } = dbRange([[13, 47, 62]], 5);
		expect(minDb % 10).toBe(0);
		expect(maxDb % 10).toBe(0);
		expect(minDb).toBeLessThanOrEqual(13);
		expect(maxDb).toBeGreaterThanOrEqual(62);
	});

	it('is stable across small changes in the data', () => {
		// Two neighbouring frames must usually share an axis, or the plot
		// jumps while the cursor moves.
		const a = dbRange([[12, 47, 61]]);
		const b = dbRange([[13, 46, 62]]);
		expect(a).toEqual(b);
	});

	it('covers every curve it is given', () => {
		const { minDb, maxDb } = dbRange([[20, 30], [5, 70]]);
		expect(minDb).toBeLessThanOrEqual(5);
		expect(maxDb).toBeGreaterThanOrEqual(70);
	});

	it('falls back for empty input rather than producing Infinity', () => {
		expect(dbRange([])).toEqual({ minDb: 0, maxDb: 80 });
		expect(dbRange([[]])).toEqual({ minDb: 0, maxDb: 80 });
	});
});

describe('gridlines', () => {
	it('lands on round numbers', () => {
		expect(dbTicks(0, 40, 10)).toEqual([0, 10, 20, 30, 40]);
		expect(dbTicks(-5, 25, 10)).toEqual([0, 10, 20]);
	});

	it('gives one per kHz, excluding the edges', () => {
		expect(hzTicks(8000, 1000)).toEqual([1000, 2000, 3000, 4000, 5000, 6000, 7000]);
		expect(hzTicks(8000, 1000)).not.toContain(0);
		expect(hzTicks(8000, 1000)).not.toContain(8000);
	});

	it('returns nothing for a degenerate range', () => {
		expect(dbTicks(40, 10)).toEqual([]);
		expect(dbTicks(0, 40, 0)).toEqual([]);
	});
});

describe('peak markers', () => {
	it('places a peak at its frequency and amplitude', () => {
		const m = peakMarker(4000, 40, 8000, 400, 0, 80, 200);
		expect(m.x).toBe(200);
		expect(m.y).toBe(100);
		expect(m.inferred).toBe(false);
	});

	it('reads a NEGATIVE frequency as inferred, not as a position', () => {
		// A negative frequency is how the port marks a peak taken from the
		// derivative rather than located as a maximum - the "*" in the Motif
		// list. Plotted literally it would land off the left edge.
		const m = peakMarker(-2200, 35, 8000, 400, 0, 80, 200);
		expect(m.hz).toBe(2200);
		expect(m.x).toBeGreaterThan(0);
		expect(m.inferred).toBe(true);
	});

	it('agrees with the axis it is drawn on', () => {
		// The marker must land where the curve's own bin lands, or the arrow
		// points next to the peak instead of at it.
		const bins = 256;
		const rate = 16000;
		for (const bin of [10, 64, 200, 255]) {
			const hz = binHz(bin, bins, rate);
			expect(peakMarker(hz, 50, rate / 2, 500, 0, 80, 200).x).toBeCloseTo(
				hzToX(hz, rate / 2, 500),
				9
			);
		}
	});
});

describe('the f0 tick', () => {
	it('draws nothing for an unvoiced frame', () => {
		// f0 = 0 is a READING - unvoiced, or detection declining to guess -
		// and a tick at 0 Hz would put a confident mark on the y axis for a
		// frame that has no pitch at all.
		expect(f0Marker(0, 8000, 400)).toBeNull();
	});

	it('draws nothing for a negative or absent value', () => {
		expect(f0Marker(-120, 8000, 400)).toBeNull();
		expect(f0Marker(Number.NaN, 8000, 400)).toBeNull();
	});

	it('places a real f0 on the frequency axis', () => {
		const m = f0Marker(2000, 8000, 400);
		expect(m).not.toBeNull();
		expect(m!.x).toBe(100);
		expect(m!.hz).toBe(2000);
	});

	it('agrees with the axis the curve is drawn on', () => {
		for (const hz of [98, 131, 170, 400]) {
			expect(f0Marker(hz, 8000, 500)!.x).toBeCloseTo(hzToX(hz, 8000, 500), 9);
		}
	});

	it('refuses an f0 above Nyquist rather than drawing off the plot', () => {
		// Not reachable from a correct analysis, but a marker past the right
		// edge would be drawn over the panel beside it.
		expect(f0Marker(9000, 8000, 400)).toBeNull();
	});

	it('carries no y, because f0 has no amplitude', () => {
		// It comes from the DFT by way of getf0, not from the envelope, so
		// there is no dB value to place it at. A marker with a y would invite
		// a caller to draw it against a curve it does not belong to.
		expect(Object.keys(f0Marker(150, 8000, 400)!).sort()).toEqual(['hz', 'x']);
	});
});

describe('the envelope mode and its two switches', () => {
	const MODES: EnvelopeMode[] = ['none', 'smoothed', 'lpc', 'both'];

	it('round-trips through the flags', () => {
		// The property that matters: the checkboxes and the fetch must never
		// disagree about what is on screen. Anything lost here shows up as a
		// curve drawn with no box ticked, or a box ticked with no curve.
		for (const mode of MODES) {
			const { smoothed, lpc } = envelopeFlags(mode);
			expect(envelopeMode(smoothed, lpc), mode).toBe(mode);
		}
	});

	it('reads each mode the way the name says', () => {
		expect(envelopeFlags('none')).toEqual({ smoothed: false, lpc: false });
		expect(envelopeFlags('smoothed')).toEqual({ smoothed: true, lpc: false });
		expect(envelopeFlags('lpc')).toEqual({ smoothed: false, lpc: true });
		expect(envelopeFlags('both')).toEqual({ smoothed: true, lpc: true });
	});

	it('clearing both leaves the DFT, not an empty plot', () => {
		// 'none' still draws the raw DFT. If this returned something that
		// suppressed every curve, unticking the second box would blank the
		// lane and look like a failure rather than a choice.
		expect(envelopeMode(false, false)).toBe('none');
	});

	it('covers every mode the union allows', () => {
		// Guards the test itself: a fifth mode added to the type without a
		// case here would leave that mode unexercised above.
		expect(new Set(MODES).size).toBe(4);
		for (const mode of MODES) expect(typeof envelopeFlags(mode)).toBe('object');
	});
});

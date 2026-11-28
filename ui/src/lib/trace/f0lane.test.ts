import { describe, expect, it } from 'vitest';
import { f0Axis, clipToAxis } from './trace';
import { f0LaneFrom, F0_LANE_DEFAULTS, TRACE_HEIGHT } from './f0lane';

const AUTO = { range: 'auto', floorHz: 50, ceilingHz: 500 } as const;

describe('f0Axis', () => {
	it('fits the voiced values of the whole layer with a margin, never an unvoiced 0', () => {
		const a = f0Axis([0, 0, 100, 200, 0, 150], AUTO);
		expect(a.min).toBeCloseTo(90);
		expect(a.max).toBeCloseTo(210);
	});
	it('does not move with what is in view: it takes the values, not a window', () => {
		expect(f0Axis([100, 200], AUTO)).toEqual(f0Axis([100, 200, 0, 0], AUTO));
	});
	it('is limited to the floor and the ceiling in auto', () => {
		expect(f0Axis([20, 900], AUTO)).toEqual({ min: 50, max: 500 });
	});
	it('with nothing voiced still has a scale', () => {
		expect(f0Axis([0, 0], AUTO)).toEqual({ min: 50, max: 500 });
		expect(f0Axis([], AUTO)).toEqual({ min: 50, max: 500 });
	});
	it('a preset or a pair is the span chosen, and the floor and ceiling do not cut it', () => {
		expect(f0Axis([300], { ...AUTO, range: 'high' })).toEqual({ min: 100, max: 800 });
		expect(f0Axis([300], { ...AUTO, range: [60, 700] })).toEqual({ min: 60, max: 700 });
		expect(f0Axis([300], { ...AUTO, range: 'low' })).toEqual({ min: 50, max: 300 });
	});
	it('a lane whose values are flat is not a zero-height axis', () => {
		const a = f0Axis([120, 120], AUTO);
		expect(a.max).toBeGreaterThan(a.min);
	});
});

describe('clipToAxis', () => {
	it('puts a value beyond the axis on its edge and leaves the rest', () => {
		expect(clipToAxis(900, 100, 800)).toBe(800);
		expect(clipToAxis(10, 100, 800)).toBe(100);
		expect(clipToAxis(300, 100, 800)).toBe(300);
	});
});

describe('f0Axis beyond the floor and ceiling', () => {
	it('is the whole window, not a sliver, when every voiced value is above the ceiling or below the floor', () => {
		expect(f0Axis([600, 650, 700], AUTO)).toEqual({ min: 50, max: 500 });
		expect(f0Axis([20, 30, 40], AUTO)).toEqual({ min: 50, max: 500 });
	});
	it('is the whole window when only a sliver of the data is inside it', () => {
		expect(f0Axis([499, 700], AUTO)).toEqual({ min: 50, max: 500 });
	});
});

describe('f0LaneFrom', () => {
	it('does not break on a range it does not know, or a pair that is not a span', () => {
		const base = { height_factor: 2, max_height_factor: 4, floor_hz: 50, ceiling_hz: 500 };
		expect(f0LaneFrom({ ...base, range: 'wide' as never }).axis.range).toBe('auto');
		expect(f0LaneFrom({ ...base, range: [400, 100] }).axis.range).toBe('auto');
		expect(f0LaneFrom({ ...base, range: [100, 400] }).axis.range).toEqual([100, 400]);
	});
	it('is twice the trace height by default, and the defaults when the server says nothing', () => {
		expect(F0_LANE_DEFAULTS.height).toBe(TRACE_HEIGHT * 2);
		expect(f0LaneFrom(undefined)).toBe(F0_LANE_DEFAULTS);
	});
	it('takes the factor and the axis from the settings', () => {
		const l = f0LaneFrom({ height_factor: 3, max_height_factor: 4, range: [60, 400], floor_hz: 50, ceiling_hz: 500 });
		expect(l.height).toBe(TRACE_HEIGHT * 3);
		expect(l.axis.range).toEqual([60, 400]);
	});
	it('never draws a lane smaller than the energy one or taller than the maximum', () => {
		const base = { max_height_factor: 4, range: 'auto', floor_hz: 50, ceiling_hz: 500 } as const;
		expect(f0LaneFrom({ ...base, height_factor: 0 }).height).toBe(TRACE_HEIGHT);
		expect(f0LaneFrom({ ...base, height_factor: 9 }).height).toBe(TRACE_HEIGHT * 4);
	});
});

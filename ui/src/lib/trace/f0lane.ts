import { F0_DEFAULTS, type F0AxisSettings } from './trace';

/** A range this page knows: a name, or two finite numbers, the first below the second. A newer server's name is not one. */
function validAxis(r: unknown): r is F0AxisSettings['range'] {
	if (typeof r === 'string') return ['auto', 'low', 'mid', 'high'].includes(r);
	return Array.isArray(r) && r.length === 2 && r.every(Number.isFinite) && r[0] < r[1];
}

/** The energy lane's height, which the F0 lane's `height_factor` multiplies (design 19, §2). */
export const TRACE_HEIGHT = 38;

/** How tall the F0 lane is, in pixels, and what its y axis spans. */
export interface F0Lane {
	height: number;
	axis: F0AxisSettings;
}

export const F0_LANE_DEFAULTS: F0Lane = { height: TRACE_HEIGHT * 2, axis: F0_DEFAULTS };

/** The settings file's `ui.annotation.f0` as the page uses it; absent (an older server) is the defaults. */
export function f0LaneFrom(
	f0:
		| { height_factor: number; max_height_factor: number; range: F0AxisSettings['range']; floor_hz: number; ceiling_hz: number }
		| undefined
): F0Lane {
	if (!f0) return F0_LANE_DEFAULTS;
	// The server has already refused a file outside 1 to max; this only keeps a bad value from drawing a lane of no height.
	const axis = validAxis(f0.range) ? f0.range : F0_DEFAULTS.range;
	const factor = Math.min(Math.max(f0.height_factor, 1), Math.max(f0.max_height_factor, 1));
	return {
		height: Math.round(TRACE_HEIGHT * factor),
		axis: { range: axis, floorHz: f0.floor_hz, ceilingHz: f0.ceiling_hz }
	};
}

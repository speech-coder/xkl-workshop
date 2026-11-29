/**
 * The length of an interval as the hover label writes it (design 19, §3.1).
 *
 * Measured in samples (W7) and only then rounded, once, to the nearest whole millisecond; the seconds are written from
 * that, to two decimals, so the two units never disagree about a length. `auto` is milliseconds up to the last one below
 * a second and seconds from there: a length that rounds to 1000 ms is written in seconds ("1.00 s"), so there is no
 * "1000 ms" next to "1.00 s". `ms` and `s` fix the unit (`s` is for people who want seconds; a few milliseconds are
 * then "0.00 s"). A length of nothing or less is not written: it is no duration to read.
 */
export type DurationUnit = 'auto' | 'ms' | 's';

export function formatDuration(samples: number, sampleRate: number, unit: DurationUnit = 'auto'): string {
	if (!(sampleRate > 0) || !Number.isFinite(samples) || samples <= 0) return '';
	const ms = Math.round((samples / sampleRate) * 1000);
	if (unit === 'ms' || (unit === 'auto' && ms < 1000)) return `${ms} ms`;
	return `${(Math.round(ms / 10) / 100).toFixed(2)} s`;
}

/** The unit the settings reply names; anything else (an older server, a newer unit) is `auto`. */
export function durationUnitFrom(unit: string | undefined): DurationUnit {
	return unit === 'ms' || unit === 's' ? unit : 'auto';
}

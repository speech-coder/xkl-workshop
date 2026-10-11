/**
 * A time as a person types it into the "Go to time" dialog, in milliseconds, or null if it is not one.
 *
 * A bare number is SECONDS: `10.500` is 10 seconds and 500 milliseconds, three decimals being
 * milliseconds. A unit after it says otherwise: `10500 ms`, or `10.5 s`, with or without a space.
 * (It used to be milliseconds with no unit; a bare `32400` that meant 32.4 s now means 9 hours, and the
 * dialog says so by refusing it as past the end.)
 *
 * `10.5` and `10,5` mean the same: a comma is the decimal separator in Italian, and for the speakers of
 * the corpora this is for. Nothing else is guessed at: `1,234.5` could be a thousands separator or a
 * typo, so it is refused, and so are the things `Number()` would take without being asked (`0x10`,
 * `Infinity`, an empty string, which is 0).
 */
export function parseTimeMs(text: string): number | null {
	const m = /^([+-]?(?:\d+(?:[.,]\d*)?|[.,]\d+)(?:e[+-]?\d+)?)\s*(ms|s)?$/i.exec(text.trim());
	if (!m) return null;
	const number = m[1];
	if (number.includes(',') && number.includes('.')) return null;
	const n = Number(number.replace(',', '.'));
	if (!Number.isFinite(n)) return null;
	// Rounded to a millionth of a millisecond, so 1.1 s is 1100 ms and not 1100.0000000000002.
	const ms = (m[2] ?? 's').toLowerCase() === 'ms' ? n : n * 1000;
	return Math.round(ms * 1e6) / 1e6;
}

/** A length of time in the unit the dialog speaks, three decimals: 2924.8125 -> "2.925 s". */
export function formatSeconds(ms: number): string {
	return `${(ms / 1000).toFixed(3)} s`;
}

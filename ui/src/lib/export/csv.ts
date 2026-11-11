/**
 * Export of what the views show, as one CSV table (design 15, step WX1).
 *
 * One table for every view, in a schema that does not depend on which tracks were on: a row is something at an instant of a recording
 * (a frame of a contour, the formants at the cursor, a boundary or a landmark), and a column it does not have is empty. Rows are ordered by
 * the recording and then by time, so two views of one recording come out interleaved in time, told apart by `view`.
 *
 * Pure: it is given plain data (see `ExportView`) and returns text, so it is tested without a page.
 */

/** A contour (energy, F0) as the service returns it: the sample of each frame and its value. */
export interface ExportLayer {
	t0: number[];
	values: number[];
}

/** What one view contributes: its recording, the span it shows, and the tracks that are shown (a track that is not is null or empty). */
export interface ExportView {
	/** The recording's name in the corpus. */
	recording: string;
	/** The view's number on the page, from 1. */
	view: number;
	sampleRate: number;
	/** The span in view, in samples (from inclusive, to inclusive). */
	from: number;
	to: number;
	energy: ExportLayer | null;
	f0: ExportLayer | null;
	/** The formants at the cursor (Hz, F1 first), when the cursor is in view and the formants are shown. */
	formants: { sample: number; hz: number[] } | null;
	/** The annotation that is on show, by file name; its lanes. */
	annotation: string;
	intervalLanes: { name: string; intervals: { start_sample: number; end_sample: number; label: string }[] }[];
	pointLanes: { name: string; points: { t_s: number; text: string }[] }[];
}

export const COLUMNS = [
	'recording',
	'view',
	'time_ms',
	'f0_hz',
	'energy_db',
	'f1_hz',
	'f2_hz',
	'f3_hz',
	'f4_hz',
	'boundary_type',
	'tier',
	'boundary_label',
	'annotation'
] as const;

export type Column = (typeof COLUMNS)[number];
export type Row = Record<Column, string | number | null>;

/** The most formants the table has columns for. */
export const MAX_FORMANTS = 4;

/** What kind of instant a boundary row is. */
export type BoundaryType = 'interval_start' | 'interval_end' | 'landmark';

const blank = (recording: string, view: number, annotation: string): Row => ({
	recording,
	view,
	time_ms: null,
	f0_hz: null,
	energy_db: null,
	f1_hz: null,
	f2_hz: null,
	f3_hz: null,
	f4_hz: null,
	boundary_type: null,
	tier: null,
	boundary_label: null,
	annotation
});

/** Milliseconds from a sample count, to the microsecond (a sample at 44.1 kHz is 22.7 µs, so three decimals is not a rounding of the sample). */
export const toMs = (sample: number, rate: number): number => Math.round((sample * 1_000_000) / rate) / 1000;

interface Keyed {
	/** Where it sorts among rows at one instant: contours, then the formants, then boundaries. */
	order: number;
	sample: number;
	row: Row;
}

/** The rows of one view, unsorted. Contour frames at one sample share a row (F0 and energy frames that coincide). */
function rowsOf(v: ExportView): Keyed[] {
	const out: Keyed[] = [];
	const rate = v.sampleRate;
	const at = (sample: number, order: number, set: (r: Row) => void) => {
		const row = blank(v.recording, v.view, v.annotation);
		row.time_ms = toMs(sample, rate);
		set(row);
		out.push({ order, sample, row });
	};

	// Contours: a frame is in the table when its instant is in view. Zero is a reading (unvoiced), never a gap; NaN is.
	const frames = new Map<number, Row>(); // a lookup built and dropped here
	const addLayer = (layer: ExportLayer | null, col: 'f0_hz' | 'energy_db') => {
		if (!layer) return;
		for (let i = 0; i < layer.t0.length; i++) {
			const s = layer.t0[i];
			const x = layer.values[i];
			if (s < v.from || s > v.to || !Number.isFinite(x)) continue;
			let row = frames.get(s);
			if (!row) {
				row = blank(v.recording, v.view, v.annotation);
				row.time_ms = toMs(s, rate);
				frames.set(s, row);
				out.push({ order: 0, sample: s, row });
			}
			row[col] = x;
		}
	};
	addLayer(v.f0, 'f0_hz');
	addLayer(v.energy, 'energy_db');

	if (v.formants && v.formants.sample >= v.from && v.formants.sample <= v.to) {
		at(v.formants.sample, 1, (r) => {
			v.formants!.hz.slice(0, MAX_FORMANTS).forEach((hz, i) => {
				r[`f${i + 1}_hz` as Column] = hz;
			});
		});
	}

	const boundary = (sample: number, type: BoundaryType, tier: string, label: string) =>
		at(sample, 2, (r) => {
			r.boundary_type = type;
			r.tier = tier;
			r.boundary_label = label;
		});
	for (const lane of v.intervalLanes) {
		for (const iv of lane.intervals) {
			if (iv.start_sample >= v.from && iv.start_sample <= v.to) boundary(iv.start_sample, 'interval_start', lane.name, iv.label);
			if (iv.end_sample >= v.from && iv.end_sample <= v.to) boundary(iv.end_sample, 'interval_end', lane.name, iv.label);
		}
	}
	for (const lane of v.pointLanes) {
		for (const p of lane.points) {
			const sample = Math.round(p.t_s * rate);
			if (sample >= v.from && sample <= v.to) boundary(sample, 'landmark', lane.name, p.text);
		}
	}
	return out;
}

/**
 * The table: every view's rows, ordered by the recording, then time ascending, then view, then contours before the formants before
 * boundaries, then as they were found (so the order is the same every time).
 */
export function exportRows(views: ExportView[]): Row[] {
	const all: (Keyed & { n: number })[] = [];
	for (const v of views) for (const k of rowsOf(v)) all.push({ ...k, n: all.length });
	all.sort((a, b) => {
		const ua = a.row.recording as string;
		const ub = b.row.recording as string;
		if (ua !== ub) return ua < ub ? -1 : 1;
		if (a.row.time_ms !== b.row.time_ms) return (a.row.time_ms as number) - (b.row.time_ms as number);
		const va = a.row.view as number;
		const vb = b.row.view as number;
		if (va !== vb) return va - vb;
		return a.order - b.order || a.n - b.n;
	});
	return all.map((k) => k.row);
}

/**
 * One field of the file. A string is always in double quotes (the quote inside it doubled, RFC 4180), so that a label that looks like a
 * number or holds a comma is still a string and an empty label (`""`) is not mistaken for a missing value (nothing between the commas); a
 * number is written as it is. A label that a spreadsheet would read as a formula (it starts with =, + or @, or a tab or return) gets a
 * leading apostrophe, so that opening the file in one runs nothing; every other label is written as it is.
 */
export function field(x: string | number | null): string {
	if (x === null) return '';
	if (typeof x === 'number') return String(x);
	const s = /^[=+@\t\r]/.test(x) ? "'" + x : x;
	return '"' + s.replaceAll('"', '""') + '"';
}

/** The file: a byte order mark (so that a spreadsheet reads the IPA as UTF-8), the header, a line per row, CRLF throughout. */
export function toCsv(rows: Row[]): string {
	const lines = [COLUMNS.join(','), ...rows.map((r) => COLUMNS.map((c) => field(r[c])).join(','))];
	return '﻿' + lines.join('\r\n') + '\r\n';
}

export const CSV_MIME = 'text/csv;charset=utf-8';

/** The file's name: the application and the moment, local time, so that two exports do not overwrite each other. */
export function csvName(now: Date): string {
	const p = (n: number, w = 2) => String(n).padStart(w, '0');
	return `mxklab-view-${now.getFullYear()}${p(now.getMonth() + 1)}${p(now.getDate())}-${p(now.getHours())}${p(now.getMinutes())}${p(now.getSeconds())}.csv`;
}

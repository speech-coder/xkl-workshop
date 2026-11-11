import { describe, expect, it } from 'vitest';
import { COLUMNS, csvName, exportRows, field, toCsv, toMs, type ExportView } from './csv';

const view = (over: Partial<ExportView> = {}): ExportView => ({
	recording: 'a',
	view: 1,
	sampleRate: 1000,
	from: 0,
	to: 1000,
	energy: null,
	f0: null,
	formants: null,
	annotation: 'a.T.annot.json',
	intervalLanes: [],
	pointLanes: [],
	...over
});

describe('rows', () => {
	it('puts a contour frame in the table when its instant is in view, and nothing outside it', () => {
		const rows = exportRows([view({ from: 100, to: 300, f0: { t0: [50, 100, 200, 300, 350], values: [1, 2, 3, 4, 5] } })]);
		expect(rows.map((r) => [r.time_ms, r.f0_hz])).toEqual([
			[100, 2],
			[200, 3],
			[300, 4]
		]);
	});
	it('shares a row between F0 and energy frames at the same sample, and keeps others apart', () => {
		const rows = exportRows([view({ f0: { t0: [10, 20], values: [100, 110] }, energy: { t0: [10, 25], values: [-30, -31] } })]);
		expect(rows.map((r) => [r.time_ms, r.f0_hz, r.energy_db])).toEqual([
			[10, 100, -30],
			[20, 110, null],
			[25, null, -31]
		]);
	});
	it('keeps zero (unvoiced) as a reading and drops what is not a number', () => {
		const rows = exportRows([view({ f0: { t0: [1, 2, 3], values: [0, NaN, 120] } })]);
		expect(rows.map((r) => r.f0_hz)).toEqual([0, 120]);
	});
	it('puts the formants at the cursor on a row of their own, F1 first, at most four', () => {
		const [r] = exportRows([view({ formants: { sample: 400, hz: [700, 1200, 2500, 3500, 4500] } })]);
		expect([r.time_ms, r.f1_hz, r.f2_hz, r.f3_hz, r.f4_hz, r.boundary_type]).toEqual([400, 700, 1200, 2500, 3500, null]);
	});
	it('leaves out the formants when the cursor is outside the view', () => {
		expect(exportRows([view({ from: 0, to: 100, formants: { sample: 400, hz: [700] } })])).toEqual([]);
	});
	it('writes both ends of an interval, and a landmark, with their lane and label', () => {
		const rows = exportRows([
			view({
				intervalLanes: [{ name: 'words', intervals: [{ start_sample: 100, end_sample: 300, label: 'il' }] }],
				pointLanes: [{ name: 'LM', points: [{ t_s: 0.2, text: 'V' }] }]
			})
		]);
		expect(rows.map((r) => [r.time_ms, r.boundary_type, r.tier, r.boundary_label])).toEqual([
			[100, 'interval_start', 'words', 'il'],
			[200, 'landmark', 'LM', 'V'],
			[300, 'interval_end', 'words', 'il']
		]);
	});
	it('leaves out a boundary that is outside the view, keeping the end of one that begins before it', () => {
		const rows = exportRows([view({ from: 150, to: 400, intervalLanes: [{ name: 'w', intervals: [{ start_sample: 100, end_sample: 300, label: 'x' }] }] })]);
		expect(rows.map((r) => r.boundary_type)).toEqual(['interval_end']);
	});
});

describe('order', () => {
	it('is by the recording, then time ascending, whatever order the views came in', () => {
		const a = view({ recording: 'b', f0: { t0: [30, 10], values: [3, 1] } });
		const b = view({ recording: 'a', f0: { t0: [20], values: [2] } });
		expect(exportRows([a, b]).map((r) => [r.recording, r.time_ms])).toEqual([
			['a', 20],
			['b', 10],
			['b', 30]
		]);
	});
	it('interleaves two views of one recording in time, then by view, and at one instant the contour comes before the boundary', () => {
		const a = view({ view: 1, f0: { t0: [10, 30], values: [1, 3] }, intervalLanes: [{ name: 'w', intervals: [{ start_sample: 10, end_sample: 40, label: 'x' }] }] });
		const b = view({ view: 2, f0: { t0: [20, 30], values: [2, 3] } });
		expect(exportRows([a, b]).map((r) => [r.time_ms, r.view, r.boundary_type])).toEqual([
			[10, 1, null],
			[10, 1, 'interval_start'],
			[20, 2, null],
			[30, 1, null],
			[30, 2, null],
			[40, 1, 'interval_end']
		]);
	});
	it('is the same every time', () => {
		const vs = [view({ f0: { t0: [1, 2], values: [1, 2] } }), view({ view: 2, f0: { t0: [1, 2], values: [1, 2] } })];
		expect(exportRows(vs)).toEqual(exportRows([...vs]));
	});
});

describe('the file', () => {
	it('has a byte order mark, the header, then a line per row, with CRLF', () => {
		const text = toCsv(exportRows([view({ f0: { t0: [10], values: [100] } })]));
		expect(text.startsWith('﻿' + COLUMNS.join(',') + '\r\n')).toBe(true);
		expect(text.split('\r\n')).toHaveLength(3);
		expect(text.endsWith('\r\n')).toBe(true);
	});
	it('puts every string in double quotes, doubles a quote inside it, and keeps a line break in it', () => {
		expect(field('plain')).toBe('"plain"');
		expect(field('a,b')).toBe('"a,b"');
		expect(field('say "hi"')).toBe('"say ""hi"""');
		expect(field('a\nb')).toBe('"a\nb"');
	});
	it('writes a label that looks like a number as a string, and an empty label apart from a missing value', () => {
		expect(field('12')).toBe('"12"');
		expect(field('')).toBe('""');
		expect(field(null)).toBe('');
	});
	it('writes a number as it is, without quotes', () => {
		expect(field(0)).toBe('0');
		expect(field(-31.25)).toBe('-31.25');
	});
	it('keeps IPA as it is', () => {
		expect(field('tʰɪŋ')).toBe('"tʰɪŋ"');
	});
	it('keeps a label from being read as a formula, and no other', () => {
		expect(field('=SUM(A1)')).toBe('"\'=SUM(A1)"');
		expect(field('+1')).toBe('"\'+1"');
		expect(field('@x')).toBe('"\'@x"');
		expect(field('-')).toBe('"-"');
		expect(field('a=b')).toBe('"a=b"');
	});
	it('quotes the strings of a row and not its numbers', () => {
		const text = toCsv(exportRows([view({ intervalLanes: [{ name: 'words', intervals: [{ start_sample: 100, end_sample: 300, label: 'il' }] }] })]));
		expect(text.split('\r\n')[1]).toBe('"a",1,100,,,,,,,"interval_start","words","il","a.T.annot.json"');
	});
	it('counts a time to the microsecond', () => {
		expect(toMs(1, 44100)).toBe(0.023);
		expect(toMs(44100, 44100)).toBe(1000);
	});
	it('names the file for the moment, so that two exports differ', () => {
		expect(csvName(new Date(2026, 10, 30, 9, 5, 7))).toBe('mxklab-view-20261130-090507.csv');
	});
});

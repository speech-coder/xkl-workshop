import { describe, expect, it } from 'vitest';
import { columnsFromText, columnsToText, DEFAULT_NAME, FORMAT, fromWire, toWire, type CardState } from './snapshot';
import { MAX_CARDS } from '../view/cards';

const card = (over: Partial<CardState> = {}): CardState => ({ recording: 'a.wav', level: null, cursor: null, viewStart: 0, samplesPerPixel: 0, tracks: ['spectrogram'], ...over });

describe('toWire', () => {
	it('writes what the server keeps, leaving out a level and a cursor there are none of', () => {
		const w = toWire('W', 'auto', 0, [card(), card({ recording: 'sub/b.wav', level: 'b.x.annot.json', cursor: 4800.4, viewStart: 100.2, samplesPerPixel: 2.5 })]) as { cards: Record<string, unknown>[] };
		expect(w.cards[0]).toEqual({ recording: 'a.wav', view_start: 0, samples_per_pixel: 0, tracks: ['spectrogram'] });
		expect(w.cards[1]).toEqual({ recording: 'sub/b.wav', level: 'b.x.annot.json', cursor: 4800, view_start: 100, samples_per_pixel: 2.5, tracks: ['spectrogram'] });
	});
	it('keeps a view with no recording, keeps the active view in range, and stops at the most views a page has', () => {
		const w = toWire('W', 2, 9, [card({ recording: null })]) as { active: number; columns: string; cards: { recording: string }[] };
		expect(w.cards[0].recording).toBe('');
		expect(w.active).toBe(0);
		expect(w.columns).toBe('2');
		expect((toWire('W', 'auto', 0, Array.from({ length: MAX_CARDS + 3 }, () => card())) as { cards: unknown[] }).cards).toHaveLength(MAX_CARDS);
		expect((toWire('W', 'auto', 3, []) as { active: number }).active).toBe(0);
	});
	it('never writes a zoom that is not a number', () => {
		const w = toWire('W', 'auto', 0, [card({ samplesPerPixel: NaN })]) as { cards: { samples_per_pixel: number }[] };
		expect(w.cards[0].samples_per_pixel).toBe(0);
	});
});

describe('fromWire', () => {
	it('reads back what toWire wrote', () => {
		const cards = [card(), card({ recording: 'b.wav', level: 'b.annot.json', cursor: 10, viewStart: 5, samplesPerPixel: 3, tracks: [] })];
		const back = fromWire(toWire('Mine', 3, 1, cards))!;
		expect(back).toEqual({ format: FORMAT, name: 'Mine', columns: '3', active: 1, cards });
	});
	it('is null for anything that is not a workspace of this format', () => {
		for (const x of [null, 'x', 3, [], {}, { format: 'other/1', cards: [] }, { format: FORMAT }, { format: FORMAT, cards: 'no' }]) expect(fromWire(x)).toBeNull();
	});
	it('drops a view it does not understand and keeps the rest, with a number that is not one as the default', () => {
		const s = fromWire({ format: FORMAT, name: '', columns: 7, active: 5, cards: [{ recording: 4 }, null, { recording: 'a.wav', cursor: 'x', view_start: -3, samples_per_pixel: null, tracks: ['f0', 3] }] })!;
		expect(s.cards).toHaveLength(1);
		expect(s.cards[0]).toEqual({ recording: 'a.wav', level: null, cursor: null, viewStart: 0, samplesPerPixel: 0, tracks: ['f0'] });
		expect(s.name).toBe(DEFAULT_NAME);
		expect(s.columns).toBe('auto');
		expect(s.active).toBe(0);
	});
	it('does not read more views than a page has', () => {
		const many = Array.from({ length: MAX_CARDS + 4 }, () => ({ recording: 'a.wav' }));
		expect(fromWire({ format: FORMAT, name: 'W', columns: 'auto', active: 0, cards: many })!.cards).toHaveLength(MAX_CARDS);
	});
});

describe('columns', () => {
	it('go to text and back', () => {
		for (const c of ['auto', 1, 2, 3, 4] as const) expect(columnsFromText(columnsToText(c))).toBe(c);
		expect(columnsFromText('9')).toBe('auto');
	});
});

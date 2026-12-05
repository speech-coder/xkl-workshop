import { describe, expect, it } from 'vitest';
import { propertiesChange, propertiesProblem, resolveTimes, sampleOf, type Subject } from './properties';

const RATE = 16000;
// an interval of 1 s to 2 s in a lane; its begin may go 1 sample after the one before it began (0.5 s), its end up to 1 sample before the next ends (3 s)
const iv: Subject = { kind: 'interval', lane: 'words', label: 'she', begin: 16000, end: 32000, beginRoom: { lo: 8001, hi: 31999 }, endRoom: { lo: 16001, hi: 47999 }, sampleRate: RATE };
const pt: Subject = { kind: 'point', lane: 'LM', label: 'b', begin: 16000, end: null, beginRoom: { lo: 8001, hi: 24000 }, endRoom: null, sampleRate: RATE };
const same = { label: 'she', beginMs: 1000, endMs: 2000 };

describe('what is wrong with the properties typed', () => {
	it('nothing, when they are as they were', () => {
		expect(propertiesProblem(iv, same)).toBeNull();
		expect(propertiesProblem(pt, { label: 'b', beginMs: 1000, endMs: 0 })).toBeNull();
	});
	it('accepts a time within the room, at either end of it', () => {
		expect(propertiesProblem(iv, { ...same, beginMs: 500.0625 })).toBeNull(); // 8001 samples
		expect(propertiesProblem(iv, { ...same, endMs: 2999.9375 })).toBeNull(); // 47999
		expect(propertiesProblem(pt, { label: 'b', beginMs: 1500, endMs: 0 })).toBeNull();
	});
	it('refuses a time outside the room, with the room', () => {
		expect(propertiesProblem(iv, { ...same, beginMs: 500 })).toBe('Begin must be between 500.06 and 1999.94 ms.');
		expect(propertiesProblem(iv, { ...same, endMs: 3000 })).toBe('End must be between 1000.06 and 2999.94 ms.');
		expect(propertiesProblem(pt, { label: 'b', beginMs: 2000, endMs: 0 })).toBe('Time must be between 500.06 and 1500 ms.');
	});
	it('refuses a time that is not one', () => {
		expect(propertiesProblem(iv, { ...same, beginMs: NaN })).toBe('Begin is not a time.');
		expect(propertiesProblem(iv, { ...same, endMs: NaN })).toBe('End is not a time.');
	});
	it('refuses a move of an edge that cannot move, but not the same time typed again', () => {
		const first = { ...iv, begin: 0, beginRoom: null };
		expect(propertiesProblem(first, { label: 'she', beginMs: 0, endMs: 2000 })).toBeNull();
		expect(propertiesProblem(first, { label: 'she', beginMs: 10, endMs: 2000 })).toBe('Begin cannot be moved here.');
		const last = { ...iv, endRoom: null };
		expect(propertiesProblem(last, { ...same, endMs: 2100 })).toBe('End cannot be moved here.');
	});
	it('refuses an end that is not after the begin, though each is in its own room', () => {
		const wide = { ...iv, beginRoom: { lo: 1, hi: 47999 }, endRoom: { lo: 1, hi: 47999 } };
		expect(propertiesProblem(wide, { ...same, beginMs: 2500, endMs: 2000 })).toBe('The end must come after the start.');
		expect(propertiesProblem(wide, { ...same, beginMs: 2000, endMs: 2000 })).toBe('The end must come after the start.');
		expect(propertiesProblem(wide, { ...same, beginMs: 1999.9375, endMs: 2000 })).toBeNull();
	});
	it('refuses a label that is not one, and allows an empty one for an interval (a stretch with no label) but not for a landmark', () => {
		expect(propertiesProblem(iv, { ...same, label: 'a\nb' })).not.toBeNull();
		expect(propertiesProblem(iv, { ...same, label: '' })).toBeNull();
		expect(propertiesProblem(pt, { label: '', beginMs: 1000, endMs: 0 })).not.toBeNull();
	});
});

describe('what the properties change', () => {
	it('nothing, when they are as they were, and a trimmed label is not a change', () => {
		expect(propertiesChange(iv, same)).toEqual({ label: null, begin: null, end: null });
		expect(propertiesChange(iv, { ...same, label: ' she ' })).toEqual({ label: null, begin: null, end: null });
	});
	it('the label, and each edge moved, in samples', () => {
		expect(propertiesChange(iv, { label: 'sha', beginMs: 1100, endMs: 2000 })).toEqual({ label: 'sha', begin: 17600, end: null });
		expect(propertiesChange(iv, { ...same, endMs: 2500 })).toEqual({ label: null, begin: null, end: 40000 });
		expect(propertiesChange(pt, { label: 'b', beginMs: 1250, endMs: 0 })).toEqual({ label: null, begin: 20000, end: null });
	});
	it('a time typed as the one shown (rounded to a hundredth) is not a move', () => {
		const odd = { ...iv, begin: 16001 }; // 1000.0625 ms, shown as 1000.06
		expect(propertiesChange(odd, { ...same, beginMs: 1000.06 })).toEqual({ label: null, begin: null, end: null });
	});
	it('sampleOf rounds a time to the nearest sample', () => {
		expect(sampleOf(1000.03, RATE)).toBe(16000);
		expect(sampleOf(1000.04, RATE)).toBe(16001);
	});
});

describe('times typed relative to the other edge', () => {
	it('reads a plain number as a place, with or without the unit', () => {
		expect(resolveTimes(iv, '1000', '2000')).toMatchObject({ beginMs: 1000, endMs: 2000, problem: null, relative: { begin: false, end: false } });
		expect(resolveTimes(iv, ' 1000.5 ms', '2000 MS')).toMatchObject({ beginMs: 1000.5, endMs: 2000 });
	});
	it('reads a signed End as an interval from the begin: +10 is 10 ms after it, -10 before', () => {
		expect(resolveTimes(iv, '1000', '+10.00 ms')).toMatchObject({ beginMs: 1000, endMs: 1010, relative: { begin: false, end: true } });
		expect(resolveTimes(iv, '1000', '- 10')).toMatchObject({ endMs: 990 });
	});
	it('reads a signed Begin as an interval from the end: -10 is 10 ms before it, +10 after', () => {
		expect(resolveTimes(iv, '-10', '2000')).toMatchObject({ beginMs: 1990, endMs: 2000, relative: { begin: true, end: false } });
		expect(resolveTimes(iv, '+10 ms', '2000')).toMatchObject({ beginMs: 2010 });
	});
	it('counts from the other edge as typed, not as it was', () => {
		expect(resolveTimes(iv, '1500', '+20')).toMatchObject({ beginMs: 1500, endMs: 1520 });
	});
	it('refuses both relative, and a signed text that is not a number', () => {
		expect(resolveTimes(iv, '-10', '+10').problem).toBe('Type only one edge relative to the other.');
		expect(Number.isNaN(resolveTimes(iv, '1000', '+abc').endMs)).toBe(true);
		expect(Number.isNaN(resolveTimes(iv, '1000', '+').endMs)).toBe(true);
	});
	it('does not read a space inside a number as part of it', () => {
		expect(Number.isNaN(resolveTimes(iv, '1000', '1 5').endMs)).toBe(true);
		expect(Number.isNaN(resolveTimes(iv, '1000', '+1 5').endMs)).toBe(true);
	});
	it('gives a landmark its one time, and a sign there is not relative', () => {
		expect(resolveTimes(pt, '1200', '')).toMatchObject({ beginMs: 1200, endMs: 0 });
		expect(resolveTimes(pt, '+5', '').beginMs).toBe(5);
	});
	it('a relative End that lands outside the interval is refused by the rules that refuse any time', () => {
		const r = resolveTimes(iv, '1000', '-10');
		expect(propertiesProblem(iv, { label: 'she', beginMs: r.beginMs, endMs: r.endMs })).toBe('End must be between 1000.06 and 2999.94 ms.');
	});
});

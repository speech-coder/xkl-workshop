import { describe, expect, it } from 'vitest';
import { propertiesChange, propertiesProblem, sampleOf, type Subject } from './properties';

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
		expect(propertiesProblem(first, { label: 'she', beginMs: 10, endMs: 2000 })).toBe('Begin cannot be moved: it is the edge of the lane.');
		const last = { ...iv, endRoom: null };
		expect(propertiesProblem(last, { ...same, endMs: 2100 })).toBe('End cannot be moved: it is the edge of the recording.');
	});
	it('refuses an end that is not after the begin, though each is in its own room', () => {
		const wide = { ...iv, beginRoom: { lo: 1, hi: 47999 }, endRoom: { lo: 1, hi: 47999 } };
		expect(propertiesProblem(wide, { ...same, beginMs: 2500, endMs: 2000 })).toBe('It must end after it begins.');
		expect(propertiesProblem(wide, { ...same, beginMs: 2000, endMs: 2000 })).toBe('It must end after it begins.');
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

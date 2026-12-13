import { describe, expect, it } from 'vitest';
import { pinIsAlt, pinsOf } from './pins';

const slice = { f0_hz: 239, peaks: [{ freq_hz: 713, amp: 54, hidden: false }, { freq_hz: 1969, amp: 39, hidden: true }, { freq_hz: 2875, amp: 39, hidden: false }] };

describe('pinsOf: the pinned labels that are in this frame', () => {
	it('is empty when nothing is pinned or there is no slice', () => {
		expect(pinsOf(new Set(), slice)).toEqual([]);
		expect(pinsOf(new Set(['F1']), null)).toEqual([]);
	});
	it('names a formant by its place in the frame, from F1, and carries what the chip shows', () => {
		expect(pinsOf(new Set(['F2']), slice)).toEqual([{ label: 'F2', freq_hz: 1969, amp: 39, hidden: true }]);
	});
	it('gives F0 at its frequency, with no level', () => {
		expect(pinsOf(new Set(['F0']), slice)).toEqual([{ label: 'F0', freq_hz: 239, amp: null, hidden: false }]);
	});
	it('leaves out a pinned label that has no peak in this frame, and F0 when unvoiced', () => {
		expect(pinsOf(new Set(['F5', 'F1']), slice).map((p) => p.label)).toEqual(['F1']);
		expect(pinsOf(new Set(['F0']), { ...slice, f0_hz: 0 })).toEqual([]);
	});
	it('is in the lane\'s order: F0, then F1 upward', () => {
		expect(pinsOf(new Set(['F3', 'F0', 'F1']), slice).map((p) => p.label)).toEqual(['F0', 'F1', 'F3']);
	});
});

describe('pinIsAlt: the second shade, for every other pin', () => {
	it('is F2, F4, F6; F0, F1, F3 are the first', () => {
		expect(['F0', 'F1', 'F2', 'F3', 'F4', 'F5', 'F6'].map(pinIsAlt)).toEqual([false, false, true, false, true, false, true]);
	});
});

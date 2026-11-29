// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest';
import { trackOffset } from './trackoffset';

function rect(left: number, width = 100) {
	return () => ({ left, width }) as DOMRect;
}

describe('trackOffset', () => {
	it('is the first signal track\'s left edge relative to the stack, not the nominal gutter', () => {
		const stack = document.createElement('div');
		stack.getBoundingClientRect = rect(20);
		const lane = document.createElement('div');
		const track = document.createElement('div');
		track.setAttribute('data-signal', '');
		track.getBoundingClientRect = rect(20 + 174);
		lane.append(track);
		stack.append(lane);
		expect(trackOffset(stack)).toBe(174);
	});
	it('is null while the track is not laid out (a hidden card measures zeros)', () => {
		const stack = document.createElement('div');
		stack.getBoundingClientRect = rect(0, 0);
		const track = document.createElement('div');
		track.setAttribute('data-signal', '');
		track.getBoundingClientRect = rect(0, 0);
		stack.append(track);
		expect(trackOffset(stack)).toBeNull();
	});
	it('is null before any track exists', () => {
		expect(trackOffset(document.createElement('div'))).toBeNull();
	});
});

import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { ownsWheel } from './scroll';

const HERE = dirname(fileURLToPath(import.meta.url));

const box = (scrollHeight: number, clientHeight = 200) => ({ scrollHeight, clientHeight });

describe('ownsWheel', () => {
	it('takes the wheel when the stack overflows', () => {
		expect(ownsWheel(box(600))).toBe(true);
	});

	it('keeps it at the end of the list rather than jumping the cursor', () => {
		// The rule this replaced absorbed the wheel only while there was room
		// left to scroll, so reaching the bottom and carrying on handed the
		// same gesture to the cursor and the time line jumped mid-scroll.
		//
		// Ownership must not depend on scroll POSITION, and the way to keep
		// that true is for the position never to reach this module: asserted
		// on the source, because a function cannot be asked what it was not
		// given. (Function.length was the first attempt and is no guard at
		// all - a defaulted parameter does not count towards it.)
		const src = readFileSync(join(HERE, 'scroll.ts'), 'utf8');
		expect(src, 'scroll position is back in the ownership rule').not.toContain('scrollTop');
		expect(ownsWheel(box(600))).toBe(true);
	});

	it('lets the wheel through when there is nothing to scroll', () => {
		// Six tiers in a stack sized for ten: no scrollbar, so the region does
		// not own the wheel and the lanes behave as every other lane does.
		// Static for the whole view, so no gesture can cross this boundary.
		expect(ownsWheel(box(200))).toBe(false);
		expect(ownsWheel(box(199))).toBe(false);
	});

	it('tolerates sub-pixel sizes from fractional zoom', () => {
		// scrollHeight lands on fractions at 110% browser zoom, and half a
		// pixel of overflow is not a scrollbar.
		expect(ownsWheel(box(200.6))).toBe(false);
		expect(ownsWheel(box(202))).toBe(true);
	});
});

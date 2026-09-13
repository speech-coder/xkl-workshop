import { describe, it, expect } from 'vitest';
import { stops, next, previous, step, indexAt, spanAt } from './step';

describe('stops', () => {
	it('sorts and deduplicates', () => {
		// An interval tier's starts arrive in order; a point tier's marks
		// need not, and two tiers merged would repeat a boundary.
		expect(stops([300, 100, 200, 100])).toEqual([100, 200, 300]);
	});

	it('rounds to whole samples', () => {
		// W7: times are integer samples. A stop at 99.6 would never compare
		// equal to the cursor the step itself put there.
		expect(stops([99.6, 100.4])).toEqual([100]);
	});

	it('drops values that are not numbers', () => {
		expect(stops([1, NaN, 2, Infinity])).toEqual([1, 2]);
	});

	it('is empty for an empty tier', () => {
		expect(stops([])).toEqual([]);
	});
});

describe('next and previous', () => {
	const s = stops([100, 200, 300]);

	it('moves strictly, so a second press always moves', () => {
		// Landing on 200 and pressing forward must reach 300. A step that can
		// return where it started looks like a key that does nothing.
		expect(next(s, 200)).toBe(300);
		expect(previous(s, 200)).toBe(100);
	});

	it('finds the first stop from before the tier', () => {
		expect(next(s, -1)).toBe(100);
		expect(next(s, 0)).toBe(100);
	});

	it('returns null at each end rather than wrapping', () => {
		// Wrapping would send a reader back to the beginning without saying
		// so; clamping would make the key look broken at the exact moment it
		// is telling the truth.
		expect(next(s, 300)).toBeNull();
		expect(next(s, 9999)).toBeNull();
		expect(previous(s, 100)).toBeNull();
		expect(previous(s, 0)).toBeNull();
	});

	it('handles an empty tier without throwing', () => {
		expect(next([], 5)).toBeNull();
		expect(previous([], 5)).toBeNull();
	});

	it('walks the whole tier and stops, in both directions', () => {
		const forward: number[] = [];
		let at = -1;
		for (let guard = 0; guard < 10; guard++) {
			const n = next(s, at);
			if (n === null) break;
			forward.push(n);
			at = n;
		}
		expect(forward).toEqual([100, 200, 300]);

		const back: number[] = [];
		at = 9999;
		for (let guard = 0; guard < 10; guard++) {
			const p = previous(s, at);
			if (p === null) break;
			back.push(p);
			at = p;
		}
		expect(back).toEqual([300, 200, 100]);
	});
});

describe('step', () => {
	const s = stops([100, 200]);

	it('takes a sign, so a key can pass its direction straight in', () => {
		expect(step(s, 100, 1)).toBe(200);
		expect(step(s, 200, -1)).toBe(100);
	});

	it('treats zero as forward rather than as nothing', () => {
		// A caller that computed a direction and got 0 should still move; a
		// silent no-op is the hardest kind of bug to see in a UI.
		expect(step(s, 100, 0)).toBe(200);
	});
});

describe('indexAt', () => {
	const s = stops([100, 200, 300]);

	it('names the stop the cursor is on', () => {
		expect(indexAt(s, 200)).toBe(1);
	});

	it('is null between stops', () => {
		expect(indexAt(s, 150)).toBeNull();
	});

	it('accepts a tolerance, because a click lands where the pixel was', () => {
		// Exact equality is right after a step and wrong after a click.
		expect(indexAt(s, 203, 5)).toBe(1);
		expect(indexAt(s, 203, 0)).toBeNull();
	});

	it('is null for an empty tier', () => {
		expect(indexAt([], 0)).toBeNull();
	});
});

describe('spanAt', () => {
	const spans = [
		{ start_sample: 100, end_sample: 200, label: 'il' },
		{ start_sample: 200, end_sample: 350, label: 'gatto' }
	];

	it('names the span the cursor is inside', () => {
		expect(spanAt(spans, 150)?.label).toBe('il');
		expect(spanAt(spans, 300)?.label).toBe('gatto');
	});

	it('gives a boundary to the span that STARTS there', () => {
		// Half-open, so stepping forward and reading the label agree: a step
		// lands on a start, and the label should be the one it moved to
		// rather than the one it just left.
		expect(spanAt(spans, 200)?.label).toBe('gatto');
	});

	it('is null outside every span', () => {
		expect(spanAt(spans, 50)).toBeNull();
		// The end of the last span is past it, by the same half-open rule.
		expect(spanAt(spans, 350)).toBeNull();
	});

	it('is null for an empty tier', () => {
		expect(spanAt([], 100)).toBeNull();
	});

	it('handles gaps, because empty intervals are filtered out of the lane', () => {
		const gapped = [
			{ start_sample: 0, end_sample: 100, label: 'a' },
			{ start_sample: 300, end_sample: 400, label: 'b' }
		];
		expect(spanAt(gapped, 200)).toBeNull();
	});
});

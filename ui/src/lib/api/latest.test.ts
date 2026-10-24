import { describe, expect, it } from 'vitest';
import { latestOnly } from './latest';

describe('latestOnly', () => {
	it('the only ask is current', () => {
		const begin = latestOnly();
		expect(begin()()).toBe(true);
	});

	it('an older ask is stale once a newer one has begun, whatever order the answers come in', () => {
		const begin = latestOnly();
		const first = begin();
		const second = begin();
		expect(first()).toBe(false);
		expect(second()).toBe(true);
		const third = begin();
		expect([first(), second(), third()]).toEqual([false, false, true]);
	});

	it('separate trackers do not affect each other', () => {
		const a = latestOnly(), b = latestOnly();
		const x = a();
		b();
		expect(x()).toBe(true);
	});
});

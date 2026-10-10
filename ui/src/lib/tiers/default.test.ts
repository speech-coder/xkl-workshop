import { describe, it, expect } from 'vitest';
import { defaultSetIndex } from './default';

describe('defaultSetIndex', () => {
	it('opens on the last level, which is the most worked', () => {
		const names = ['LEXI', 'LEXI_LM', 'LEXI_LMm', 'LEXI_LMm_VG_C_N_G', 'LEXI_LMm_VGm_C_N_G'];
		expect(defaultSetIndex(names)).toBe(4);
		// Some recordings stop one level earlier: the last one there is the one to open.
		expect(defaultSetIndex(names.slice(0, 4))).toBe(3);
	});

	it('is the only level when there is one', () => {
		expect(defaultSetIndex(['LEXI'])).toBe(0);
	});

	it('is 0, not -1, when there are none, so nothing indexes before the start', () => {
		expect(defaultSetIndex([])).toBe(0);
	});
});

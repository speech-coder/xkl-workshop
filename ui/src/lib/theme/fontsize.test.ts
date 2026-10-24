// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest';
import { applyFontSize } from './fontsize';

describe('applyFontSize', () => {
	it('sets the root font size in pixels', () => {
		const root = document.createElement('html');
		applyFontSize(18, root);
		expect(root.style.fontSize).toBe('18px');
		applyFontSize(12.5, root);
		expect(root.style.fontSize).toBe('12.5px');
	});

	it('puts the page\'s own size back for 0, a negative, or what is not a number', () => {
		for (const v of [0, -3, NaN, Infinity]) {
			const root = document.createElement('html');
			applyFontSize(20, root);
			applyFontSize(v, root);
			expect(root.style.fontSize, String(v)).toBe('');
		}
	});

	it('leaves other root styles alone', () => {
		const root = document.createElement('html');
		root.style.color = 'red';
		applyFontSize(18, root);
		applyFontSize(0, root);
		expect(root.style.color).toBe('red');
	});
});

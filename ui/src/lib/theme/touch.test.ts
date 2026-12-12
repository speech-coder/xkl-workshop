import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

/**
 * Touch (design: a tablet). A finger needs targets of 44 px where the pointer is coarse, and no target may be under 24 px (WCAG 2.5.8) with a
 * mouse either. These read the style sources, as the style is not computed in the test environment.
 */
const HERE = dirname(fileURLToPath(import.meta.url));
const read = (rel: string) => readFileSync(join(HERE, '..', rel), 'utf8');
const coarse = (css: string) => css.match(/@media \(pointer: coarse\) \{([\s\S]*?\n\t?\})\n?\s*\}/)?.[0] ?? '';

describe('touch targets', () => {
	it('buttons, menu items and dialog fields are 44 px tall on a coarse pointer', () => {
		const css = coarse(read('theme/controls.css'));
		for (const sel of ['.xk-button', '.xk-menu-item', 'dialog button', 'dialog select', 'dialog input']) expect(css).toContain(sel);
		expect(css).toMatch(/min-block-size:\s*44px/);
	});
	it('the lane step buttons are at least 24 px with a mouse, and bigger with a finger', () => {
		const css = read('components/StepButtons.svelte');
		expect(css).toMatch(/width:\s*1\.5rem;\s*height:\s*1\.5rem/);
		expect(css).toMatch(/@media \(pointer: coarse\)[\s\S]*width:\s*2\.5rem/);
	});
	it('boundary and landmark handles reach 24 px wide on a coarse pointer, without moving the hairline', () => {
		for (const f of ['components/TierLane.svelte', 'components/PointLane.svelte']) {
			const css = read(f);
			expect(css, f).toMatch(/@media \(pointer: coarse\) \{\s*\.(boundary|handle)::before \{[^}]*left: -8px;[^}]*right: -8px/);
			expect(css, f).toMatch(/touch-action: none/);
		}
	});
});

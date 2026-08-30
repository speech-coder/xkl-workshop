import { describe, it, expect } from 'vitest';
import { nextMode, type ThemeMode } from './theme';

describe('nextMode', () => {
	it('cycles sand → light → dark → sand', () => {
		expect(nextMode('sand')).toBe('light');
		expect(nextMode('light')).toBe('dark');
		expect(nextMode('dark')).toBe('sand');
	});

	it('returns to where it started after three steps', () => {
		// So a viewer who overshoots can keep clicking rather than hunting for
		// the ground they started on.
		for (const start of ['sand', 'light', 'dark'] as ThemeMode[]) {
			expect(nextMode(nextMode(nextMode(start)))).toBe(start);
		}
	});
});

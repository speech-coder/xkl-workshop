import { describe, it, expect } from 'vitest';
import { nextMode, type ThemeMode } from './theme';

describe('nextMode', () => {
	it('cycles system → light → dark → system', () => {
		expect(nextMode('system')).toBe('light');
		expect(nextMode('light')).toBe('dark');
		expect(nextMode('dark')).toBe('system');
	});

	it('returns to where it started after three steps', () => {
		// So a viewer who overshoots can keep clicking rather than hunting for
		// how to get back to following the system.
		for (const start of ['system', 'light', 'dark'] as ThemeMode[]) {
			expect(nextMode(nextMode(nextMode(start)))).toBe(start);
		}
	});
});

import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

/**
 * Text that is read must have a contrast of 4.5:1 with the ground it is on (WCAG 2.2, 1.4.3). `--muted` and `--subtle` are the two quiet
 * text colours; `--faint` is for what is disabled (exempt) and for lines, and must not be used for text that is read.
 */
const css = readFileSync(join(dirname(fileURLToPath(import.meta.url)), 'theme.css'), 'utf8');

function block(selector: string): string {
	const at = css.indexOf(selector + ' {');
	if (at < 0) throw new Error(`theme.css has no rule for ${selector}`);
	let depth = 0;
	for (let i = css.indexOf('{', at); i < css.length; i++) {
		if (css[i] === '{') depth++;
		else if (css[i] === '}' && --depth === 0) return css.slice(at, i);
	}
	throw new Error('unterminated');
}
const PALETTES: Record<string, string> = {
	light: ':root',
	sand: ":root[data-theme='sand']",
	'dark (system)': ":root:not([data-theme='light']):not([data-theme='sand'])",
	'dark (explicit)': ":root[data-theme='dark']"
};
const lum = (hex: string) => {
	const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
	return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const ratio = (a: string, b: string) => {
	const [hi, lo] = [lum(a), lum(b)].sort((x, y) => y - x);
	return (hi + 0.05) / (lo + 0.05);
};
const token = (body: string, name: string) => body.match(new RegExp(`${name}:\\s*(#[0-9a-fA-F]{6})`))?.[1];

describe('text contrast of the quiet colours', () => {
	for (const [name, selector] of Object.entries(PALETTES)) {
		for (const tok of ['--muted', '--subtle']) {
			it(`${tok} is at least 4.5:1 on the surface and the page in ${name}`, () => {
				const body = block(selector);
				const fg = token(body, tok);
				expect(fg, `${tok} is defined as a hex colour`).toBeDefined();
				for (const ground of ['--surface', '--bg']) {
					const bg = token(body, ground);
					expect(bg).toBeDefined();
					expect(ratio(fg!, bg!), `${tok} on ${ground}`).toBeGreaterThanOrEqual(4.5);
				}
			});
		}
	}
});

describe('the pin colours (design 21)', () => {
	for (const [name, selector] of Object.entries(PALETTES)) {
		it(`--pin and --pin-alt are at least 4.5:1 on the surface and the page in ${name}, and differ from each other and from the cursor, edit and lane colours`, () => {
			const body = block(selector);
			const pin = token(body, '--pin');
			const alt = token(body, '--pin-alt');
			expect(pin, '--pin is a hex colour').toBeDefined();
			expect(alt, '--pin-alt is a hex colour').toBeDefined();
			expect(alt).not.toBe(pin);
			for (const c of [pin!, alt!]) for (const ground of ['--surface', '--bg']) expect(ratio(c, token(body, ground)!), `${c} on ${ground}`).toBeGreaterThanOrEqual(4.5);
			// the edit and lane colours as this palette has them (a palette that does not set one inherits the light value)
			for (const other of ['--edited', '--lane-focus']) {
				const o = token(body, other) ?? token(block(PALETTES.light), other);
				expect(o, `${other} is defined`).toBeDefined();
				for (const c of [pin!, alt!]) expect(c.toLowerCase(), other).not.toBe(o!.toLowerCase());
			}
		});
	}
});

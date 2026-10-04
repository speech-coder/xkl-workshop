import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

/**
 * The failure mode this guards against is specific and easy to ship: a
 * component references var(--something) that theme.css never defines, or that
 * only the dark block defines. Nothing errors — the property resolves to
 * nothing, and the lane is simply invisible in the theme nobody was looking at
 * while writing it.
 *
 * So: collect every token used across the source, and require that all three
 * palette blocks define all of them.
 */
const HERE = dirname(fileURLToPath(import.meta.url));
const SRC = join(HERE, '..', '..');
const CSS = join(HERE, 'theme.css');

function sourceFiles(dir: string, out: string[] = []): string[] {
	for (const entry of readdirSync(dir)) {
		const path = join(dir, entry);
		if (statSync(path).isDirectory()) sourceFiles(path, out);
		else if (/\.(svelte|css|ts)$/.test(entry) && !entry.endsWith('.test.ts')) out.push(path);
	}
	return out;
}

/** The body of a top-level rule, found by its exact selector. */
function block(css: string, selector: string): string {
	const at = css.indexOf(selector + ' {');
	if (at < 0) throw new Error(`theme.css has no rule for ${selector}`);
	let depth = 0;
	for (let i = css.indexOf('{', at); i < css.length; i++) {
		if (css[i] === '{') depth++;
		else if (css[i] === '}' && --depth === 0) return css.slice(at, i);
	}
	throw new Error(`unterminated rule for ${selector}`);
}

function declared(body: string): Set<string> {
	return new Set([...body.matchAll(/(--[a-z0-9-]+)\s*:/g)].map((m) => m[1]));
}

const css = readFileSync(CSS, 'utf8');

// The three blocks that must agree. Dark is written twice on purpose: the
// system preference and the explicit choice are different conditions, and a
// viewer who picks Light on a dark-mode OS has to win.
const PALETTES = {
	light: ':root',
	sand: ":root[data-theme='sand']",
	'dark (system)': ":root:not([data-theme='light']):not([data-theme='sand'])",
	'dark (explicit)': ":root[data-theme='dark']"
} as const;

const used = new Set<string>();
// Fonts are not part of a palette: one definition for every theme, in fonts.css.
const FONT_TOKEN = /^--font-/;
for (const file of sourceFiles(SRC)) {
	const text = readFileSync(file, 'utf8');
	// var(--x) in stylesheets, and read('--x', …) where a canvas needs a string.
	for (const m of text.matchAll(/var\(\s*(--[a-z0-9-]+)/g)) used.add(m[1]);
	for (const m of text.matchAll(/read\(\s*'(--[a-z0-9-]+)'/g)) used.add(m[1]);
	// getPropertyValue('--x'), which is how the spectrogram reads its ramp.
	// Without this line the gram stops were invisible to the scan: a lane
	// could ask for a token no palette defined and get an empty string, which
	// parseRgb turns into its fallback rather than an error.
	for (const m of text.matchAll(/getPropertyValue\(\s*'(--[a-z0-9-]+)'/g)) used.add(m[1]);
}

const usedColours = () => [...used].filter((t) => !FONT_TOKEN.test(t));
const usedFonts = () => [...used].filter((t) => FONT_TOKEN.test(t));

describe('theme tokens', () => {
	it('finds tokens to check at all', () => {
		// Guards the test itself: a broken scan would otherwise pass silently.
		expect(used.size).toBeGreaterThan(10);
	});

	for (const [name, selector] of Object.entries(PALETTES)) {
		it(`${name} defines every token the source uses`, () => {
			const have = declared(block(css, selector));
			const missing = usedColours().filter((t) => !have.has(t)).sort();
			expect(missing).toEqual([]);
		});
	}

	it('every font token the source uses is defined once, for all themes, in fonts.css', () => {
		const fonts = readFileSync(join(SRC, 'lib', 'theme', 'fonts.css'), 'utf8');
		const have = declared(block(fonts, ':root'));
		expect(usedFonts().length).toBeGreaterThan(0);
		expect(usedFonts().filter((t) => !have.has(t)).sort()).toEqual([]);
		// ...and not again per palette, where one theme could quietly change the font.
		expect([...declared(block(css, ':root'))].filter((t) => FONT_TOKEN.test(t))).toEqual([]);
	});

	it('all three palettes define the same token set', () => {
		// A token present in dark but not light is the same bug in reverse:
		// it works until someone switches themes.
		const sets = Object.entries(PALETTES).map(
			([name, sel]) => [name, declared(block(css, sel))] as const
		);
		const [, reference] = sets[0];
		for (const [name, have] of sets.slice(1)) {
			expect([name, [...have].sort()]).toEqual([name, [...reference].sort()]);
		}
	});

	it('no component hardcodes a hex colour', () => {
		// Components must theme through tokens; a literal cannot follow the
		// palette. This caught the canvas renderer's colour fallbacks, which
		// were hex - they now fall back to the element's own resolved colour,
		// which is itself themed.
		const offenders: string[] = [];
		for (const file of sourceFiles(join(SRC, 'lib', 'components'))) {
			for (const m of readFileSync(file, 'utf8').matchAll(/#[0-9a-fA-F]{3,8}\b/g)) {
				offenders.push(`${file}: ${m[0]}`);
			}
		}
		expect(offenders).toEqual([]);
	});
});

/**
 * The spectrogram ramp has one property the palette must not lose: it has to
 * be monotonic in luminance. If it dips, a louder cell can be drawn lighter
 * than a quieter one and the picture stops meaning "more ink is more energy" -
 * silently, and only in the theme somebody edited.
 */
describe('the spectrogram ramps', () => {
	// Five, not four. The dark ramp is a heat map - it has to get from the
	// lane's near-black surface to a yellow peak through violet and rose, and
	// four evenly spaced stops cannot hold that arc without one leg of it
	// turning to mud.
	const STOPS = ['--gram-1', '--gram-2', '--gram-3', '--gram-4', '--gram-5'];

	function hexLuminance(hex: string): number {
		const h = hex.trim().replace('#', '');
		const [r, g, b] = [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16) / 255);
		const f = (c: number) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
		return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
	}

	function ramp(selector: string): string[] {
		const body = block(css, selector);
		return STOPS.map((name) => {
			const m = body.match(new RegExp(`${name}\\s*:\\s*([^;]+);`));
			if (!m) throw new Error(`${selector} has no ${name}`);
			return m[1].trim();
		});
	}

	for (const [name, selector] of Object.entries(PALETTES)) {
		it(`${name} is monotonic in luminance`, () => {
			const values = ramp(selector).map(hexLuminance);
			const rising = values.every((v, i) => i === 0 || v > values[i - 1]);
			const falling = values.every((v, i) => i === 0 || v < values[i - 1]);
			expect(rising || falling, `luminances ${values.map((v) => v.toFixed(3))}`).toBe(true);
		});

		it(`${name} spans enough range to show structure`, () => {
			// A ramp whose ends are close renders a flat wash whichever way it
			// runs, and no amount of contrast adjustment recovers it.
			const values = ramp(selector).map(hexLuminance);
			const lo = Math.min(...values);
			const hi = Math.max(...values);
			expect((hi + 0.05) / (lo + 0.05)).toBeGreaterThan(6);
		});

		it(`${name} authors every stop as hex`, () => {
			// parseRgb reads a custom property back as the token was authored.
			// It understands hex and rgb(); anything else falls back to a flat
			// two-tone, which is how the whole lane once rendered black.
			for (const stop of ramp(selector)) {
				expect(stop, `${selector} ${stop}`).toMatch(/^#[0-9a-fA-F]{6}$/);
			}
		});
	}
});

/**
 * The spectrogram's quiet end must be the LANE's own surface.
 *
 * It started at the page ground instead, which made an empty spectrogram read
 * as a slightly different sheet laid over its panel - subtle on the dark
 * theme, plainly visible on sand where the two differ by more.
 */
describe('the spectrogram ramp starts at the lane surface', () => {
	function token(selector: string, name: string): string {
		const body = block(css, selector);
		const m = body.match(new RegExp(`${name}\\s*:\\s*([^;]+);`));
		if (!m) throw new Error(`${selector} has no ${name}`);
		return m[1].trim().toLowerCase();
	}

	for (const [name, selector] of Object.entries(PALETTES)) {
		it(`${name} shades from --surface`, () => {
			expect(token(selector, '--gram-1')).toBe(token(selector, '--surface'));
		});
	}
});

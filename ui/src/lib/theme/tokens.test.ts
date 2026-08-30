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
for (const file of sourceFiles(SRC)) {
	const text = readFileSync(file, 'utf8');
	// var(--x) in stylesheets, and read('--x', …) where a canvas needs a string.
	for (const m of text.matchAll(/var\(\s*(--[a-z0-9-]+)/g)) used.add(m[1]);
	for (const m of text.matchAll(/read\(\s*'(--[a-z0-9-]+)'/g)) used.add(m[1]);
}

describe('theme tokens', () => {
	it('finds tokens to check at all', () => {
		// Guards the test itself: a broken scan would otherwise pass silently.
		expect(used.size).toBeGreaterThan(10);
	});

	for (const [name, selector] of Object.entries(PALETTES)) {
		it(`${name} defines every token the source uses`, () => {
			const have = declared(block(css, selector));
			const missing = [...used].filter((t) => !have.has(t)).sort();
			expect(missing).toEqual([]);
		});
	}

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

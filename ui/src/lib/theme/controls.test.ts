import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

/**
 * The colours the editing toolbar (design 16) and the shared controls put text on, held to a contrast a person can read
 * in every theme. The toolbar adds no colour of its own: each pair is two theme tokens, or a token mixed into the surface
 * the way the stylesheet mixes it (`color-mix(in srgb, …)`), so a palette change that makes one of them unreadable fails here
 * and not on somebody's screen. (A dimmed command is meant to be quiet and is not held to this: it is told apart by its edge.)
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
	throw new Error(`unterminated rule for ${selector}`);
}

type RGB = [number, number, number];
/** A token as written, with its alpha: some are translucent (`rgb(88 56 224 / 0.12)`) and sit over the surface. */
function token(body: string, name: string): { rgb: RGB; alpha: number } {
	const m = new RegExp(`${name}\\s*:\\s*([^;]+);`).exec(body);
	if (!m) throw new Error(`${name} is not defined`);
	const v = m[1].trim();
	const hex = /^#([0-9a-f]{6})$/i.exec(v);
	if (hex) return { rgb: [0, 2, 4].map((i) => parseInt(hex[1].slice(i, i + 2), 16)) as RGB, alpha: 1 };
	const rgb = /^rgba?\(\s*([\d.]+)[\s,]+([\d.]+)[\s,]+([\d.]+)(?:\s*[/,]\s*([\d.]+))?/.exec(v);
	if (rgb) return { rgb: [Number(rgb[1]), Number(rgb[2]), Number(rgb[3])], alpha: rgb[4] === undefined ? 1 : Number(rgb[4]) };
	throw new Error(`${name}: ${v} is not a colour this test can read`);
}
/** The colour as it is seen: a translucent one over `ground`. */
function colour(body: string, name: string, ground?: RGB): RGB {
	const { rgb, alpha } = token(body, name);
	if (alpha === 1) return rgb;
	if (!ground) throw new Error(`${name} is translucent: say what it is over`);
	return rgb.map((x, i) => x * alpha + ground[i] * (1 - alpha)) as RGB;
}
/** color-mix(in srgb, <a> <pct>%, <b>) */
const mix = (a: RGB, pct: number, b: RGB): RGB => a.map((x, i) => x * (pct / 100) + b[i] * (1 - pct / 100)) as RGB;
function luminance([r, g, b]: RGB): number {
	const lin = (v: number) => ((v /= 255) <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4));
	return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
}
const contrast = (a: RGB, b: RGB) => {
	const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
	return (hi + 0.05) / (lo + 0.05);
};

// The dark block is written twice on purpose (theme.test.ts says why); the explicit one is read here.
const THEMES = { light: ':root', sand: ":root[data-theme='sand']", dark: ":root[data-theme='dark']" } as const;

describe.each(Object.entries(THEMES))('the toolbar in the %s theme', (_name, selector) => {
	const body = block(selector);
	const c = (t: string) => colour(body, t);
	const surface = () => c('--surface');
	// [what, text, ground, the least contrast]
	const pairs: [string, () => RGB, () => RGB, number][] = [
		['text on the surface', () => c('--text'), surface, 7],
		['the quiet text (hints, the status) on the surface', () => c('--muted'), surface, 4.5],
		['Save: the surface on the filled button', surface, () => c('--text'), 7],
		['Retry save: the surface on the danger fill', surface, () => c('--danger'), 4.5],
		['the Edit segment: the edit colour on the surface', () => c('--edited'), surface, 4.5],
		['the lane chip: the edit colour on its tint', () => c('--edited'), () => mix(c('--edited'), 6, surface()), 4.5],
		['a check chip: the danger colour on its tint', () => c('--danger'), () => mix(c('--danger'), 12, surface()), 4.5],
		['the danger colour on the surface (Delete, the failure note)', () => c('--danger'), surface, 4.5],
		['a pressed tool: the accent text on its soft fill', () => c('--accent-text'), () => colour(body, '--accent-soft', surface()), 4.5],
		['the count badge: the text on the sunken surface', () => c('--text'), () => colour(body, '--surface-sunken', surface()), 7]
	];
	for (const [what, text, ground, least] of pairs) {
		it(`${what} is at least ${least}:1`, () => {
			expect(contrast(text(), ground())).toBeGreaterThanOrEqual(least);
		});
	}
});

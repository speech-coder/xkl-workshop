import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

/**
 * The hover label of an interval is "the theme turned over": a dark label on a light page and a light
 * one on a dark page. That is a promise about the colours, so it is tested on the colours: in every
 * palette the label's text is readable on the label, and the label stands apart from the page.
 */
const css = readFileSync(join(dirname(fileURLToPath(import.meta.url)), 'theme.css'), 'utf8');

const PALETTES = {
	light: ':root',
	sand: ":root[data-theme='sand']",
	'dark (system)': ":root:not([data-theme='light']):not([data-theme='sand'])",
	'dark (explicit)': ":root[data-theme='dark']"
} as const;

function block(selector: string): string {
	const at = css.indexOf(selector + ' {');
	if (at < 0) throw new Error(`no rule for ${selector}`);
	let depth = 0;
	for (let i = css.indexOf('{', at); i < css.length; i++) {
		if (css[i] === '{') depth++;
		else if (css[i] === '}' && --depth === 0) return css.slice(at, i);
	}
	throw new Error(`unterminated rule for ${selector}`);
}

function token(body: string, name: string): [number, number, number] {
	const m = new RegExp(`${name}:\\s*(#[0-9a-fA-F]{6}|rgb\\(\\s*\\d+\\s+\\d+\\s+\\d+\\s*\\))`).exec(body);
	if (!m) throw new Error(`${name} is not a plain colour here`);
	const v = m[1];
	if (v.startsWith('#')) return [1, 3, 5].map((i) => parseInt(v.slice(i, i + 2), 16)) as [number, number, number];
	return (v.match(/\d+/g) as string[]).map(Number) as [number, number, number];
}

const luminance = ([r, g, b]: [number, number, number]) => {
	const f = (c: number) => ((c /= 255) <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
	return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
};
const contrast = (a: [number, number, number], b: [number, number, number]) => {
	const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
	return (hi + 0.05) / (lo + 0.05);
};

describe('the hover label is the theme turned over', () => {
	for (const [name, selector] of Object.entries(PALETTES)) {
		it(`${name}: readable text, and a label that stands apart from the page`, () => {
			const body = block(selector);
			const page = token(body, '--bg');
			const bg = token(body, '--hover-bg');
			const fg = token(body, '--hover-fg');
			expect(contrast(fg, bg), 'text on the label').toBeGreaterThanOrEqual(7);
			expect(contrast(bg, page), 'the label against the page').toBeGreaterThanOrEqual(7);
		});

		it(`${name}: dark on a light page, light on a dark page`, () => {
			const body = block(selector);
			const pageLight = luminance(token(body, '--bg')) > 0.4;
			const labelLight = luminance(token(body, '--hover-bg')) > 0.4;
			expect(labelLight, 'a light page gets a dark label and the reverse').toBe(!pageLight);
		});
	}
});

describe('the mark on an edited label', () => {
	for (const [name, selector] of Object.entries(PALETTES)) {
		it(`${name}: the bar can be seen against the lane and the page`, () => {
			const body = block(selector);
			const mark = token(body, '--edited');
			for (const ground of ['--surface', '--bg']) {
				expect(contrast(mark, token(body, ground)), `--edited on ${ground}`).toBeGreaterThanOrEqual(3);
			}
			// and it is no colour the page already means something by
			for (const other of ['--accent', '--danger', '--interval-end']) {
				const m = new RegExp(`${other}:\\s*(#[0-9a-fA-F]{6}|rgb\\(\\s*\\d+\\s+\\d+\\s+\\d+\\s*\\))`).exec(body);
				if (!m) continue;
				expect(m[1].toLowerCase(), `${other} is a different colour`).not.toBe(body.match(/--edited:\s*(#[0-9a-fA-F]{6})/)![1].toLowerCase());
			}
		});
	}
});

describe('the chosen lane and its boundary lines (design 19)', () => {
	const blend = (line: [number, number, number], alpha: number, under: [number, number, number]) =>
		line.map((c, i) => c * alpha + under[i] * (1 - alpha)) as [number, number, number];
	for (const [name, selector] of Object.entries(PALETTES)) {
		it(`${name}: --lane-focus is not the edit colour, the stepping accent or the end line`, () => {
			const body = block(selector);
			const mine = token(body, '--lane-focus').join();
			for (const other of ['--edited', '--accent', '--interval-end']) {
				expect(mine, `not ${other}`).not.toBe(token(body, other).join());
			}
		});
		it(`${name}: over every stop of the spectrogram ramp the line or its halo can be seen`, () => {
			// One hue cannot be seen against a ramp from white to black, so the line has a 1 px halo in the lane's ground
			// colour (at 0.6); at each stop one of the two must differ from it.
			const body = block(selector);
			const line = token(body, '--lane-focus');
			const halo = token(body, '--surface');
			for (const g of ['--gram-1', '--gram-2', '--gram-3', '--gram-4', '--gram-5', '--surface']) {
				const under = token(body, g);
				const best = Math.max(contrast(blend(line, 0.45, under), under), contrast(blend(halo, 0.6, under), under));
				expect(best, `over ${g}`).toBeGreaterThanOrEqual(1.25);
			}
		});
	}
});

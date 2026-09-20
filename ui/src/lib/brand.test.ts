import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';
import { BRAND_NAME, WORDMARK } from './brand';

const HERE = dirname(fileURLToPath(import.meta.url));
const SRC = join(HERE, '..');
const UI = join(SRC, '..');
const CSS = readFileSync(join(HERE, 'theme', 'theme.css'), 'utf8');

/** The four palette blocks every token has to appear in (see tokens.test.ts). */
const PALETTES = [
	':root',
	":root[data-theme='sand']",
	":root:not([data-theme='light']):not([data-theme='sand'])",
	":root[data-theme='dark']"
];

function block(selector: string): string {
	const at = CSS.indexOf(selector + ' {');
	if (at < 0) throw new Error(`theme.css has no rule for ${selector}`);
	let depth = 0;
	for (let i = CSS.indexOf('{', at); i < CSS.length; i++) {
		if (CSS[i] === '{') depth++;
		else if (CSS[i] === '}' && --depth === 0) return CSS.slice(at, i);
	}
	throw new Error(`unterminated rule for ${selector}`);
}

describe('the display name', () => {
	it('is mxklab', () => {
		expect(BRAND_NAME).toBe('mxklab');
	});

	it('is exactly what the wordmark spells', () => {
		// The header draws the letters and gives screen readers the name; if the
		// two were written separately they could say different words.
		expect(WORDMARK.map((l) => l.letter).join('')).toBe(BRAND_NAME);
	});
});

describe('the static copies of the name', () => {
	// The page title and the favicon label are text the browser uses without
	// running any script, so they cannot import BRAND_NAME. This is the only
	// thing keeping them equal to it.
	it('the tab title is the display name', () => {
		const html = readFileSync(join(SRC, 'app.html'), 'utf8');
		expect(html.match(/<title>([^<]*)<\/title>/)?.[1]).toBe(BRAND_NAME);
	});

	it('the favicon label is the display name', () => {
		const svg = readFileSync(join(UI, 'static', 'xklab-icon.svg'), 'utf8');
		expect(svg.match(/<svg[^>]*\saria-label="([^"]*)"/)?.[1]).toBe(BRAND_NAME);
	});
});

describe('the wordmark colours', () => {
	it.each(PALETTES)('every letter token is defined in %s', (selector) => {
		// The page sets these through a style attribute built at run time, so the
		// scan in tokens.test.ts, which only reads var(--x) in source text, cannot
		// see them. A token missing from one palette would leave a letter
		// uncoloured in that theme alone (W28 found the spectrogram ramp the same
		// way).
		const body = block(selector);
		for (const { token } of WORDMARK) {
			expect(body, `${token} in ${selector}`).toMatch(new RegExp(`${token}\\s*:`));
		}
	});

	it('keeps the five hues in their old order, on x k l a b', () => {
		// icon.test.ts matches the favicon to --title-1 .. --title-5 in reading
		// order, and the icon still has five letters. Moving a hue to another
		// letter would make the logotype and the icon disagree.
		expect(WORDMARK.slice(1).map((l) => l.token)).toEqual([
			'--title-1',
			'--title-2',
			'--title-3',
			'--title-4',
			'--title-5'
		]);
	});

	it('gives the m a hue of its own', () => {
		expect(WORDMARK[0].token).toBe('--title-0');
	});
});

describe('the m is part of the rainbow', () => {
	// It was first drawn in the text ink, which on the sand ground read as
	// black beside a brown k. These hold it to the same register as the five
	// hues: a hue of its own, visibly coloured, and as legible on its ground.
	const GROUNDS = {
		light: ':root',
		sand: ":root[data-theme='sand']",
		dark: ":root[data-theme='dark']"
	} as const;

	function token(body: string, name: string): string {
		const m = body.match(new RegExp(`${name}\\s*:\\s*(#[0-9a-fA-F]{6})`));
		if (!m) throw new Error(`${name} is not a hex colour here`);
		return m[1];
	}
	const rgb = (hex: string) =>
		[1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255) as [number, number, number];

	/** Hue in degrees, lightness and saturation (HSL). */
	function hsl(hex: string): { h: number; l: number; s: number } {
		const [r, g, b] = rgb(hex);
		const max = Math.max(r, g, b);
		const min = Math.min(r, g, b);
		const l = (max + min) / 2;
		const d = max - min;
		if (d === 0) return { h: 0, l, s: 0 };
		const s = d / (1 - Math.abs(2 * l - 1));
		const h =
			max === r ? ((g - b) / d + (g < b ? 6 : 0)) * 60 : max === g ? ((b - r) / d + 2) * 60 : ((r - g) / d + 4) * 60;
		return { h, l, s };
	}

	function luminance(hex: string): number {
		const f = (v: number) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
		const [r, g, b] = rgb(hex).map(f);
		return 0.2126 * r + 0.7152 * g + 0.0722 * b;
	}
	function contrast(a: string, b: string): number {
		const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
		return (hi + 0.05) / (lo + 0.05);
	}
	const hueGap = (a: number, b: number) => {
		const d = Math.abs(a - b) % 360;
		return Math.min(d, 360 - d);
	};

	describe.each(Object.entries(GROUNDS))('on the %s ground', (_name, selector) => {
		const body = block(selector);
		const m = token(body, '--title-0');
		const others = [1, 2, 3, 4, 5].map((n) => token(body, `--title-${n}`));
		const bg = token(body, '--bg');

		it('has a hue at least 40 degrees from every other letter', () => {
			for (const o of others) {
				expect(hueGap(hsl(m).h, hsl(o).h), `${m} against ${o}`).toBeGreaterThanOrEqual(40);
			}
		});

		it('is visibly coloured, not a near-neutral or near-black', () => {
			const { s, l } = hsl(m);
			expect(s).toBeGreaterThanOrEqual(0.25);
			const ls = others.map((o) => hsl(o).l);
			expect(l).toBeGreaterThanOrEqual(Math.min(...ls) - 0.05);
			expect(l).toBeLessThanOrEqual(Math.max(...ls) + 0.05);
		});

		it('is as legible as the other letters, no more and no less', () => {
			const mean = others.reduce((t, o) => t + contrast(o, bg), 0) / others.length;
			expect(Math.abs(contrast(m, bg) - mean)).toBeLessThanOrEqual(0.8);
		});
	});
});

describe('no user-visible text still says xklab', () => {
	// Historical text keeps the old name (decisions.md, the design documents);
	// the application does not. The favicon file and its gradient ids are file
	// and element names, not words a person reads, and icon.test.ts refers to
	// them by those names.
	const ALLOWED = new Set(['lib/theme/icon.test.ts', 'lib/brand.test.ts', 'lib/brand.ts']);

	function files(dir: string, out: string[] = []): string[] {
		for (const entry of readdirSync(dir)) {
			const path = join(dir, entry);
			if (statSync(path).isDirectory()) files(path, out);
			else if (/\.(svelte|ts|html|css)$/.test(entry)) out.push(path);
		}
		return out;
	}

	/**
	 * The old name as a word. Two things are not it: "mxklab" contains "xklab"
	 * but is the new name, so a letter before it rules the match out; and the
	 * favicon is still called xklab-icon.svg, which a page has to link by that
	 * name.
	 */
	function oldName(text: string): boolean {
		return /(?<![A-Za-z])xklab/i.test(text.replace(/xklab-icon\.svg/g, ''));
	}

	it('recognises the old name and not the new one', () => {
		// The test of the test: a pattern that matched mxklab would fail every
		// run, and one that matched nothing would pass forever.
		expect(oldName('<title>xklab</title>')).toBe(true);
		expect(oldName('Xklab')).toBe(true);
		expect(oldName('<title>mxklab</title>')).toBe(false);
		expect(oldName('href="/xklab-icon.svg"')).toBe(false);
	});

	it('in the application source', () => {
		const offenders = files(SRC)
			.filter((f) => !ALLOWED.has(relative(SRC, f)))
			.filter((f) => oldName(readFileSync(f, 'utf8')))
			.map((f) => relative(UI, f));
		expect(offenders).toEqual([]);
	});

	it('in the favicon, outside its element ids', () => {
		const svg = readFileSync(join(UI, 'static', 'xklab-icon.svg'), 'utf8');
		const words = svg.replace(/id="xklab-(light|dark)"/g, '').replace(/#xklab-(light|dark)/g, '');
		expect(oldName(words)).toBe(false);
	});
});

import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

/**
 * The favicon carries the wordmark's colours, and it has to carry them as
 * literal hex: a favicon is rendered by the browser chrome, outside the
 * document, so no custom property from theme.css reaches it. That makes the
 * icon the one place in the app that duplicates a palette instead of
 * referencing it — W28's "no component hardcodes a hex colour" cannot apply
 * here, and the tokens test cannot see this file either, because it scans
 * .svelte/.css/.ts and the icon is .svg.
 *
 * So the duplication is real and the only question is whether it stays true.
 * Nothing about a stale favicon looks wrong: it renders, at 16 pixels, in a
 * palette that used to be current. This test is what turns that into a build
 * failure the moment a title token moves.
 */
const HERE = dirname(fileURLToPath(import.meta.url));
const CSS = readFileSync(join(HERE, 'theme.css'), 'utf8');
const SVG = readFileSync(join(HERE, '..', '..', '..', 'static', 'xklab-icon.svg'), 'utf8');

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

/** The five wordmark colours of one palette, in letter order. */
function titleColours(selector: string): string[] {
	const body = block(CSS, selector);
	return [1, 2, 3, 4, 5].map((n) => {
		const m = body.match(new RegExp(`--title-${n}\\s*:\\s*([^;]+);`));
		if (!m) throw new Error(`${selector} does not define --title-${n}`);
		return m[1].trim().toLowerCase();
	});
}

/** The stop colours of one gradient in the icon, in document order. */
function gradientStops(id: string): string[] {
	const at = SVG.indexOf(`id="${id}"`);
	expect(at, `the icon has no gradient ${id}`).toBeGreaterThan(-1);
	const end = SVG.indexOf('</linearGradient>', at);
	return [...SVG.slice(at, end).matchAll(/stop-color="([^"]+)"/g)].map((m) =>
		m[1].trim().toLowerCase()
	);
}

describe('the favicon carries the wordmark palette', () => {
	// The light palette is the bare :root; the dark one is what a dark tab
	// strip gets. Sand shares the page with the header rather than the chrome,
	// and its wordmark is a third set — the icon does not try to follow it,
	// because a favicon cannot know which theme the app is in.
	it.each([
		['xklab-light', ':root'],
		['xklab-dark', ":root[data-theme='dark']"]
	])('%s matches %s', (id, selector) => {
		expect(gradientStops(id)).toEqual(titleColours(selector));
	});

	it('runs the hues in reading order, left to right', () => {
		// x is --title-1 and b is --title-5 (WORDMARK in lib/brand.ts, after the "m"), and the
		// trace spans x=2 to x=22. If the gradient ran the other way the icon
		// and the logotype would disagree about which end is rose — visible
		// only if you had both in front of you, which nobody does.
		for (const id of ['xklab-light', 'xklab-dark']) {
			const at = SVG.indexOf(`id="${id}"`);
			const decl = SVG.slice(at, SVG.indexOf('>', at));
			expect(decl, `${id} must be in user space to align with the trace`).toContain(
				'gradientUnits="userSpaceOnUse"'
			);
			expect(decl).toContain('x1="2"');
			expect(decl).toContain('x2="22"');
		}
	});

	it('stops are evenly spaced across the five hues', () => {
		const offsets = [...SVG.matchAll(/offset="([^"]+)"/g)].map((m) => Number(m[1]));
		expect(offsets).toEqual([0, 0.25, 0.5, 0.75, 1, 0, 0.25, 0.5, 0.75, 1]);
	});

	it('the dark palette is selected by preference, not by chance', () => {
		// Without the media query the file still renders — in the light set,
		// on every ground. That is the silent half of this feature.
		expect(SVG).toContain('@media (prefers-color-scheme: dark)');
		expect(SVG).toMatch(/@media \(prefers-color-scheme: dark\)[^}]*\{[^}]*url\(#xklab-dark\)/);
	});

	it('is the icon the app actually links, from app.html', () => {
		// app.html and not a route: a <svelte:head> link exists only after
		// hydration, and the browser asks for the icon with its first request.
		// The build showed this - index.html went out with no rel="icon" at
		// all, so the browser fell back to a 404 on /favicon.ico.
		const html = readFileSync(join(HERE, '..', '..', 'app.html'), 'utf8');
		expect(html).toMatch(/<link[^>]+rel="icon"[^>]+xklab-icon\.svg/);
		// The SvelteKit starter's logo, replaced rather than left beside it.
		expect(html).not.toContain('favicon.svg');
	});
});

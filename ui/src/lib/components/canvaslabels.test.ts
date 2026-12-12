import { describe, expect, it } from 'vitest';
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

/** A canvas is a picture to a screen reader, and says nothing unless it is given a role and a name (WCAG 1.1.1). The point lane's canvas takes clicks and is the exception: its landmarks are the handles and the list of the lane. */
const HERE = dirname(fileURLToPath(import.meta.url));
describe('signal canvases', () => {
	for (const file of readdirSync(HERE).filter((f) => f.endsWith('.svelte') && f !== 'PointLane.svelte')) {
		const text = readFileSync(join(HERE, file), 'utf8');
		for (const m of text.matchAll(/<canvas\b[^>]*>/g)) {
			it(`${file}: <canvas> has role="img" and an aria-label`, () => {
				expect(m[0]).toMatch(/role="img"/);
				expect(m[0]).toMatch(/aria-label=/);
			});
		}
	}
});

describe('the page error line', () => {
	it('is an alert, so that a screen reader hears what the page could not do (a device that cannot play, nothing to play)', () => {
		const card = readFileSync(join(HERE, 'ViewCard.svelte'), 'utf8');
		expect(card).toMatch(/\{#if view\.error\}<p class="error" role="alert">/);
	});
});

describe('focus indicators', () => {
	it('the lane menu keeps a real focus outline: a hover tint is not 3:1 (WCAG 2.4.7, 1.4.11)', () => {
		const menu = readFileSync(join(HERE, 'LaneMenu.svelte'), 'utf8');
		expect(menu).toMatch(/button:focus-visible\s*\{[^}]*outline:\s*2px solid var\(--accent\)/);
		expect(menu).not.toMatch(/button:focus-visible[^{]*\{[^}]*outline:\s*none/);
	});
});

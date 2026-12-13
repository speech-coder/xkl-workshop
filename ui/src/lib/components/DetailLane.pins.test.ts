import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

/** The panel is a canvas, which the test environment does not have: the geometry is tested on `periodMarks` (waveform/periods.test.ts); this is the wiring. */
const here = dirname(fileURLToPath(import.meta.url));
const read = (f: string) => readFileSync(join(here, f), 'utf8');

describe('the detail lane draws the pins (design 21)', () => {
	const lane = read('DetailLane.svelte');
	it('takes the pins, draws periodMarks in both pin colours under the cursor line, and redraws when they change', () => {
		expect(lane).toMatch(/pins = \[\]/);
		expect(lane).toContain('periodMarks(pins,');
		expect(lane).toContain("'--pin-alt' : '--pin'");
		expect(lane).toMatch(/void \[[^\]]*\bmarks\b[^\]]*\]/);
		expect(lane.indexOf('periodMarks(pins,')).toBeLessThan(lane.indexOf('if (cursorSample !== null) {\n\t\t\tconst cursorX'));
	});
	it('draws an inferred peak\'s lines dashed, and the solid ticks and the cursor line solid again', () => {
		expect(lane).toMatch(/m\.hidden\) g\.setLineDash\(\[2, 2\]\)/);
		expect(lane.indexOf('g.setLineDash([2, 2])')).toBeLessThan(lane.indexOf('g.setLineDash([])'));
	});
	it('names the canvas with the tags, so a screen reader has the periods', () => {
		expect(lane).toContain('aria-label={plotLabel(name, marks)}');
	});
	it('takes its geometry from the panel\'s timeline', () => {
		expect(lane).toMatch(/periodMarks\(pins, \{ view,/);
	});
	it('the card hands it the pins', () => {
		expect(read('ViewCard.svelte')).toMatch(/<DetailLane[^>]*pins=\{view\.pins\}/s);
	});
});

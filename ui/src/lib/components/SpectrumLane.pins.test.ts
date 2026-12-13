import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

/** The plot's pixels are drawn on a canvas, which the test environment does not have: what is tested here is the wiring, and the geometry is tested on `pinMarks` (spectrum/plot.test.ts). */
const here = dirname(fileURLToPath(import.meta.url));
const read = (f: string) => readFileSync(join(here, f), 'utf8');

describe('the spectrum lane draws the pins (design 21)', () => {
	const lane = read('SpectrumLane.svelte');
	it('takes the pins and draws them from pinMarks, in both pin colours, and redraws when they change', () => {
		expect(lane).toMatch(/pins = \[\]/);
		expect(lane).toContain('pinMarks(pins,');
		expect(lane).toContain('labelRows(marks');
		expect(lane).toContain('maxLabelRows(plotH)');
		expect(lane).toContain("'--pin-alt' : '--pin'");
		expect(lane).toMatch(/void \[[^\]]*\bpins\b[^\]]*\]/);
	});
	it('the card hands it the pins, and only F0 when no envelope is shown (no peaks are marked then)', () => {
		const card = read('ViewCard.svelte');
		expect(card).toContain('pins={view.mode');
		expect(card).toContain("p.label === 'F0'");
	});
});

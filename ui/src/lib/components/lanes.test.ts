import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

/**
 * Structural rules about the lanes that no unit test can reach, because they
 * are about the DOM the components produce rather than about a function.
 *
 * Both were live defects: the wheel and the click each worked over the
 * waveform alone, because each was bound in the lane that happened to be
 * written first.
 */
const HERE = dirname(fileURLToPath(import.meta.url));
const ROUTE = join(HERE, '..', '..', 'routes', '+page.svelte');

const read = (f: string) => readFileSync(join(HERE, f), 'utf8');
const lanes = readdirSync(HERE).filter((f) => f.endsWith('Lane.svelte'));

/** Lanes whose x axis is time. The formant lane's track is a readout. */
const TIME_LANES = ['WaveformLane.svelte', 'TimeLane.svelte', 'TierLane.svelte', 'SpectrogramLane.svelte'];

describe('the lanes agree about what a track is', () => {
	it('finds the lanes at all', () => {
		// Guards the rest: a broken scan would let every check below pass.
		expect(lanes.length).toBeGreaterThanOrEqual(5);
		for (const f of TIME_LANES) expect(lanes).toContain(f);
	});

	it('marks every time-positioned track with data-timeline', () => {
		// The click handler finds the track through this attribute. A lane
		// added without it is simply dead to the mouse - it still draws, and
		// nothing errors.
		for (const f of TIME_LANES) {
			expect(read(f), f).toMatch(/class="track"[^>]*data-timeline/);
		}
	});

	it('does not mark a track that is not a time axis', () => {
		// A click on the formant readout would otherwise seek to wherever a
		// dB label happened to sit.
		expect(read('FormantLane.svelte')).not.toContain('data-timeline');
	});
});

describe('the wheel and the click are bound once', () => {
	const route = readFileSync(ROUTE, 'utf8');

	it('binds them on the stack, not in a lane', () => {
		expect(route).toContain('onwheel={onWheel}');
		expect(route).toContain('onclick={onLaneClick}');
	});

	it('no lane binds the wheel', () => {
		// Bound in both places, a notch over the waveform would be counted
		// twice - which looks like an acceleration curve, not like a bug.
		for (const f of lanes) expect(read(f), f).not.toContain('onwheel');
	});

	it('no lane seeks on its own click', () => {
		// Same reasoning: two handlers would seek to two different samples,
		// and whichever ran last would win.
		for (const f of lanes) expect(read(f), f).not.toContain('onSeek');
	});

	it('leaves genuine controls their own click', () => {
		// TierLane's intervals are buttons and keep seeking to the boundary
		// they name; the stack handler skips anything inside a control.
		expect(read('TierLane.svelte')).toContain('onclick={() => onSelect(iv)}');
		expect(route).toContain("closest('button, a, input, select, textarea')");
	});
});

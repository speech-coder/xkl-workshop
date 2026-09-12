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

/**
 * Lanes whose x axis is the SHARED time axis, derived by exclusion rather than
 * listed.
 *
 * It was a list, and a list is the wrong shape here: a lane added and not
 * remembered is simply not checked, and the rules below are exactly the ones
 * whose absence is invisible - a lane with no `data-timeline` still draws, and
 * is merely dead to the mouse. Excluding by name means a new lane is covered
 * by default and has to argue its way out.
 */
const NOT_SHARED_TIME: Record<string, string> = {
	'FormantLane.svelte': 'a readout: its track has no axis at all',
	'SpectrumLane.svelte': 'frequency against dB, not time',
	'DetailLane.svelte': 'its own cursor-centred timeline, not the shared one'
};
const TIME_LANES = lanes.filter((f) => !(f in NOT_SHARED_TIME));

describe('the lanes agree about what a track is', () => {
	it('finds the lanes at all', () => {
		// Guards the rest: a broken scan would let every check below pass.
		expect(lanes.length).toBeGreaterThanOrEqual(5);
		expect(TIME_LANES.length).toBeGreaterThanOrEqual(4);
		// Every excluded name must still exist, or the exclusion is silently
		// covering nothing while a renamed lane goes unchecked.
		for (const f of Object.keys(NOT_SHARED_TIME)) expect(lanes).toContain(f);
	});

	it('marks every time-positioned track with data-timeline', () => {
		// The click handler finds the track through this attribute. A lane
		// added without it is simply dead to the mouse - it still draws, and
		// nothing errors.
		for (const f of TIME_LANES) {
			expect(read(f), f).toMatch(/class="track"[^>]*data-timeline/);
		}
	});

	it('the trace lane is treated as a time lane', () => {
		// Named explicitly because it is the newest, and because the energy
		// contour replacing a tier is exactly the kind of swap that loses a
		// rule the old component satisfied.
		expect(TIME_LANES).toContain('TraceLane.svelte');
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

/**
 * The formant text and the spectrum plot must describe the same peaks.
 *
 * They read one array from one slice, so the DATA cannot disagree - but the
 * text used to be truncated to four while the plot marked every peak, and at
 * many instants there are five or six. A reader matching arrows to labels
 * would have found two arrows with no chip.
 */
describe('the formant list and the spectrum markers agree', () => {
	const route = readFileSync(ROUTE, 'utf8');

	it('both read the same slice', () => {
		expect(route).toContain('peaks={slice.peaks}');
		expect(route).toContain('peaks={envelopeRep ? (slice?.peaks ?? []) : []}');
	});

	it('the formant lane no longer truncates by default', () => {
		// maxFormants 0 means "all". A non-zero default would silently
		// reintroduce the mismatch.
		expect(read('FormantLane.svelte')).toMatch(/maxFormants = 0\b/);
	});

	it('the plot labels its markers in the same order', () => {
		// F1..Fn ascending, which is how the formant lane numbers them.
		expect(read('SpectrumLane.svelte')).toContain('`F${i + 1}`');
	});

	it('the readings sit in the right column, above the plot they label', () => {
		// Placement, not styling. The formant text names the peaks the spectrum
		// plot marks - same array, same F1..Fn order - so it belongs above that
		// plot rather than at the foot of the time lanes, where matching a
		// label to its arrow cost a glance across the page.
		const columns = [...route.matchAll(/<div class="lanes">/g)].map((m) => m.index as number);
		expect(columns.length, 'the workspace should have two columns').toBe(2);
		const formant = route.indexOf('<FormantLane');
		const spectrum = route.indexOf('<SpectrumLane');
		expect(formant, 'FormantLane is not in the right column').toBeGreaterThan(columns[1]);
		expect(formant, 'FormantLane is not above SpectrumLane').toBeLessThan(spectrum);
	});

	it('DFT-only shows no peaks in either place', () => {
		// The dft representation returns none, and the plot is passed an
		// empty array explicitly - so neither invents markers the other
		// cannot label.
		expect(route).toContain('envelopeRep ? (slice?.peaks ?? []) : []');
	});
});

/**
 * Every lane on the shared time axis must show the cursor.
 *
 * The tier lanes did not, which made them the one place you could not see
 * where you were while reading a label against the waveform above it.
 */
/**
 * The two contour lanes. Both draw through TraceLane, and the ONE thing that
 * distinguishes them is the thing that is invisible when wrong.
 */
describe('the contour lanes', () => {
	const route = readFileSync(ROUTE, 'utf8');

	/** One <TraceLane …/> element, from its name attribute to its own close. */
	function laneProps(name: string): string {
		const at = route.indexOf(`name="${name}"`);
		expect(at, `there is no ${name} lane`).toBeGreaterThan(-1);
		const end = route.indexOf('/>', at);
		expect(end, `the ${name} lane is not self-closing`).toBeGreaterThan(at);
		return route.slice(at, end);
	}

	it('F0 treats zero as unvoiced, not as a pitch', () => {
		// Without gapBelow={0} the lane draws a line through every unvoiced
		// stretch, joining the pitch before a silence to the pitch after. It
		// looks like a contour, it is smooth, and it is a glide nobody spoke.
		// Nothing else in the stack would notice.
		expect(laneProps('f0')).toContain('gapBelow={0}');
	});

	it('energy does not suppress its own quiet end', () => {
		// The mirror image: dB values are negative, so a gapBelow copied
		// across from F0 would erase the whole lane.
		expect(laneProps('energy')).not.toContain('gapBelow');
	});

	it('F0 is fetched on its own, so a service without it costs one lane', () => {
		// One combined request would make the energy lane depend on an
		// analyzer that older services do not have (W22: capabilities are
		// discovered, not assumed).
		expect(route).toContain("analyze(item, [{ type: 'energy' }])");
		expect(route).toContain("analyze(item, [{ type: 'f0' }])");
	});

	it('the contours are shorter than the picture they support', () => {
		// The waveform and the spectrogram are what the page is FOR. A contour
		// lane tall enough to compete with them is a hierarchy stated by
		// accident, so this pins the relationship rather than the number.
		const heightOf = (f: string) => {
			const m = read(f).match(/height = (\d+)/);
			expect(m, `${f} declares no default height`).not.toBeNull();
			return Number(m![1]);
		};
		expect(heightOf('TraceLane.svelte')).toBeLessThan(heightOf('WaveformLane.svelte') / 2);
		expect(heightOf('TraceLane.svelte')).toBeLessThan(heightOf('SpectrogramLane.svelte') / 2);
	});

	it('both lanes label their y axis', () => {
		// A contour with no axis is a shape with no scale: you can see that
		// pitch rose, and not from what to what. Drawn on the canvas at the
		// left edge, as the waveform lane labels its amplitude - an axis
		// column beside the gutter would widen it, and the gutter width is
		// what makes sampleToX land on the same pixel in every lane.
		const src = read('TraceLane.svelte');
		expect(src).toContain('traceTicks(');
		expect(src, 'ticks are drawn but never labelled').toMatch(/fillText\(/);
	});

	it('the legend and the gridlines come from one range', () => {
		// Both must read the same derived `range`. Computing the legend from
		// the layer a second time would let it claim a span the axis does not
		// have - and traceRange pads a flat layer, so they would differ on the
		// very case where a reader most needs the number.
		const src = read('TraceLane.svelte');
		expect(src).toContain('rangeLabel(range.min, range.max');
		expect(src).toContain('traceTicks(min, max, tickCountFor(height))');
	});

	it('layers are selected by type, not by position', () => {
		// res.layers[0] is correct until a second analysis is added to a
		// request, and then it is silently the wrong layer.
		expect(route).toContain("res.layers.find((l) => l.type === 'energy')");
		expect(route).toContain("res.layers.find((l) => l.type === 'f0')");
		expect(route).not.toContain('res.layers[0]');
	});
});

describe('every time lane draws the cursor', () => {
	for (const f of TIME_LANES) {
		it(`${f.replace('.svelte', '')} takes a cursor and draws it`, () => {
			const src = read(f);
			expect(src, `${f} does not accept cursorSample`).toContain('cursorSample');
			// Either a positioned element or a stroke in the cursor's colour -
			// the DOM lanes do the first, the canvas lanes the second.
			const drawn = src.includes('class="cursor"') || src.includes('--wave-cursor');
			expect(drawn, `${f} accepts a cursor but never draws one`).toBe(true);
		});
	}

	it('the formant lane does not, because it has no time axis', () => {
		expect(read('FormantLane.svelte')).not.toContain('class="cursor"');
	});
});

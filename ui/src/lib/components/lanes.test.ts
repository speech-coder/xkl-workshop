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
// What the page did is in three files now (design 15, WR1 and WR2): the page that hosts a view, the card that draws it (its template), and the
// controller that holds its state and what is done to it. A test reads the one it is about: the card for what is drawn (which props a lane is
// given), the controller for what is done. Where a name is held (`view.x` in the card, `this.x` in the controller) is not what they are about,
// so either is read as the bare name the page used to be written with.
const CONTROLLER = join(HERE, '..', 'view', 'controller.svelte.ts');
const CARD = join(HERE, 'ViewCard.svelte');
const bare = (text: string) => text.replace(/(?<![\w$.])(?:view|this)\./g, '');
const templateSource = () => bare(readFileSync(CARD, 'utf8'));
const logicSource = () => bare(readFileSync(CONTROLLER, 'utf8'));
const pageSource = templateSource;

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

	it('the point lane is treated as a time lane', () => {
		expect(TIME_LANES).toContain('PointLane.svelte');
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
	const route = pageSource();
	const logic = logicSource();

	it('binds them on the stack, not in a lane', () => {
		expect(route).toContain('onWheel(e)');
		expect(route).toContain('onLaneClick(e)');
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
		expect(read('TierLane.svelte')).toMatch(/onclick=\{[^}]*selectClick\(e, iv, box\)/); // the behaviour is in TierLane.svelte.test.ts
		expect(logic).toContain("closest('button, a, input, select, textarea')");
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
	const route = pageSource();
	const logic = logicSource();

	it('both read the same slice', () => {
		// One array, one slice. With two envelopes on screen this matters more
		// than it did with one: `slice` points at whichever curve owns the
		// peaks, and if the plot took its markers from anywhere else the
		// arrows would belong to one curve and the chips to the other.
		expect(route).toContain('peaks={slice?.peaks ?? []}');
		expect(route).toContain("peaks={mode === 'none' ? [] : (slice?.peaks ?? [])}");
	});

	it('the markers are drawn on the curve they are maxima of', () => {
		// Marking both curves would put two arrows on one formant, and the
		// formant lane could not say which set it had listed.
		expect(route).toContain("peaksOn={lpcSlice ? 'lpc' : smoothedSlice ? 'smoothed' : 'none'}");
		expect(read('SpectrumLane.svelte')).toContain("peaksOn !== 'none'");
	});

	it('the legend is the control, so the modes can be found without the keys', () => {
		// The keys are the original's and they stay, but nothing on screen
		// named them: a reader had no way to discover that s, l and L exist.
		// Ticking a box beside the curve's own name needs no documentation.
		const lane = read('SpectrumLane.svelte');
		expect(lane).toContain('type="checkbox"');
		expect(lane).toContain("onToggle('smoothed'");
		expect(lane).toContain("onToggle('lpc'");
		// The lane reports; the route owns the mode.
		expect(lane).not.toMatch(/\bmode\s*=/);
		expect(route).toContain('onToggle={(which, on) =>');
	});

	it('the boxes follow what was requested, not what has arrived', () => {
		// Bound to the curve data instead, every cursor move would blink them
		// off and on again while the next slice was in flight.
		expect(route).toContain('showSmoothed={envelopeShown.smoothed}');
		expect(route).toContain('showLpc={envelopeShown.lpc}');
	});

	it('the mode has one encoding, converted in one place', () => {
		// The enum and the two booleans carry the same fact. A second
		// conversion written inline is how they start to disagree.
		expect(logic).toContain('envelopeFlags(mode)');
		expect(route).toContain('mode = envelopeMode(');
	});

	it('LPC owns the peaks whenever it is on screen', () => {
		// It is the pole model: its maxima ARE its formant estimates, which is
		// what you turned it on to read. The rule has to be stated somewhere,
		// and a ternary in the markup is where it is enforced.
		const at = route.indexOf('peaksOn=');
		expect(at).toBeGreaterThan(-1);
		expect(route.slice(at, at + 80)).toMatch(/lpcSlice \? 'lpc'/);
	});

	it('the readings lane keeps its height whatever it has to show', () => {
		// It wraps a variable number of chips, and the peak count changes
		// between adjacent frames - so every cursor move used to resize it and
		// shove the spectrum plot below up or down the page.
		const lane = read('FormantLane.svelte');
		expect(lane).toMatch(/height:\s*calc\(/);
		expect(lane).toContain('box-sizing: border-box');
		// Scrolls rather than clips: losing a formant silently is worse than
		// a scrollbar.
		expect(lane).toContain('overflow-y: auto');
	});

	it('the readings lane is always rendered', () => {
		// Within half a window of either end there is no slice. Hiding the
		// lane there was the largest jump of all.
		//
		// Comments are stripped first: this is an assertion about the markup,
		// and a prose mention of `{#if slice}` explaining why it is gone would
		// otherwise fail it.
		const markup = route.replace(/<!--[\s\S]*?-->/g, '');
		expect(markup).not.toContain('{#if slice}');
		expect(markup).toContain('f0Hz={slice ? slice.f0_hz : null}');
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
		expect(route).toContain("mode === 'none' ? []");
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
	const route = pageSource();
	const logic = logicSource();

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
		expect(logic).toContain("analyze(item, [{ type: 'energy' }])");
		expect(logic).toContain("analyze(item, [{ type: 'f0' }])");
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
		expect(logic).toContain("res.layers.find((l) => l.type === 'energy')");
		expect(logic).toContain("res.layers.find((l) => l.type === 'f0')");
		expect(logic).not.toContain('res.layers[0]');
	});
});

/**
 * Point tiers are most of the annotation in this corpus and were none of the
 * display: the richest LaMIT level has two interval tiers and EIGHT point
 * tiers, and the reader counted them and moved on.
 */
describe('the annotation levels are all drawn', () => {
	const route = pageSource();
	const logic = logicSource();

	it('point tiers are rendered, not tallied', () => {
		expect(route).toContain('<PointLane');
		// The old surface said how many it was NOT showing. A count of what a
		// reader cannot see is not a feature.
		expect(route).not.toContain('point_tiers_skipped');
	});

	it('a landmark is a tick, never a span', () => {
		// Giving it a width invites reading a duration into it that nobody
		// annotated. TierLane positions boxes; this one strokes lines.
		const lane = read('PointLane.svelte');
		expect(lane).not.toContain('spanToWidth');
		expect(lane).toContain('g.stroke()');
	});

	it('the canvas measures its own labels', () => {
		// The thinning module cannot know the font, and a guessed width is
		// how labels either overlap or vanish for no visible reason.
		expect(read('PointLane.svelte')).toContain('g.measureText');
	});

	it('both kinds of tier step by the same rule', () => {
		// Spans and instants look like different problems and are not: each
		// offers a sorted list of samples the cursor can land on. Two
		// implementations would drift, and the two lanes would stop behaving
		// alike under the same key.
		expect(logic).toContain("from '$lib/tiers/step'");
		for (const f of ['TierLane.svelte', 'PointLane.svelte']) {
			expect(read(f), f).toContain('StepButtons');
			expect(read(f), f).toContain('onStep');
		}
	});

	it('the stepped tier is marked, because ten lanes can be on screen', () => {
		// "Which one does < move" cannot be guessed from an unmarked stack.
		for (const f of ['TierLane.svelte', 'PointLane.svelte']) {
			expect(read(f), f).toContain('class:active');
		}
		expect(route).toContain('active={steppingTier === tier.name}');
	});

	it('the ends of a tier are visible, not discovered by pressing', () => {
		// A key that does nothing reads as broken. The buttons disable.
		expect(route).toContain('canStepBack={canStep(tier.name, -1)}');
		expect(read('StepButtons.svelte')).toContain('disabled={!canBack}');
	});

	it('the active lane is outlined, not merely recoloured', () => {
		// Stacked lanes drop their top border so neighbours do not draw a
		// double rule, and a border that is not there cannot be recoloured -
		// the active lane was missing its top edge. An outline is drawn on
		// all four sides and takes up no space, so marking a lane active
		// never nudges the stack by a pixel.
		for (const f of ['TierLane.svelte', 'PointLane.svelte']) {
			const src = read(f);
			expect(src, f).toMatch(/\.active \{[^}]*outline:/);
			expect(src, f).toContain('outline-offset: -1px');
		}
	});

	it('the spectrum is captioned with the annotation it belongs to', () => {
		// Stepping a tier re-analyses the slice, and the question that follows
		// is always "of what?". Without the caption the plot changes and the
		// reader looks back up the stack to find out where they landed.
		expect(route).toContain('annotations={sliceCaptions}');
		const lane = read('SpectrumLane.svelte');
		expect(lane).toContain('annotation.tier');
		expect(lane).toContain('annotation.text');
		// In the annotation ink - the colour its own ticks are drawn in.
		expect(lane).toMatch(/\.annotation \{[^}]*var\(--wave-progress\)/);
	});

	it('the caption names the word, the smallest label and the stepped tier, not every tier', () => {
		// Ten lanes can be on screen; naming all of them beside the plot
		// would be a second copy of the stack rather than a caption for it.
		// What it names is decided in tiers/caption.ts, tested there.
		expect(logic).toContain('sliceCaption(labelTiers, cursorSample, activeTier ? cursorAnnotation : null)');
		// The stepped tier only once the reader has chosen one, not the first-tier fallback.
		expect(logic).toMatch(/activeTier \? cursorAnnotation : null/);
		expect(logic).toContain('if (!steppingTier || cursorSample === null) return null;');
	});

	it('the end of a selected interval is a thin line in every lane on the time axis, in its own colour', () => {
		// Every lane that shares the time axis (not the spectrum, the formants or the detail view, which
		// have their own), from a token every palette defines (tokens.test.ts proves that): a stroke in
		// the canvas lanes, a positioned element in the DOM lanes. Never the cursor's colour.
		for (const f of TIME_LANES) {
			const src = read(f);
			expect(src, `${f} does not take endSample`).toContain('endSample');
			expect(src, `${f} does not draw it in --interval-end`).toContain('--interval-end');
			expect(src, `${f} draws it in the cursor's colour`).not.toMatch(/end[A-Za-z]*[^;]{0,200}--wave-cursor/);
		}
		for (const f of Object.keys(NOT_SHARED_TIME)) {
			expect(read(f), `${f} is not on the time axis`).not.toContain('endSample');
		}
		// the page selects it with an interval and drops it by the cursor's rule
		expect(logic).toContain('intervalEnd = { start: iv.start_sample, end: iv.end_sample };');
		expect(logic).toContain('endMarkAfterMove(intervalEnd, cursorSample)');
		// ...and passes it to every one of them: the waveform, the spectrogram, the time lane, the two
		// traces, and the two kinds of tier
		for (const lane of ['WaveformLane', 'SpectrogramLane', 'TimeLane', 'TraceLane', 'TierLane', 'PointLane']) {
			const uses = [...route.matchAll(new RegExp('<' + lane + '\\b[\\s\\S]*?/>', 'g'))].map((m) => m[0]);
			expect(uses.length, lane).toBeGreaterThan(0);
			for (const u of uses) expect(u, lane).toContain('endSample={intervalEnd ? otherOf(intervalEnd) : null}');
		}
	});

	it('a double-click on a label, a boundary or a landmark does what a right click does', () => {
		expect(read('TierLane.svelte')).toContain('ondblclick={(e) => !onInsertAt && !onDeleteClick && openAt(e, iv, box.clippedLeft)}');
		expect(route).toContain('onBoundaryOpen={(bd) => openBoundary(tier, bd.sample)}');
		expect(route).toContain('(sample) => labelLandmarkByMouse(tier, sample)');
		expect(read('PointLane.svelte')).toContain('ondblclick={onDoubleClick}');
	});

	it('asks for a time in a dialog of its own, never window.prompt', () => {
		// window.prompt is titled by the engine; in the desktop window it read
		// "JavaScript - wails://localhost/". The page's own dialog has a title it chose.
		expect(route).not.toMatch(/window\.(prompt|alert|confirm)/);
		expect(route).toMatch(/^<GoToTime\s+open=\{gotoOpen\}/m);
		expect(read('GoToTime.svelte')).toContain('<h2 id="{uid}-title">Go to time</h2>');
		// The dialog is told how long the recording is, from the same timeline the lanes draw.
		expect(route).toMatch(/<GoToTime\s+open=\{gotoOpen\}\s+durationMs=\{[^<]*timeline\.totalSamples \/ timeline\.sampleRate/);
	});

	it('the tier stack scrolls instead of pushing the plots off the page', () => {
		// An arbitrary number of tiers cannot all be on screen, and the
		// waveform, spectrogram and spectrum are what the page is for - so the
		// annotation stack is the part that gives way. Sized against the
		// viewport, because the corpus decides the tier count and the window
		// decides the room, and only one of those is knowable here.
		expect(route).toContain('data-tier-scroll');
		expect(route).toMatch(/\.tiers \{[^}]*overflow-y: auto/);
		expect(route).toMatch(/max-height: clamp\([^)]*vh/);
	});

	it('a scrollable stack owns the wheel outright', () => {
		// W23's one exception. A region with a scrollbar that ignores the
		// wheel is broken by every expectation a reader brings to a page.
		//
		// Ownership must NOT depend on how far it has scrolled: absorbing the
		// wheel only while there was room left meant that reaching the bottom
		// and carrying on handed the same gesture to the cursor, and the time
		// line jumped mid-scroll.
		expect(logic).toContain('ownsWheel(box)');
		expect(logic).not.toContain('event.deltaY)');
		expect(logic).toContain("closest?.('[data-tier-scroll]')");
	});

	it('the stepped tier is scrolled into view', () => {
		// The scroller made a hole: with ten tiers and six visible, pressing
		// < on a tier scrolled away moved the cursor and showed nothing.
		expect(logic).toContain("scrollIntoView({ block: 'nearest' })");
		for (const f of ['TierLane.svelte', 'PointLane.svelte']) {
			expect(read(f), f).toContain('data-tier={name}');
		}
	});

	it('both kinds of tier come from the selected level', () => {
		expect(logic).toContain('set.point_tiers');
		expect(logic).toContain('tierSets[tierSetIndex]');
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

describe('the toolbar and the find bar are there for a level of landmark lanes alone', () => {
	it('their block is gated on either kind of lane, not on interval lanes only', () => {
		const route = pageSource();
		const at = route.indexOf('<EditToolbar');
		expect(at).toBeGreaterThan(0);
		const gate = route.slice(route.lastIndexOf('{#if', at), at);
		// the gate is `toolbarShown`, fed with the number of lanes of either kind (`laneCount`), not of interval lanes only
		expect(gate).toContain('toolbarShown');
		expect(gate).toContain('laneCount');
		expect(read('ViewCard.svelte')).toMatch(/laneCount = \$derived\(view\.labelTiers\.length \+ view\.pointTiers\.length\)/);
		// and the search bar is inside that same block
		const bar = route.indexOf('<SearchBar');
		expect(bar).toBeGreaterThan(at);
		expect(route.slice(at, bar)).not.toMatch(/\{\/if\}\s*\n\s*<!-- One scroller/);
	});
	it('has New annotation in the card header, with the state of newAnnotationButton, and not in the toolbar', () => {
		const card = read('ViewCard.svelte');
		const header = card.slice(card.indexOf('<header>'), card.indexOf('</header>'));
		expect(header).toContain('aria-label="New annotation"');
		expect(header).toContain('newButton.off');
		expect(read('EditToolbar.svelte')).not.toMatch(/New annotation…|newAnnotation|onNew/);
	});
});

describe('the signal lanes are marked for the Insert tool', () => {
	it('the waveform, the spectrogram and the traces carry data-signal, and the time ruler and the label lanes do not', () => {
		for (const f of ['WaveformLane.svelte', 'SpectrogramLane.svelte', 'TraceLane.svelte']) expect(read(f), f).toMatch(/data-signal/);
		for (const f of ['TimeLane.svelte', 'TierLane.svelte', 'PointLane.svelte']) expect(read(f), f).not.toMatch(/data-signal/);
	});
	it('each names its track, which the tip over the signal reads to know what to say (W137)', () => {
		expect(read('WaveformLane.svelte')).toMatch(/data-signal="waveform"/);
		expect(read('SpectrogramLane.svelte')).toMatch(/data-signal="spectrogram"/);
		expect(read('TraceLane.svelte')).toMatch(/data-signal=\{name\}/);
	});
});

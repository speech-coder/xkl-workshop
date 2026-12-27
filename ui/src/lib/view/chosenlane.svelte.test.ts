// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import { createTimeline } from '$lib/timeline/timeline';
import type { Track } from '$lib/tracks/tracks';

const RATE = 16000;
const words = { item: 1, name: 'word', intervals: [{ t0_s: 0, t1_s: 1, text: 'a' }, { t0_s: 1, t1_s: 3, text: 'b' }, { t0_s: 3, t1_s: 10, text: 'c' }] };
const phones = { item: 2, name: 'phone', intervals: [{ t0_s: 0, t1_s: 2, text: 'x' }, { t0_s: 2, t1_s: 10, text: 'y' }] };
const burst = { item: 3, name: 'burst', points: [{ t_s: 0.5, text: 'p' }, { t_s: 4, text: 'q' }] };
const SET = { source: 'r.annot.json', variant: 'v', revision: 1, sample_rate: RATE, schema_id: 's', xmax_s: 10, tiers: [words, phones], point_tiers: [burst] };
vi.mock('$lib/api/client', async (orig) => ({
	...(await orig<typeof import('$lib/api/client')>()),
	listCorpus: async () => [],
	userSettings: async () => null,
	annotationSchemas: async () => ({ schemas: [], canCreate: true, problems: [] }),
	tiersFor: async () => ({ sets: [SET], skipped: [] })
}));

import { AppContext } from './app.svelte';
import { ViewController } from './controller.svelte';

let stop: () => void;
let view: ViewController;

beforeEach(async () => {
	vi.stubGlobal('fetch', () => new Promise(() => {}));
	stop = $effect.root(() => {
		view = new ViewController(new AppContext());
	});
	flushSync();
	view.shown = new Set<Track>(['annotations']);
	view.selected = 'r.wav';
	await view.loadTiers('r.wav');
	view.laneWidth = 1000;
	view.timeline = createTimeline(RATE, 160000, 1000);
	flushSync();
});
afterEach(() => {
	stop();
	vi.unstubAllGlobals();
});
const press = (k: string) => {
	view.onKeydown(new KeyboardEvent('keydown', { key: k, code: 'Key' + k.toUpperCase(), cancelable: true }));
	flushSync();
};

describe('the lane chosen to look at (design 19, §1.2)', () => {
	it('is none at first, and has no boundary lines', () => {
		expect(view.chosenLane).toBeNull();
		expect(view.chosenSamples).toEqual([]);
	});

	it('a click on a lane name in View chooses it, and the same click again chooses none', () => {
		view.toggleViewLane(1);
		expect(view.chosenLane).toBe(1);
		view.toggleViewLane(2);
		expect(view.chosenLane).toBe(2);
		view.toggleViewLane(2);
		expect(view.chosenLane).toBeNull();
	});

	it('the lines are the lane\'s boundaries, once each (the end of one interval is the start of the next)', () => {
		view.toggleViewLane(1);
		expect(view.chosenSamples).toEqual([1 * RATE, 3 * RATE]);
	});

	it('the lines are the edges of what the lane draws: an unlabelled interval is not drawn in View, so its edges are not lines', () => {
		view.toggleViewLane(1);
		const drawn = view.chosenSamples;
		view.setEditMode(true);
		flushSync();
		// Edit draws the unlabelled intervals as well, and the lane has none here, so the same lines
		expect(view.chosenSamples).toEqual(drawn);
	});

	it('a choice made in one annotation is not a choice in another, whose lane of the same number is another lane', () => {
		view.toggleViewLane(2);
		expect(view.chosenLane).toBe(2);
		const was = view.tierSets[0];
		view.tierSets = [{ ...was, source: 'other.annot.json' }];
		flushSync();
		expect(view.chosenLane).toBeNull();
		view.tierSets = [was];
		flushSync();
		expect(view.chosenLane).toBe(2);
	});

	it('coming out of Edit leaves no lane chosen if none was chosen going in', () => {
		view.setEditMode(true);
		flushSync();
		view.chooseEditLane(2);
		view.setEditMode(false);
		flushSync();
		expect(view.chosenLane).toBeNull();
	});

	it('the lines of a landmark lane are its points, in order', () => {
		view.toggleViewLane(3);
		expect(view.chosenSamples).toEqual([0.5 * RATE, 4 * RATE]);
	});

	it('y steps to the next lane in the order they are drawn and wraps to the first; Y chooses none', () => {
		press('y');
		expect(view.chosenLane).toBe(1);
		press('y');
		expect(view.chosenLane).toBe(2);
		press('y');
		expect(view.chosenLane).toBe(3);
		press('y');
		expect(view.chosenLane).toBe(1); // wraps: the next after the last point lane is the first lane
		press('Y');
		expect(view.chosenLane).toBeNull();
	});

	it('is the lane being edited in Edit mode, and keeps what was chosen going in and coming out', () => {
		view.toggleViewLane(2);
		view.setEditMode(true);
		flushSync();
		expect(view.editLane).toBe(2);
		expect(view.chosenLane).toBe(2);
		view.chooseEditLane(1);
		flushSync();
		expect(view.chosenLane).toBe(1);
		view.setEditMode(false);
		flushSync();
		expect(view.chosenLane).toBe(1);
	});

	it('in Edit a click on the name does nothing (an edit always has a lane) and Y says so', () => {
		view.setEditMode(true);
		flushSync();
		const was = view.chosenLane;
		view.toggleViewLane(was as number);
		expect(view.chosenLane).toBe(was);
		press('Y');
		expect(view.chosenLane).toBe(was);
		expect(view.saveNote?.text).toMatch(/Pick a lane to edit/);
	});

	it('choosing a lane makes it the stepping lane too: one lane, not two (W139, reverses W120\'s independence)', () => {
		view.toggleViewLane(2);
		expect(view.steppingTier).toBe('phone');
		view.nextLane();
		expect(view.chosenLane).toBe(3);
		expect(view.steppingTier).toBe('burst');
	});
});

describe('one lane in View: the choice, the stepping lane and the selection agree (W139)', () => {
	const tier = (item: number) => view.labelTiers.find((t) => t.item === item)!;
	const iv = (item: number, label: string) => tier(item).intervals.find((x) => x.label === label)!;

	it('stepping in another lane while one is chosen moves the choice there', () => {
		view.toggleViewLane(1);
		view.stepTier('phone', 1);
		expect(view.chosenLane).toBe(2);
		expect(view.steppingTier).toBe('phone');
	});

	it('stepping with no lane chosen chooses none: "none" stays until the reader chooses', () => {
		view.stepTier('phone', 1);
		expect(view.chosenLane).toBeNull();
		expect(view.steppingTier).toBe('phone');
	});

	it('choosing another lane lets go of the selection and its end line in the old one; the cursor stays', () => {
		view.selectLabel(tier(1), iv(1, 'b'));
		flushSync();
		expect(view.intervalEnd).not.toBeNull();
		const cursor = view.cursorSample;
		view.toggleViewLane(2);
		expect(view.selectedRef).toBeNull();
		expect(view.intervalEnd).toBeNull();
		expect(view.cursorSample).toBe(cursor);
	});

	it('choosing none lets go of the selection too', () => {
		view.selectLabel(tier(1), iv(1, 'b'));
		view.noLane();
		expect(view.chosenLane).toBeNull();
		expect(view.selectedRef).toBeNull();
		expect(view.intervalEnd).toBeNull();
	});

	it('a selection in the lane chosen stays, and so does its end line', () => {
		view.selectLabel(tier(1), iv(1, 'b'));
		view.chooseViewLane(1);
		expect(view.selectedRef).toMatchObject({ item: 1 });
		expect(view.intervalEnd).toEqual({ start: 1 * RATE, end: 3 * RATE });
	});

	it('a landmark selected in another lane goes when the choice moves', () => {
		const burst = view.pointTiers.find((t) => t.item === 3)!;
		view.selectLandmark(burst, Math.round(0.5 * RATE));
		expect(view.selectedPoint).toMatchObject({ item: 3 });
		view.chooseViewLane(1);
		expect(view.selectedPoint).toBeNull();
	});

	it('a match of Find is gone to as a click: its lane is chosen, so its selection is never in a lane not chosen (review)', () => {
		const b = iv(1, 'b');
		view.goToMatch({ lane: 'word', item: 1, kind: 'interval', id: b.id, index: 1, start: b.start_sample, end: b.end_sample, label: 'b' });
		expect(view.chosenLane).toBe(1);
		expect(view.selectedRef).toMatchObject({ item: 1, id: b.id });
		expect(view.intervalEnd).toEqual({ start: b.start_sample, end: b.end_sample });
	});

	it('a lane is moved to by its number where it is known, not by its name: two lanes may share one (review)', () => {
		view.chooseViewLane(2);
		view.setActiveTier('word', 3);
		expect(view.chosenLane).toBe(3);
	});

	it('a step key along the chosen lane keeps it chosen, even when another lane has its name (review)', () => {
		const burst = view.pointTiers.find((t) => t.item === 3)!;
		// a landmark lane named as the interval lane 1, to stand for two lanes that share a name
		burst.name = 'word';
		view.chooseViewLane(3);
		view.selectLandmark(burst, Math.round(0.5 * RATE));
		view.stepTier(view.steppingTier, 1);
		expect(view.chosenLane).toBe(3);
		expect(view.selectedPoint).toMatchObject({ item: 3 });
	});

	it('choosing the lane already chosen lets go of nothing, an end line with no selected interval included (review)', () => {
		view.chooseViewLane(1);
		view.intervalEnd = { start: 100, end: 200 };
		view.chooseViewLane(1);
		expect(view.intervalEnd).toEqual({ start: 100, end: 200 });
	});

	it('in View with a lane chosen the step keys go along it, whatever the last stepped lane was (a switch of annotation set) (review)', () => {
		view.chooseViewLane(1);
		view.activeTier = 'phone'; // as a step in another annotation set leaves it
		expect(view.steppingTier).toBe('word');
	});

	it('leaving Edit into the lane chosen before keeps its selection, and lets go of one left in another lane (review)', () => {
		view.chooseViewLane(1);
		view.setEditMode(true);
		flushSync();
		// a selection in another lane, as one left while the label editor held the lane being edited
		view.selectedRef = { item: 2, id: iv(2, 'y').id };
		view.intervalEnd = { start: iv(2, 'y').start_sample, end: iv(2, 'y').end_sample };
		view.setEditMode(false);
		flushSync();
		expect(view.chosenLane).toBe(1);
		expect(view.selectedRef).toBeNull();
		expect(view.intervalEnd).toBeNull();
	});

	it('a chosen lane with no name leaves the step keys working, along the lane they fall back to (review)', () => {
		view.labelTiers.find((t) => t.item === 2)!.name = '';
		view.chooseViewLane(2);
		expect(view.steppingTier).toBe('word');
	});

	it('a step key with an unnamed lane chosen keeps it chosen, and its selection (review)', () => {
		const phone = view.labelTiers.find((t) => t.item === 2)!;
		phone.name = '';
		view.chooseViewLane(2);
		view.selectLabel(phone, phone.intervals[0]);
		view.stepTier(view.steppingTier, 1);
		expect(view.chosenLane).toBe(2);
		expect(view.selectedRef).toMatchObject({ item: 2 });
	});

	it('choosing a lane keeps the end line of a region dragged over the signal: it is no lane\'s (review)', () => {
		view.selectionStart = 100;
		view.selectionEnd = 900;
		view.intervalEnd = { start: 100, end: 900 };
		view.chooseViewLane(1);
		expect(view.intervalEnd).toEqual({ start: 100, end: 900 });
	});

	it('a right click on an interval in View opens its dialog to read and play, stays View, and moves no cursor (W156)', () => {
		const at = view.cursorSample;
		const b = iv(1, 'b');
		view.labelIntervalByMouse(tier(1), b);
		flushSync();
		expect(view.editMode).toBe(false);
		expect(view.properties).toMatchObject({ id: b.id, view: {} });
		expect(view.cursorSample).toBe(at);
		const was = view.edits;
		view.commitProperties({ label: 'changed', beginMs: 0, endMs: 1 });
		expect(view.edits).toBe(was);
	});

	it('a right click on a landmark in View changes nothing and says where to change it (W154)', () => {
		view.labelLandmarkByMouse(view.pointTiers.find((t) => t.item === 3)!, Math.round(0.5 * RATE));
		flushSync();
		expect(view.editMode).toBe(false);
		expect(view.properties).toBeNull();
		expect(view.saveNote?.text).toBe('Click Edit to change a label.');
	});

	it('undo and redo are Edit\'s: in View the edits stay as they are (W154)', () => {
		view.setEditMode(true);
		flushSync();
		view.setEditMode(false);
		flushSync();
		const was = view.edits;
		view.undoLabel(false);
		expect(view.edits).toBe(was);
		expect(view.saveNote?.text).toBe('Click Edit to undo.');
		view.undoLabel(true);
		expect(view.saveNote?.text).toBe('Click Edit to redo.');
	});

	it('leaving Edit with none looked at before: none, and the selection made in Edit goes with it (review)', () => {
		view.setEditMode(true);
		flushSync();
		view.selectLabel(tier(1), iv(1, 'b'));
		view.setEditMode(false);
		flushSync();
		expect(view.chosenLane).toBeNull();
		expect(view.selectedRef).toBeNull();
		expect(view.intervalEnd).toBeNull();
	});

	it('leaving Edit with a lane looked at: the edited lane, and the step keys along it, though they went along another in Edit (review)', () => {
		view.chooseViewLane(1);
		view.setEditMode(true);
		flushSync();
		view.stepTier('phone', 1);
		expect(view.steppingTier).toBe('phone');
		view.setEditMode(false);
		flushSync();
		expect(view.chosenLane).toBe(1);
		expect(view.steppingTier).toBe('word');
	});

	it('in Edit nothing here changes the lane being edited, the stepping lane or the selection', () => {
		view.chooseViewLane(1);
		view.setEditMode(true);
		flushSync();
		const editing = view.chosenLane;
		view.selectLabel(tier(1), iv(1, 'b'));
		view.chooseViewLane(2);
		expect(view.chosenLane).toBe(editing);
		expect(view.steppingTier).toBe('word');
		expect(view.selectedRef).toMatchObject({ item: 1 });
		expect(view.intervalEnd).not.toBeNull();
		view.stepTier('phone', 1);
		expect(view.chosenLane).toBe(editing);
	});
});

describe('what the chosen lane has under the pointer over the signal (design 19, §3.2)', () => {
	// the timeline is 160 samples per pixel (1000 px over 10 s): x is the time in pixels
	const at = (seconds: number) => (view.signalPointer = { x: (seconds * RATE) / view.timeline.samplesPerPixel, clientX: 10, clientY: 10 });

	it('is nothing with no lane chosen, however the pointer sits', () => {
		at(1.5);
		expect(view.tipItem).toBeNull();
	});

	it('is the interval of the chosen lane at the time, and the one that starts there on a shared boundary', () => {
		view.toggleViewLane(1);
		at(2);
		expect(view.tipItem).toMatchObject({ kind: 'interval', label: 'b', start: 1 * RATE, end: 3 * RATE });
		at(3);
		expect(view.tipItem).toMatchObject({ label: 'c' });
	});

	it('follows the chosen lane, not the lane the pointer is over', () => {
		view.toggleViewLane(2);
		at(2.5);
		expect(view.tipItem).toMatchObject({ label: 'y' });
	});

	it('is a landmark within the hit area of a landmark lane, and nothing outside it', () => {
		view.toggleViewLane(3);
		at(0.5);
		expect(view.tipItem).toMatchObject({ kind: 'landmark', label: 'p' });
		at(2);
		expect(view.tipItem).toBeNull();
	});

	it('is nothing once the pointer has left the signal', () => {
		view.toggleViewLane(1);
		at(2);
		expect(view.tipItem).not.toBeNull();
		view.onSignalLeave();
		expect(view.tipItem).toBeNull();
	});

	it('follows the timeline: a zoom under a still pointer puts another time under it', () => {
		view.toggleViewLane(1);
		at(2); // x = 125 px: 2 s at 160 samples per pixel
		expect(view.tipItem).toMatchObject({ label: 'b' });
		// the same 125 px, but the view now starts at 5 s
		view.timeline = { ...view.timeline, viewStartSample: 5 * RATE };
		flushSync();
		expect(view.tipItem).toMatchObject({ label: 'c' });
	});
});

describe('what the track under the pointer reads at its time (W137)', () => {
	// the pointer at 2 s
	const over = (track: string | null, y = 0, height = 100) =>
		(view.signalPointer = { x: (2 * RATE) / view.timeline.samplesPerPixel, clientX: 10, clientY: 10, track: track as never, y, height });
	const layer = (type: string, values: number[]) => ({
		layer_id: type,
		type,
		frames: values.length,
		hop_samples: 160,
		window_samples: 400,
		t0: values.map((_, i) => i * 160),
		values
	});
	// frame 200 is at 2 s
	const at2s = (v: number) => Array.from({ length: 400 }, (_, i) => (i === 200 ? v : 0));

	it('is the F0 over the F0 lane and the energy over the energy lane, each only over its own', () => {
		view.f0Layer = layer('f0', at2s(120.4));
		view.energyLayer = layer('energy', at2s(-29.2));
		over('f0');
		expect(view.signalReading).toBe('F0: 120 Hz');
		over('energy');
		expect(view.signalReading).toBe('energy: -29 dB');
		view.onSignalLeave();
		expect(view.signalReading).toBeNull();
	});

	it('is the amplitude over the waveform, from the decoded samples (W137)', () => {
		over('waveform');
		expect(view.signalReading).toBeNull(); // nothing decoded yet
		const samples = new Float32Array(160000);
		// the pixel column at 2 s: 160 samples from 32000
		samples[32000] = -0.1;
		samples[32159] = 0.25;
		view.decoded = { samples, sampleRate: RATE, peak: 0.25 };
		expect(view.signalReading).toBe('amplitude: -1000 … 2499');
		over('f0');
		expect(view.signalReading ?? '').not.toMatch(/amplitude/);
	});

	it('is the spectrogram cell the lane reported, and never one of another recording', () => {
		const cells = { frames: 1, channels: 2, hop_samples: 160, t0: [2 * RATE], values: [-300, -450], sampleRate: RATE };
		view.onGram('r.wav', cells);
		over('spectrogram', 25, 100);
		expect(view.signalReading).toBe('6000 Hz, -45 dB');
		view.onGram('other.wav', cells);
		expect(view.signalReading).toBeNull();
		view.onGram('r.wav', cells);
		view.onGram(null, null); // the lane gone, or its request failed
		expect(view.signalReading).toBeNull();
	});

	it('zoomed in, is the cell the pointer is inside, not the one its rounded sample falls in (Copilot, #200)', () => {
		// 32 px per sample from sample 1000: frames 1000..1099 and 1100..1199
		view.timeline = { ...view.timeline, viewStartSample: 1000, samplesPerPixel: 1 / 32 };
		const cells = { frames: 2, channels: 1, hop_samples: 100, t0: [1000, 1100], values: [-300, -450], sampleRate: RATE };
		view.onGram('r.wav', cells);
		// x = 99.75 samples in: inside the first cell, 8 px from its edge; the time shown rounds to 1100
		view.signalPointer = { x: 99.75 * 32, clientX: 10, clientY: 10, track: 'spectrogram', y: 50, height: 100 };
		expect(view.signalSample).toBe(1100);
		expect(view.signalReading).toBe('4000 Hz, -30 dB');
		view.signalPointer = { x: 100 * 32, clientX: 10, clientY: 10, track: 'spectrogram', y: 50, height: 100 };
		expect(view.signalReading).toBe('4000 Hz, -45 dB');
	});

	it('takes the track and the height from the element the pointer is over', () => {
		const track = document.createElement('div');
		track.setAttribute('data-signal', 'spectrogram');
		track.getBoundingClientRect = () => ({ left: 100, top: 50, width: 1000, height: 200, right: 1100, bottom: 250, x: 100, y: 50, toJSON: () => ({}) });
		document.body.append(track);
		const e = new PointerEvent('pointermove', { clientX: 225, clientY: 100, bubbles: true });
		Object.defineProperty(e, 'target', { value: track });
		Object.defineProperty(e, 'pointerType', { value: 'mouse' });
		view.onSignalMove(e);
		expect(view.signalPointer).toMatchObject({ x: 125, track: 'spectrogram', y: 50, height: 200 });
		track.remove();
	});
});

describe('a click on an item in View chooses its lane, as in Edit (W138)', () => {
	const tier = (item: number) => view.labelTiers.find((t) => t.item === item)!;
	const points = (item: number) => view.pointTiers.find((t) => t.item === item)!;

	it('an interval: its lane is chosen, and its span is shaded under the pointer over the signal', () => {
		expect(view.editMode).toBe(false);
		const b = tier(1).intervals.find((x) => x.label === 'b')!;
		view.selectLabel(tier(1), b);
		flushSync();
		expect(view.chosenLane).toBe(1);
		view.signalPointer = { x: (2 * RATE) / view.timeline.samplesPerPixel, clientX: 10, clientY: 10, track: 'waveform' };
		expect(view.tipItem).toMatchObject({ kind: 'interval', label: 'b' });
	});

	it('a second click in the same lane keeps it chosen (a click on the name is what turns it off)', () => {
		const b = tier(1).intervals.find((x) => x.label === 'b')!;
		view.selectLabel(tier(1), b);
		view.selectLabel(tier(1), b);
		flushSync();
		expect(view.chosenLane).toBe(1);
	});

	it('a click in another lane moves the choice there', () => {
		view.toggleViewLane(1);
		const y = tier(2).intervals.find((x) => x.label === 'y')!;
		view.selectLabel(tier(2), y);
		flushSync();
		expect(view.chosenLane).toBe(2);
	});

	it('a landmark: its lane is chosen', () => {
		view.selectLandmark(points(3), Math.round(0.5 * RATE));
		flushSync();
		expect(view.chosenLane).toBe(3);
	});
});

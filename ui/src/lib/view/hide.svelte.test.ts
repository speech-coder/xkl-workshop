// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import { allTracks, type Shown, type Track } from '$lib/tracks/tracks';
import { setLabel } from '$lib/tiers/edits';

vi.mock('$lib/api/client', async (orig) => ({
	...(await orig<typeof import('$lib/api/client')>()),
	listCorpus: async () => [],
	userSettings: async () => null,
	annotationSchemas: async () => ({ schemas: [], canCreate: false, problems: [] })
}));

import { AppContext } from './app.svelte';
import { ViewController } from './controller.svelte';

/** Taking the annotations off the page (W109): the branches of `setShown` and `confirmHide`, on a view with no recording. */
let stop: () => void;
let view: ViewController;
const noAnnotations = (): Shown => new Set<Track>(['f0']);

beforeEach(() => {
	vi.stubGlobal('fetch', () => new Promise(() => {})); // the shell's close request: never answered
	stop = $effect.root(() => {
		view = new ViewController(new AppContext());
	});
	flushSync();
	view.shown = allTracks();
});
afterEach(() => {
	stop();
	vi.unstubAllGlobals();
});

const pend = () => {
	view.edits = setLabel(view.edits, { source: 'a.annot.json', item: 1, index: 1 }, 'x', 'y');
	expect(view.dirty).toBe(true);
};

describe('hiding the annotations', () => {
	it('is done at once when nothing is pending, and leaves Edit mode', () => {
		view.editMode = true;
		view.setShown(noAnnotations());
		expect(view.shown.has('annotations')).toBe(false);
		expect(view.editMode).toBe(false);
		expect(view.askHide).toBeNull();
	});
	it('closes Find and the nesting bar, which are of the lanes', () => {
		view.searchOpen = true;
		view.nestingOpen = true;
		view.setShown(noAnnotations());
		expect(view.searchOpen).toBe(false);
		expect(view.nestingOpen).toBe(false);
	});
	it('asks first when edits are pending, and changes nothing until the answer', () => {
		pend();
		view.setShown(noAnnotations());
		expect(view.askHide).not.toBeNull();
		expect(view.shown.has('annotations')).toBe(true);
		expect(view.dirty).toBe(true);
	});
	it('does what was asked, edits dropped and Edit mode left, when the reader chooses to undo them', () => {
		pend();
		view.editMode = true;
		view.setShown(noAnnotations());
		view.confirmHide();
		expect(view.askHide).toBeNull();
		expect(view.dirty).toBe(false);
		expect(view.editMode).toBe(false);
		expect(view.shown).toEqual(noAnnotations());
	});
	it('does not drop the edits under a save in flight, and keeps the question answered', () => {
		pend();
		view.setShown(noAnnotations());
		view.saving = true;
		view.confirmHide();
		expect(view.dirty).toBe(true);
		expect(view.shown.has('annotations')).toBe(true);
	});
	it('keeps the annotations but does the rest of the change while a save is running', () => {
		view.saving = true;
		view.setShown(noAnnotations());
		expect(view.shown).toEqual(new Set<Track>(['f0', 'annotations']));
		expect(view.keyMessage).toMatch(/Saving/);
	});
	it('keeps the annotations while a label is being typed, and says so', () => {
		view.editingId = 'x';
		view.setShown(noAnnotations());
		expect(view.shown.has('annotations')).toBe(true);
		expect(view.keyMessage).toMatch(/label being edited/);
	});
	it('is nothing when the annotations are not among what goes', () => {
		pend();
		view.setShown(new Set<Track>(['f0', 'annotations']));
		expect(view.askHide).toBeNull();
		expect(view.shown).toEqual(new Set(['f0', 'annotations']));
	});
});

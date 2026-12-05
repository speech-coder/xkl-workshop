// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';

const made = vi.fn(async () => ({ source: 'r.s.annot.json' }));
vi.mock('$lib/api/client', async (orig) => ({
	...(await orig<typeof import('$lib/api/client')>()),
	listCorpus: async () => [],
	userSettings: async () => null,
	annotationSchemas: async () => ({ schemas: [], canCreate: true, problems: [] }),
	createAnnotation: (...a: unknown[]) => (made as (...x: unknown[]) => unknown)(...a),
	tiersFor: async () => ({ sets: [] })
}));

import { AppContext } from './app.svelte';
import { ViewController } from './controller.svelte';

let stop: () => void;
let view: ViewController;
beforeEach(() => {
	made.mockClear();
	vi.stubGlobal('fetch', () => new Promise(() => {}));
	stop = $effect.root(() => {
		view = new ViewController(new AppContext());
	});
	flushSync();
	view.selected = 'r.wav';
});
afterEach(() => {
	stop();
	vi.unstubAllGlobals();
});

describe('making an annotation while a save is under way', () => {
	it('is not done: the form says to try again, and nothing is asked of the service', async () => {
		view.saving = true;
		await view.makeAnnotation({ schema: 's', variant: 's' });
		expect(made).not.toHaveBeenCalled();
		expect(view.createError).toMatch(/Saving your edits/);
		expect(view.creating).toBe(false);
	});
	it('is done when no save is under way', async () => {
		await view.makeAnnotation({ schema: 's', variant: 's' });
		expect(made).toHaveBeenCalledTimes(1);
		expect(view.createError).toBeNull();
	});
});

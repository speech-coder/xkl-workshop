// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';

const SET = { source: 'r.annot.json', variant: 'v', revision: 1, sample_rate: 16000, tiers: [], point_tiers: [] };
const listed: string[] = [];
let settingsAnswer: unknown = null;
vi.mock('$lib/api/client', async (orig) => ({
	...(await orig<typeof import('$lib/api/client')>()),
	tiersFor: async () => ({ sets: [SET], skipped: [] }),
	listCorpus: async (source = '') => {
		listed.push(source);
		if (source === 'bad') throw new Error('404: no such source');
		return source === '' ? [{ id: 'tone' }, { id: 'zebra' }] : [{ id: `@${source}/d1` }, { id: `@${source}/d2` }];
	},
	listSources: async () => ({
		sources: [
			{ name: '', path: '/data/main', missing: false },
			{ name: 'drive', path: '/mnt/drive', missing: false }
		],
		can_add: true
	}),
	addSource: async (path: string) => ({ name: 'added', path }),
	userSettings: async () => settingsAnswer,
	annotationSchemas: async () => ({ schemas: [], canCreate: true, problems: [] })
}));

let folderAnswer: import('$lib/export/folder').FolderResult = { how: 'cancelled' };
vi.mock('$lib/export/folder', () => ({ pickFolder: async () => folderAnswer }));

import { AppContext } from './app.svelte';
import { ViewController } from './controller.svelte';

let stop: () => void;
let app: AppContext;
let view: ViewController;
const settle = async () => {
	for (let i = 0; i < 5; i++) {
		await Promise.resolve();
		await new Promise((r) => setTimeout(r, 0));
		flushSync();
	}
};

beforeEach(async () => {
	listed.length = 0;
	settingsAnswer = null;
	vi.stubGlobal('fetch', () => new Promise(() => {}));
	stop = $effect.root(() => {
		app = new AppContext();
		view = new ViewController(app);
	});
	flushSync();
	await settle();
});
afterEach(() => {
	stop();
	vi.unstubAllGlobals();
});

describe('a view and its source', () => {
	it('starts in the first source, with its recordings, and opens the first of them', () => {
		expect(view.sourceName).toBe('');
		expect(view.items.map((i) => i.id)).toEqual(['tone', 'zebra']);
		expect(view.selected).toBe('tone');
		expect(view.sources.map((s) => s.name)).toEqual(['', 'drive']);
		expect(view.canAddSource).toBe(true);
	});
	it('choosing another source lists it and shows its recordings, and the recording that is open stays', async () => {
		view.chooseSource('drive');
		await settle();
		expect(listed).toContain('drive');
		expect(view.items.map((i) => i.id)).toEqual(['@drive/d1', '@drive/d2']);
		expect(view.selected).toBe('tone');
	});
	it('choosing a recording of another source moves the view to that source', async () => {
		view.chooseSource('drive');
		await settle();
		view.chooseRecording('@drive/d2');
		await settle();
		expect(view.selected).toBe('@drive/d2');
		expect(view.sourceName).toBe('drive');
	});
	it('choosing a recording of the first source after looking in another moves the view back', async () => {
		view.chooseSource('drive');
		await settle();
		view.chooseRecording('zebra');
		await settle();
		expect(view.sourceName).toBe('');
	});
	it('a view put back on a recording of a source looks in that source', async () => {
		await app.loadSource('drive');
		view.putBack({ recording: '@drive/d1', level: null } as never);
		await settle();
		expect(view.sourceName).toBe('drive');
	});
	it('two views look in different sources', async () => {
		let other!: ViewController;
		const off = $effect.root(() => {
			other = new ViewController(app);
		});
		view.chooseSource('drive');
		await settle();
		expect(view.sourceName).toBe('drive');
		expect(other.sourceName).toBe('');
		expect(other.items.map((i) => i.id)).toEqual(['tone', 'zebra']);
		off();
	});
	it('a source that cannot be listed gives no recordings and keeps the reason; the view is not stuck', async () => {
		view.chooseSource('bad');
		await settle();
		expect(view.items).toEqual([]);
		expect(app.sourceErrors['bad']).toMatch(/no such source/);
		view.chooseSource('');
		expect(view.items.map((i) => i.id)).toEqual(['tone', 'zebra']);
	});
	it('a view given a recording of a source not listed yet lists that source', async () => {
		view.selected = '@drive/d1';
		await settle();
		expect(view.sourceName).toBe('drive');
		expect(view.items.map((i) => i.id)).toEqual(['@drive/d1', '@drive/d2']);
	});
	it('says why a source cannot be listed', async () => {
		view.chooseSource('bad');
		await settle();
		expect(view.sourceError).toMatch(/no such source/);
		view.chooseSource('');
		expect(view.sourceError).toBeNull();
	});
	it('reads the sources and the lists again when focus returns', async () => {
		view.chooseSource('drive');
		await settle();
		listed.length = 0;
		window.dispatchEvent(new Event('focus'));
		await settle();
		expect(listed.sort()).toEqual(['', 'drive']);
	});
	it('leaving the dialog with nothing opened puts the view back in the folder of the open recording', async () => {
		view.chooseSource('drive');
		await settle();
		expect(view.sourceName).toBe('drive');
		view.resetSource();
		expect(view.sourceName).toBe('');
	});
	it('a slower, older listing does not land over a newer one', async () => {
		const answers: ((v: { id: string }[]) => void)[] = [];
		const client = await import('$lib/api/client');
		const spy = vi.spyOn(client, 'listCorpus').mockImplementation(() => new Promise((res) => answers.push(res as never)));
		const old = app.loadSource('drive');
		const fresh = app.loadSource('drive');
		answers[1]([{ id: '@drive/new' }]);
		await fresh;
		answers[0]([{ id: '@drive/old' }]);
		await old;
		expect(app.itemsOf('drive').map((i) => i.id)).toEqual(['@drive/new']);
		spy.mockRestore();
	});
	it('a source no longer listed is forgotten and not asked for again', async () => {
		await app.loadSource('gone');
		expect(app.itemsOf('gone').length).toBeGreaterThan(0);
		listed.length = 0;
		await app.refreshSources();
		expect(app.itemsOf('gone')).toEqual([]);
		expect(listed).not.toContain('gone');
	});
	it('a folder added becomes a source, is listed, and its name is given back', async () => {
		const name = await app.addFolder('/mnt/new');
		expect(name).toBe('added');
		expect(listed).toContain('added');
		expect(app.itemsOf('added').map((i) => i.id)).toEqual(['@added/d1', '@added/d2']);
	});

	describe('adding a folder from the system dialog', () => {
		it('makes the chosen folder a source and puts this view in it', async () => {
			folderAnswer = { how: 'shell', path: '/mnt/new' };
			await view.addFolderFromDialog();
			expect(view.sourceName).toBe('added');
			expect(view.items.map((i) => i.id)).toEqual(['@added/d1', '@added/d2']);
			expect(view.folderError).toBeNull();
		});
		it('does nothing when the dialog was cancelled', async () => {
			folderAnswer = { how: 'cancelled' };
			await view.addFolderFromDialog();
			expect(view.sourceName).toBe('');
			expect(view.folderError).toBeNull();
		});
		it('says that a folder needs the desktop app where there is no shell', async () => {
			folderAnswer = { how: 'none' };
			await view.addFolderFromDialog();
			expect(view.sourceName).toBe('');
			expect(view.folderError).toMatch(/desktop/i);
		});
		it('forgets what went wrong when the view is put on another folder', async () => {
			folderAnswer = { how: 'none' };
			await view.addFolderFromDialog();
			view.chooseSource('drive');
			expect(view.folderError).toBeNull();
			folderAnswer = { how: 'none' };
			await view.addFolderFromDialog();
			view.resetSource();
			expect(view.folderError).toBeNull();
		});
		it('asks the dialog once while it is open', async () => {
			let asked = 0;
			let release: () => void = () => {};
			const wait = new Promise<void>((r) => (release = r));
			const spy = vi.spyOn(await import('$lib/export/folder'), 'pickFolder').mockImplementation(async () => {
				asked++;
				await wait;
				return { how: 'cancelled' };
			});
			const a = view.addFolderFromDialog();
			const b = view.addFolderFromDialog();
			release();
			await Promise.all([a, b]);
			expect(asked).toBe(1);
			spy.mockRestore();
		});
		it('says what the dialog said when it failed, and clears it at the next try', async () => {
			folderAnswer = { how: 'failed', message: 'the folder dialog failed: x' };
			await view.addFolderFromDialog();
			expect(view.folderError).toBe('the folder dialog failed: x');
			folderAnswer = { how: 'cancelled' };
			await view.addFolderFromDialog();
			expect(view.folderError).toBeNull();
		});
	});
});

describe('the longest take, from the settings', () => {
	it('is 30 minutes until the file says otherwise, and follows it when it is read again', async () => {
		expect(app.maxRecordMinutes).toBe(30);
		settingsAnswer = { settings: { autosave: { enabled: false, seconds: 5 }, ui: { source: { max_record_minutes: 12 } } } };
		app.loadSettings();
		await settle();
		expect(app.maxRecordMinutes).toBe(12);
		settingsAnswer = { settings: { autosave: { enabled: false, seconds: 5 }, ui: { source: { max_record_minutes: 500 } } } };
		app.loadSettings();
		await settle();
		expect(app.maxRecordMinutes).toBe(30);
	});
});

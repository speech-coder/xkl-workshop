// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import Source from './Source.svelte';
import { forgetAudioHint } from '../audio/hint';

// Play in the Source dialog: a recording heard before it is opened.
let mounted: ReturnType<typeof mount>[] = [];
// the page's log and the shell's hint go nowhere here (a test that wants an answer stubs its own)
beforeEach(() => vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 204 }))));
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
	vi.unstubAllGlobals();
	forgetAudioHint();
});

const ITEMS = ['timit/sa1', 'timit/sa2', '@drive/heavens/heavens_standard'].map((id) => ({ id }));
const settle = async () => {
	for (let i = 0; i < 4; i++) {
		await Promise.resolve();
		await new Promise((r) => setTimeout(r, 0));
		flushSync();
	}
};

function show(opts: { previewUrl?: ((id: string) => string) | null; selected?: string | null; fetchAudio?: (url: string, signal?: AbortSignal) => Promise<Response>; items?: () => { id: string }[] } = {}) {
	const log: string[] = [];
	const ends: ((error?: string) => void)[] = [];
	const warns: ((m: string) => void)[] = [];
	const play = vi.fn((blob: Blob, onEnd: (error?: string) => void, _onTime?: (t: number) => void, onWarn?: (m: string) => void) => {
		log.push(`play ${blob.size}`);
		ends.push(onEnd);
		warns.push(onWarn ?? (() => {}));
		return () => void log.push('stopped');
	});
	const fetchAudio = vi.fn(opts.fetchAudio ?? (async (url: string) => (log.push(`fetch ${url}`), new Response(new Uint8Array(44), { status: 200 }))));
	const props: Record<string, unknown> = { selected: opts.selected ?? null, play, fetchAudio };
	const items = opts.items;
	Object.defineProperty(props, 'items', { enumerable: true, get: () => (items ? items() : ITEMS) });
	if (opts.previewUrl !== undefined) props.previewUrl = opts.previewUrl;
	else props.previewUrl = (id: string) => `/api/audio/${id}`;
	mounted.push(mount(Source, { target: document.body, props }));
	flushSync();
	(document.querySelector('button.source-open') as HTMLButtonElement).click();
	flushSync();
	const dialog = () => document.querySelector('dialog') as HTMLDialogElement;
	const row = (id: string) => Array.from(dialog().querySelectorAll<HTMLButtonElement>('ul.files button')).find((b) => b.textContent!.trim() === id)!;
	const button = () => dialog().querySelector<HTMLButtonElement>('button.preview');
	const pick = (id: string) => (row(id).click(), flushSync());
	return { log, ends, warns, play, fetchAudio, dialog, row, button, pick };
}

describe('Source: Play before opening', () => {
	it('is not there where the page gives no way to reach the sound', () => {
		const d = show({ previewUrl: null });
		expect(d.button()).toBeNull();
	});

	it('sits just left of Cancel, and is off until a recording is chosen in the list', () => {
		const d = show();
		const names = Array.from(d.dialog().querySelectorAll('.actions button')).map((b) => b.textContent!.trim());
		expect(names.indexOf('Play')).toBe(names.indexOf('Cancel') - 1);
		expect(d.button()!.disabled).toBe(true);
		d.pick('timit/sa2');
		expect(d.button()!.disabled).toBe(false);
	});

	it('fetches the chosen recording, plays it, and says Stop until it ends', async () => {
		const d = show();
		d.pick('@drive/heavens/heavens_standard');
		d.button()!.click();
		await settle();
		expect(d.log).toEqual(['fetch /api/audio/@drive/heavens/heavens_standard', 'play 44']);
		expect(d.button()!.textContent!.trim()).toBe('Stop');
		expect(d.button()!.getAttribute('aria-pressed')).toBe('true');
		d.ends[0]();
		flushSync();
		expect(d.button()!.textContent!.trim()).toBe('Play');
	});

	it('stops on Stop', async () => {
		const d = show();
		d.pick('timit/sa1');
		d.button()!.click();
		await settle();
		d.button()!.click();
		flushSync();
		expect(d.log.at(-1)).toBe('stopped');
		expect(d.button()!.textContent!.trim()).toBe('Play');
	});

	it('stops when another recording is chosen, and plays that one on the next Play', async () => {
		const d = show();
		d.pick('timit/sa1');
		d.button()!.click();
		await settle();
		d.pick('timit/sa2');
		expect(d.log.at(-1)).toBe('stopped');
		expect(d.button()!.textContent!.trim()).toBe('Play');
		d.button()!.click();
		await settle();
		expect(d.log.at(-2)).toBe('fetch /api/audio/timit/sa2');
	});

	it('stops when the dialog is left, and when a recording is opened', async () => {
		const d = show();
		d.pick('timit/sa1');
		d.button()!.click();
		await settle();
		(d.dialog().querySelector('button.cancel') as HTMLButtonElement).click();
		flushSync();
		expect(d.log.at(-1)).toBe('stopped');

		(document.querySelector('button.source-open') as HTMLButtonElement).click();
		flushSync();
		d.pick('timit/sa2');
		d.button()!.click();
		await settle();
		d.row('timit/sa2').dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
		flushSync();
		expect(d.log.at(-1)).toBe('stopped');
	});

	it('plays nothing if it was stopped while the recording loaded', async () => {
		let answer!: (r: Response) => void;
		const d = show({ fetchAudio: () => new Promise<Response>((r) => (answer = r)) });
		d.pick('timit/sa1');
		d.button()!.click();
		flushSync();
		expect(d.button()!.textContent!.trim()).toBe('Loading…');
		d.button()!.click(); // Stop while it loads
		flushSync();
		answer(new Response(new Uint8Array(4), { status: 200 }));
		await settle();
		expect(d.play).not.toHaveBeenCalled();
		expect(d.button()!.textContent!.trim()).toBe('Play');
	});

	it('says why when the recording cannot be loaded or played', async () => {
		const d = show({ fetchAudio: async () => new Response('', { status: 404 }) });
		d.pick('timit/sa1');
		d.button()!.click();
		await settle();
		expect(d.dialog().querySelector('[role=alert]')!.textContent!.trim()).toBe('The recording could not be loaded for playing. (the audio could not be loaded (404))');
		expect(d.button()!.textContent!.trim()).toBe('Play');
		d.pick('timit/sa2'); // another choice clears it
		expect(d.dialog().querySelector('[role=alert]')).toBeNull();
	});

	it('says when the system blocked it, and what to do', async () => {
		const d = show();
		d.pick('timit/sa1');
		d.button()!.click();
		await settle();
		d.ends[0]('NotAllowedError');
		flushSync();
		expect(d.dialog().querySelector('[role=alert]')!.textContent!.trim()).toBe('Playing was blocked by the system. Click Play again.');
	});

	it('under WSLg, a stall gets the hint and Reset sound, and a good reset frees Play again', async () => {
		const hint = "Under WSL, WSLg's sound server may have hung: Reset sound restarts it if so.";
		const answers: Record<string, () => Response> = {
			'/__shell/audio-hint': () => new Response(hint, { status: 200, headers: { 'Content-Type': 'text/plain' } }),
			'/__shell/audio-reset': () => new Response('A new PulseAudio (pid 9) is running and answers.', { status: 200, headers: { 'Content-Type': 'text/plain' } })
		};
		vi.stubGlobal('fetch', vi.fn(async (url: string) => (answers[url] ?? (() => new Response(null, { status: 204 })))()));
		const d = show();
		d.pick('timit/sa1');
		d.button()!.click();
		await settle();
		d.warns[0]('The sound did not start: the audio output is not taking it.');
		await settle();
		expect(d.dialog().querySelector('[role=alert]')!.textContent).toContain(`The sound did not start: the audio output is not taking it. ${hint}`);
		expect(d.button()!.textContent!.trim()).toBe('Stop'); // a stall is a warning: it is still under way
		(d.dialog().querySelector('button.sound-reset') as HTMLButtonElement).click();
		await settle();
		expect(d.dialog().querySelector('[role=alert]')).toBeNull();
		expect(d.dialog().querySelector('[role=status]')!.textContent!.trim()).toBe('A new PulseAudio (pid 9) is running and answers.');
		expect(d.log.at(-1)).toBe('stopped');
		expect(d.button()!.textContent!.trim()).toBe('Play');
	});

	it('stops the download too when it is stopped while the recording loads (review finding)', async () => {
		let signal: AbortSignal | undefined;
		const d = show({ fetchAudio: (_url, s) => ((signal = s), new Promise<Response>(() => {})) });
		d.pick('timit/sa1');
		d.button()!.click();
		flushSync();
		expect(signal?.aborted).toBe(false);
		d.button()!.click();
		flushSync();
		expect(signal?.aborted).toBe(true);
	});

	it('says nothing when a download it stopped ends in an abort', async () => {
		const d = show({ fetchAudio: (_url, s) => new Promise<Response>((_r, fail) => s!.addEventListener('abort', () => fail(new DOMException('aborted', 'AbortError')))) });
		d.pick('timit/sa1');
		d.button()!.click();
		flushSync();
		d.button()!.click();
		await settle();
		expect(d.dialog().querySelector('[role=alert]')).toBeNull();
	});

	it('stops when the list no longer has what it plays (another folder) (review finding)', async () => {
		const list = $state({ items: ITEMS });
		const d = show({ items: () => list.items });
		d.pick('timit/sa1');
		d.button()!.click();
		await settle();
		list.items = [{ id: '@drive/other' }];
		flushSync();
		expect(d.log.at(-1)).toBe('stopped');
		expect(d.button()!.textContent!.trim()).toBe('Play');
	});

	it('takes a stall warning back when the recording then plays to its end (review finding)', async () => {
		const d = show();
		d.pick('timit/sa1');
		d.button()!.click();
		await settle();
		d.warns[0]('The sound did not start: the audio output is not taking it.');
		await settle();
		expect(d.dialog().querySelector('[role=alert]')).not.toBeNull();
		d.ends[0]();
		flushSync();
		expect(d.dialog().querySelector('[role=alert]')).toBeNull();
	});

	it('does not bring back what it said last time when the dialog is opened again (review finding)', async () => {
		const d = show();
		d.pick('timit/sa1');
		d.button()!.click();
		await settle();
		d.ends[0]('NotAllowedError');
		flushSync();
		(d.dialog().querySelector('button.cancel') as HTMLButtonElement).click();
		flushSync();
		(document.querySelector('button.source-open') as HTMLButtonElement).click();
		await settle();
		expect(d.dialog().querySelector('[role=alert]')).toBeNull();
	});

	it('logs the cause the system gave when it cannot play (review finding)', async () => {
		const logged = vi.spyOn(console, 'error').mockImplementation(() => {});
		const d = show();
		d.pick('timit/sa1');
		d.button()!.click();
		await settle();
		d.ends[0]('AbortError');
		flushSync();
		expect(logged).toHaveBeenCalledWith('Source: the recording could not be played', 'AbortError');
		logged.mockRestore();
	});
});

// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import RecordDialog from './RecordDialog.svelte';
import { forgetAudioHint } from '../audio/hint';
import type { Recorder } from '../audio/recorder';
import type { SaveResult } from '../export/save';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	vi.restoreAllMocks();
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

const settle = async () => {
	for (let i = 0; i < 4; i++) {
		await Promise.resolve();
		await new Promise((r) => setTimeout(r, 0));
		flushSync();
	}
};

function setup(opts: { maxMinutes?: number; rate?: number; fail?: unknown; save?: SaveResult; slowStop?: Promise<void> } = {}) {
	let feed: (c: Float32Array) => void = () => {};
	const log: string[] = [];
	const start = vi.fn(async (onChunk: (c: Float32Array) => void): Promise<Recorder> => {
		if (opts.fail) throw opts.fail;
		feed = onChunk;
		return { rate: opts.rate ?? 100, stop: async () => (await opts.slowStop, void log.push('stopped')) };
	});
	const saved: { name: string; mime: string; parts: BlobPart[]; folder?: string }[] = [];
	const save = vi.fn(async (name: string, mime: string, parts: string | BlobPart[], folder?: string) => {
		saved.push({ name, mime, parts: parts as BlobPart[], folder });
		return opts.save ?? ({ how: 'shell', path: `/home/u/${name}` } as SaveResult);
	});
	const played: Blob[] = [];
	let playEnd: (error?: string) => void = () => {};
	let playTime: (t: number) => void = () => {};
	let playWarn: (message: string) => void = () => {};
	const play = vi.fn((blob: Blob, onEnd: (error?: string) => void, onTime?: (t: number) => void, onWarn?: (message: string) => void) => {
		playEnd = onEnd;
		playWarn = onWarn ?? (() => {});
		playTime = onTime ?? (() => {});
		played.push(blob);
		return () => void log.push('play-stopped');
	});
	const closed: string[] = [];
	const savedTo: string[] = [];
	mounted.push(
		mount(RecordDialog, {
			target: document.body,
			props: {
				open: true,
				maxMinutes: opts.maxMinutes ?? 1,
				folder: '/data/corpus',
				start,
				save,
				play,
				now: () => new Date(2026, 11, 5, 9, 4, 7),
				onClose: () => closed.push('closed'),
				onSaved: (p: string) => savedTo.push(p)
			}
		})
	);
	flushSync();
	const q = (s: string) => document.querySelector(s) as HTMLElement;
	const btn = (label: string) => Array.from(document.querySelectorAll('dialog button')).find((b) => b.textContent?.trim() === label) as HTMLButtonElement;
	const name = () => q('input.name') as HTMLInputElement;
	const typeName = (v: string) => {
		name().value = v;
		name().dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
	};
	return { playWarn: (m: string) => (playWarn(m), flushSync()), playTime: (t: number) => (playTime(t), flushSync()), start, save, saved, play, played, playEnd: (e?: string) => (playEnd(e), flushSync()), log, closed, savedTo, q, btn, name, typeName, feed: (c: Float32Array) => (feed(c), flushSync()) };
}

describe('RecordDialog', () => {
	it('starts with a name from the date and time, nothing to stop, play or save, and the buttons in order', () => {
		const d = setup();
		expect(d.name().value).toBe('recording-2026-12-05-090407');
		expect(d.btn('Record').disabled).toBe(false);
		expect(d.btn('Stop').disabled).toBe(true);
		expect(d.btn('Play').disabled).toBe(true);
		expect(d.btn('Save As…').disabled).toBe(true);
		expect(d.q('.clock').textContent).toBe('0:00.0');
	});
	it('records: the clock and the level follow the samples, and the rate it is at is said', async () => {
		const d = setup({ rate: 100 });
		d.btn('Record').click();
		await settle();
		expect(d.start).toHaveBeenCalledOnce();
		expect(d.btn('Record').disabled).toBe(true);
		expect(d.btn('Stop').disabled).toBe(false);
		expect(d.q('.rate').textContent).toContain('100 Hz');
		d.feed(new Float32Array(150).fill(0.5));
		expect(d.q('.clock').textContent).toBe('0:01.5');
		expect(d.q('.meter').getAttribute('aria-valuenow')).toBe('0.5');
	});
	it('does not lose the samples that come before the recorder has answered', async () => {
		let release: (r: Recorder) => void = () => {};
		let feed: (c: Float32Array) => void = () => {};
		const start = vi.fn((onChunk: (c: Float32Array) => void) => {
			feed = onChunk;
			return new Promise<Recorder>((r) => (release = r));
		});
		mounted.push(mount(RecordDialog, { target: document.body, props: { open: true, maxMinutes: 1, start, now: () => new Date(2026, 0, 1) } }));
		flushSync();
		(Array.from(document.querySelectorAll('dialog button')).find((b) => b.textContent?.trim() === 'Record') as HTMLButtonElement).click();
		await settle();
		feed(new Float32Array(100).fill(0.1));
		release({ rate: 100, stop: async () => {} });
		await settle();
		expect(document.querySelector('.clock')!.textContent).toBe('0:01.0');
	});
	it('stops, and then it can be played and saved', async () => {
		const d = setup();
		d.btn('Record').click();
		await settle();
		d.feed(new Float32Array(100).fill(0.2));
		d.btn('Stop').click();
		await settle();
		expect(d.log).toContain('stopped');
		expect(d.btn('Play').disabled).toBe(false);
		expect(d.btn('Save As…').disabled).toBe(false);
		expect(d.btn('Record').disabled).toBe(false);
		expect(d.btn('Stop').disabled).toBe(true);
	});
	it('says so, and has nothing to save, when nothing came in', async () => {
		const d = setup();
		d.btn('Record').click();
		await settle();
		d.btn('Stop').click();
		await settle();
		expect(d.q('[role=status]').textContent).toMatch(/nothing was recorded/i);
		expect(d.btn('Save As…').disabled).toBe(true);
	});
	it('stops by itself at the limit, keeps exactly that, and says what to do', async () => {
		const d = setup({ maxMinutes: 1, rate: 100 });
		d.btn('Record').click();
		await settle();
		d.feed(new Float32Array(5000).fill(0.1));
		d.feed(new Float32Array(2000).fill(0.1));
		await settle();
		expect(d.log).toContain('stopped');
		expect(d.q('.clock').textContent).toBe('1:00.0');
		expect(d.q('[role=status]').textContent).toBe('1 minute reached. Save it, or record again.');
		expect(d.btn('Save As…').disabled).toBe(false);
	});
	it('counts down the last minute', async () => {
		const d = setup({ maxMinutes: 2, rate: 100 });
		d.btn('Record').click();
		await settle();
		d.feed(new Float32Array(5000).fill(0.1));
		expect(d.q('.countdown')).toBeNull();
		d.feed(new Float32Array(2000).fill(0.1));
		expect(d.q('.countdown').textContent).toBe('50 s left');
	});
	it('says at once, when it opens, that the system lists no microphone', async () => {
		vi.spyOn(console, 'warn').mockImplementation(() => {});
		vi.stubGlobal('navigator', { mediaDevices: { enumerateDevices: async () => [{ kind: 'audiooutput' }] } });
		try {
			const d = setup();
			await settle();
			expect(d.q('[role=alert]').textContent).toMatch(/No microphone was found/);
			expect(d.btn('Record').disabled).toBe(false); // it may still be tried: the list can be wrong
		} finally {
			vi.unstubAllGlobals();
		}
	});
	it('says why when the microphone cannot be used, and can be tried again', async () => {
		const logged = vi.spyOn(console, 'error').mockImplementation(() => {});
		const d = setup({ fail: { name: 'NotFoundError' } });
		d.btn('Record').click();
		await settle();
		expect(logged).toHaveBeenCalledWith('Record: the microphone could not be opened', { name: 'NotFoundError' });
		expect(d.q('[role=alert]').textContent).toMatch(/no microphone/i);
		expect(d.btn('Record').disabled).toBe(false);
		expect(d.btn('Save As…').disabled).toBe(true);
	});
	it('saves what was taken, as a WAV, under the name with .wav, and says where', async () => {
		const d = setup({ rate: 100 });
		d.btn('Record').click();
		await settle();
		d.feed(new Float32Array(100).fill(0.5));
		d.btn('Stop').click();
		await settle();
		d.typeName('take 1');
		d.btn('Save As…').click();
		await settle();
		expect(d.saved).toHaveLength(1);
		expect(d.saved[0].name).toBe('take 1.wav');
		expect(d.saved[0].mime).toBe('audio/wav');
		expect(d.saved[0].folder).toBe('/data/corpus');
		const wav = new Uint8Array(await new Blob(d.saved[0].parts).arrayBuffer());
		expect(String.fromCharCode(...wav.slice(0, 4))).toBe('RIFF');
		expect(new DataView(wav.buffer).getUint32(24, true)).toBe(100);
		expect(wav.length).toBe(44 + 200);
		expect(d.q('[role=status]').textContent).toContain('/home/u/take 1.wav');
		expect(d.savedTo).toEqual(['/home/u/take 1.wav']);
	});
	it('says nothing is saved when the Save dialog was cancelled, and keeps the take', async () => {
		const d = setup({ save: { how: 'cancelled' } });
		d.btn('Record').click();
		await settle();
		d.feed(new Float32Array(100).fill(0.5));
		d.btn('Stop').click();
		await settle();
		d.btn('Save As…').click();
		await settle();
		expect(d.savedTo).toEqual([]);
		expect(d.btn('Save As…').disabled).toBe(false);
	});
	it('does not save under a name that cannot be a file name, and says why', async () => {
		const d = setup();
		d.btn('Record').click();
		await settle();
		d.feed(new Float32Array(100).fill(0.5));
		d.btn('Stop').click();
		await settle();
		d.typeName('a/b');
		expect(d.q('.name-problem').textContent).toMatch(/slash/i);
		expect(d.btn('Save As…').disabled).toBe(true);
		d.typeName('ok');
		expect(d.q('.name-problem')).toBeNull();
		expect(d.btn('Save As…').disabled).toBe(false);
	});
	it('plays the take, and Stop stops the playing', async () => {
		const d = setup();
		d.btn('Record').click();
		await settle();
		d.feed(new Float32Array(100).fill(0.5));
		d.btn('Stop').click();
		await settle();
		d.btn('Play').click();
		flushSync();
		expect(d.played).toHaveLength(1);
		expect(d.played[0].type).toBe('audio/wav');
		expect(d.btn('Stop').disabled).toBe(false);
		d.btn('Stop').click();
		flushSync();
		expect(d.log).toContain('play-stopped');
		expect(d.btn('Play').disabled).toBe(false);
	});
	it('shows how far the playing has come of the whole take, and the length again when it is over', async () => {
		const d = setup();
		d.btn('Record').click();
		await settle();
		d.feed(new Float32Array(200).fill(0.5));
		d.btn('Stop').click();
		await settle();
		expect(d.q('.clock').textContent).toBe('0:02.0');
		d.btn('Play').click();
		flushSync();
		expect(d.q('.clock').textContent).toBe('0:00.0 / 0:02.0');
		d.playTime(1.26);
		expect(d.q('.clock').textContent).toBe('0:01.2 / 0:02.0');
		d.playEnd();
		expect(d.q('.clock').textContent).toBe('0:02.0');
	});
	it('lets the microphone go when it is closed while recording, and keeps the take until a second Close', async () => {
		const d = setup();
		d.btn('Record').click();
		await settle();
		d.feed(new Float32Array(100).fill(0.5));
		d.btn('Close').click();
		await settle();
		expect(d.log).toContain('stopped');
		expect(d.closed).toEqual([]);
		expect(d.q('[role=alert]').textContent).toMatch(/not saved/i);
		expect(d.btn('Save As…').disabled).toBe(false);
		d.btn('Close').click();
		await settle();
		expect(d.closed).toEqual(['closed']);
	});
	it('waits for a stop that is under way when it is closed, and then warns that the take is not saved', async () => {
		let release!: () => void;
		const d = setup({ slowStop: new Promise<void>((r) => (release = r)) });
		d.btn('Record').click();
		await settle();
		d.feed(new Float32Array(100).fill(0.5));
		d.btn('Stop').click(); // the worklet is still being asked for what it holds
		flushSync();
		d.btn('Close').click(); // Close while that is so
		await settle();
		expect(d.closed).toEqual([]); // not closed before the take is whole
		release();
		await settle();
		expect(d.closed).toEqual([]);
		expect(d.q('[role=alert]').textContent).toBe('The take is not saved. Close again to drop it.');
		d.btn('Close').click();
		await settle();
		expect(d.closed).toEqual(['closed']);
	});
	it('does not drop a take that is not saved at the first Close: it says so, and the second Close does it', async () => {
		const d = setup();
		d.btn('Record').click();
		await settle();
		d.feed(new Float32Array(100).fill(0.5));
		d.btn('Stop').click();
		await settle();
		d.btn('Close').click();
		await settle();
		expect(d.closed).toEqual([]);
		expect(d.q('[role=alert]').textContent).toMatch(/not saved/i);
		d.btn('Close').click();
		await settle();
		expect(d.closed).toEqual(['closed']);
	});
	it('closes at once when the take was saved, or there was none', async () => {
		const d = setup();
		d.btn('Close').click();
		await settle();
		expect(d.closed).toEqual(['closed']);
	});
	it('a new take replaces the old one', async () => {
		const d = setup({ rate: 100 });
		d.btn('Record').click();
		await settle();
		d.feed(new Float32Array(500).fill(0.5));
		d.btn('Stop').click();
		await settle();
		d.btn('Record').click();
		await settle();
		expect(d.q('.clock').textContent).toBe('0:00.0');
	});

	it('lets the microphone go when the dialog is closed before the microphone had answered', async () => {
		const log: string[] = [];
		let release: (r: Recorder) => void = () => {};
		const start = vi.fn(() => new Promise<Recorder>((r) => (release = r)));
		const closed: string[] = [];
		mounted.push(mount(RecordDialog, { target: document.body, props: { open: true, maxMinutes: 1, start, now: () => new Date(2026, 0, 1), onClose: () => closed.push('c') } }));
		flushSync();
		const btn = (l: string) => Array.from(document.querySelectorAll('dialog button')).find((b) => b.textContent?.trim() === l) as HTMLButtonElement;
		btn('Record').click();
		await settle();
		btn('Close').click();
		await settle();
		expect(closed).toEqual(['c']);
		release({ rate: 100, stop: async () => void log.push('stopped') });
		await settle();
		expect(log).toEqual(['stopped']);
	});

	it('says why when the take cannot be played, and Play is there again', async () => {
		const logged = vi.spyOn(console, 'error').mockImplementation(() => {});
		const d = setup();
		d.btn('Record').click();
		await settle();
		d.feed(new Float32Array(100).fill(0.5));
		d.btn('Stop').click();
		await settle();
		d.btn('Play').click();
		flushSync();
		d.playEnd('error 4');
		expect(d.q('[role=alert]').textContent).toBe('The take could not be played (error 4).');
		expect(logged).toHaveBeenCalled();
		expect(d.btn('Play').disabled).toBe(false);
	});
	it('under WSLg, offers Reset sound with the hint, and says what came of it (W143)', async () => {
		forgetAudioHint();
		vi.spyOn(console, 'error').mockImplementation(() => {});
		const HINT = "Under WSL, WSLg's sound server may have hung: Reset sound restarts it if so.";
		const answers: Record<string, () => Response> = {
			'/__shell/audio-hint': () => new Response(HINT, { status: 200, headers: { 'Content-Type': 'text/plain' } }),
			'/__shell/audio-reset': () => new Response('A new PulseAudio (pid 9) is running and answers. Press Play again in the app.', { status: 200, headers: { 'Content-Type': 'text/plain' } })
		};
		const fetch = vi.fn(async (url: string) => answers[url]());
		vi.stubGlobal('fetch', fetch);
		try {
			const d = setup();
			d.btn('Record').click();
			await settle();
			d.feed(new Float32Array(100).fill(0.5));
			d.btn('Stop').click();
			await settle();
			d.btn('Play').click();
			flushSync();
			d.playEnd('error 4');
			await settle();
			expect(d.q('[role=alert]').textContent).toContain(`The take could not be played (error 4). ${HINT}`);
			d.btn('Reset sound').click();
			await settle();
			expect(fetch).toHaveBeenCalledWith('/__shell/audio-reset', { method: 'POST' });
			expect(document.querySelector('dialog [role=alert]')).toBeNull();
			expect(d.q('[role=status]').textContent?.trim()).toBe('A new PulseAudio (pid 9) is running and answers. Press Play again in the app.');
		} finally {
			vi.unstubAllGlobals();
			forgetAudioHint();
		}
	});
	it('leaves a message that came while the reset ran (review finding)', async () => {
		forgetAudioHint();
		vi.spyOn(console, 'error').mockImplementation(() => {});
		let answerReset!: (r: Response) => void;
		const fetch = vi.fn(async (url: string) =>
			url === '/__shell/audio-hint'
				? new Response('Reset sound restarts it if so.', { status: 200, headers: { 'Content-Type': 'text/plain' } })
				: url === '/__shell/audio-reset'
					? new Promise<Response>((r) => (answerReset = r))
					: new Response(null, { status: 204 }) // the page's log
		);
		vi.stubGlobal('fetch', fetch);
		try {
			const d = setup();
			d.btn('Record').click();
			await settle();
			d.feed(new Float32Array(100).fill(0.5));
			d.btn('Stop').click();
			await settle();
			d.btn('Play').click();
			flushSync();
			d.playEnd('error 4');
			await settle();
			d.btn('Reset sound').click();
			await settle();
			d.btn('Play').click(); // the person plays again meanwhile, and it fails another way
			flushSync();
			d.playEnd('NotAllowedError');
			await settle();
			answerReset(new Response('A new PulseAudio (pid 9) is running and answers.', { status: 200, headers: { 'Content-Type': 'text/plain' } }));
			await new Promise((r) => setTimeout(r, 20)); // the answer's body is read on a later turn
			await settle();
			expect(d.q('[role=alert]').textContent?.trim()).toBe('Playing was blocked by the system. Click Play again.');
		} finally {
			vi.unstubAllGlobals();
			forgetAudioHint();
		}
	});
	it('after a stall, a good reset lets the take go, so that Play can be pressed again (Copilot on #203)', async () => {
		forgetAudioHint();
		const answers: Record<string, () => Response> = {
			'/__shell/audio-hint': () => new Response('Reset sound restarts it if so.', { status: 200, headers: { 'Content-Type': 'text/plain' } }),
			'/__shell/audio-reset': () => new Response('A new PulseAudio (pid 9) is running and answers.', { status: 200, headers: { 'Content-Type': 'text/plain' } })
		};
		vi.stubGlobal('fetch', vi.fn(async (url: string) => (answers[url] ?? (() => new Response(null, { status: 204 })))()));
		try {
			const d = setup();
			d.btn('Record').click();
			await settle();
			d.feed(new Float32Array(100).fill(0.5));
			d.btn('Stop').click();
			await settle();
			d.btn('Play').click();
			flushSync();
			d.playWarn('The sound did not start: the audio output is not taking it.');
			await settle();
			expect(d.btn('Play').disabled).toBe(true); // the stalled take is still under way
			d.btn('Reset sound').click();
			await settle();
			expect(d.q('[role=status]').textContent?.trim()).toBe('A new PulseAudio (pid 9) is running and answers.');
			expect(d.log).toContain('play-stopped');
			expect(d.btn('Play').disabled).toBe(false);
		} finally {
			vi.unstubAllGlobals();
			forgetAudioHint();
		}
	});
	it('offers no Reset sound where the shell gives no hint', async () => {
		forgetAudioHint();
		vi.spyOn(console, 'error').mockImplementation(() => {});
		vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 204 })));
		try {
			const d = setup();
			d.btn('Record').click();
			await settle();
			d.feed(new Float32Array(100).fill(0.5));
			d.btn('Stop').click();
			await settle();
			d.btn('Play').click();
			flushSync();
			d.playEnd('error 4');
			await settle();
			expect(d.q('[role=alert]').textContent?.trim()).toBe('The take could not be played (error 4).');
			expect(d.btn('Reset sound')).toBeUndefined();
		} finally {
			vi.unstubAllGlobals();
			forgetAudioHint();
		}
	});
	it('is quiet when the take played to its end', async () => {
		const d = setup();
		d.btn('Record').click();
		await settle();
		d.feed(new Float32Array(100).fill(0.5));
		d.btn('Stop').click();
		await settle();
		d.btn('Play').click();
		flushSync();
		d.playEnd();
		expect(d.q('[role=alert]')).toBeNull();
		expect(d.btn('Play').disabled).toBe(false);
	});

	it('says that playing was blocked, and what to do, when the system will not start it', async () => {
		const d = setup();
		d.btn('Record').click();
		await settle();
		d.feed(new Float32Array(100).fill(0.5));
		d.btn('Stop').click();
		await settle();
		d.btn('Play').click();
		flushSync();
		d.playEnd('NotAllowedError');
		expect(d.q('[role=alert]').textContent).toBe('Playing was blocked by the system. Click Play again.');
	});

	it('has an icon on Record, Stop and Play, and Record shows its dot red and filled only while recording', async () => {
		const d = setup();
		for (const b of ['Record', 'Stop', 'Play']) expect(d.btn(b).querySelector('svg.icon'), b).not.toBeNull();
		expect(d.btn('Record').classList.contains('recording')).toBe(false);
		expect(d.btn('Record').querySelector('svg')!.getAttribute('fill')).toBe('none');
		d.btn('Record').click();
		await settle();
		expect(d.btn('Record').classList.contains('recording')).toBe(true);
		expect(d.btn('Record').querySelector('svg')!.getAttribute('fill')).toBe('currentColor');
		d.feed(new Float32Array(100).fill(0.5));
		d.btn('Stop').click();
		await settle();
		expect(d.btn('Record').classList.contains('recording')).toBe(false);
		expect(d.btn('Record').querySelector('svg')!.getAttribute('fill')).toBe('none');
	});
});

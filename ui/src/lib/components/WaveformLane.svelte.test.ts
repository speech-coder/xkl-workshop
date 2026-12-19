// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import WaveformLane from './WaveformLane.svelte';
import { createTimeline } from '../timeline/timeline';

/**
 * Playback through the audio element, in the two places the page can be served from:
 * a browser (http: the element streams the API's URL) and the desktop shell (a custom
 * scheme, where the element cannot, and gets a blob URL made from a fetch instead).
 */

let mounted: ReturnType<typeof mount>[] = [];
let plays: string[] = [];
const fetched: string[] = [];

beforeEach(() => {
	plays = [];
	fetched.length = 0;
	// happy-dom's media elements do not play: record what each was asked to.
	vi.spyOn(HTMLMediaElement.prototype, 'play').mockImplementation(function (this: HTMLMediaElement) {
		plays.push(this.getAttribute('src') ?? '');
		return Promise.resolve();
	});
	vi.stubGlobal('fetch', async (u: RequestInfo | URL) => {
		fetched.push(String(u));
		return new Response(new Uint8Array([1, 2, 3]), { status: 200 });
	});
	let n = 0;
	vi.spyOn(URL, 'createObjectURL').mockImplementation(() => `blob:test/${++n}`);
	vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {});
});
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
});

function lane(protocol: 'http:' | 'wails:', audioUrl = '/api/audio/a.wav', onPlayError: (m: string) => void = () => {}) {
	vi.stubGlobal('location', { protocol });
	const target = document.body.appendChild(document.createElement('div'));
	const props = $state({ audioUrl, timeline: createTimeline(16000, 16000, 500) });
	const c = mount(WaveformLane, { target, props: Object.assign(props, { onPlayError }) }) as unknown as { playPause(): void; playAll(): void; playRegion(a: number, b: number): void };
	mounted.push(c as unknown as ReturnType<typeof mount>);
	flushSync();
	return { c, el: document.querySelector('audio') as HTMLAudioElement, props };
}
const settle = () => new Promise((r) => setTimeout(r, 0));

describe('in a browser (http)', () => {
	it('gives the element the API URL and plays it at once, fetching nothing itself', () => {
		const { c, el } = lane('http:');
		expect(el.getAttribute('src')).toBe('/api/audio/a.wav');
		c.playAll();
		expect(plays).toEqual(['/api/audio/a.wav']);
		expect(fetched).toEqual([]);
	});
});

describe('in the desktop shell (a custom scheme)', () => {
	it('starts with no source, fetches the bytes on the first play, and plays from a blob URL', async () => {
		const { c, el } = lane('wails:');
		expect(el.hasAttribute('src')).toBe(false);
		expect(fetched).toEqual([]);
		c.playAll();
		expect(plays).toEqual([]); // not before the bytes are here
		await settle();
		expect(fetched).toEqual(['/api/audio/a.wav']);
		expect(plays).toEqual(['blob:test/1']);
	});

	it('fetches once however many times it plays', async () => {
		const { c } = lane('wails:');
		c.playAll(); await settle();
		c.playRegion(0, 8000); await settle();
		c.playPause(); await settle();
		expect(fetched).toHaveLength(1);
		expect(plays.length).toBeGreaterThanOrEqual(2);
	});

	it('does not play a recording the person has already moved away from', async () => {
		const { c, props } = lane('wails:');
		c.playAll();
		props.audioUrl = '/api/audio/b.wav'; // before the fetch lands
		flushSync();
		await settle();
		expect(plays).toEqual([]);
	});

	it('fetches the new recording after the URL changes', async () => {
		const { c, props } = lane('wails:');
		c.playAll(); await settle();
		props.audioUrl = '/api/audio/b.wav';
		flushSync();
		c.playAll(); await settle();
		expect(fetched).toEqual(['/api/audio/a.wav', '/api/audio/b.wav']);
		expect(plays.at(-1)).toBe('blob:test/2');
	});

	it('says why in the console and in a line, and plays nothing, if the bytes cannot be had', async () => {
		vi.stubGlobal('fetch', async () => new Response('no', { status: 404 }));
		const err = vi.spyOn(console, 'error').mockImplementation(() => {});
		const said: string[] = [];
		const { c } = lane('wails:', '/api/audio/a.wav', (m) => said.push(m));
		c.playAll(); await settle();
		expect(plays).toEqual([]);
		expect(err).toHaveBeenCalled();
		expect(said).toHaveLength(1);
		expect(said[0]).toMatch(/recording could not be loaded for playing/); // not the sound: no hint about the sound server (W140)
	});
});

describe('when the system will not play', () => {
	it('says so in the console and in a line when play() is refused, and not when it was only interrupted', async () => {
		const err = vi.spyOn(console, 'error').mockImplementation(() => {});
		const play = vi.spyOn(HTMLMediaElement.prototype, 'play');
		const said: string[] = [];
		const { c } = lane('http:', '/api/audio/a.wav', (m) => said.push(m));
		play.mockImplementation(() => Promise.reject({ name: 'Error', message: 'no sink' }));
		c.playRegion(0, 8000);
		await settle();
		expect(said).toHaveLength(1);
		expect(said[0]).toContain('no sink');
		expect(err).toHaveBeenCalled();
		play.mockImplementation(() => Promise.reject({ name: 'AbortError' })); // a new play or a pause cut it short: nothing is wrong
		c.playRegion(0, 8000);
		await settle();
		expect(said).toHaveLength(1);
	});
	it('says so when the element itself fails', async () => {
		vi.spyOn(console, 'error').mockImplementation(() => {});
		const said: string[] = [];
		const { el } = lane('http:', '/api/audio/a.wav', (m) => said.push(m));
		Object.defineProperty(el, 'error', { value: { code: 4, message: 'bad source' }, configurable: true });
		el.dispatchEvent(new Event('error'));
		expect(said).toHaveLength(1);
		expect(said[0]).toContain('bad source');
	});
	it('warns when it plays but the sound does not move, and not because the system lists no output (W141: WebKitGTK never does)', async () => {
		vi.spyOn(console, 'warn').mockImplementation(() => {});
		vi.stubGlobal('navigator', { mediaDevices: { enumerateDevices: async () => [{ kind: 'audioinput' }] } });
		const said: string[] = [];
		const { c, el } = lane('http:', '/api/audio/a.wav', (m) => said.push(m));
		Object.defineProperty(el, 'readyState', { value: 4, configurable: true });
		Object.defineProperty(el, 'paused', { value: false, configurable: true }); // the mocked play() does not start it
		vi.useFakeTimers();
		try {
			c.playAll();
			await vi.advanceTimersByTimeAsync(2000);
		} finally {
			vi.useRealTimers();
		}
		expect(said.some((m) => /No audio output was found/.test(m))).toBe(false);
		expect(said.some((m) => /did not start/.test(m))).toBe(true);
	});
});

describe('after a play that stalled or failed, the next one rebuilds the playback (W142)', () => {
	function stalled(protocol: 'http:' | 'wails:' = 'http:') {
		vi.spyOn(console, 'warn').mockImplementation(() => {});
		const loads: (string | null)[] = [];
		vi.spyOn(HTMLMediaElement.prototype, 'load').mockImplementation(function (this: HTMLMediaElement) {
			loads.push(this.getAttribute('src'));
			this.currentTime = 0; // as a real element does when it loads
		});
		const said: string[] = [];
		const made = lane(protocol, '/api/audio/a.wav', (m) => said.push(m));
		return { ...made, loads, said };
	}
	async function stallOnce(c: { playAll(): void }, el: HTMLAudioElement) {
		Object.defineProperty(el, 'readyState', { value: 4, configurable: true });
		Object.defineProperty(el, 'paused', { value: false, configurable: true }); // the mocked play() does not start it
		vi.useFakeTimers();
		try {
			c.playAll();
			await vi.advanceTimersByTimeAsync(2000);
		} finally {
			vi.useRealTimers();
		}
	}

	it('lets the source go and loads it again, keeping where it was to play from', async () => {
		const { c, el, loads, said } = stalled();
		await stallOnce(c, el);
		expect(said.some((m) => /did not start/.test(m))).toBe(true);
		expect(loads).toEqual([]);
		c.playRegion(8000, 12000); // 0.5 s to 0.75 s
		expect(loads).toEqual([null, '/api/audio/a.wav']); // let go, then the same source again
		expect(el.getAttribute('src')).toBe('/api/audio/a.wav');
		expect(el.currentTime).toBeCloseTo(0.5);
		expect(plays.at(-1)).toBe('/api/audio/a.wav');
	});
	it('sets the time again when the metadata comes, for a web view that dropped the seek made before it', async () => {
		const { c, el } = stalled();
		await stallOnce(c, el);
		c.playRegion(8000, 12000);
		el.currentTime = 0; // dropped
		el.dispatchEvent(new Event('loadedmetadata'));
		expect(el.currentTime).toBeCloseTo(0.5);
	});
	it('does not move a newer play with that late seek', async () => {
		const { c, el } = stalled();
		await stallOnce(c, el);
		c.playRegion(8000, 12000);
		c.playAll(); // from 0, before the metadata came
		el.dispatchEvent(new Event('loadedmetadata'));
		expect(el.currentTime).toBe(0);
	});
	it('does it once: the play after a good one is left alone', async () => {
		const { c, el, loads } = stalled();
		await stallOnce(c, el);
		c.playAll();
		c.playAll();
		expect(loads).toHaveLength(2);
	});
	it('does it after the element itself failed', () => {
		vi.spyOn(console, 'error').mockImplementation(() => {});
		const { c, el, loads } = stalled();
		Object.defineProperty(el, 'error', { value: { code: 2, message: 'network' }, configurable: true });
		el.dispatchEvent(new Event('error'));
		c.playAll();
		expect(loads).toEqual([null, '/api/audio/a.wav']);
	});
	it('does it with the blob source of the desktop shell, keeping that blob', async () => {
		const { c, el, loads } = stalled('wails:');
		c.playAll();
		await settle();
		const blob = el.getAttribute('src');
		expect(blob).toMatch(/^blob:/);
		await stallOnce(c, el);
		c.playAll();
		await settle();
		expect(loads).toEqual([null, blob]);
		expect(el.getAttribute('src')).toBe(blob);
	});
	it('does nothing when every play went well', () => {
		const { c, loads } = stalled();
		c.playAll();
		c.playRegion(0, 8000);
		expect(loads).toEqual([]);
	});
});

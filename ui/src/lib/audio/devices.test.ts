// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { missingDevice, watchStall, STALL_MESSAGE } from './devices';

afterEach(() => {
	vi.restoreAllMocks();
	vi.useRealTimers();
});

const devices = (kinds: string[]) => ({ enumerateDevices: async () => kinds.map((kind) => ({ kind })) }) as unknown as MediaDevices;

describe('missingDevice', () => {
	it('says so, and logs a warning, when the system lists no microphone', async () => {
		const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
		expect(await missingDevice('audioinput', devices(['audiooutput']))).toBe('No microphone was found. Connect one, or choose it in the system settings.');
		expect(warn).toHaveBeenCalled();
	});
	it('says so when the system lists no speakers', async () => {
		vi.spyOn(console, 'warn').mockImplementation(() => {});
		expect(await missingDevice('audiooutput', devices(['audioinput']))).toBe('No audio output was found. Connect speakers or headphones, or choose them in the system settings.');
	});
	it('says nothing when there is one', async () => {
		expect(await missingDevice('audioinput', devices(['audioinput']))).toBeNull();
	});
	it('says nothing when the web view does not list devices of that kind at all (not knowing is not a warning)', async () => {
		expect(await missingDevice('audiooutput', undefined)).toBeNull();
		expect(await missingDevice('audiooutput', { enumerateDevices: async () => Promise.reject(new Error('x')) } as unknown as MediaDevices)).toBeNull();
	});
});

function fakeAudio(over: Partial<Record<string, unknown>> = {}) {
	return Object.assign(new EventTarget(), { paused: false, ended: false, currentTime: 2, readyState: 4 }, over) as unknown as HTMLAudioElement;
}

describe('watchStall', () => {
	beforeEach(() => vi.useFakeTimers());
	it('warns, in the console and to the caller, when it is playing and the time has not moved', () => {
		const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
		const said: string[] = [];
		watchStall(fakeAudio(), (m) => said.push(m));
		vi.advanceTimersByTime(2000);
		expect(said).toEqual([STALL_MESSAGE]);
		expect(warn).toHaveBeenCalled();
	});
	it('says nothing when the time moved', () => {
		const a = fakeAudio();
		const said: string[] = [];
		watchStall(a, (m) => said.push(m));
		a.currentTime = 2.5;
		vi.advanceTimersByTime(2000);
		expect(said).toEqual([]);
	});
	it('says nothing when it is still loading (the network, not the device), or was paused or finished', () => {
		for (const over of [{ readyState: 1 }, { paused: true }, { ended: true }]) {
			const said: string[] = [];
			watchStall(fakeAudio(over), (m) => said.push(m));
			vi.advanceTimersByTime(2000);
			expect(said).toEqual([]);
		}
	});
	it('says nothing once cancelled', () => {
		const said: string[] = [];
		watchStall(fakeAudio(), (m) => said.push(m))();
		vi.advanceTimersByTime(2000);
		expect(said).toEqual([]);
	});
});

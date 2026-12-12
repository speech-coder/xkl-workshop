// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { playBlob } from './playblob';

afterEach(() => {
	vi.unstubAllGlobals();
	vi.useRealTimers();
});

function fakeAudio(play: () => Promise<void>) {
	const made: { onended: (() => void) | null; onerror: (() => void) | null; error: { message: string; code: number } | null; paused: boolean; currentTime: number }[] = [];
	vi.stubGlobal(
		'Audio',
		class {
			onended: (() => void) | null = null;
			onerror: (() => void) | null = null;
			error: { message: string; code: number } | null = null;
			paused = false;
			currentTime = 0;
			constructor() {
				made.push(this);
			}
			play = play;
			pause() {
				this.paused = true;
			}
		}
	);
	URL.createObjectURL = () => 'blob:x';
	URL.revokeObjectURL = () => {};
	return made;
}

describe('playBlob', () => {
	it('says nothing when it plays to its end, once', async () => {
		const made = fakeAudio(async () => {});
		const ends: (string | undefined)[] = [];
		playBlob(new Blob(['x']), (e) => ends.push(e));
		await Promise.resolve();
		made[0].onended!();
		made[0].onended!();
		expect(ends).toEqual([undefined]);
	});
	it('says what the system said when play() is refused, once, even if the element also complains', async () => {
		const made = fakeAudio(() => Promise.reject({ name: 'NotAllowedError' }));
		const ends: (string | undefined)[] = [];
		playBlob(new Blob(['x']), (e) => ends.push(e));
		made[0].error = { message: '', code: 4 };
		made[0].onerror!();
		await Promise.resolve();
		await Promise.resolve();
		expect(ends).toEqual(['NotAllowedError']);
	});
	it('does not say anything when it is stopped by the person', async () => {
		const made = fakeAudio(async () => {});
		const ends: (string | undefined)[] = [];
		const stop = playBlob(new Blob(['x']), (e) => ends.push(e));
		stop();
		made[0].onended?.();
		expect(ends).toEqual([]);
	});
	it('tells how far it has played, as it plays, and stops telling when it ends or is stopped', async () => {
		vi.useFakeTimers();
		const made = fakeAudio(async () => {});
		const times: number[] = [];
		const stop = playBlob(new Blob(['x']), () => {}, (t) => times.push(t));
		await Promise.resolve();
		made[0].currentTime = 0.5;
		vi.advanceTimersByTime(100);
		made[0].currentTime = 1.25;
		vi.advanceTimersByTime(100);
		expect(times).toEqual([0.5, 1.25]);
		stop();
		vi.advanceTimersByTime(500);
		expect(times).toHaveLength(2);
		const again = fakeAudio(async () => {});
		playBlob(new Blob(['x']), () => {}, (t) => times.push(t));
		again[0].currentTime = 2;
		again[0].onended!();
		vi.advanceTimersByTime(500);
		expect(times).toHaveLength(2);
	});
	it('warns, and does not end, when it plays but the sound does not move', async () => {
		vi.useFakeTimers();
		vi.spyOn(console, 'warn').mockImplementation(() => {});
		const made = fakeAudio(async () => {});
		Object.assign(made, {});
		const warned: string[] = [];
		const ends: unknown[] = [];
		playBlob(new Blob(['x']), (e) => ends.push(e), undefined, (m) => warned.push(m));
		Object.assign(made[0], { readyState: 4 });
		await Promise.resolve();
		await Promise.resolve();
		vi.advanceTimersByTime(2000);
		expect(warned).toHaveLength(1);
		expect(ends).toEqual([]);
	});
});

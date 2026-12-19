import { afterEach, describe, expect, it, vi } from 'vitest';
import { describePlayError, playFailed } from './playerror';

afterEach(() => vi.restoreAllMocks());

describe('describePlayError', () => {
	it('says that the system blocked it, and to press again', () => {
		expect(describePlayError({ name: 'NotAllowedError' })).toBe('Playing was blocked by the system. Press play again.');
	});
	it('says that the audio is not playable', () => {
		expect(describePlayError({ name: 'NotSupportedError' })).toBe('The system cannot play this audio.');
	});
	it('names the cause the system gave, in one short line', () => {
		expect(describePlayError({ name: 'Error', message: 'no sink' })).toBe('The sound could not be played (no sink).');
		expect(describePlayError({ code: 4 })).toContain('error 4');
		expect(describePlayError(undefined)).toBe('The sound could not be played.');
	});
});

describe('playFailed', () => {
	it('logs the cause to the console and returns the words', () => {
		const log = vi.spyOn(console, 'error').mockImplementation(() => {});
		const e = { name: 'Error', message: 'x' };
		expect(playFailed('Play', e)).toContain('x');
		expect(log).toHaveBeenCalledWith('Play: audio failed', e);
	});
});

describe('mayBeTheSoundServer (W140)', () => {
	it('is true for a play that failed or stalled, false for the autoplay rule, a missing decoder and a recording that did not load', async () => {
		const { mayBeTheSoundServer, describePlayError, describeLoadError } = await import('./playerror');
		const { STALL_MESSAGE } = await import('./devices');
		expect(mayBeTheSoundServer(STALL_MESSAGE)).toBe(true);
		expect(mayBeTheSoundServer(describePlayError({ name: 'AbortError', message: 'pipeline error' }))).toBe(true);
		expect(mayBeTheSoundServer(describePlayError({ code: 4 }))).toBe(true);
		expect(mayBeTheSoundServer(describePlayError({ name: 'NotAllowedError' }))).toBe(false);
		expect(mayBeTheSoundServer(describePlayError({ name: 'NotSupportedError' }))).toBe(false);
		expect(mayBeTheSoundServer(describeLoadError(new TypeError('Failed to fetch')))).toBe(false);
	});
	it('says what did not load, with the cause', async () => {
		const { describeLoadError } = await import('./playerror');
		expect(describeLoadError(new TypeError('Failed to fetch'))).toBe('The recording could not be loaded for playing. (Failed to fetch)');
	});
});

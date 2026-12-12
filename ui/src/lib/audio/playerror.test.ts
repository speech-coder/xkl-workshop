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
	it('names the cause the system gave, and where to look', () => {
		expect(describePlayError({ name: 'Error', message: 'no sink' })).toBe("The sound could not be played: no sink. Check the system's audio output and sound server.");
		expect(describePlayError({ code: 4 })).toContain('error 4');
		expect(describePlayError(undefined)).toBe("The sound could not be played. Check the system's audio output and sound server.");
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

import { describe, expect, it, vi } from 'vitest';
import { resetSound } from './hint';
import { onSoundReset } from './wasreset';

describe('a reset of the sound', () => {
	it('tells whoever holds a playback before the shell is asked and after it answers, and no one who has left (W157)', async () => {
		const seen: string[] = [];
		const off = onSoundReset(() => seen.push('drop'));
		const fetch = vi.fn(async () => {
			seen.push('asked');
			return new Response('done', { status: 200, headers: { 'Content-Type': 'text/plain' } });
		});
		await resetSound(fetch);
		expect(seen).toEqual(['drop', 'asked', 'drop']);
		off();
		await resetSound(fetch);
		expect(seen).toEqual(['drop', 'asked', 'drop', 'asked']);
	});
});

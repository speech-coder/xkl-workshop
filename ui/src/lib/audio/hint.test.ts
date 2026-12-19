import { afterEach, describe, expect, it, vi } from 'vitest';
import { audioHint, carriesAudioHint, forgetAudioHint, resetSound, sayWithHint } from './hint';

afterEach(() => forgetAudioHint());

const HINT = 'Under WSL this is usually WSLg’s sound server: run desktop/wslg-audio-reset.sh.';
const shell = (status: number, body = '', type = 'text/plain; charset=utf-8') =>
	vi.fn(async () => new Response(status === 204 ? null : body, { status, headers: status === 204 ? {} : { 'Content-Type': type } }));

describe('audioHint', () => {
	it('is the shell’s text when it has one', async () => {
		expect(await audioHint(shell(200, `${HINT}\n`))).toBe(HINT);
	});
	it('is empty when the shell has nothing to add (204), when there is no shell (404), and when the request fails', async () => {
		expect(await audioHint(shell(204))).toBe('');
		forgetAudioHint();
		expect(await audioHint(shell(404, 'not found'))).toBe('');
		forgetAudioHint();
		expect(await audioHint(vi.fn(async () => Promise.reject(new TypeError('no route'))))).toBe('');
	});
	it('is empty when a host answers with the site’s own page (an SPA fallback gives every path a 200)', async () => {
		expect(await audioHint(shell(200, '<!doctype html><html><body>mxklab</body></html>', 'text/html'))).toBe('');
		forgetAudioHint();
		expect(await audioHint(shell(200, '<!doctype html><html></html>'))).toBe(''); // even if it said text/plain
		forgetAudioHint();
		expect(await audioHint(shell(200, 'Not found', 'text/html'))).toBe(''); // and any answer that is not plain text
	});
	it('asks the shell once per page', async () => {
		const f = shell(200, HINT);
		await audioHint(f);
		await audioHint(f);
		expect(f).toHaveBeenCalledTimes(1);
		expect(f).toHaveBeenCalledWith('/__shell/audio-hint');
	});
});

describe('sayWithHint', () => {
	it('says the message at once, then again with the hint after it', async () => {
		let shown: string | null = null;
		const said: string[] = [];
		await sayWithHint('No audio output was found.', (t) => said.push((shown = t)), () => shown, shell(200, HINT));
		expect(said).toEqual(['No audio output was found.', `No audio output was found. ${HINT}`]);
	});
	it('says the message alone when there is no hint', async () => {
		let shown: string | null = null;
		await sayWithHint('The sound did not start.', (t) => (shown = t), () => shown, shell(204));
		expect(shown).toBe('The sound did not start.');
	});
	it('does not bring the message back when it was replaced or cleared before the hint came', async () => {
		let shown: string | null = null;
		let answer!: (r: Response) => void;
		const slow = vi.fn(() => new Promise<Response>((r) => (answer = r)));
		const done = sayWithHint('The sound did not start.', (t) => (shown = t), () => shown, slow);
		shown = null; // the person went on, or another message took its place
		answer(new Response(HINT, { status: 200 }));
		await done;
		expect(shown).toBeNull();
	});
});

describe('carriesAudioHint', () => {
	it('is true for a message that ends with the shell’s hint, once the hint has come', async () => {
		expect(carriesAudioHint(`The sound did not start. ${HINT}`)).toBe(false); // not asked yet
		await audioHint(shell(200, HINT));
		expect(carriesAudioHint(`The sound did not start. ${HINT}`)).toBe(true);
		expect(carriesAudioHint('The sound did not start.')).toBe(false);
		expect(carriesAudioHint(null)).toBe(false);
	});
	it('is false everywhere when there is no hint (a browser, or a Linux that is not WSLg)', async () => {
		await audioHint(shell(204));
		expect(carriesAudioHint('The sound did not start.')).toBe(false);
		expect(carriesAudioHint('')).toBe(false); // '' ends with '': the empty hint must not count
	});
	it('forgets the hint with the answer', async () => {
		await audioHint(shell(200, HINT));
		forgetAudioHint();
		expect(carriesAudioHint(`x ${HINT}`)).toBe(false);
	});
});

describe('resetSound', () => {
	const RESTARTED = 'A new PulseAudio (pid 9) is running and answers. Press Play again in the app.';
	it('posts to the shell and hands on what it said, ok when it ended well', async () => {
		const f = shell(200, `${RESTARTED}\n`);
		expect(await resetSound(f)).toEqual({ ok: true, text: RESTARTED });
		expect(f).toHaveBeenCalledWith('/__shell/audio-reset', { method: 'POST' });
	});
	it('is not ok, with the shell’s reason, when the reset failed or one is already running', async () => {
		const why = 'No new PulseAudio started within 15 s. Run wsl --shutdown in Windows (it closes every WSL app).';
		expect(await resetSound(shell(502, why))).toEqual({ ok: false, text: why });
		expect(await resetSound(shell(409, 'The sound is already being reset.\n'))).toEqual({ ok: false, text: 'The sound is already being reset.' });
	});
	it('says only that it could not, for no shell, a site’s page, an empty answer or a failed request', async () => {
		const failed = { ok: false, text: 'The sound could not be reset.' };
		expect(await resetSound(shell(200, '<!doctype html><html></html>', 'text/html'))).toEqual(failed);
		expect(await resetSound(shell(200, '<!doctype html><html></html>'))).toEqual(failed);
		expect(await resetSound(shell(200, ''))).toEqual(failed);
		expect(await resetSound(shell(404, 'Not found', 'text/html'))).toEqual(failed);
		expect(await resetSound(vi.fn(async () => Promise.reject(new TypeError('no route'))))).toEqual(failed);
	});
});

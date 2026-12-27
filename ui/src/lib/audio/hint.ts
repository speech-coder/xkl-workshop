/**
 * A sentence the desktop shell adds to a sound that would not play, for a cause only it can see: under WSLg, WSLg's own sound server
 * hangs at times, and then every message the page has ("no audio output", "the sound did not start", a refused play) points at the
 * wrong thing (desktop/audiohint.go, docs/troubleshooting-linux.md). In a browser there is no shell and no hint.
 *
 * Asked once per page, and only when a sound has failed.
 */
import { soundWasReset } from './wasreset';

type Fetch = (input: string, init?: RequestInit) => Promise<Response>;

let asked: Promise<string> | null = null;
let known = ''; // the hint, once it has come

/** The shell's hint, or '' when there is none (no shell, nothing to add, or the shell did not answer). */
export function audioHint(doFetch: Fetch = (i, init) => fetch(i, init)): Promise<string> {
	asked ??= doFetch('/__shell/audio-hint')
		.then(async (r) => {
			// Only the shell's plain sentence: a host that answers every path with the site's own page (an SPA fallback) gives a 200 too.
			if (r.status !== 200 || !(r.headers.get('Content-Type') ?? '').startsWith('text/plain')) return '';
			known = plainText(await r.text());
			return known;
		})
		.catch(() => '');
	return asked;
}

/**
 * Says `message` at once through `say`, and again with the shell's hint after it when there is one, unless `current` shows that the
 * message has been replaced or cleared by then (another message, or the person going on).
 */
export function sayWithHint(message: string, say: (text: string) => void, current: () => string | null | undefined, doFetch?: Fetch): Promise<void> {
	say(message);
	return audioHint(doFetch).then((hint) => {
		if (hint && current() === message) say(`${message} ${hint}`);
	});
}

/** The shell's sentence, or '' for anything else: too long, or markup. */
function plainText(body: string): string {
	const text = body.trim();
	return text.length <= 400 && !text.includes('<') ? text : '';
}

/** Whether a message ends with the shell's hint: then the shell can also reset the sound (`resetSound`, the Reset sound button). */
export function carriesAudioHint(text: string | null | undefined): boolean {
	return known !== '' && !!text?.endsWith(known);
}

/**
 * Asks the shell to restart WSLg's sound server, hung or not (desktop/audioreset.go, which runs desktop/wslg-audio-reset.sh). `text`
 * is what the shell said happened, or why it could not; `ok` is whether it ended well. Usually 5 to 15 s, at worst a few minutes (the shell
 * stops it at 3): it looks twice, 5 s apart, and waits for the new server to answer. Nothing else is needed after it: the next play rebuilds the element (W142).
 */
export async function resetSound(doFetch: Fetch = (i, init) => fetch(i, init)): Promise<{ ok: boolean; text: string }> {
	const failed = { ok: false, text: 'The sound could not be reset.' };
	// before: what plays or waits to play is let go; after: whatever was made while the server was restarting, too
	soundWasReset();
	try {
		const r = await doFetch('/__shell/audio-reset', { method: 'POST' });
		if (!(r.headers.get('Content-Type') ?? '').startsWith('text/plain')) return failed;
		const text = plainText(await r.text());
		return text ? { ok: r.status === 200, text } : failed;
	} catch {
		return failed;
	} finally {
		soundWasReset();
	}
}

/** For tests: forget the answer, as a new page would. */
export function forgetAudioHint() {
	asked = null;
	known = '';
}

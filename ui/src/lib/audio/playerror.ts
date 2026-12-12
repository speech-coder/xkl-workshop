/**
 * What went wrong when the system would not play a sound, in words for the person. The causes are outside the app (no output device, the
 * sound server not running or stalled, the system's autoplay rule), and differ by platform, so the text names the cause the system gave
 * and says where to look, and `playFailed` also writes it to the console for whoever has to dig.
 *
 * `e` is what `play()` was refused with (a DOMException), or an element's MediaError.
 */
import { report } from '../log';
export function describePlayError(e: unknown): string {
	const x = e as { name?: string; message?: string; code?: number } | null | undefined;
	if (x?.name === 'NotAllowedError') return 'Playing was blocked by the system. Press play again.';
	if (x?.name === 'NotSupportedError') return 'The system cannot play this audio.';
	const said = (x?.message || x?.name || (x?.code ? `error ${x.code}` : '') || String(e ?? '')).trim();
	return `The sound could not be played${said ? `: ${said}` : ''}. Check the system's audio output and sound server.`;
}

/** Say it in the console, with the cause as the system gave it, and give back the words for the page. */
export function playFailed(what: string, e: unknown): string {
	report('error', `${what}: audio failed`, e);
	return describePlayError(e);
}

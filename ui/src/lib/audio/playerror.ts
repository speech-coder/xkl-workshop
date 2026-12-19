/**
 * What went wrong when the system would not play a sound, in words for the person. The causes are outside the app (no output device, the
 * sound server not running or stalled, the system's autoplay rule), and differ by platform, so the text names the cause the system gave
 * and says where to look, and `playFailed` also writes it to the console for whoever has to dig.
 *
 * `e` is what `play()` was refused with (a DOMException), or an element's MediaError.
 */
import { report } from '../log';

/** The system's autoplay rule refused: pressing again is the cure, and no sound server is at fault. */
export const BLOCKED_MESSAGE = 'Playing was blocked by the system. Press play again.';

/** The web view has no decoder or output for it (missing GStreamer plugins, on Linux): no sound server is at fault either. */
export const UNSUPPORTED_MESSAGE = 'The system cannot play this audio.';

const LOAD_FAILED = 'The recording could not be loaded for playing.';

/** The recording's bytes did not arrive for playing (desktop: the blob the element plays from): the network or the server, not the sound. */
export function describeLoadError(e: unknown): string {
	const x = e as { message?: string } | null | undefined;
	const said = (x?.message || String(e ?? '')).trim();
	return `${LOAD_FAILED} ${said ? `(${said})` : ''}`.trim();
}

/**
 * Whether the sound server could be behind this message, so that the shell's hint about it belongs after it (W140): a play that was
 * refused for another reason, or failed, or stalled. Not the autoplay rule, a missing decoder, or a recording that did not load.
 */
export function mayBeTheSoundServer(message: string): boolean {
	return message !== BLOCKED_MESSAGE && message !== UNSUPPORTED_MESSAGE && !message.startsWith(LOAD_FAILED);
}

export function describePlayError(e: unknown): string {
	const x = e as { name?: string; message?: string; code?: number } | null | undefined;
	if (x?.name === 'NotAllowedError') return BLOCKED_MESSAGE;
	if (x?.name === 'NotSupportedError') return UNSUPPORTED_MESSAGE;
	const said = (x?.message || x?.name || (x?.code ? `error ${x.code}` : '') || String(e ?? '')).trim();
	return `The sound could not be played${said ? ` (${said})` : ''}.`;
}

/** Say it in the console, with the cause as the system gave it, and give back the words for the page. */
export function playFailed(what: string, e: unknown): string {
	report('error', `${what}: audio failed`, e);
	return describePlayError(e);
}

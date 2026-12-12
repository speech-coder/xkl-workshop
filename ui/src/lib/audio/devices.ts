/**
 * Warnings about the audio devices (design 20). Whether a microphone or speakers can be reached is the system's: what the web view says
 * differs by platform (WebKitGTK on Linux, WKWebView on macOS, WebView2 on Windows) and some of it is not said at all, so these say
 * what is known, log it as a warning, and say nothing when it is not known.
 */
import { report } from '../log';

export const STALL_MESSAGE = 'The sound did not start. The audio output may be unavailable or stalled: check the system’s sound settings and the sound server.';

const NONE = {
	audioinput: 'No microphone was found. Connect one, or choose it in the system settings.',
	audiooutput: 'No audio output was found. Connect speakers or headphones, or choose them in the system settings.'
} as const;

/** The warning for a missing device of this kind, or null when there is one or the web view does not tell. */
export async function missingDevice(kind: keyof typeof NONE, media: MediaDevices | undefined = typeof navigator === 'undefined' ? undefined : navigator.mediaDevices): Promise<string | null> {
	if (!media?.enumerateDevices) return null;
	let all: MediaDeviceInfo[];
	try {
		all = await media.enumerateDevices();
	} catch (e) {
		report('warn', 'The audio devices could not be listed', e);
		return null;
	}
	// A web view that lists no outputs at all (some do not list them) lists no inputs either, or lists only the kinds it knows: nothing of
	// the other kind is then not a finding. A list with something in it and none of this kind is.
	if (all.length === 0 || all.some((d) => d.kind === kind)) return null;
	report('warn', NONE[kind], all.map((d) => d.kind));
	return NONE[kind];
}

/**
 * Watches an element that has been told to play: if, after `ms`, it is playing (not paused or ended), has the data, and its time has not
 * moved, the device is not taking the sound (a sound server that is down or stalled does this, with no error). `onStall` hears it once.
 * Gives back the call that stops watching.
 */
export function watchStall(a: HTMLAudioElement, onStall: (message: string) => void, ms = 1500): () => void {
	const from = a.currentTime;
	const timer = setTimeout(() => {
		if (a.paused || a.ended || a.readyState < 3 || a.currentTime !== from) return;
		report('warn', 'Audio: playing, but the time has not moved', { currentTime: a.currentTime, readyState: a.readyState });
		onStall(STALL_MESSAGE);
	}, ms);
	return () => clearTimeout(timer);
}

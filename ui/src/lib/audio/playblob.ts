import { watchStall } from './devices';

/**
 * Plays a blob (a take's WAV) through an audio element. `onEnd` is called once: with no argument when it played to its end, or with what went
 * wrong when it could not play (what `play()` was refused with, which is the cause, and not the element's own error that follows it). What it
 * answers stops it, and then `onEnd` is not called: the person did that. `onWarn` hears it if the element plays but the sound does not move
 * (an output device that is not taking it), which is not an end: it may still come right.
 */
export function playBlob(blob: Blob, onEnd: (error?: string) => void, onTime?: (seconds: number) => void, onWarn?: (message: string) => void): () => void {
	const url = URL.createObjectURL(blob);
	const audio = new Audio(url);
	let over = false;
	let settled = false; // play() has answered
	let elementError: string | undefined;
	// `onTime` hears how far the playing has come, ten times a second (the element's own timeupdate is too coarse for tenths).
	const timer = onTime ? setInterval(() => onTime(audio.currentTime), 100) : undefined;
	let unwatch: (() => void) | undefined;
	const release = () => {
		clearInterval(timer);
		unwatch?.();
		audio.pause();
		URL.revokeObjectURL(url);
	};
	const end = (error?: string) => {
		if (over) return;
		over = true;
		release();
		onEnd(error);
	};
	audio.onended = () => end();
	audio.onerror = () => {
		const said = audio.error?.message || `error ${audio.error?.code ?? ''}`.trim();
		if (settled) end(said);
		else elementError = said; // play() is about to say why
	};
	audio.play().then(
		() => {
			settled = true;
			if (elementError) end(elementError);
			else if (!over && onWarn) unwatch = watchStall(audio, onWarn);
		},
		(e) => {
			settled = true;
			end(e?.name || elementError || String(e));
		}
	);
	return () => {
		if (over) return;
		over = true;
		release();
	};
}

/**
 * Whoever holds a playback (a media element's pipeline, a sound context) says here what to do when the sound server is reset:
 * what was made before goes nowhere after it (W142), and what waits to be played is not wanted any more.
 */
const holders = new Set<() => void>();

/** Calls `drop` at each reset until the returned function is called. */
export function onSoundReset(drop: () => void): () => void {
	holders.add(drop);
	return () => holders.delete(drop);
}

export function soundWasReset(): void {
	for (const drop of holders) drop();
}

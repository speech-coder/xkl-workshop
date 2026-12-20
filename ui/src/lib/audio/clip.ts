/**
 * Plays a stretch of the decoded recording exactly, sample for sample, through Web Audio (design 22 step 2, W147): what the boundary
 * popup plays, one side of a boundary or both. The waveform lane's audio element stops at the end of a region on its `timeupdate`,
 * which WebKit fires about every 250 ms, so a side would run on into the next word; here the stretch is cut from the samples, and so
 * it ends where it ends. Each end fades in or out over 5 ms (Q4: no snapping to a zero crossing, and no click either).
 *
 * The failures are said as the element's are (audio/playerror.ts, audio/devices.ts): a refused start with the cause, and a start
 * that does not move (the sound server down or hung, as WSLg's does) as STALL_MESSAGE. After either, the next play makes a new
 * context, as W142 makes a new pipeline for the element: one made before a sound server was restarted goes nowhere after it.
 *
 * Between plays the context is suspended, so it holds no stream open on the sound server (under WSLg, the very thing that hangs), and
 * `dispose` closes it when the view goes.
 */
import { report } from '../log';
import { describePlayError } from './playerror';
import { STALL_MESSAGE } from './devices';

/** How long each end fades, in seconds. Shorter than any phone, long enough that a cut in the middle of a wave does not click. */
export const FADE_S = 0.005;

/**
 * A context that would not resume. WebKit starts Web Audio only after a real gesture (a click or a key), and a play without one waits
 * for ever with no error; a sound server that has hung may do the same. Either way pressing again is the first thing to try.
 */
export const NOT_LET_MESSAGE = 'The sound did not start: the system did not let it play. Press Play again.';

/** How long a start may take before it is a stall: as the element's (watchStall). */
export const STALL_MS = 1500;

export type ClipDeps = {
	newContext: () => AudioContext;
	setTimer: (f: () => void, ms: number) => unknown;
	clearTimer: (t: unknown) => void;
};

const defaults: ClipDeps = {
	newContext: () => new (window.AudioContext || (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext)(),
	setTimer: (f, ms) => setTimeout(f, ms),
	clearTimer: (t) => clearTimeout(t as ReturnType<typeof setTimeout>)
};

export type ClipEvents = {
	/** Once: with nothing when it played to its end, or with what went wrong. Not when it is stopped (the person did that). */
	onEnd?: (error?: string) => void;
	/** The start did not move: not an end, it may still come right. */
	onWarn?: (message: string) => void;
};

/**
 * A player of stretches, with one context it keeps between plays. A new play stops the one before (without its `onEnd`). `play`
 * gives back what stops it.
 */
export function createClipPlayer(deps: ClipDeps = defaults) {
	let ctx: AudioContext | null = null;
	let broken = false; // the last play failed or stalled: the next one makes a new context
	let stopCurrent: (() => void) | null = null;
	let replacing = false; // a new play is stopping the one before: the context is about to be used, not idle

	/** Nothing is playing: the context lets go of the sound server until the next play. */
	function idle() {
		if (replacing || !ctx || ctx.state !== 'running') return;
		ctx.suspend().catch(() => {});
	}

	function context(): AudioContext {
		if (ctx && (broken || ctx.state === 'closed')) {
			const old = ctx;
			ctx = null;
			old.close().catch(() => {});
		}
		broken = false;
		ctx ??= deps.newContext();
		return ctx;
	}

	function play(samples: Float32Array, sampleRate: number, from: number, to: number, ev: ClipEvents = {}): () => void {
		replacing = true;
		stopCurrent?.();
		replacing = false;
		const a = Math.max(0, Math.min(from, to, samples.length));
		const b = Math.min(samples.length, Math.max(from, to));
		let over = false;
		let timer: unknown = null;
		let source: AudioBufferSourceNode | null = null;
		const release = () => {
			if (timer !== null) deps.clearTimer(timer);
			timer = null;
			if (source) {
				source.onended = null;
				try {
					source.stop();
				} catch {
					// not started yet, or already stopped
				}
				source.disconnect();
			}
			if (stopCurrent === stop) stopCurrent = null;
		};
		const end = (error?: string) => {
			if (over) return;
			over = true;
			release();
			idle();
			ev.onEnd?.(error);
		};
		const fail = (what: string, e: unknown) => {
			report('error', `${what}: audio failed`, e);
			broken = true;
			end(describePlayError(e));
		};
		function stop() {
			if (over) return;
			over = true;
			release();
			idle();
		}
		stopCurrent = stop;
		if (b - a <= 0 || !(sampleRate > 0)) {
			end();
			return stop;
		}
		let c: AudioContext;
		try {
			c = context();
			const buffer = c.createBuffer(1, b - a, sampleRate);
			buffer.getChannelData(0).set(samples.subarray(a, b));
			source = c.createBufferSource();
			source.buffer = buffer;
			const gain = c.createGain();
			source.connect(gain).connect(c.destination);
			const length = (b - a) / sampleRate;
			const fade = Math.min(FADE_S, length / 4);
			const startAt = (t0: number) => {
				gain.gain.setValueAtTime(0, t0);
				gain.gain.linearRampToValueAtTime(1, t0 + fade);
				gain.gain.setValueAtTime(1, t0 + length - fade);
				gain.gain.linearRampToValueAtTime(0, t0 + length);
				source!.onended = () => end();
				source!.start(t0);
			};
			const stall = (why: string) => {
				report('warn', why, { currentTime: c.currentTime, state: c.state });
				broken = true;
				ev.onWarn?.(STALL_MESSAGE);
			};
			// The time of a context that is running moves; one that does not move after a while is not taking the sound.
			const begin = () => {
				const t0 = c.currentTime;
				startAt(t0);
				timer = deps.setTimer(() => {
					timer = null;
					if (!over && c.currentTime === t0) stall('Audio: a clip is playing, but the time has not moved');
				}, STALL_MS);
			};
			if (c.state === 'running') begin();
			else {
				// suspended (between plays, or before the first gesture): resume first. One that does not answer in time ends the play,
				// with NOT_LET_MESSAGE (no gesture, or a hung server), and the next play makes a new context; one that answers in time
				// is watched from when it starts.
				timer = deps.setTimer(() => {
					timer = null;
					if (over) return;
					report('warn', 'Audio: the clip player did not resume', { state: c.state });
					broken = true;
					end(NOT_LET_MESSAGE);
				}, STALL_MS);
				c.resume().then(
					() => {
						// ended while it resumed (stopped, the popup closed, or not in time): the context it woke is let go again, unless a
						// newer play has it (Copilot on #207)
						if (over) {
							if (stopCurrent === null && c.state === 'running') c.suspend().catch(() => {});
							return;
						}
						if (timer !== null) deps.clearTimer(timer);
						timer = null;
						try {
							begin();
						} catch (e) {
							fail('Clip', e);
						}
					},
					(e) => {
						if (!over) fail('Clip', e);
					}
				);
			}
		} catch (e) {
			fail('Clip', e);
		}
		return stop;
	}

	/** Stops what is playing, if anything (no `onEnd`). */
	function stopAll() {
		stopCurrent?.();
	}

	/** The view is gone: what plays stops, and the context is closed. */
	function dispose() {
		stopAll();
		const old = ctx;
		ctx = null;
		old?.close().catch(() => {});
	}

	return { play, stop: stopAll, dispose };
}

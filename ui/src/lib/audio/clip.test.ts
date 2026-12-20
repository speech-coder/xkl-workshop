import { describe, expect, it, vi } from 'vitest';
import { createClipPlayer, FADE_S, NOT_LET_MESSAGE, STALL_MS } from './clip';
import { STALL_MESSAGE } from './devices';

vi.mock('../log', () => ({ report: () => {} }));

/** A context that records what is asked of it, with a time that moves only when told. */
function fakeContext(state: AudioContextState = 'running') {
	const ramps: [string, number, number][] = [];
	const started: number[] = [];
	const sources: { onended: (() => void) | null; stopped: boolean; disconnected: boolean; start: (t: number) => void; buffer: { data: Float32Array; rate: number } | null }[] = [];
	const resumes: { ok: () => void; no: (e: unknown) => void }[] = [];
	const c = {
		state,
		currentTime: 0,
		destination: {},
		closed: false,
		createBuffer: (_ch: number, n: number, rate: number) => {
			const data = new Float32Array(n);
			return { data, rate, getChannelData: () => data };
		},
		createBufferSource: () => {
			const s = {
				buffer: null as { data: Float32Array; rate: number } | null,
				onended: null as (() => void) | null,
				stopped: false,
				disconnected: false,
				connect: (g: unknown) => g,
				disconnect: () => (s.disconnected = true),
				start: (t: number) => started.push(t),
				stop: () => (s.stopped = true)
			};
			sources.push(s);
			return s;
		},
		createGain: () => ({
			connect: () => {},
			gain: {
				setValueAtTime: (v: number, t: number) => ramps.push(['set', v, t]),
				linearRampToValueAtTime: (v: number, t: number) => ramps.push(['ramp', v, t])
			}
		}),
		resume: () =>
			new Promise<void>((ok, no) => {
				resumes.push({ ok: () => ((c.state = 'running'), ok()), no });
			}),
		suspends: 0,
		suspend: () => {
			c.suspends++;
			c.state = 'suspended';
			return Promise.resolve();
		},
		close: () => {
			c.closed = true;
			c.state = 'closed';
			return Promise.resolve();
		}
	};
	// the last resume asked for, or the one numbered
	return { c, ramps, started, sources, answer: (i = resumes.length - 1) => resumes[i] ?? null };
}

function setup(state: AudioContextState = 'running') {
	const made: ReturnType<typeof fakeContext>[] = [];
	const timers: { f: () => void; ms: number; cleared: boolean }[] = [];
	const player = createClipPlayer({
		newContext: () => {
			const f = fakeContext(state);
			made.push(f);
			return f.c as unknown as AudioContext;
		},
		setTimer: (f, ms) => {
			const t = { f, ms, cleared: false };
			timers.push(t);
			return t;
		},
		clearTimer: (t) => ((t as { cleared: boolean }).cleared = true)
	});
	const fire = () => timers.filter((t) => !t.cleared).forEach((t) => t.f());
	return { player, made, timers, fire };
}

const samples = Float32Array.from({ length: 16000 }, (_, i) => i / 16000);

describe('createClipPlayer (design 22: a side of a boundary, exactly)', () => {
	it('plays exactly the samples asked for, at their own rate', () => {
		const { player, made } = setup();
		player.play(samples, 16000, 4000, 8000);
		const buf = made[0].sources[0].buffer!;
		expect(buf.rate).toBe(16000);
		expect(buf.data.length).toBe(4000);
		expect(buf.data[0]).toBe(samples[4000]);
		expect(buf.data[3999]).toBe(samples[7999]);
		expect(made[0].started).toEqual([0]);
	});

	it('fades in and out over 5 ms at its ends, and no more than a quarter of a short stretch', () => {
		const { player, made } = setup();
		player.play(samples, 16000, 0, 8000); // 0.5 s
		expect(made[0].ramps).toEqual([
			['set', 0, 0],
			['ramp', 1, FADE_S],
			['set', 1, 0.5 - FADE_S],
			['ramp', 0, 0.5]
		]);
		player.play(samples, 16000, 0, 160); // 10 ms: 2.5 ms fades
		expect(made[0].ramps.slice(4)).toEqual([
			['set', 0, 0],
			['ramp', 1, 0.0025],
			['set', 1, 0.0075],
			['ramp', 0, 0.01]
		]);
	});

	it('says when it played to its end, once', () => {
		const { player, made } = setup();
		const onEnd = vi.fn();
		player.play(samples, 16000, 0, 100, { onEnd });
		const ended = made[0].sources[0].onended!; // a late second event, from a handler that was already taken
		ended();
		ended();
		expect(onEnd).toHaveBeenCalledTimes(1);
		expect(onEnd).toHaveBeenCalledWith(undefined);
	});

	it('stops what it plays when told, and when another play starts, without saying it ended', () => {
		const { player, made } = setup();
		const first = vi.fn();
		player.play(samples, 16000, 0, 100, { onEnd: first });
		player.play(samples, 16000, 100, 200);
		expect(made[0].sources[0].stopped).toBe(true);
		expect(made[0].sources[0].disconnected).toBe(true);
		expect(first).not.toHaveBeenCalled();
		const stop = player.play(samples, 16000, 200, 300, { onEnd: first });
		stop();
		expect(made[0].sources[2].stopped).toBe(true);
		player.play(samples, 16000, 0, 10, { onEnd: first });
		player.stop();
		expect(made[0].sources[3].stopped).toBe(true);
		expect(first).not.toHaveBeenCalled();
		expect(made).toHaveLength(1); // one context for all of them
	});

	it('keeps the stretch inside the recording, and plays nothing of an empty one', () => {
		const { player, made } = setup();
		const onEnd = vi.fn();
		player.play(samples, 16000, 15900, 99999);
		expect(made[0].sources[0].buffer!.data.length).toBe(100);
		player.play(samples, 16000, 500, 500, { onEnd });
		expect(onEnd).toHaveBeenCalledWith(undefined);
		expect(made[0].sources).toHaveLength(1);
	});

	it('resumes a suspended context first, and starts once it runs', async () => {
		const { player, made } = setup('suspended');
		player.play(samples, 16000, 0, 100);
		expect(made[0].started).toEqual([]);
		made[0].answer()!.ok();
		await Promise.resolve();
		expect(made[0].started).toHaveLength(1);
	});

	it('says why when the context will not resume, and makes a new one for the next play', async () => {
		const { player, made } = setup('suspended');
		const onEnd = vi.fn();
		player.play(samples, 16000, 0, 100, { onEnd });
		made[0].answer()!.no(Object.assign(new Error('no'), { name: 'NotAllowedError' }));
		await Promise.resolve();
		await Promise.resolve();
		expect(onEnd).toHaveBeenCalledWith('Playing was blocked by the system. Press play again.');
		player.play(samples, 16000, 0, 100);
		expect(made).toHaveLength(2);
		expect(made[0].c.closed).toBe(true);
	});

	it('warns once when the time does not move after the start (a hung sound server), and the next play has a new context', () => {
		const { player, made, timers, fire } = setup();
		const onWarn = vi.fn();
		const onEnd = vi.fn();
		player.play(samples, 16000, 0, 8000, { onWarn, onEnd });
		expect(timers[0].ms).toBe(STALL_MS);
		fire();
		expect(onWarn).toHaveBeenCalledWith(STALL_MESSAGE);
		expect(onEnd).not.toHaveBeenCalled(); // a warning, not an end
		player.play(samples, 16000, 0, 100);
		expect(made).toHaveLength(2);
		expect(made[0].c.closed).toBe(true);
	});

	it('does not warn when the time moved, nor after it was stopped', () => {
		const { player, made, fire } = setup();
		const onWarn = vi.fn();
		player.play(samples, 16000, 0, 8000, { onWarn });
		made[0].c.currentTime = 0.2;
		fire();
		const stop = player.play(samples, 16000, 0, 8000, { onWarn });
		stop();
		fire();
		expect(onWarn).not.toHaveBeenCalled();
		player.play(samples, 16000, 0, 100);
		expect(made).toHaveLength(1);
	});

	it('ends, saying so, when a suspended context does not resume in time (no gesture, or a hung server), and the next play has a new context', async () => {
		const { player, made, fire } = setup('suspended');
		const onWarn = vi.fn();
		const onEnd = vi.fn();
		player.play(samples, 16000, 0, 100, { onWarn, onEnd });
		fire();
		expect(onEnd).toHaveBeenCalledWith(NOT_LET_MESSAGE);
		expect(onWarn).not.toHaveBeenCalled();
		made[0].answer()!.ok(); // a resume that answers after all plays nothing: that play is over
		await Promise.resolve();
		expect(made[0].started).toEqual([]);
		player.play(samples, 16000, 0, 100);
		expect(made).toHaveLength(2);
	});

	it('lets go of the sound server between plays: suspended when a play ends or is stopped, not when another replaces it', () => {
		const { player, made } = setup();
		player.play(samples, 16000, 0, 100);
		made[0].sources[0].onended!();
		expect(made[0].c.suspends).toBe(1);
		made[0].c.state = 'running';
		player.play(samples, 16000, 0, 100);
		player.play(samples, 16000, 0, 100); // replaces the one before: no suspend in between
		expect(made[0].c.suspends).toBe(1);
		player.stop();
		expect(made[0].c.suspends).toBe(2);
	});

	it('does not call a resume that answers late a stall, and watches the time from when it starts (review finding)', async () => {
		const { player, made, timers, fire } = setup('suspended');
		const onWarn = vi.fn();
		player.play(samples, 16000, 0, 8000, { onWarn });
		made[0].answer()!.ok();
		await Promise.resolve();
		expect(timers[0].cleared).toBe(true); // the resume's watch, stopped once it answered
		expect(made[0].started).toHaveLength(1);
		made[0].c.currentTime = 0.1;
		fire();
		expect(onWarn).not.toHaveBeenCalled();
	});

	it('says why when the sound cannot start after the resume, and makes a new context next (review finding)', async () => {
		const { player, made } = setup('suspended');
		const onEnd = vi.fn();
		player.play(samples, 16000, 0, 100, { onEnd });
		made[0].sources[0].start = () => {
			throw Object.assign(new Error('closed'), { name: 'InvalidStateError' });
		};
		made[0].answer()!.ok();
		await Promise.resolve();
		expect(onEnd).toHaveBeenCalledWith('The sound could not be played (closed).');
		player.play(samples, 16000, 0, 100);
		expect(made).toHaveLength(2);
	});

	it('lets the context go again when its play ended while it resumed, unless a newer play has it (Copilot on #207)', async () => {
		const { player, made } = setup('suspended');
		const stop = player.play(samples, 16000, 0, 100);
		stop();
		made[0].answer()!.ok();
		await Promise.resolve();
		expect(made[0].c.suspends).toBe(1);
		expect(made[0].started).toEqual([]);
		made[0].c.state = 'suspended';
		player.play(samples, 16000, 0, 100);
		player.play(samples, 16000, 0, 100); // the newer play owns the context
		made[0].answer(1)!.ok(); // the older play's resume answers first
		await Promise.resolve();
		expect(made[0].c.suspends).toBe(1);
		made[0].answer(2)!.ok();
		await Promise.resolve();
		expect(made[0].started).toHaveLength(1);
	});

	it('closes its context when disposed, and stops what plays', () => {
		const { player, made } = setup();
		const onEnd = vi.fn();
		player.play(samples, 16000, 0, 100, { onEnd });
		player.dispose();
		expect(made[0].sources[0].stopped).toBe(true);
		expect(made[0].c.closed).toBe(true);
		expect(onEnd).not.toHaveBeenCalled();
		player.play(samples, 16000, 0, 100);
		expect(made).toHaveLength(2);
	});

	it('says why when the context cannot be made', () => {
		const onEnd = vi.fn();
		const player = createClipPlayer({
			newContext: () => {
				throw Object.assign(new Error('no output'), { name: 'NotSupportedError' });
			},
			setTimer: () => 0,
			clearTimer: () => {}
		});
		player.play(samples, 16000, 0, 100, { onEnd });
		expect(onEnd).toHaveBeenCalledWith('The system cannot play this audio.');
	});
});

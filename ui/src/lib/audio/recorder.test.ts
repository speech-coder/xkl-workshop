import { describe, expect, it, vi } from 'vitest';
import { micErrorMessage, startRecorder, WORKLET_NAME, WORKLET_SOURCE, type RecorderDeps } from './recorder';

describe('the worklet', () => {
	// run the processor's source with a stand-in for what the audio thread provides
	function load() {
		let Processor: new () => { port: { onmessage: ((e: { data: unknown }) => void) | null; postMessage: (m: unknown) => void }; process: (i: Float32Array[][]) => boolean };
		const posted: unknown[] = [];
		class Base {
			port = { onmessage: null as ((e: { data: unknown }) => void) | null, postMessage: (m: unknown) => void posted.push(m) };
		}
		new Function('AudioWorkletProcessor', 'registerProcessor', WORKLET_SOURCE)(Base, (name: string, cls: typeof Processor) => {
			expect(name).toBe(WORKLET_NAME);
			Processor = cls;
		});
		return { p: new Processor!(), posted };
	}
	const quantum = (v: number) => [[new Float32Array(128).fill(v)]];

	it('hands on the first channel in blocks, not 128 samples at a time, and keeps running', () => {
		const { p, posted } = load();
		let alive = true;
		for (let i = 0; i < 31; i++) alive = alive && p.process(quantum(0.25));
		expect(posted).toHaveLength(0); // 31 * 128 = 3968 < 4096
		expect(p.process(quantum(0.25))).toBe(true);
		expect(posted).toHaveLength(1);
		const block = (posted[0] as { samples: Float32Array }).samples;
		expect(block).toHaveLength(4096);
		expect(block.every((x) => x === 0.25)).toBe(true);
		expect(alive).toBe(true);
	});
	it('hands on what is left when it is asked to, then says it has', () => {
		const { p, posted } = load();
		p.process(quantum(0.5));
		p.port.onmessage!({ data: 'flush' });
		expect(posted).toHaveLength(2);
		expect((posted[0] as { samples: Float32Array }).samples).toHaveLength(128);
		expect(posted[1]).toEqual({ flushed: true });
	});
	it('copies what it is given: the audio thread reuses its buffer', () => {
		const { p, posted } = load();
		const buf = new Float32Array(128).fill(1);
		for (let i = 0; i < 32; i++) {
			buf.fill(i === 0 ? 1 : 0.5);
			p.process([[buf]]);
		}
		expect((posted[0] as { samples: Float32Array }).samples[0]).toBe(1);
	});
	it('does not fail when there is no input yet', () => {
		const { p, posted } = load();
		expect(p.process([])).toBe(true);
		expect(p.process([[]])).toBe(true);
		expect(posted).toHaveLength(0);
	});
});

describe('micErrorMessage', () => {
	for (const [name, re] of [
		['NotAllowedError', /not allowed|allow/i],
		['NotFoundError', /no microphone/i],
		['NotReadableError', /in use|cannot be read|another/i],
		['timeout', /did not answer|prompt/i]
	] as const) {
		it(`says what ${name} means for the person`, () => expect(micErrorMessage({ name })).toMatch(re));
	}
	it('says something for anything else, with what the error said', () => {
		expect(micErrorMessage(new Error('boom'))).toContain('boom');
		expect(micErrorMessage(undefined)).toMatch(/microphone/i);
	});
});

function fakes() {
	const stops: string[] = [];
	const track = { stop: () => stops.push('track') };
	const port: { onmessage: ((e: { data: unknown }) => void) | null; postMessage: (m: unknown) => void } = { onmessage: null, postMessage: () => {} };
	const events: string[] = [];
	const ctx = {
		sampleRate: 44100,
		audioWorklet: { addModule: vi.fn(async (_url: string) => void events.push('module')) },
		createMediaStreamSource: () => ({ connect: () => events.push('source-connect'), disconnect: () => events.push('source-disconnect') }),
		resume: async () => void events.push('resume'),
		close: async () => void events.push('close')
	};
	const node = { port, connect: () => events.push('node-connect'), disconnect: () => events.push('node-disconnect') };
	const deps: RecorderDeps = {
		getUserMedia: async () => ({ getTracks: () => [track] }) as unknown as MediaStream,
		newContext: () => ctx as unknown as AudioContext,
		newNode: () => node as unknown as AudioWorkletNode,
		moduleUrl: () => ({ url: 'blob:x', revoke: () => events.push('revoke') })
	};
	return { deps, port, ctx, stops, events, node };
}

describe('startRecorder', () => {
	it('opens the microphone, loads the worklet, and gives the blocks it hands on; the context runs at the rate it says', async () => {
		const f = fakes();
		const got: number[] = [];
		const rec = await startRecorder((c) => got.push(c.length), f.deps);
		expect(rec.rate).toBe(44100);
		expect(f.ctx.audioWorklet.addModule).toHaveBeenCalledWith('blob:x');
		expect(f.events).toContain('resume');
		f.port.onmessage!({ data: { samples: new Float32Array(4096) } });
		f.port.onmessage!({ data: { samples: new Float32Array(10) } });
		expect(got).toEqual([4096, 10]);
	});
	it('stops by flushing what is left, then letting everything go: the tracks, the graph, the context, the module', async () => {
		const f = fakes();
		const got: number[] = [];
		const rec = await startRecorder((c) => got.push(c.length), f.deps);
		f.node.port.postMessage = (m) => {
			if (m === 'flush') {
				f.port.onmessage!({ data: { samples: new Float32Array(7) } });
				f.port.onmessage!({ data: { flushed: true } });
			}
		};
		await rec.stop();
		expect(got).toEqual([7]);
		expect(f.stops).toEqual(['track']);
		for (const e of ['source-disconnect', 'node-disconnect', 'close', 'revoke']) expect(f.events).toContain(e);
		await rec.stop(); // twice is the same as once
		expect(f.stops).toEqual(['track']);
	});
	it('stops all the same when the worklet never answers the flush', async () => {
		vi.useFakeTimers();
		try {
			const f = fakes();
			const rec = await startRecorder(() => {}, f.deps);
			const done = rec.stop();
			await vi.advanceTimersByTimeAsync(1000);
			await done;
			expect(f.stops).toEqual(['track']);
			expect(f.events).toContain('close');
		} finally {
			vi.useRealTimers();
		}
	});
	it('lets the microphone go if the worklet cannot be loaded, and says why', async () => {
		const f = fakes();
		f.ctx.audioWorklet.addModule = vi.fn(async () => Promise.reject(new Error('no worklet')));
		await expect(startRecorder(() => {}, f.deps)).rejects.toThrow('no worklet');
		expect(f.stops).toEqual(['track']);
		expect(f.events).toContain('close');
		expect(f.events).toContain('revoke');
	});
	it('passes on a refusal as it is, for the message', async () => {
		const f = fakes();
		f.deps.getUserMedia = async () => Promise.reject({ name: 'NotAllowedError' });
		await expect(startRecorder(() => {}, f.deps)).rejects.toMatchObject({ name: 'NotAllowedError' });
	});
	it('does not wait for ever for a prompt nobody answers, and a late stream is stopped', async () => {
		vi.useFakeTimers();
		try {
			const f = fakes();
			let late: (s: MediaStream) => void = () => {};
			f.deps.getUserMedia = () => new Promise<MediaStream>((r) => (late = r));
			const started = startRecorder(() => {}, f.deps, 5000);
			const caught = started.catch((e) => e);
			await vi.advanceTimersByTimeAsync(5001);
			expect(await caught).toMatchObject({ name: 'timeout' });
			late({ getTracks: () => [{ stop: () => f.stops.push('late') }] } as unknown as MediaStream);
			await vi.advanceTimersByTimeAsync(1);
			expect(f.stops).toEqual(['late']);
		} finally {
			vi.useRealTimers();
		}
	});
});

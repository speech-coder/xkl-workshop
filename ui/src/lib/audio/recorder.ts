/**
 * The microphone into a take (design 20, §3.2, §9 Q5): `getUserMedia`, an `AudioContext`, and an `AudioWorklet` that hands the raw samples
 * on in blocks. `MediaRecorder` is not used: it compresses, and the take is saved as it was recorded (Q6).
 *
 * The rate is the context's, which the engine chooses and which may not be the device's (the track's own rate is not given by WebKitGTK,
 * W126): it is what the samples are at once they have been through the context, and it is the rate the file is written at and the dialog
 * says. The pieces the browser provides are `deps`, so the order of things (and the letting go of the microphone on every way out) is tested.
 */

export const WORKLET_NAME = 'xkl-take';
const BLOCK = 4096;

/** The processor, as the source of a module: blocks of the first channel are handed on, and what is left when it is asked to. */
export const WORKLET_SOURCE = `
class Take extends AudioWorkletProcessor {
  constructor() {
    super();
    this.block = new Float32Array(${BLOCK});
    this.n = 0;
    this.port.onmessage = (e) => {
      if (e.data === 'flush') {
        if (this.n > 0) this.port.postMessage({ samples: this.block.slice(0, this.n) });
        this.n = 0;
        this.port.postMessage({ flushed: true });
      }
    };
  }
  process(inputs) {
    const ch = inputs[0] && inputs[0][0];
    if (!ch) return true;
    let at = 0;
    while (at < ch.length) {
      const k = Math.min(ch.length - at, this.block.length - this.n);
      this.block.set(ch.subarray(at, at + k), this.n);
      this.n += k;
      at += k;
      if (this.n === this.block.length) {
        this.port.postMessage({ samples: this.block.slice() });
        this.n = 0;
      }
    }
    return true;
  }
}
registerProcessor('${WORKLET_NAME}', Take);
`;

export interface RecorderDeps {
	getUserMedia: (constraints: MediaStreamConstraints) => Promise<MediaStream>;
	newContext: () => AudioContext;
	newNode: (ctx: AudioContext) => AudioWorkletNode;
	/** A URL the worklet module can be loaded from, and the call that lets it go. */
	moduleUrl: (source: string) => { url: string; revoke: () => void };
}

const browser: RecorderDeps = {
	getUserMedia: (c) => navigator.mediaDevices.getUserMedia(c),
	newContext: () => new (window.AudioContext || (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext)(),
	newNode: (ctx) => new AudioWorkletNode(ctx, WORKLET_NAME, { numberOfInputs: 1, numberOfOutputs: 0, channelCount: 1 }),
	moduleUrl: (source) => {
		const url = URL.createObjectURL(new Blob([source], { type: 'text/javascript' }));
		return { url, revoke: () => URL.revokeObjectURL(url) };
	}
};

/** Whether this page can ask for a microphone at all (a browser without it, or a page that is not a secure context, cannot). */
export function canRecord(): boolean {
	return typeof navigator !== 'undefined' && !!navigator.mediaDevices?.getUserMedia && typeof AudioWorkletNode === 'function';
}

/** What went wrong with the microphone, as a person would want to read it. */
export function micErrorMessage(e: unknown): string {
	const name = (e as { name?: string } | null)?.name;
	switch (name) {
		case 'NotAllowedError':
		case 'SecurityError':
			return 'The microphone is not allowed. Allow it for this app in the system settings, then try again.';
		case 'NotFoundError':
			return 'No microphone was found.';
		case 'NotReadableError':
		case 'AbortError':
			return 'The microphone cannot be read: another program may be using it.';
		case 'timeout':
			return 'The system did not answer the microphone prompt. Answer it, then try again.';
	}
	const said = e instanceof Error ? e.message : '';
	return said ? `The microphone could not be used: ${said}` : 'The microphone could not be used.';
}

export interface Recorder {
	/** The rate the samples are at (the context's). */
	rate: number;
	/** Hands on what is left, then lets the microphone and everything else go. Twice is once. */
	stop: () => Promise<void>;
}

/**
 * Opens the microphone and starts handing on its samples (`onChunk`, floats from -1 to 1). Whatever fails after the microphone is open lets it
 * go again. A prompt that nobody answers within `promptMs` is a `timeout`, and a stream that comes after that is stopped.
 */
export async function startRecorder(onChunk: (chunk: Float32Array) => void, deps: RecorderDeps = browser, promptMs = 60_000): Promise<Recorder> {
	const ask = deps.getUserMedia({ audio: { channelCount: 1, echoCancellation: false, noiseSuppression: false, autoGainControl: false } });
	let late = false;
	ask.then(
		(s) => {
			if (late) s.getTracks().forEach((t) => t.stop());
		},
		() => {}
	);
	let timer: ReturnType<typeof setTimeout> | undefined;
	let stream: MediaStream;
	try {
		stream = await Promise.race([ask, new Promise<never>((_, no) => (timer = setTimeout(() => no({ name: 'timeout' }), promptMs)))]);
	} catch (e) {
		late = true;
		throw e;
	} finally {
		clearTimeout(timer);
	}

	let ctx: AudioContext | null = null;
	let mod: { url: string; revoke: () => void } | null = null;
	let source: MediaStreamAudioSourceNode | null = null;
	let node: AudioWorkletNode | null = null;
	let onFlushed: (() => void) | null = null;
	let closed = false;
	const release = async () => {
		if (closed) return;
		closed = true;
		stream.getTracks().forEach((t) => t.stop());
		try {
			source?.disconnect();
			node?.disconnect();
		} catch {
			/* already apart */
		}
		try {
			await ctx?.close();
		} catch {
			/* already closed */
		}
		mod?.revoke();
	};
	try {
		ctx = deps.newContext();
		mod = deps.moduleUrl(WORKLET_SOURCE);
		await ctx.audioWorklet.addModule(mod.url);
		node = deps.newNode(ctx);
		node.port.onmessage = (e: MessageEvent) => {
			const d = e.data as { samples?: Float32Array; flushed?: boolean };
			if (d.samples) onChunk(d.samples);
			if (d.flushed) onFlushed?.();
		};
		source = ctx.createMediaStreamSource(stream);
		source.connect(node);
		await ctx.resume();
	} catch (e) {
		await release();
		throw e;
	}
	const rate = ctx.sampleRate;
	return {
		rate,
		stop: async () => {
			if (closed) return;
			// what the worklet still holds comes first; one that does not answer is not waited for
			await new Promise<void>((done) => {
				const t = setTimeout(done, 500);
				onFlushed = () => {
					clearTimeout(t);
					done();
				};
				node!.port.postMessage('flush');
			});
			await release();
		}
	};
}

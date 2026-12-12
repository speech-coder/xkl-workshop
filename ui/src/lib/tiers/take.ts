import { maxTakeSamples, toInt16, wavParts } from './recording';

/**
 * A take while it is being made (design 20, §3.2, §3.3a): the samples as they arrive from the microphone, held as 16-bit chunks, with how
 * long it is, how loud the last chunk was and how much of its time is left. It stops taking samples at its limit and keeps exactly that
 * many. The limit is worked out once, when the take starts, from the rate and the minutes it was given: a change in the settings while it
 * runs is for the next take.
 */
export class Take {
	readonly rate: number;
	readonly limit: number;
	readonly chunks: Int16Array[] = [];
	samples = 0;
	/** The peak of the last chunk given, 0 to 1. */
	level = 0;

	constructor(rate: number, minutes: number) {
		if (!Number.isInteger(minutes) || minutes <= 0) throw new Error(`the limit ${minutes} is not whole minutes above zero`);
		this.limit = maxTakeSamples(rate, minutes); // refuses a rate that cannot be
		this.rate = rate;
	}

	get seconds() {
		return this.samples / this.rate;
	}
	get full() {
		return this.samples >= this.limit;
	}
	/** Whole seconds left, in the last minute of the take's time; null before it. */
	get countdown(): number | null {
		const left = (this.limit - this.samples) / this.rate;
		return left <= 60 ? Math.max(0, Math.ceil(left - 1e-9)) : null;
	}

	/** Adds a chunk from the microphone (floats, -1 to 1); answers whether the take is now full. What is past the limit is dropped. */
	add(chunk: Float32Array): boolean {
		if (this.full) return true;
		const room = this.limit - this.samples;
		const kept = chunk.length > room ? chunk.subarray(0, room) : chunk;
		let peak = 0;
		for (let i = 0; i < kept.length; i++) peak = Math.max(peak, Math.abs(kept[i]));
		this.level = Math.min(1, Number.isNaN(peak) ? 0 : peak);
		this.chunks.push(toInt16(kept));
		this.samples += kept.length;
		return this.full;
	}

	/** The parts of the WAV file of what has been taken (`new Blob(parts)`). */
	wavParts() {
		return wavParts(this.chunks, this.rate);
	}
}

/** A time as m:ss.t, for the readout. */
export function formatClock(seconds: number): string {
	const t = Math.max(0, Math.floor(seconds * 10)) / 10;
	const m = Math.floor(t / 60);
	const s = t - m * 60;
	return `${m}:${s < 10 ? '0' : ''}${s.toFixed(1)}`;
}

/**
 * What a take is made of (design 20, §3.2, §3.3, §3.3a): the WAV file the page writes from the samples it captured, the name the person
 * gives it, and how long it may be. Pure, so each part is tested on known values; the microphone and the dialog are elsewhere.
 */

export const DEFAULT_MAX_RECORD_MINUTES = 30;
export const MAX_MAX_RECORD_MINUTES = 60;

/** What the take is held as: 16-bit samples, two bytes each, so a long take takes half what floats would. */
export type TakeChunk = Int16Array | Float32Array;

/** One captured chunk as 16-bit samples: a sample outside -1 to 1 is held at the end (a clipped take is better than a wrapped one), one that is not a number is silence. */
export function toInt16(chunk: Float32Array): Int16Array {
	const out = new Int16Array(chunk.length);
	for (let i = 0; i < chunk.length; i++) {
		const x = chunk[i];
		const f = Number.isNaN(x) ? 0 : Math.max(-1, Math.min(1, x));
		out[i] = Math.round(f < 0 ? f * 32768 : f * 32767);
	}
	return out;
}

function header(frames: number, sampleRate: number): Uint8Array {
	if (!Number.isInteger(sampleRate) || sampleRate <= 0) throw new Error(`the sample rate ${sampleRate} is not a whole number above zero`);
	const bytes = frames * 2;
	const out = new Uint8Array(44);
	const v = new DataView(out.buffer);
	const tag = (at: number, s: string) => [...s].forEach((c, i) => v.setUint8(at + i, c.charCodeAt(0)));
	tag(0, 'RIFF');
	v.setUint32(4, 36 + bytes, true);
	tag(8, 'WAVE');
	tag(12, 'fmt ');
	v.setUint32(16, 16, true);
	v.setUint16(20, 1, true); // PCM
	v.setUint16(22, 1, true); // mono
	v.setUint32(24, sampleRate, true);
	v.setUint32(28, sampleRate * 2, true);
	v.setUint16(32, 2, true);
	v.setUint16(34, 16, true);
	tag(36, 'data');
	v.setUint32(40, bytes, true);
	return out;
}

/**
 * The take as the parts of a WAV file (mono, 16-bit PCM, at `sampleRate`, the samples as captured: no resampling, Q6): the 44-byte header,
 * then the chunks themselves, so `new Blob(parts)` is made without first joining them into one array of the file's size. The Blob does copy the bytes into its own storage, so while it is made the take is there twice (about 690 MB for 60 minutes at 48 kHz); the chunks are let go once it is. The chunks are 16-bit, and a Blob takes their bytes as the machine has them, which is little-endian on every machine this runs on (x86-64 and arm64; `encodeWav` writes it explicitly).
 */
export function wavParts(chunks: readonly Int16Array[], sampleRate: number): (Uint8Array | Int16Array)[] {
	return [header(chunks.reduce((n, c) => n + c.length, 0), sampleRate), ...chunks];
}

/** The whole file in one piece (for the tests, and for a take already small); a long take goes through `wavParts`. */
export function encodeWav(chunks: readonly TakeChunk[], sampleRate: number): Uint8Array {
	const ints = chunks.map((c) => (c instanceof Int16Array ? c : toInt16(c)));
	const head = header(ints.reduce((n, c) => n + c.length, 0), sampleRate);
	const out = new Uint8Array(head.length + ints.reduce((n, c) => n + c.length * 2, 0));
	out.set(head);
	let at = head.length;
	for (const c of ints) {
		const v = new DataView(out.buffer, at, c.length * 2);
		for (let i = 0; i < c.length; i++) v.setInt16(i * 2, c[i], true);
		at += c.length * 2;
	}
	return out;
}

const two = (n: number) => String(n).padStart(2, '0');

/** The name a take starts with: `recording-` and the local date and time. */
export function recordingName(now: Date): string {
	return `recording-${now.getFullYear()}-${two(now.getMonth() + 1)}-${two(now.getDate())}-${two(now.getHours())}${two(now.getMinutes())}${two(now.getSeconds())}`;
}

const DEVICE = /^(con|prn|aux|nul|com[1-9]|lpt[1-9])$/i;
const MAX_SEGMENT_BYTES = 255;

/** The name as it is kept: the spaces around it are not part of it, and the file ends in .wav once. */
export function wavFileName(name: string): string {
	const n = name.trim();
	return /\.wav$/i.test(n) ? n : `${n}.wav`;
}

/**
 * Why a name cannot be a recording's file name, or null. The rules are the store's (W48): the file must be legal on every system the tree is
 * synced to, so nothing is accepted here that the store would refuse later.
 */
export function checkRecordingName(name: string): string | null {
	const n = name.trim();
	if (n === '') return 'Give the recording a name.';
	if (!n.isWellFormed()) return 'A name cannot have a character that is not valid Unicode.';
	if (/[\\/]/.test(n)) return 'A name cannot have a slash in it.';
	if (/[<>:"|?*]/.test(n)) return 'A name cannot have any of < > : " | ? *';
	// eslint-disable-next-line no-control-regex
	if (/[\u0000-\u001f\u007f]/.test(n)) return 'A name cannot have a control character in it.';
	if (/[. ]$/.test(n)) return 'A name cannot end with a dot or a space.';
	if (n === '.' || n === '..') return 'A name cannot be only dots.';
	if (n.startsWith('.tmp-')) return 'A name cannot start with .tmp- (it is kept for files being written).';
	if (DEVICE.test(n.split('.')[0])) return `${n.split('.')[0]} is a name Windows keeps for itself.`;
	if (new TextEncoder().encode(wavFileName(n)).length > MAX_SEGMENT_BYTES) return 'That name is too long.';
	return null;
}

/** How many samples a take may have: the longest it may be, at the rate it is captured. */
export function maxTakeSamples(sampleRate: number, minutes: number): number {
	if (!Number.isInteger(sampleRate) || sampleRate <= 0) throw new Error(`the sample rate ${sampleRate} is not a whole number above zero`);
	return sampleRate * minutes * 60;
}

/** The longest take from the settings (`ui.source.max_record_minutes`): whole minutes from 1 to 60, else 30. */
export function maxRecordMinutesFrom(source: { max_record_minutes?: number } | undefined): number {
	const m = source?.max_record_minutes;
	return typeof m === 'number' && Number.isInteger(m) && m >= 1 && m <= MAX_MAX_RECORD_MINUTES ? m : DEFAULT_MAX_RECORD_MINUTES;
}

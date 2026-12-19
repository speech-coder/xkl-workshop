/**
 * What the tip over the signal says about the time and the track under the pointer (W137).
 *
 * Pure: the time in samples, the track's data and, for the spectrogram, the height under the pointer in; a line of text
 * out, or null when the track has nothing to say there. The tip puts the lines together; nothing here draws.
 */
import type { TraceLayer } from './trace';
import type { TimelineState } from '../timeline/timeline';
import { showsIndividualSamples, xklAmplitude } from '../waveform/render';

/** The signal tracks, as their `data-signal` attribute names them. */
export type SignalTrack = 'waveform' | 'spectrogram' | 'f0' | 'energy';

export function signalTrackFrom(name: string | null | undefined): SignalTrack | null {
	return name === 'waveform' || name === 'spectrogram' || name === 'f0' || name === 'energy' ? name : null;
}

/** Milliseconds, whole, from samples (W7: samples in, a display format out). */
export function msText(sample: number, sampleRate: number): string {
	return `${Math.round((sample / sampleRate) * 1000)} ms`;
}

/** The pointer's time: `time: 866 ms`. Empty with no rate. */
export function timeText(sample: number, sampleRate: number): string {
	return sampleRate > 0 && Number.isFinite(sample) ? `time: ${msText(sample, sampleRate)}` : '';
}

/** The frame of a layer whose reading answers for a sample: the nearest frame centre, as the lanes' own readout picks it. */
function frameOf(layer: TraceLayer, sample: number): number | null {
	const n = layer.t0.length;
	if (n === 0 || layer.hop_samples <= 0) return null;
	const i = Math.round((sample - layer.t0[0]) / layer.hop_samples);
	return i >= 0 && i < n ? i : null;
}

/**
 * F0 at the sample: `F0: 120 Hz`; `F0: unvoiced` where the layer has a frame there with no pitch (0 or below, or not a
 * number); null off the layer.
 */
export function f0Text(layer: TraceLayer | null, sample: number): string | null {
	if (!layer) return null;
	const i = frameOf(layer, sample);
	if (i === null) return null;
	const v = layer.values[i];
	return Number.isFinite(v) && v > 0 ? `F0: ${Math.round(v)} Hz` : 'F0: unvoiced';
}

/** Energy at the sample: `energy: -29 dB`; null off the layer or where the frame holds no number. */
export function energyText(layer: TraceLayer | null, sample: number): string | null {
	if (!layer) return null;
	const i = frameOf(layer, sample);
	if (i === null) return null;
	const v = layer.values[i];
	return Number.isFinite(v) ? `energy: ${Math.round(v)} dB` : null;
}

/** The part of a spectrogram reply the readout needs (`GramResult`). */
export interface GramCells {
	frames: number;
	channels: number;
	hop_samples: number;
	t0: ArrayLike<number>;
	/** frames * channels values, dB times ten, frame-major. */
	values: ArrayLike<number>;
	sampleRate: number;
}

/**
 * The spectrogram under the pointer: `1850 Hz, -42 dB`.
 *
 * The cell is the one DRAWN there, so the text and the picture agree: the lane paints frame f from t0[f] for one hop
 * (from t0[0] to the last t0 plus a hop), and channel c in row `channels - 1 - c` of `height`, lowest frequency at the
 * bottom. The frequency is the pointer's own on the lane's linear axis (the gridlines' scale), not the channel centre;
 * the level is the cell's. `sample` may be fractional (the pointer's exact place), and should be when zoomed in. Null outside the frames the reply covers (a pan still being fetched) or off the lane.
 */
export function gramText(gram: GramCells | null, sample: number, y: number, height: number): string | null {
	if (!gram || gram.frames <= 0 || gram.channels <= 0 || gram.hop_samples <= 0 || !(height > 0)) return null;
	if (!(y >= 0 && y < height)) return null;
	const f = Math.floor((sample - gram.t0[0]) / gram.hop_samples);
	if (!(f >= 0 && f < gram.frames)) return null;
	const row = Math.min(gram.channels - 1, Math.floor((y / height) * gram.channels));
	const c = gram.channels - 1 - row;
	const hz = (1 - y / height) * (gram.sampleRate / 2);
	const v = gram.values[f * gram.channels + c];
	const level = Number.isFinite(v) ? `, ${Math.round(v / 10)} dB` : '';
	return `${Math.round(hz)} Hz${level}`;
}

/**
 * The waveform under the pointer, in xkl's amplitude units (full scale 9997.56, the lane's axis): what the lane DRAWS
 * there. Zoomed in so far that the samples themselves are drawn, the sample nearest the pointer: `amplitude: 1234`.
 * Further out a pixel column holds many samples and the lane draws their extent, so the tip gives the same column's
 * extent, from `columns` in waveform/render.ts: `amplitude: -1200 … 3400` (an ellipsis, as the lanes' ranges, since a
 * dash beside minus signs misreads). `samples` is the decoded PCM at the canonical rate, index i being sample i.
 * Null off the signal.
 */
export function amplitudeText(samples: ArrayLike<number> | null, t: TimelineState, x: number): string | null {
	if (!samples || samples.length === 0 || !Number.isFinite(x)) return null;
	const n = samples.length;
	const amp = (v: number) => Math.round(xklAmplitude(v));
	if (showsIndividualSamples(t)) {
		const i = Math.round(t.viewStartSample + x * t.samplesPerPixel);
		return i >= 0 && i < n ? `amplitude: ${amp(samples[i])}` : null;
	}
	const px = Math.floor(x);
	const lo = Math.floor(t.viewStartSample + px * t.samplesPerPixel);
	const hi = Math.floor(t.viewStartSample + (px + 1) * t.samplesPerPixel);
	let min = Infinity;
	let max = -Infinity;
	for (let i = Math.max(0, lo); i < Math.min(n, Math.max(hi, lo + 1)); i++) {
		if (samples[i] < min) min = samples[i];
		if (samples[i] > max) max = samples[i];
	}
	if (min === Infinity) return null;
	const a = amp(min);
	const b = amp(max);
	return a === b ? `amplitude: ${a}` : `amplitude: ${a} … ${b}`;
}

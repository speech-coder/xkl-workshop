import { sampleToX, spanToWidth, type TimelineState } from '../timeline/timeline';
import { pinIsAlt, type Pin } from '../view/pins';

/** What the detail waveform draws for one pinned value (design 21). */
export interface PeriodMark {
	label: string;
	hz: number;
	periodMs: number;
	/** Lines closer than this are not drawn: a forest of lines hides the signal they are meant to measure. */
	dense: boolean;
	/** x of each line, in the panel's pixels, left to right; empty when dense. Never on the cursor, which is drawn by the panel. */
	xs: number[];
	/** An inferred peak (the `*`): its lines are dashed, as on the spectrum. */
	hidden: boolean;
	/** The second shade (every other pin), as the chips and the spectrum have it. */
	alt: boolean;
	/** The tag that says what the lines are. */
	text: string;
}

/** The nearest two lines may be, in px, and still be told apart. */
export const MIN_LINE_PX = 6;

/**
 * Lines at the cursor plus or minus whole periods, 1 / f, of each pinned value, across the panel (`view`, its own timeline, `width` px
 * wide). Every position goes through that timeline, as the waveform's does (W6): a period is `sampleRate / f` samples, and a sample is
 * where `sampleToX` says. For F0 that is the pitch period; for a formant it is the period of that frequency, a ruler and not a pitch
 * period: the formant rings inside each pitch cycle. The lines are anchored at the cursor, not at the glottal pulses, so for F0 they are
 * evenly spaced but will not in general sit on the pulses; the tag says "from the cursor".
 */
export function periodMarks(pins: Pin[], a: { view: TimelineState; cursorSample: number | null; width: number }): PeriodMark[] {
	if (!(a.width > 0) || a.cursorSample === null || !(a.view.samplesPerPixel > 0)) return [];
	const { view, cursorSample: c } = a;
	const cursorX = sampleToX(view, c);
	const viewMs = (a.width * view.samplesPerPixel * 1000) / view.sampleRate;
	const out: PeriodMark[] = [];
	for (const p of pins) {
		const hz = Math.abs(p.freq_hz);
		if (!(hz > 0)) continue;
		const periodMs = 1000 / hz;
		const periodSamples = view.sampleRate / hz;
		const step = spanToWidth(view, c, c + periodSamples);
		const dense = step < MIN_LINE_PX;
		const xs: number[] = [];
		if (!dense) {
			// each line is the cursor plus k periods, from the first inside the panel: no walking from a cursor far outside it, and no drift from adding
			for (let k = Math.ceil(-cursorX / step); k <= Math.floor((a.width - cursorX) / step); k++) {
				const x = sampleToX(view, c + k * periodSamples);
				if (k !== 0 && x > 0 && x < a.width) xs.push(x);
			}
		}
		const ms = periodMs.toFixed(2);
		out.push({
			label: p.label,
			hz,
			periodMs,
			dense,
			xs,
			hidden: p.hidden,
			alt: pinIsAlt(p.label),
			text: dense ? `${p.label} period ${ms} ms: ${Math.round(viewMs / periodMs)} in view, too close to draw` : `${p.label} period ${ms} ms from the cursor`
		});
	}
	return out;
}

/** The panel's accessible name: its own, and what the tags on the canvas say, so that a screen reader has the periods and the anchoring. */
export function plotLabel(name: string, marks: PeriodMark[]): string {
	return marks.length ? `${name} plot. ${marks.map((m) => m.text).join('. ')}.` : `${name} plot`;
}

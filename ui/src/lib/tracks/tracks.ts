/**
 * Which tracks of a view are shown (design 15, §4).
 *
 * Pure: no DOM, no fetch. The page decides from these functions what to draw and what to ask for, so that a hidden
 * track costs nothing, and a test can say so without a window.
 *
 * The waveform is not a track in this sense: a view always has it (and the time axis that goes with it), so it is
 * not in any list here.
 */

/** The optional tracks, in the order the page draws them. api/settings/settings.go has the same list (a test holds the two). */
export const TRACKS = ['spectrogram', 'f0', 'energy', 'annotations', 'formants', 'slice', 'detail'] as const;
export type Track = (typeof TRACKS)[number];

/** What the menu calls each, and the column it sits in: time tracks on the left, frequency tracks on the right. */
export const TRACK_INFO: Record<Track, { label: string; column: 'time' | 'frequency' }> = {
	spectrogram: { label: 'Spectrogram', column: 'time' },
	f0: { label: 'Pitch (F0)', column: 'time' },
	energy: { label: 'Energy', column: 'time' },
	annotations: { label: 'Annotations', column: 'time' },
	formants: { label: 'Formants', column: 'frequency' },
	slice: { label: 'Spectral slice', column: 'frequency' },
	detail: { label: 'Detail waveform', column: 'frequency' }
};

export const isTrack = (name: string): name is Track => (TRACKS as readonly string[]).includes(name);

/** The tracks shown, as a set. Order is not kept: the page's own order is TRACKS. */
export type Shown = ReadonlySet<Track>;

export const allTracks = (): Shown => new Set(TRACKS);
export const waveformOnly = (): Shown => new Set();

/**
 * The tracks a list of names (the settings file's `ui.tracks`) stands for. No list is every track, as the page was
 * before there was a menu; an empty list is the waveform alone. A name nobody knows is left out here (the server has
 * already refused a file that has one), and "waveform" means nothing.
 */
export function fromNames(names: readonly string[] | null | undefined): Shown {
	if (!names) return allTracks();
	return new Set(names.filter(isTrack));
}

export const toggle = (shown: Shown, track: Track): Shown => {
	const next = new Set(shown);
	if (next.has(track)) next.delete(track);
	else next.add(track);
	return next;
};

/** Presets of design 09, in the order the menu lists them. */
export const PRESETS: { name: string; tracks: readonly Track[] }[] = [
	{ name: 'Waveform only', tracks: [] },
	{ name: 'Waveform and spectrum slice', tracks: ['slice'] },
	{ name: 'Waveform and pitch', tracks: ['f0'] },
	{ name: 'Waveform and spectrogram', tracks: ['spectrogram'] },
	{ name: 'Everything', tracks: TRACKS }
];

/** The preset whose tracks are exactly these, if one is. */
export const presetOf = (shown: Shown): string | null =>
	PRESETS.find((p) => p.tracks.length === shown.size && p.tracks.every((t) => shown.has(t)))?.name ?? null;

/**
 * Whether the spectral slice at the cursor is analysed: for the slice itself and for the formants read from it. The
 * detail waveform and the waveform draw the analysis window from a constant and need no analysis, except that a value
 * pinned in the formant lane (design 21) is drawn on the detail waveform too, and is read from the slice: `pinned` says
 * there is one. Hiding all of them stops the requests, and showing one asks at once.
 */
export const needsSlice = (shown: Shown, pinned = false): boolean => shown.has('slice') || shown.has('formants') || (pinned && shown.has('detail'));

/** The two columns of the page: the right one is the frequency tracks, and it is not there when none is shown. */
export const hasFrequencyColumn = (shown: Shown): boolean => TRACKS.some((t) => TRACK_INFO[t].column === 'frequency' && shown.has(t));

/**
 * Whether going from the tracks shown to `next` takes the annotations off the page. That is allowed when nothing in them is pending (a lane
 * being edited is then left, since Edit mode is about the lanes); with edits not saved the reader is asked first, because the toolbar with
 * its Save goes with the lanes and the edits would be out of sight.
 */
export const hidesAnnotations = (current: Shown, next: Shown): boolean => current.has('annotations') && !next.has('annotations');

/** The tracks with the annotations among them: what is kept when they may not be hidden just now. */
export const withAnnotations = (shown: Shown): Shown => (shown.has('annotations') ? shown : new Set<Track>([...shown, 'annotations']));

/** What a key that needs a hidden track says instead of doing nothing (design 15, §4.3). */
export const hiddenNote = (track: Track, what: string): string => `${what} needs the ${TRACK_INFO[track].label.toLowerCase()} track, which is hidden: turn it on in the Show menu.`;

/**
 * The keys (by the request the key handler gives, timeline/keys.ts) that act on one track and nothing else, and what to
 * call the action when saying it was not done. Every other key acts on the waveform, which is always there.
 */
export const KEY_NEEDS: Record<string, { track: Track; what: string }> = {
	lighten: { track: 'spectrogram', what: 'Lightening the spectrogram' },
	darken: { track: 'spectrogram', what: 'Darkening the spectrogram' },
	'contrast-more': { track: 'spectrogram', what: 'Changing the contrast' },
	'contrast-less': { track: 'spectrogram', what: 'Changing the contrast' },
	'cycle-levels': { track: 'spectrogram', what: 'Changing the levels' },
	'next-lane': { track: 'annotations', what: 'Choosing the next lane' },
	'no-lane': { track: 'annotations', what: 'Choosing no lane' },
	'gamma-down': { track: 'spectrogram', what: 'Changing the gamma' },
	'gamma-up': { track: 'spectrogram', what: 'Changing the gamma' },
	'reset-gram': { track: 'spectrogram', what: 'Resetting the spectrogram' },
	'cycle-window': { track: 'spectrogram', what: 'Changing the spectrogram window' },
	'spectrum-dft': { track: 'slice', what: 'Choosing the spectrum' },
	'spectrum-smoothed': { track: 'slice', what: 'Choosing the spectrum' },
	'spectrum-lpc': { track: 'slice', what: 'Choosing the spectrum' },
	'spectrum-both': { track: 'slice', what: 'Choosing the spectrum' },
	'lpc-fewer': { track: 'slice', what: 'Changing the LPC order' },
	'lpc-more': { track: 'slice', what: 'Changing the LPC order' },
	'tier-back': { track: 'annotations', what: 'Stepping through the annotations' },
	'tier-forward': { track: 'annotations', what: 'Stepping through the annotations' }
};

/** What to say about a key whose track is hidden, or null when the key can act. */
export function keyNote(kind: string | undefined, shown: Shown): string | null {
	const need = kind ? KEY_NEEDS[kind] : undefined;
	return need && !shown.has(need.track) ? hiddenNote(need.track, need.what) : null;
}

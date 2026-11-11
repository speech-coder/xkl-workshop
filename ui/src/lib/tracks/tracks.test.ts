import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import {
	PRESETS,
	TRACKS,
	TRACK_INFO,
	allTracks,
	cannotHide,
	keptNote,
	fromNames,
	hasFrequencyColumn,
	hiddenNote,
	whileEditing,
	KEY_NEEDS,
	keyNote,
	needsSlice,
	presetOf,
	toggle,
	waveformOnly,
	type Track
} from './tracks';

describe('which tracks are shown', () => {
	it('is every track when no list is given, and the waveform alone for an empty one', () => {
		expect([...fromNames(undefined)]).toEqual([...TRACKS]);
		expect([...fromNames(null)]).toEqual([...TRACKS]);
		expect(fromNames([]).size).toBe(0);
	});
	it('leaves out a name it does not know, and the waveform, which is always there', () => {
		expect([...fromNames(['f0', 'pitch', 'waveform'])]).toEqual(['f0']);
	});
	it('toggles one track and leaves the rest', () => {
		const a = toggle(allTracks(), 'energy');
		expect(a.has('energy')).toBe(false);
		expect(a.size).toBe(TRACKS.length - 1);
		expect(toggle(a, 'energy').has('energy')).toBe(true);
	});
	it('does not change the set it was given', () => {
		const a = allTracks();
		toggle(a, 'f0');
		expect(a.has('f0')).toBe(true);
	});
});

describe('the presets', () => {
	it('each is a real list of tracks, and is recognised as itself', () => {
		for (const p of PRESETS) {
			expect(p.tracks.every((t) => TRACKS.includes(t))).toBe(true);
			expect(presetOf(new Set(p.tracks))).toBe(p.name);
		}
	});
	it('says nothing for a choice that is none of them', () => {
		expect(presetOf(new Set(['f0', 'energy']))).toBeNull();
	});
});

describe('what the slice analysis is asked for', () => {
	it('is asked for by the slice and by the formants, and by nothing else', () => {
		expect(needsSlice(allTracks())).toBe(true);
		expect(needsSlice(new Set(['slice']))).toBe(true);
		expect(needsSlice(new Set(['formants']))).toBe(true);
		for (const t of TRACKS) if (t !== 'slice' && t !== 'formants') expect(needsSlice(new Set([t]))).toBe(false);
		expect(needsSlice(waveformOnly())).toBe(false);
	});
});

describe('the layout', () => {
	it('has a frequency column only while a frequency track is shown', () => {
		expect(hasFrequencyColumn(allTracks())).toBe(true);
		expect(hasFrequencyColumn(new Set(['detail']))).toBe(true);
		expect(hasFrequencyColumn(new Set(['spectrogram', 'energy', 'f0', 'annotations']))).toBe(false);
		expect(hasFrequencyColumn(waveformOnly())).toBe(false);
	});
});

describe('what cannot be hidden', () => {
	it('is the annotations while they are being edited, with the reason', () => {
		expect(cannotHide('annotations', true)).toMatch(/edited/);
		expect(cannotHide('annotations', false)).toBeNull();
		expect(cannotHide('spectrogram', true)).toBeNull();
	});
	it('names the track a key needs', () => {
		expect(hiddenNote('spectrogram', 'Changing the window')).toBe(
			'Changing the window needs the spectrogram track, which is hidden: turn it on in the Show menu.'
		);
	});
});

describe('the settings file and the page agree on the names', () => {
	it('is the same list, in the same order, as api/settings', () => {
		const go = readFileSync(fileURLToPath(new URL('../../../../api/settings/settings.go', import.meta.url)), 'utf8');
		const listed = /var Tracks = \[\]string\{([^}]*)\}/.exec(go);
		expect(listed).not.toBeNull();
		const names = [...listed![1].matchAll(/"([a-z0-9]+)"/g)].map((m) => m[1]);
		expect(names).toEqual([...TRACKS]);
		expect(Object.keys(TRACK_INFO)).toEqual([...TRACKS]);
	});
});

describe('the keys of a track that is hidden', () => {
	it('say so, naming the track, and only while it is hidden', () => {
		expect(keyNote('cycle-window', allTracks())).toBeNull();
		expect(keyNote('cycle-window', new Set(['f0']))).toMatch(/spectrogram track, which is hidden/);
		expect(keyNote('spectrum-lpc', new Set(['formants']))).toMatch(/spectral slice track/);
		expect(keyNote('tier-forward', waveformOnly())).toMatch(/annotations track/);
	});
	it('leave the keys of the waveform alone', () => {
		for (const kind of ['goto-time', 'play-all', 'play-pause', 'play-region', 'stop-audio', 'help', undefined]) expect(keyNote(kind, waveformOnly())).toBeNull();
	});
	it('are exactly the requests the key handler can make, less the waveform ones', () => {
		const keys = readFileSync(fileURLToPath(new URL('../timeline/keys.ts', import.meta.url)), 'utf8');
		const kinds = new Set([...keys.matchAll(/kind: '([a-z-]+)'/g)].map((m) => m[1]));
		const waveform = ['goto-time', 'play-all', 'play-pause', 'play-region', 'stop-audio', 'help'];
		expect([...kinds].filter((k) => !waveform.includes(k)).sort()).toEqual(Object.keys(KEY_NEEDS).sort());
	});
});

describe('what may be shown while a lane is being edited', () => {
	it('keeps the annotations whatever was asked, in Edit mode only', () => {
		expect(whileEditing(waveformOnly(), true).has('annotations')).toBe(true);
		expect(whileEditing(new Set<Track>(['f0']), true)).toEqual(new Set(['f0', 'annotations']));
		expect(whileEditing(waveformOnly(), false).size).toBe(0);
	});
	it('is the same set, not a copy, when nothing needs keeping', () => {
		const a = allTracks();
		expect(whileEditing(a, true)).toBe(a);
		const b = waveformOnly();
		expect(whileEditing(b, false)).toBe(b);
	});
	it('does not change what it was given', () => {
		const a = waveformOnly();
		whileEditing(a, true);
		expect(a.size).toBe(0);
	});
	it('holds for every preset the menu offers', () => {
		for (const p of PRESETS) expect(whileEditing(new Set(p.tracks), true).has('annotations'), p.name).toBe(true);
	});
});

describe('the annotations are held while edited or unsaved', () => {
	it('cannot be hidden while a lane is being edited, nor while there are unsaved edits, and says which', () => {
		expect(cannotHide('annotations', true, false)).toMatch(/being edited/);
		expect(cannotHide('annotations', false, true)).toMatch(/unsaved edits/);
		expect(cannotHide('annotations', false, false)).toBeNull();
		expect(cannotHide('annotations', true, true)).toMatch(/being edited/);
		for (const t of TRACKS) if (t !== 'annotations') expect(cannotHide(t, true, true), t).toBeNull();
	});
	it('says what was kept, and why, only when something was held', () => {
		expect(keptNote(true, false)).toMatch(/^The annotations stay while a lane is being edited/);
		expect(keptNote(false, true)).toMatch(/^The annotations stay while there are unsaved edits/);
		expect(keptNote(false, false)).toBeNull();
	});
	it('keeps the annotations through every preset when they are held, for either reason', () => {
		for (const p of PRESETS) expect(whileEditing(new Set(p.tracks), true).has('annotations'), p.name).toBe(true);
	});
});


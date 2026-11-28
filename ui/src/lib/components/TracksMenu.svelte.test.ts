// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import { TRACKS, allTracks, type Shown, type Track } from '../tracks/tracks';
import TracksMenu from './TracksMenu.svelte';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

function show(shown: Shown = allTracks(), reasons: Partial<Record<Track, string>> = {}) {
	const toggled: Track[] = [];
	const presets: (readonly Track[])[] = [];
	mounted.push(mount(TracksMenu, { target: document.body, props: { shown, reasons, onToggle: (t: Track) => toggled.push(t), onPreset: (p: readonly Track[]) => presets.push(p) } }));
	flushSync();
	const trigger = () => document.querySelector<HTMLButtonElement>('button[aria-haspopup=menu]')!;
	const open = () => (trigger().click(), flushSync());
	const track = (t: string) => document.querySelector<HTMLButtonElement>(`[data-track=${t}]`)!;
	return { toggled, presets, trigger, open, track };
}

describe('TracksMenu', () => {
	it('is called Show (View is the annotation lane\'s), and its menu is the Show menu', () => {
		const { trigger, open } = show();
		expect(trigger().textContent).toMatch(/^Show/);
		open();
		expect(document.querySelector('[role=menu]')!.getAttribute('aria-label')).toBe('Show');
	});
	it('is closed until the button is pressed, and says so to a screen reader', () => {
		const { trigger, open } = show();
		expect(document.querySelector('[role=menu]')).toBeNull();
		expect(trigger().getAttribute('aria-expanded')).toBe('false');
		open();
		expect(document.querySelector('[role=menu]')).not.toBeNull();
		expect(trigger().getAttribute('aria-expanded')).toBe('true');
	});

	it('lists the waveform ticked and dimmed, then every track, ticked as it is shown', () => {
		const { open, track } = show(new Set<Track>(['f0', 'slice']));
		open();
		const labels = Array.from(document.querySelectorAll('[role=menuitemcheckbox]')).map((b) => b.textContent);
		expect(labels).toEqual(['Waveform', 'Spectrogram', 'Pitch (F0)', 'Energy', 'Annotations', 'Formants', 'Spectral slice', 'Detail waveform']);
		const waveform = document.querySelectorAll<HTMLButtonElement>('[role=menuitemcheckbox]')[0];
		expect(waveform.disabled).toBe(true);
		expect(waveform.getAttribute('aria-checked')).toBe('true');
		for (const t of TRACKS) expect(track(t).getAttribute('aria-checked')).toBe(String(t === 'f0' || t === 'slice'));
	});

	it('says which track was toggled and stays open for the next', () => {
		const { open, track, toggled } = show();
		open();
		track('energy').click();
		track('f0').click();
		flushSync();
		expect(toggled).toEqual(['energy', 'f0']);
		expect(document.querySelector('[role=menu]')).not.toBeNull();
	});

	it('shows a track that cannot be changed now as dimmed, with the reason, and does not report a click on it', () => {
		const { open, track, toggled } = show(allTracks(), { annotations: 'Annotations are being edited: go back to viewing first' });
		open();
		expect(track('annotations').disabled).toBe(true);
		expect(track('annotations').title).toMatch(/being edited/);
		track('annotations').click();
		expect(toggled).toEqual([]);
		expect(track('energy').disabled).toBe(false);
	});

	it('offers the presets, marks the one that is the choice, and closes when one is chosen', () => {
		const { open, presets } = show(new Set<Track>(['f0']));
		open();
		const radios = Array.from(document.querySelectorAll<HTMLButtonElement>('[role=menuitemradio]'));
		expect(radios.map((b) => b.textContent)).toEqual(['Waveform only', 'Waveform and spectrum slice', 'Waveform and pitch', 'Waveform and spectrogram', 'Everything']);
		expect(radios.filter((b) => b.getAttribute('aria-checked') === 'true').map((b) => b.textContent)).toEqual(['Waveform and pitch']);
		radios[3].click();
		flushSync();
		expect(presets).toEqual([['spectrogram']]);
		expect(document.querySelector('[role=menu]')).toBeNull();
	});

	it('closes on Escape, and keeps the key from the page behind it', () => {
		const { open, trigger } = show();
		open();
		let reached = false;
		const seen = () => (reached = true);
		window.addEventListener('keydown', seen);
		const e = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true });
		document.querySelector('[role=menu]')!.dispatchEvent(e);
		flushSync();
		window.removeEventListener('keydown', seen);
		expect(document.querySelector('[role=menu]')).toBeNull();
		expect(reached).toBe(false);
		expect(trigger().getAttribute('aria-expanded')).toBe('false');
	});

	it('closes on a press elsewhere, and not on one inside it', () => {
		const { open, track } = show();
		open();
		track('f0').dispatchEvent(new Event('pointerdown', { bubbles: true }));
		flushSync();
		expect(document.querySelector('[role=menu]')).not.toBeNull();
		document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }));
		flushSync();
		expect(document.querySelector('[role=menu]')).toBeNull();
	});

	it('moves between the entries that can be used with the arrow keys, round the ends', () => {
		const { open } = show(allTracks(), { energy: 'no' });
		open();
		const menu = document.querySelector<HTMLElement>('[role=menu]')!;
		const press = (key: string) => (menu.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true })), flushSync());
		const names = () => (document.activeElement as HTMLElement).textContent;
		press('Home');
		expect(names()).toBe('Waveform only');
		press('End');
		expect(names()).toBe('Detail waveform');
		press('ArrowDown');
		expect(names()).toBe('Waveform only');
		press('ArrowUp');
		expect(names()).toBe('Detail waveform');
		// the dimmed ones are stepped over: the waveform entry and energy
		for (let i = 0; i < 20; i++) {
			press('ArrowUp');
			expect(['Waveform', 'Energy']).not.toContain(names());
		}
	});
});

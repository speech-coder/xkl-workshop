<script lang="ts">
	import { report } from '../log';
	import { untrack } from 'svelte';
	import ModalDialog from './ModalDialog.svelte';
	import Icon from './Icon.svelte';
	import DialogActions from './DialogActions.svelte';
	import { micErrorMessage, startRecorder, type Recorder } from '../audio/recorder';
	import { playBlob } from '../audio/playblob';
	import { missingDevice } from '../audio/devices';
	import { carriesAudioHint, sayWithHint } from '../audio/hint';
	import { saveFile, type SaveResult } from '../export/save';
	import { checkRecordingName, recordingName, wavFileName } from '../tiers/recording';
	import { formatClock, Take } from '../tiers/take';
	import SoundReset from './SoundReset.svelte';

	/**
	 * Record (design 20, §3.2, §3.3): a take from the microphone with Record, Stop and Play, a clock, a level meter and the rate the samples are
	 * at, a name checked by the store's rules, and Save As. A take stops by itself at `maxMinutes`. A take that is not saved is not dropped by
	 * the first Close: it says so, and the second Close drops it. The microphone is let go whenever recording ends, however it ends.
	 * `start`, `save`, `play` and `now` are what the browser provides, so the dialog's own behaviour can be tested.
	 */
	let {
		open = false,
		maxMinutes = 30,
		start = startRecorder,
		folder = '',
		save = (n: string, m: string, parts: BlobPart[], f: string) => saveFile(n, m, parts, {}, f),
		play = playBlob,
		now = () => new Date(),
		onClose = () => {},
		onSaved = (_path: string) => {}
	}: {
		open?: boolean;
		/** How long a take may be, in minutes; read once when a take starts. */
		maxMinutes?: number;
		/** The folder the Save dialog starts in: the base folder of the source that is shown. */
		folder?: string;
		start?: (onChunk: (c: Float32Array) => void) => Promise<Recorder>;
		save?: (name: string, mime: string, parts: BlobPart[], folder: string) => Promise<SaveResult>;
		play?: (blob: Blob, onEnd: (error?: string) => void, onTime?: (seconds: number) => void, onWarn?: (message: string) => void) => () => void;
		now?: () => Date;
		onClose?: () => void;
		/** A take was saved by the shell at this path. */
		onSaved?: (path: string) => void;
	} = $props();

	const uid = $props.id();
	type Phase = 'idle' | 'starting' | 'recording' | 'stopped';
	let phase = $state<Phase>('idle');
	let name = $state('');
	let seconds = $state(0);
	let level = $state(0);
	let countdown = $state<number | null>(null);
	let rate = $state<number | null>(null);
	let playing = $state(false);
	let playedAt = $state(0);
	let saving = $state(false);
	let note = $state<{ kind: 'status' | 'alert'; text: string } | null>(null);
	let take: Take | null = null;
	let recorder: Recorder | null = null;
	let stopPlaying: (() => void) | null = null;
	let takeMinutes = 30;
	let attempt = 0; // which take is being started: a start that answers after the dialog was closed is let go
	let saved = true; // nothing taken is nothing to lose
	let nameTouched = $state(false);

	let problem = $derived(checkRecordingName(name));
	let hasTake = $derived(phase === 'stopped' && seconds > 0);

	function reset() {
		phase = 'idle';
		name = recordingName(now());
		seconds = 0;
		level = 0;
		countdown = null;
		rate = null;
		playing = false;
		saving = false;
		note = null;
		take = null;
		recorder = null;
		saved = true;
		nameTouched = false;
	}
	// every time it opens it is a new take with a new name
	$effect(() => {
		if (open) {
			untrack(reset);
			untrack(() => void warnIfNoMicrophone());
		}
	});
	// A microphone the system does not list is said when the dialog opens, not only when Record is pressed. Not knowing is not a warning.
	async function warnIfNoMicrophone() {
		const mine = attempt;
		const w = await missingDevice('audioinput');
		if (w && mine === attempt && phase === 'idle' && !note) note = { kind: 'alert', text: w };
	}

	function show() {
		if (!take) return;
		seconds = take.seconds;
		level = take.level;
		countdown = take.countdown;
	}

	function minutesText(n: number) {
		return n === 1 ? '1 minute' : `${n} minutes`;
	}

	async function record() {
		stopPlayback();
		note = null;
		take = null;
		seconds = 0;
		level = 0;
		countdown = null;
		rate = null;
		saved = true;
		phase = 'starting';
		const minutes = maxMinutes; // the limit of this take: a change in the settings is for the next one
		takeMinutes = minutes;
		const mine = ++attempt;
		const pending: Float32Array[] = [];
		const onChunk = (chunk: Float32Array) => {
			if (!take) {
				pending.push(chunk);
				return;
			}
			if (take.add(chunk)) void finish(true);
			show();
		};
		try {
			const r = await start(onChunk);
			if (mine !== attempt) {
				// the dialog was closed (or another take begun) while the microphone was being opened: it is let go at once
				await r.stop();
				return;
			}
			recorder = r;
			take = new Take(r.rate, minutes);
			rate = r.rate;
			phase = 'recording';
			for (const c of pending.splice(0)) onChunk(c);
		} catch (e) {
			if (mine !== attempt) return;
			recorder = null;
			phase = 'idle';
			report('error', 'Record: the microphone could not be opened', e); // the cause is the system's: its name and message are kept for whoever digs
			note = { kind: 'alert', text: micErrorMessage(e) };
		}
	}

	/** Recording ends: what the worklet still holds is taken, then the microphone is let go. */
	let finishing = false;
	let finishingNow: Promise<void> = Promise.resolve();
	async function finish(full: boolean) {
		if (finishing) return finishingNow; // a Close or a Stop that comes while it is under way waits for it, and then sees the take
		if (!recorder) return;
		const r = recorder;
		finishing = true;
		finishingNow = (async () => {
			try {
				await r.stop();
			} finally {
				recorder = null;
				finishing = false;
			}
		})();
		await finishingNow;
		show();
		phase = 'stopped';
		if (!take || take.samples === 0) {
			note = { kind: 'status', text: 'Nothing was recorded.' };
			seconds = 0;
		} else {
			saved = false;
			note = full ? { kind: 'status', text: `${minutesText(takeMinutes)} reached. Save it, or record again.` } : null;
		}
	}

	function stopPlayback() {
		stopPlaying?.();
		stopPlaying = null;
		playing = false;
	}
	function stop() {
		if (phase === 'recording') void finish(false);
		else stopPlayback();
	}
	function playTake() {
		if (!take || playing) return;
		const blob = new Blob(take.wavParts() as BlobPart[], { type: 'audio/wav' });
		playing = true;
		playedAt = 0;
		note = null;
		stopPlaying = play(blob, (error) => {
			playing = false;
			stopPlaying = null;
			if (error) report('error', 'Play: the take could not be played', error);
			if (error === 'NotAllowedError') note = { kind: 'alert', text: 'Playing was blocked by the system. Click Play again.' };
			else if (error === 'NotSupportedError') note = { kind: 'alert', text: 'The take could not be played: the system cannot play this audio.' };
			else if (error) alertWithHint(`The take could not be played (${error}).`);
		}, (t) => (playedAt = t), alertWithHint);
	}
	/** An audio failure, with the shell's hint about its cause when it has one (WSLg's sound server, lib/audio/hint.ts). */
	function alertWithHint(text: string) {
		void sayWithHint(text, (t) => (note = { kind: 'alert', text: t }), () => note?.text);
	}

	async function saveAs() {
		if (!take || problem || saving) return;
		nameTouched = true;
		saving = true;
		note = null;
		const file = wavFileName(name);
		try {
			const r = await save(file, 'audio/wav', take.wavParts() as BlobPart[], folder);
			if (r.how === 'shell') {
				saved = true;
				note = { kind: 'status', text: `Saved as ${r.path}` };
				onSaved(r.path);
			} else if (r.how === 'download') {
				saved = true;
				note = { kind: 'status', text: `Downloaded as ${r.name}` };
			}
		} catch (e) {
			note = { kind: 'alert', text: `It could not be saved: ${e instanceof Error ? e.message : String(e)}` };
		} finally {
			saving = false;
		}
	}

	async function close() {
		stopPlayback();
		if (phase === 'starting') {
			attempt++;
			phase = 'idle';
			onClose();
			return;
		}
		if (phase === 'recording') await finish(false);
		if (!saved && take && take.samples > 0 && note?.text !== NOT_SAVED) {
			note = { kind: 'alert', text: NOT_SAVED };
			return;
		}
		onClose();
	}
	const NOT_SAVED = 'The take is not saved. Close again to drop it.';
</script>

<ModalDialog {open} labelledBy="{uid}-title" onClose={() => void close()} size="md" busy={saving}>
	<div class="record">
		<h2 id="{uid}-title">Record</h2>
		<label class="name">
			<span>Name</span>
			<input class="name" type="text" bind:value={name} oninput={() => (nameTouched = true)} autocomplete="off" spellcheck="false" />
		</label>
		{#if nameTouched && problem}<p class="name-problem problem" role="alert">{problem}</p>{/if}
		<div class="controls">
			<button type="button" class="xk-button" disabled={phase === 'recording' || phase === 'starting'} class:recording={phase === 'recording'} onclick={() => void record()}><Icon name="record" filled={phase === 'recording'} /> Record</button>
			<button type="button" class="xk-button" disabled={phase !== 'recording' && !playing} onclick={stop}><Icon name="stop" /> Stop</button>
			<button type="button" class="xk-button" disabled={!hasTake || playing} onclick={playTake}><Icon name="play" /> Play</button>
			<span class="clock" aria-live="off">{playing ? `${formatClock(playedAt)} / ${formatClock(seconds)}` : formatClock(seconds)}</span>
			{#if phase === 'recording' && countdown !== null}<span class="countdown">{countdown} s left</span>{/if}
		</div>
		<div class="meter" role="meter" aria-label="Level" aria-valuemin="0" aria-valuemax="1" aria-valuenow={level}>
			<span style:width="{Math.round(level * 100)}%"></span>
		</div>
		<p class="rate">{rate ? `${rate} Hz, mono, 16 bit` : ' '}</p>
		{#if note}<p class="note" class:problem={note.kind === 'alert'} role={note.kind === 'alert' ? 'alert' : 'status'}>
				{note.text}{#if note.kind === 'alert' && carriesAudioHint(note.text)}{@const shown = note.text}<SoundReset
						onReset={(text, ok) => {
							// only over the message it was pressed on: one that came meanwhile is not the reset's to replace
							if (note?.text !== shown) return;
							// A take that stalled is still "playing" (a stall is a warning, not an end): let it go, so that Play can be pressed again.
							if (ok && playing) stopPlayback();
							note = { kind: ok ? 'status' : 'alert', text };
						}}
					/>{/if}
			</p>{/if}
		<DialogActions>
			<button type="button" class="cancel" onclick={() => void close()}>Close</button>
			<button type="button" class="primary" disabled={!hasTake || !!problem || saving} onclick={() => void saveAs()}>Save As…</button>
		</DialogActions>
	</div>
</ModalDialog>

<style>
	h2 {
		margin: 0 0 0.75rem;
		font-size: 1rem;
		font-weight: 600;
	}
	label.name {
		display: flex;
		flex-direction: column;
		gap: 0.3rem;
		font-size: 0.85rem;
		color: var(--muted);
	}
	input.name {
		padding: 0.4rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: 5px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
		font-family: var(--font-code);
	}
	input.name:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
	}
	.controls {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin: 0.75rem 0 0.5rem;
	}
	.controls button {
		display: inline-flex;
		align-items: center;
		gap: 0.35rem;
	}
	/* the dot is red while the microphone is being recorded: the one sign that it is open */
	.controls button.recording {
		color: var(--danger);
	}
	.clock {
		margin-left: auto;
		font-family: var(--font-code);
		font-variant-numeric: tabular-nums;
	}
	.countdown {
		font-size: 0.8rem;
		color: var(--danger);
	}
	.meter {
		height: 8px;
		border: 1px solid var(--border);
		border-radius: 4px;
		background: var(--surface);
		overflow: hidden;
	}
	.meter span {
		display: block;
		height: 100%;
		background: var(--accent);
	}
	.rate,
	.note {
		margin: 0.4rem 0;
		font-size: 0.8rem;
		color: var(--muted);
		min-height: 1.1em;
	}
	.problem {
		color: var(--danger);
	}
	.name-problem {
		margin: 0.3rem 0 0;
		font-size: 0.8rem;
	}
</style>

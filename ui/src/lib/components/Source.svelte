<script lang="ts">
	import { tick } from 'svelte';
	import ModalDialog from './ModalDialog.svelte';
	import DialogActions from './DialogActions.svelte';
	import CompactText from './CompactText.svelte';
	import RecordDialog from './RecordDialog.svelte';
	import Icon from './Icon.svelte';
	import { canRecord } from '../audio/recorder';
	import { playBlob } from '../audio/playblob';
	import { describeLoadError } from '../audio/playerror';
	import { carriesAudioHint, sayWithHint } from '../audio/hint';
	import SoundReset from './SoundReset.svelte';
	import { onDestroy } from 'svelte';
	import { report } from '../log';
	import { filterRecordings, MATCH_MODES, noMatchMessage, sourceLabel, type MatchMode, type SourceInfo } from '../tiers/source';

	/**
	 * Source (design 20): where a card's recording comes from. A bar with the recording that is open and a button to change it; the
	 * button opens a dialog with the recordings of the source, a pattern on the file name (contains, starts with or ends with) and
	 * the list that is left. It chooses nothing itself: it says which recording was picked and the page opens it.
	 */
	// Unique to this instance: with several views on the page, a fixed id would be on the page twice.
	const uid = $props.id();
	let {
		items = [],
		selected = null,
		sources = [],
		source = '',
		onSource = (_name: string) => {},
		onAdd = null,
		onCancel = () => {},
		error = null,
		addError = null,
		recordable = canRecord(),
		maxRecordMinutes = 30,
		onRecordSaved = (_path: string) => {},
		onChoose = (_id: string) => {},
		previewUrl = null,
		play = playBlob,
		fetchAudio = (url: string, signal?: AbortSignal) => fetch(url, { signal })
	}: {
		/** The recordings of the source, in the order to list them. */
		items?: { id: string }[];
		/** The recording that is open, or null. */
		selected?: string | null;
		/** The sources to look in (design 20, §3.1a); with one and no way to add another, the row is not shown. */
		sources?: SourceInfo[];
		/** The name of the one the list is of. */
		source?: string;
		onSource?: (name: string) => void;
		/** Add a folder as a source (the desktop's): null where it cannot be done. */
		onAdd?: (() => void) | null;
		/** The dialog was left with nothing opened (Cancel, Escape, or the recording that is already open): the folder looked in goes back. */
		onCancel?: () => void;
		/** Why the folder's recordings could not be listed, or null. */
		error?: string | null;
		/** Why a folder could not be added (Add folder…), or null. */
		addError?: string | null;
		/** The page can record from a microphone (design 20, §3.2): Record… is offered. */
		recordable?: boolean;
		/** How long a take may be, in minutes. */
		maxRecordMinutes?: number;
		/** A take was saved at this path (the desktop's Save As): the list may have a new recording. */
		onRecordSaved?: (path: string) => void;
		onChoose?: (id: string) => void;
		/** Where a listed recording's sound is (the API's audio route): Play in the dialog plays it before it is opened. null: no Play. */
		previewUrl?: ((id: string) => string) | null;
		/** Plays the bytes (lib/audio/playblob.ts); for tests. */
		play?: typeof playBlob;
		/** Fetches them: a blob is what both a browser and the desktop shell can play (lib/audio/source.ts); for tests. */
		fetchAudio?: (url: string, signal?: AbortSignal) => Promise<Response>;
	} = $props();

	let open = $state(false);
	let recording = $state(false);
	let recordFolder = $state('');
	let pattern = $state('');
	let mode = $state<MatchMode>('contains');
	let field = $state<HTMLInputElement | null>(null);

	let matches = $derived(filterRecordings(items, pattern, mode));

	const ADD = '__add__'; // a source's name is letters, digits and . _ -, never two underscores around add
	// the folder the list is of is in the menu even before the sources have been read (a view put back on another folder)
	let shownSources = $derived(sources.some((x) => x.name === source) ? sources : [...sources, { name: source, path: source === '' ? '' : `@${source}`, missing: false }]);
	let showSources = $derived(shownSources.length > 1 || onAdd !== null);
	function sourceChosen(e: Event & { currentTarget: HTMLSelectElement }) {
		const value = e.currentTarget.value;
		if (value === ADD) {
			e.currentTarget.value = source; // the menu stays on the source it was on until the folder is a source
			onAdd?.();
		} else {
			onSource(value);
		}
	}

	// What was chosen in the list, not yet opened. The pattern, the way to match and this are kept while the view is there, so that the dialog
	// opens as it was left; it starts on the recording that is open.
	let chosen = $state<string | null>(null);
	let canOpen = $derived(chosen !== null && matches.some((m) => m.id === chosen));

	async function opened() {
		previewNote = resetSaid = null; // what was said about the last time is not news
		if (chosen === null || !items.some((i) => i.id === chosen)) chosen = items.some((i) => i.id === selected) ? selected : null;
		await tick();
		field?.focus();
	}
	// Play: the recording chosen in the list, heard before it is opened. Fetched whole and played from a blob, from its start until it ends
	// or Stop; choosing another, opening, leaving or closing the dialog stops it.
	let preview = $state<{ id: string; loading: boolean } | null>(null);
	let previewNote = $state<string | null>(null);
	let resetSaid = $state<string | null>(null); // what a good Reset sound said
	let stopPlaying: (() => void) | null = null;
	let loading: AbortController | null = null; // a stop while the bytes come stops the download too
	let attempt = 0;
	function stopPreview() {
		attempt++;
		loading?.abort();
		loading = null;
		stopPlaying?.();
		stopPlaying = null;
		preview = null;
	}
	function failed(text: string) {
		void sayWithHint(text, (t) => (previewNote = t), () => previewNote);
	}
	async function startPreview(id: string) {
		stopPreview();
		previewNote = resetSaid = null;
		const mine = ++attempt;
		preview = { id, loading: true };
		const ctl = (loading = new AbortController());
		let blob: Blob;
		try {
			const r = await fetchAudio(previewUrl!(id), ctl.signal);
			if (!r.ok) throw new Error(`the audio could not be loaded (${r.status})`);
			blob = await r.blob();
		} catch (e) {
			if (mine !== attempt) return; // stopped: the abort is not a failure
			loading = null;
			preview = null;
			report('error', 'Source: the recording could not be loaded to play', e);
			previewNote = describeLoadError(e);
			return;
		}
		loading = null;
		if (mine !== attempt) return; // stopped, or another chosen, while it loaded
		preview = { id, loading: false };
		stopPlaying = play(
			blob,
			(error) => {
				if (mine !== attempt) return;
				stopPlaying = null;
				preview = null;
				if (error) report('error', 'Source: the recording could not be played', error);
				else previewNote = null; // it played to its end: a stall said on the way came right
				if (error === 'NotAllowedError') previewNote = 'Playing was blocked by the system. Click Play again.';
				else if (error === 'NotSupportedError') previewNote = 'The system cannot play this recording.';
				else if (error) failed(`The recording could not be played (${error}).`);
			},
			undefined,
			(warning) => mine === attempt && failed(warning)
		);
	}
	function togglePreview() {
		if (preview) stopPreview();
		else if (canOpen && chosen !== null) void startPreview(chosen);
	}
	function choose(id: string) {
		if (preview && preview.id !== id) stopPreview();
		if (id !== chosen) previewNote = resetSaid = null;
		chosen = id;
	}
	onDestroy(stopPreview);
	$effect(() => {
		if (!open) stopPreview();
	});
	// Another folder, or a list read again without it: what plays is no longer in the list, and nothing would show it.
	$effect(() => {
		if (preview && !items.some((i) => i.id === preview!.id)) stopPreview();
	});

	function leave() {
		open = false;
		onCancel();
	}
	function openIt(id: string) {
		open = false;
		// the recording that is open is not chosen again: that would ask about its edits for nothing
		if (id !== selected) onChoose(id);
		else onCancel();
	}
	// Record… leaves the list (it is not a choice of a recording) and opens the Record dialog; the folder looked in goes back
	function startRecording() {
		// the folder of the source shown NOW: leaving puts the view back in the folder of the recording that is open, and a take is saved where it was browsed
		recordFolder = sources.find((s) => s.name === source)?.path ?? '';
		leave();
		recording = true;
	}
	function submit(event: Event) {
		event.preventDefault();
		// what is chosen, if the pattern leaves it in the list; else the first match of a pattern that was typed; else nothing to open
		if (canOpen && chosen !== null) openIt(chosen);
		else if (pattern.trim() !== '' && matches.length > 0) openIt(matches[0].id);
	}
</script>

<div class="source">
	<button
		type="button"
		class="xk-button source-open"
		aria-label={selected ? `Recording ${selected}. Change it.` : 'Choose a recording'}
		title={selected ?? 'Choose a recording'}
		onclick={() => (open = true)}
	>
		<span class="current"><CompactText text={selected ?? 'Choose a recording…'} /></span><span class="caret" aria-hidden="true">▾</span>
	</button>
</div>

<ModalDialog {open} labelledBy="{uid}-title" onClose={leave} size="md" onOpen={opened}>
	<form onsubmit={submit}>
		<h2 id="{uid}-title">Choose a recording</h2>
		{#if showSources}
			<label class="src">
				<span>Folder</span>
				<select class="source-menu" value={source} onchange={sourceChosen}>
					{#each shownSources as s (s.name)}<option value={s.name} disabled={s.missing}>{sourceLabel(s)}</option>{/each}
					{#if onAdd}<option value={ADD}>Add folder…</option>{/if}
				</select>
			</label>
		{/if}
		{#if addError}<p class="add-error problem" role="alert">{addError}</p>{/if}
		<div class="find">
			<select class="mode" aria-label="Match" bind:value={mode}>
				{#each MATCH_MODES as m (m.mode)}<option value={m.mode}>{m.label}</option>{/each}
			</select>
			<input class="pattern" bind:this={field} bind:value={pattern} type="text" autocomplete="off" placeholder="Part of the name" aria-label="Name" />
		</div>
		<p class="count" aria-live="polite">{matches.length} of {items.length} recordings</p>
		{#if error && items.length === 0}
			<p class="none problem" role="alert">This folder cannot be listed. {error}</p>
		{:else if matches.length === 0}
			<p class="none" role="status">{noMatchMessage(items.length, pattern)}</p>
		{:else}
			<ul class="files">
				{#each matches as item (item.id)}
					<li>
						<button
							type="button"
							aria-current={item.id === selected ? 'true' : undefined}
							aria-pressed={item.id === chosen}
							onclick={() => choose(item.id)}
							ondblclick={() => openIt(item.id)}>{item.id}</button
						>
					</li>
				{/each}
			</ul>
		{/if}
		{#if previewNote}<p class="preview-note problem" role="alert">
				{previewNote}{#if carriesAudioHint(previewNote)}{@const shown = previewNote}<SoundReset
						onReset={(text, ok) => {
							if (previewNote !== shown) return;
							if (ok) stopPreview(); // a stalled one is still "playing": let it go, so that Play can be pressed again
							previewNote = ok ? null : text;
							resetSaid = ok ? text : null;
						}}
					/>{/if}
			</p>{/if}
		{#if resetSaid}<p class="preview-note" role="status">{resetSaid}</p>{/if}
		<DialogActions>
			{#if recordable}<button type="button" class="record-open" onclick={startRecording}><Icon name="mic" /> Record…</button>{/if}
			{#if previewUrl}<button
					type="button"
					class="preview"
					disabled={!preview && !canOpen}
					aria-pressed={preview !== null}
					title={preview ? `Stop playing ${preview.id}` : canOpen ? `Play ${chosen} before opening it` : 'Choose a recording in the list to hear it.'}
					onclick={togglePreview}
					>{#if preview}<Icon name="stop" /> {preview.loading ? 'Loading…' : 'Stop'}{:else}<Icon name="play" /> Play{/if}</button
				>{/if}
			<button type="button" class="cancel" onclick={leave}>Cancel</button>
			<button type="submit" class="primary open" disabled={!canOpen} title={canOpen ? undefined : 'Choose a recording in the list.'}>Open</button>
		</DialogActions>
	</form>
</ModalDialog>

<RecordDialog open={recording} maxMinutes={maxRecordMinutes} folder={recordFolder} onClose={() => (recording = false)} onSaved={onRecordSaved} />

<style>
	.source {
		display: contents;
	}
	.source-open {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		max-width: 100%;
		min-width: 0;
		font-size: 0.95rem;
	}
	.current {
		flex: 1 1 auto;
		min-width: 0;
		text-align: left;
	}
	h2 {
		margin: 0 0 0.75rem;
		font-size: 1rem;
		font-weight: 600;
	}
	.src {
		display: flex;
		flex-direction: column;
		gap: 0.3rem;
		margin-bottom: 0.6rem;
		font-size: 0.85rem;
		color: var(--muted);
	}
	.source-menu {
		padding: 0.4rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: 5px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
		font-family: var(--font-code);
	}
	.source-menu:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
	}
	.preview {
		display: inline-flex;
		align-items: center;
		gap: 0.35rem;
		min-width: 6.5rem;
		justify-content: center;
	}
	.preview-note {
		margin: 0.4rem 0 0;
		font-size: 0.9rem;
	}
	.record-open {
		margin-right: auto;
		display: inline-flex;
		align-items: center;
		gap: 0.35rem;
	}
	.find {
		display: flex;
		gap: 0.5rem;
	}
	.pattern {
		flex: 1 1 auto;
		min-width: 0;
	}
	.pattern,
	.mode {
		padding: 0.4rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: 5px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
	}
	.pattern:focus-visible,
	.mode:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
	}
	.count,
	.none {
		margin: 0.5rem 0;
		font-size: 0.8rem;
		color: var(--muted);
	}
	.problem {
		color: var(--danger);
	}
	.files {
		list-style: none;
		margin: 0 0 0.5rem;
		padding: 0;
		max-height: 50vh;
		overflow-y: auto;
		border: 1px solid var(--border);
		border-radius: 5px;
	}
	.files button {
		display: block;
		width: 100%;
		padding: 0.35rem 0.6rem;
		border: 0;
		background: transparent;
		color: var(--text);
		font: inherit;
		font-family: var(--font-code);
		text-align: left;
		cursor: pointer;
	}
	.files button:hover,
	.files button:focus-visible {
		background: var(--surface-hover);
	}
	.files button[aria-current='true'] {
		font-weight: 600;
		box-shadow: inset 3px 0 0 var(--accent);
	}
	.files button[aria-pressed='true'] {
		background: var(--accent-soft);
		outline: 1px solid var(--accent);
		outline-offset: -1px;
	}
</style>

<script lang="ts">
	import { tick } from 'svelte';
	import ModalDialog from './ModalDialog.svelte';
	import DialogActions from './DialogActions.svelte';
	import { timesProblem, type LaneChoice } from '../tiers/annotatechoices';
	import { annotateLabelProblem } from '../tiers/span';

	/**
	 * "Annotate": what a span dragged on the waveform (or a double-click) becomes (design 17). The lane, the label, the two times; Play
	 * hears the span; OK makes it. It makes nothing itself: it says what was chosen, and the page does it and closes the dialog (a
	 * refusal stays here, with its reason). Cancel closes it and nothing else: the marks stay where they were.
	 */
	// Unique to this instance: with several views on the page, a fixed id would be on the page twice.
	const uid = $props.id();
	let {
		open = false,
		gesture = 'span',
		beginMs = 0,
		endMs = 0,
		totalMs = 0,
		choices = [],
		waiting = null,
		blocked = null,
		error = null,
		busy = false,
		onEdit = () => {},
		onMarks = (_begin: number, _end: number) => {},
		onPlay = (_begin: number, _end: number) => {},
		onSubmit = (_: { lane: LaneChoice; label: string; beginMs: number; endMs: number }) => {},
		onClose = () => {}
	}: {
		open?: boolean;
		gesture?: 'span' | 'point';
		/** Where it begins and ends, ms (a landmark has only the first). */
		beginMs?: number;
		endMs?: number;
		/** How long the recording is, ms. */
		totalMs?: number;
		/** The lanes it can go in, the first chosen at first. */
		choices?: LaneChoice[];
		/** Why OK waits (a save is under way), or null. */
		waiting?: string | null;
		/** Why a lane of the schema cannot be added now (the annotation has edits not saved, or cannot be changed), or null. */
		blocked?: string | null;
		/** What the page said when it refused. */
		error?: string | null;
		busy?: boolean;
		/** The lane or the label was changed: what the page refused with no longer applies. */
		onEdit?: () => void;
		/** The times typed here are a span of the recording: the marks on the page follow. */
		onMarks?: (begin: number, end: number) => void;
		onPlay?: (begin: number, end: number) => void;
		onSubmit?: (r: { lane: LaneChoice; label: string; beginMs: number; endMs: number }) => void;
		onClose?: () => void;
	} = $props();

	let label = $state('');
	let lane = $state('');
	let begin = $state('');
	let end = $state('');
	let field = $state<HTMLInputElement | null>(null);

	const fmt = (ms: number) => String(Math.round(ms * 100) / 100);
	const num = (s: string) => (s.trim() === '' ? NaN : Number(s));

	async function opened() {
		label = '';
		lane = choices[0]?.name ?? '';
		begin = fmt(beginMs);
		end = fmt(endMs);
		await tick();
		field?.focus();
	}

	let chosen = $derived(choices.find((c) => c.name === lane) ?? null);
	let timeWhy = $derived(timesProblem(gesture, num(begin), num(end), totalMs));
	let labelWhy = $derived(label.trim() === '' ? null : annotateLabelProblem(label.trim()));
	// Why OK is dimmed, in the order a person would fix it: the lane, the times, the label.
	let why = $derived(
		waiting ??
			(!chosen ? 'There is no lane to put it in.' : chosen.schema && blocked ? blocked : timeWhy ?? (label.trim() === '' ? 'Give it a label.' : labelWhy))
	);

	function marks() {
		onEdit();
		if (!timeWhy) onMarks(num(begin), gesture === 'span' ? num(end) : num(begin));
	}
	function submit(event: Event) {
		event.preventDefault();
		if (why || busy || !chosen) return;
		onSubmit({ lane: chosen, label: label.trim(), beginMs: num(begin), endMs: gesture === 'span' ? num(end) : num(begin) });
	}
	// what the page was given while a box is empty or half typed, so the title (the dialog's name) never reads NaN
	const good = (typed: string, given: number) => (Number.isFinite(num(typed)) ? num(typed) : given);
	const title = $derived(gesture === 'span' ? `Annotate ${fmt(good(begin, beginMs))}–${fmt(good(end, endMs))} ms` : `Annotate at ${fmt(good(begin, beginMs))} ms`);
</script>

<ModalDialog {open} labelledBy="{uid}-title" {onClose} {busy} size="md" onOpen={opened}>
	<form onsubmit={submit} class="annotate">
		<h2 id="{uid}-title">{title}</h2>
		<label>
			<span>Lane</span>
			{#if choices.length === 0}
				<p class="none">This {gesture === 'span' ? 'annotation has no interval lane' : 'annotation has no landmark lane'}, and its schema has none to add.</p>
			{:else}
				<select disabled={busy} value={lane} onchange={(e) => ((lane = e.currentTarget.value), onEdit())}>
					{#each choices as c (c.name)}<option value={c.name}>{c.schema ? `${c.name} (new lane, from the schema)` : c.name}</option>{/each}
				</select>
			{/if}
		</label>
		<label>
			<span>Label</span>
			<input disabled={busy} bind:this={field} bind:value={label} oninput={() => onEdit()} type="text" autocomplete="off" class="label" aria-invalid={labelWhy ? 'true' : undefined} />
		</label>
		<div class="times">
			<label>
				<span>{gesture === 'span' ? 'Begin (ms)' : 'Time (ms)'}</span>
				<input disabled={busy} bind:value={begin} oninput={marks} type="text" inputmode="decimal" autocomplete="off" class="begin" aria-invalid={timeWhy ? 'true' : undefined} />
			</label>
			{#if gesture === 'span'}
				<label>
					<span>End (ms)</span>
					<input disabled={busy} bind:value={end} oninput={marks} type="text" inputmode="decimal" autocomplete="off" class="end" aria-invalid={timeWhy ? 'true' : undefined} />
				</label>
			{/if}
		</div>
		{#if error}<p class="message" role="alert">{error}</p>{:else if why && why !== 'Give it a label.'}<p class="message" role="status">{why}</p>{/if}
		<DialogActions>
			{#if gesture === 'span'}
				<button type="button" class="play" disabled={!!timeWhy} onclick={() => onPlay(num(begin), num(end))}>▶ Play</button>
			{/if}
			<button type="button" class="cancel" disabled={busy} onclick={onClose}>Cancel</button>
			<button type="submit" class="primary ok" disabled={!!why || busy}>OK</button>
		</DialogActions>
	</form>
</ModalDialog>

<style>
	h2 {
		margin: 0 0 0.75rem;
		font-size: 1rem;
		font-weight: 600;
		font-variant-numeric: tabular-nums;
	}
	label {
		display: flex;
		flex-direction: column;
		gap: 0.3rem;
		margin-bottom: 0.6rem;
		font-size: 0.85rem;
		color: var(--muted);
	}
	.times {
		display: flex;
		gap: 0.75rem;
	}
	.times label {
		flex: 1;
	}
	input,
	select {
		padding: 0.4rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: 5px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
	}
	input.label {
		font-family: var(--font-annotation, inherit);
	}
	.begin,
	.end {
		font-family: var(--font-code);
	}
	input:focus-visible,
	select:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
	}
	.none,
	.message {
		margin: 0 0 0.5rem;
		font-size: 0.8rem;
		color: var(--danger);
	}
</style>

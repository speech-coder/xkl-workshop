<script lang="ts">
	import { tick } from 'svelte';
	import ModalDialog from './ModalDialog.svelte';
	import DialogActions from './DialogActions.svelte';
	import { propertiesProblem, resolveTimes, type Subject, type Values } from '../tiers/properties';

	/**
	 * "Properties" of an interval or a landmark (design 18, the Select tool): its label and its time or times. It changes nothing itself:
	 * it says what was typed, and the page applies it as one step and closes the dialog (a refusal stays here, with its reason). Cancel
	 * closes it and nothing else.
	 */
	const uid = $props.id();
	let {
		open = false,
		subject = null,
		waiting = null,
		error = null,
		onEdit = () => {},
		onSubmit = (_: Values) => {},
		onPlay = (_beginMs: number, _endMs: number) => {},
		onClose = () => {},
		view = null,
		onBoundary = (_: number) => {}
	}: {
		open?: boolean;
		subject?: Subject | null;
		/** Why OK waits (a save is under way), or null. */
		waiting?: string | null;
		/** What the page said when it refused. */
		error?: string | null;
		onEdit?: () => void;
		onSubmit?: (v: Values) => void;
		/** Play the interval, as p does (in milliseconds). */
		onPlay?: (beginMs: number, endMs: number) => void;
		onClose?: () => void;
		/** In View: nothing can be changed. The samples are the boundaries at the label's start and end, null where there is none. */
		view?: { start: number | null; end: number | null } | null;
		onBoundary?: (sample: number) => void;
	} = $props();

	let label = $state('');
	let begin = $state('');
	let end = $state('');
	let field = $state<HTMLInputElement | null>(null);
	let play = $state<HTMLButtonElement | null>(null);

	const fmt = (samples: number | null) => (samples === null || !subject ? '' : String(Math.round(((samples / subject.sampleRate) * 1000) * 100) / 100));

	async function opened() {
		label = subject?.label ?? '';
		begin = fmt(subject?.begin ?? null);
		end = fmt(subject?.end ?? null);
		await tick();
		if (view) play?.focus();
		else field?.select();
	}

	let isInterval = $derived(subject?.kind === 'interval');
	// what is typed, as times: a sign makes a time an interval from the other edge ("+10" in End is 10 ms after the begin)
	let times = $derived(subject ? resolveTimes(subject, begin, end) : null);
	const shown = (x: number) => (Number.isFinite(x) ? `${Math.round(x * 100) / 100} ms` : '');
	let why = $derived(subject && times ? (waiting ?? times.problem ?? propertiesProblem(subject, { label, beginMs: times.beginMs, endMs: times.endMs })) : 'No item selected.');
	let title = $derived(subject ? subject.lane : 'Properties');

	/** The places an edge can snap to: the start and the end of each labelled interval around this one in the parent lane. Only for an edge that can be typed in. */
	function snapChoices(edge: 'begin' | 'end') {
		const p = subject?.parent;
		if (!subject || subject.kind !== 'interval' || !p || (edge === 'begin' ? subject.beginRoom : subject.endRoom) === null) return [];
		const room = edge === 'begin' ? subject.beginRoom : subject.endRoom;
		const reach = (at: number) => room !== null && at >= room.lo && at <= room.hi;
		// only the places the edge can go to
		return p.intervals.map((iv, i) => ({ i, label: iv.label, begin: iv.begin, end: iv.end, canStart: reach(iv.begin), canEnd: reach(iv.end) })).filter((c) => c.canStart || c.canEnd);
	}
	function snap(edge: 'begin' | 'end', e: Event) {
		const select = e.currentTarget as HTMLSelectElement;
		const [i, side] = select.value.split(':');
		select.value = '';
		const iv = subject?.parent?.intervals[Number(i)];
		if (!iv || (side !== 'start' && side !== 'end')) return;
		const at = side === 'start' ? iv.begin : iv.end;
		if (edge === 'begin') begin = fmt(at);
		else end = fmt(at);
		onEdit();
	}
	let duration = $derived(isInterval && times && Number.isFinite(times.beginMs) && Number.isFinite(times.endMs) ? times.endMs - times.beginMs : null);

	function submit(event: Event) {
		event.preventDefault();
		if (view || why || !subject) return;
		if (times) onSubmit({ label: label.trim(), beginMs: times.beginMs, endMs: times.endMs });
	}
</script>

<ModalDialog {open} labelledBy="{uid}-title" {onClose} size="md" onOpen={opened}>
	<form onsubmit={submit} class="properties">
		<h2 id="{uid}-title">{title}</h2>
		<label>
			<span>Label</span>
			<input bind:this={field} bind:value={label} oninput={() => onEdit()} type="text" autocomplete="off" class="label" readonly={!!view} />
		</label>
		<div class="times">
			<label>
				<span>{isInterval ? 'Begin (ms)' : 'Time (ms)'}</span>
				<input bind:value={begin} oninput={() => onEdit()} type="text" inputmode="decimal" autocomplete="off" class="begin" readonly={!!view || (isInterval && subject?.beginRoom === null)} />
				{#if times?.relative.begin}<small class="resolved" data-resolved="begin">= {shown(times.beginMs)}</small>{/if}
				{#if !view && snapChoices('begin').length > 0}
					<select class="snap" data-snap="begin" aria-label="Snap begin to" onchange={(e) => snap('begin', e)}>
						<option value="">Snap to…</option>
						{#each snapChoices('begin') as c (c.i)}
							<optgroup label="“{c.label}”">
								<option value="{c.i}:start" disabled={!c.canStart}>start of “{c.label}” ({fmt(c.begin)} ms)</option>
								<option value="{c.i}:end" disabled={!c.canEnd}>end of “{c.label}” ({fmt(c.end)} ms)</option>
							</optgroup>
						{/each}
					</select>
				{/if}
			</label>
			{#if isInterval}
				<label>
					<span>End (ms)</span>
					<input bind:value={end} oninput={() => onEdit()} type="text" inputmode="decimal" autocomplete="off" class="end" readonly={!!view || subject?.endRoom === null} />
					{#if times?.relative.end}<small class="resolved" data-resolved="end">= {shown(times.endMs)}</small>{/if}
					{#if !view && snapChoices('end').length > 0}
						<select class="snap" data-snap="end" aria-label="Snap end to" onchange={(e) => snap('end', e)}>
							<option value="">Snap to…</option>
							{#each snapChoices('end') as c (c.i)}
								<optgroup label="“{c.label}”">
									<option value="{c.i}:start" disabled={!c.canStart}>start of “{c.label}” ({fmt(c.begin)} ms)</option>
									<option value="{c.i}:end" disabled={!c.canEnd}>end of “{c.label}” ({fmt(c.end)} ms)</option>
								</optgroup>
							{/each}
						</select>
					{/if}
				</label>
			{/if}
		</div>
		{#if duration !== null}<p class="duration" data-duration>Duration: {shown(duration)}</p>{/if}
		{#if view}<p class="note">View: to change the label or its times, close this and click Edit.</p>
		{:else if error}<p class="message" role="alert">{error}</p>{:else if why}<p class="message" role="status">{why}</p>{/if}
		{#if isInterval && !view}
			<p class="note">
				An edge moves in this lane only. Type +10 or -10 to set it 10 ms from the other edge.
			</p>
		{/if}
		<DialogActions>
			{#if view && view.start !== null}
				{@const at = view.start}
				<button type="button" class="boundary-start" title="The boundary this label begins at: play each side and across" onclick={() => onBoundary(at)}>Start boundary…</button>
			{/if}
			{#if view && view.end !== null}
				{@const at = view.end}
				<button type="button" class="boundary-end" title="The boundary this label ends at: play each side and across" onclick={() => onBoundary(at)}>End boundary…</button>
			{/if}
			{#if subject && subject.kind === 'interval' && subject.end !== null}
				{@const s = subject}
				<button bind:this={play} type="button" class="play" onclick={() => onPlay((s.begin / s.sampleRate) * 1000, ((s.end ?? s.begin) / s.sampleRate) * 1000)}>▶ Play</button>
			{/if}
			<button type="button" class="cancel" onclick={onClose}>{view ? 'Close' : 'Cancel'}</button>
			{#if !view}<button type="submit" class="primary ok" disabled={!!why}>OK</button>{/if}
		</DialogActions>
	</form>
</ModalDialog>

<style>
	h2 {
		margin: 0 0 0.75rem;
		font-size: 1rem;
		font-weight: 600;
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
	input {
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
	.duration {
		margin: 0 0 0.5rem;
		font-size: 0.85rem;
		font-family: var(--font-code);
	}
	.snap {
		align-self: flex-start;
		max-width: 100%;
		text-overflow: ellipsis;
		padding: 0.15rem 0.3rem;
		border: 1px solid var(--border);
		border-radius: 5px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
		font-size: 0.75rem;
		cursor: pointer;
	}
	input[readonly] {
		opacity: 0.6;
	}
	input:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
	}
	.message {
		margin: 0 0 0.5rem;
		font-size: 0.8rem;
		color: var(--danger);
	}
	.note {
		margin: 0 0 0.5rem;
		font-size: 0.78rem;
		color: var(--muted);
	}
	.resolved {
		font-family: var(--font-code);
		font-size: 0.78rem;
		color: var(--muted);
	}
	.note:empty {
		display: none;
	}
</style>

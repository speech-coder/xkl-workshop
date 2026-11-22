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
		onClose = () => {}
	}: {
		open?: boolean;
		subject?: Subject | null;
		/** Why OK waits (a save is under way), or null. */
		waiting?: string | null;
		/** What the page said when it refused. */
		error?: string | null;
		onEdit?: () => void;
		onSubmit?: (v: Values) => void;
		onClose?: () => void;
	} = $props();

	let label = $state('');
	let begin = $state('');
	let end = $state('');
	let field = $state<HTMLInputElement | null>(null);

	const fmt = (samples: number | null) => (samples === null || !subject ? '' : String(Math.round(((samples / subject.sampleRate) * 1000) * 100) / 100));

	async function opened() {
		label = subject?.label ?? '';
		begin = fmt(subject?.begin ?? null);
		end = fmt(subject?.end ?? null);
		await tick();
		field?.select();
	}

	let isInterval = $derived(subject?.kind === 'interval');
	// what is typed, as times: a sign makes a time an interval from the other edge ("+10" in End is 10 ms after the begin)
	let times = $derived(subject ? resolveTimes(subject, begin, end) : null);
	const shown = (x: number) => (Number.isFinite(x) ? `${Math.round(x * 100) / 100} ms` : '');
	let why = $derived(subject && times ? (waiting ?? times.problem ?? propertiesProblem(subject, { label, beginMs: times.beginMs, endMs: times.endMs })) : 'Nothing is selected.');
	let cuts = $derived(!!subject && ((subject.beginCuts ?? false) || (subject.endCuts ?? false)));
	let title = $derived(subject ? `${subject.kind === 'interval' ? 'Label' : 'Landmark'} in ${subject.lane}` : 'Properties');

	/** The parent's edge an edge can snap to: only for an interval that has a parent, an edge that can be typed in, and not where the edge is now (as typed). */
	function snapTo(edge: 'begin' | 'end'): number | null {
		const p = subject?.parent;
		if (!subject || subject.kind !== 'interval' || !p || (edge === 'begin' ? subject.beginRoom : subject.endRoom) === null) return null;
		const at = edge === 'begin' ? p.begin : p.end;
		const typed = edge === 'begin' ? times?.beginMs : times?.endMs;
		return typed !== undefined && Number.isFinite(typed) && Math.abs(typed - (at / subject.sampleRate) * 1000) < 0.005 ? null : at;
	}
	function snap(edge: 'begin' | 'end') {
		const at = snapTo(edge);
		if (at === null) return;
		if (edge === 'begin') begin = fmt(at);
		else end = fmt(at);
		onEdit();
	}

	function submit(event: Event) {
		event.preventDefault();
		if (why || !subject) return;
		if (times) onSubmit({ label: label.trim(), beginMs: times.beginMs, endMs: times.endMs });
	}
</script>

<ModalDialog {open} labelledBy="{uid}-title" {onClose} size="md" onOpen={opened}>
	<form onsubmit={submit} class="properties">
		<h2 id="{uid}-title">{title}</h2>
		<label>
			<span>Label</span>
			<input bind:this={field} bind:value={label} oninput={() => onEdit()} type="text" autocomplete="off" class="label" />
		</label>
		<div class="times">
			<label>
				<span>{isInterval ? 'Begin (ms)' : 'Time (ms)'}</span>
				<input bind:value={begin} oninput={() => onEdit()} type="text" inputmode="decimal" autocomplete="off" class="begin" readonly={isInterval && subject?.beginRoom === null} />
				{#if times?.relative.begin}<small class="resolved" data-resolved="begin">= {shown(times.beginMs)}</small>{/if}
				{#if snapTo('begin')}<button type="button" class="snap" data-snap="begin" onclick={() => snap('begin')}>Snap to start of “{subject?.parent?.label}”</button>{/if}
			</label>
			{#if isInterval}
				<label>
					<span>End (ms)</span>
					<input bind:value={end} oninput={() => onEdit()} type="text" inputmode="decimal" autocomplete="off" class="end" readonly={subject?.endRoom === null} />
					{#if times?.relative.end}<small class="resolved" data-resolved="end">= {shown(times.endMs)}</small>{/if}
					{#if snapTo('end')}<button type="button" class="snap" data-snap="end" onclick={() => snap('end')}>Snap to end of “{subject?.parent?.label}”</button>{/if}
				</label>
			{/if}
		</div>
		{#if error}<p class="message" role="alert">{error}</p>{:else if why}<p class="message" role="status">{why}</p>{/if}
		{#if isInterval}
			<p class="note">
				Moving an edge moves it in this lane only. Type +10 or -10 to put an edge 10 ms from the other one.
				{#if cuts}<br />An edge at the edge of the lane cuts the interval there: what is left over is a new interval with no label.{/if}
			</p>
		{/if}
		<DialogActions>
			<button type="button" class="cancel" onclick={onClose}>Cancel</button>
			<button type="submit" class="primary ok" disabled={!!why}>OK</button>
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
	.snap {
		align-self: flex-start;
		padding: 0.15rem 0.4rem;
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

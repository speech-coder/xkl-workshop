<script lang="ts">
	import { tick } from 'svelte';
	import ModalDialog from './ModalDialog.svelte';
	import DialogActions from './DialogActions.svelte';
	import { propertiesProblem, type Subject, type Values } from '../tiers/properties';

	/**
	 * "Properties" of an interval or a landmark (design 18, the Adjust tool): its label and its time or times. It changes nothing itself:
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
	const num = (s: string) => (s.trim() === '' ? NaN : Number(s));

	async function opened() {
		label = subject?.label ?? '';
		begin = fmt(subject?.begin ?? null);
		end = fmt(subject?.end ?? null);
		await tick();
		field?.select();
	}

	let isInterval = $derived(subject?.kind === 'interval');
	let why = $derived(subject ? (waiting ?? propertiesProblem(subject, { label, beginMs: num(begin), endMs: isInterval ? num(end) : 0 })) : 'Nothing is selected.');
	let title = $derived(subject ? `${subject.kind === 'interval' ? 'Label' : 'Landmark'} in ${subject.lane}` : 'Properties');

	function submit(event: Event) {
		event.preventDefault();
		if (why || !subject) return;
		onSubmit({ label: label.trim(), beginMs: num(begin), endMs: isInterval ? num(end) : 0 });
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
			</label>
			{#if isInterval}
				<label>
					<span>End (ms)</span>
					<input bind:value={end} oninput={() => onEdit()} type="text" inputmode="decimal" autocomplete="off" class="end" readonly={subject?.endRoom === null} />
				</label>
			{/if}
		</div>
		{#if error}<p class="message" role="alert">{error}</p>{:else if why}<p class="message" role="status">{why}</p>{/if}
		<p class="note">{isInterval ? 'Moving an edge moves it in this lane only.' : ''}</p>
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
	.note:empty {
		display: none;
	}
</style>

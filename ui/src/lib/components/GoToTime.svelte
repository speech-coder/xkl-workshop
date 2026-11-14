<script lang="ts">
	import { tick } from 'svelte';
	import { formatSeconds, parseTimeMs } from '../time/parse';
	import ModalDialog from './ModalDialog.svelte';
	import DialogActions from './DialogActions.svelte';

	/**
	 * "Go to time": a dialog of the page's own.
	 *
	 * It replaces `window.prompt`, whose dialog is titled by the browser engine and, in the
	 * desktop window, read "JavaScript - wails://localhost/" with no way for the page to say
	 * anything else. A native `<dialog>` takes the title the page gives it, the focus, and
	 * Escape, and looks the same in the browser and in the desktop window.
	 */
	// Unique to this instance: with several views on the page, a fixed id would be on the page twice.
	const uid = $props.id();
	let {
		open = false,
		durationMs = null,
		onGo = (_ms: number) => {},
		onClose = () => {}
	}: {
		open?: boolean;
		/** How long the recording is, in milliseconds: shown, and the end of what can be asked for. */
		durationMs?: number | null;
		/** The time the reader asked for, in milliseconds. The caller closes the dialog. */
		onGo?: (ms: number) => void;
		onClose?: () => void;
	} = $props();

	// Up to the length as the dialog shows it, to the millisecond: "2.925 s" can be asked for when the
	// recording is 2924.8 ms long.
	let lastMs = $derived(durationMs === null ? null : Math.round(durationMs));

	let field = $state<HTMLInputElement | null>(null);
	let value = $state('');
	let message = $state<string | null>(null);

	async function opened() {
		value = '';
		message = null;
		await tick();
		field?.focus();
	}

	function submit(event: Event) {
		event.preventDefault();
		const typed = value.trim();
		const ms = parseTimeMs(value);
		if (ms === null) {
			message = `"${typed}" is not a time. Type 10.500 or 10.500 s for seconds, or 10500 ms for milliseconds.`;
		} else if (ms < 0) {
			message = `Times start at 0, not ${formatSeconds(ms)}.`;
		} else if (lastMs !== null && ms > lastMs) {
			message = `"${typed}" is past the end: the recording is ${formatSeconds(lastMs)} long.`;
		} else {
			onGo(ms);
			return;
		}
		field?.select();
	}
</script>

<ModalDialog {open} labelledBy="{uid}-title" {onClose} size="sm" onOpen={opened}>
	<form onsubmit={submit}>
		<h2 id="{uid}-title">Go to time</h2>
		{#if durationMs !== null}
			<p class="length">The recording is <strong>{formatSeconds(durationMs)}</strong> long.</p>
		{/if}
		<label>
			<span>Time in seconds, up to three decimals (10.500 is 10 s 500 ms). A unit is accepted: 10.500 s, 10500 ms.</span>
			<input
				bind:this={field}
				bind:value
				type="text"
				inputmode="decimal"
				autocomplete="off"
				placeholder="e.g. 10.500, 10.5 s or 10500 ms"
				aria-invalid={message ? 'true' : undefined}
				aria-describedby={message ? `${uid}-message` : undefined}
			/>
		</label>
		{#if message}<p id="{uid}-message" class="message" role="alert">{message}</p>{/if}
		<DialogActions>
			<button type="button" class="cancel" onclick={onClose}>Cancel</button>
			<button type="submit" class="primary go">Go</button>
		</DialogActions>
	</form>
</ModalDialog>

<style>
	h2 {
		margin: 0 0 0.75rem;
		font-size: 1rem;
		font-weight: 600;
	}
	.length {
		margin: 0 0 0.75rem;
		font-size: 0.85rem;
		color: var(--muted);
	}
	.length strong {
		color: var(--text);
		font-weight: 600;
		font-variant-numeric: tabular-nums;
	}
	label {
		display: flex;
		flex-direction: column;
		gap: 0.3rem;
		font-size: 0.85rem;
		color: var(--muted);
	}
	input {
		padding: 0.4rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: 5px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
		font-family: var(--font-code);
	}
	input:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
	}
	.message {
		margin: 0.5rem 0 0;
		font-size: 0.8rem;
		color: var(--danger);
	}
</style>

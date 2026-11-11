<script lang="ts">
	import { untrack } from 'svelte';
	import { placePopup, type PopupAnchor } from '../tiers/popupplace';

	/**
	 * The label of what Insert has just made: a landmark at the cursor, or the interval that starts at a new boundary.
	 *
	 * A popup over the page, not a field over the lane: it sits above the lane being edited with an arrow down to the cursor, so
	 * the lane stays in view with the cursor (drawn heavier by the lane while this is open) and what was just inserted. When there
	 * is no room above the lane it opens below it. It says what is being named and where, and has one field, "Label".
	 *
	 * It decides nothing: Enter keeps what was typed (or, when nothing was changed, leaves the label as it was), Escape drops what
	 * was inserted, and leaving the popup keeps a good label and leaves a bad or empty one as it was, as the field over a lane does.
	 * With a `time` it also has a Time field, the place of the item's start in ms: a landmark's own place, or an interval's start
	 * boundary. What it may be is the page's to say (`timeProblemOf`: it stops at its neighbours, as dragging does), and with other
	 * lanes' boundaries at the same instant (`linked`) a tick says whether they go with it.
	 * Where it is comes from the page, measured: the cursor's x and the lane's top and bottom, in window coordinates.
	 */
	// Unique to this instance: with several views on the page, a fixed id would be on the page twice.
	const uid = $props.id();
	let {
		title,
		at,
		what,
		text,
		fresh = true,
		anchor,
		time = null,
		linked = 0,
		target = null,
		timeProblemOf = (_ms: number, _alone: boolean, _target: unknown): string | null => null,
		problemOf = (_text: string, _target: unknown): string | null => null,
		onCommit = (_text: string, _move: { ms: number; alone: boolean } | null, _target: unknown) => {},
		onCancel = (_target: unknown) => {},
		onKeep = (_target: unknown) => {}
	}: {
		/** What was inserted and where: "New landmark in LM". */
		title: string;
		/** When: "1250 ms". */
		at: string;
		/** What the field is the label of: "the landmark", "the interval that starts here". */
		what: string;
		/** The label it has now ("?" for a new landmark, nothing for a new interval). */
		text: string;
		/** What was just inserted (Escape drops it), or a label that was already there (Escape leaves it as it was). */
		fresh?: boolean;
		/** Where it points, and the top and bottom of the lane being edited. */
		anchor: PopupAnchor;
		/** The place of the item's start: its text in ms, and why it cannot be changed (the start of the recording), or null. */
		time?: { text: string; locked: string | null } | null;
		/** How many boundaries of other lanes are at the same instant and go with it. */
		linked?: number;
		/** What it is the label of, as the page says: handed back to every callback, as it was when the popup opened. */
		target?: unknown;
		/** What is wrong with a place (ms), moved alone or with the linked ones, or null. */
		timeProblemOf?: (ms: number, alone: boolean, target: unknown) => string | null;
		/** What is wrong with a label, or null. */
		problemOf?: (text: string, target: unknown) => string | null;
		/** The label, and where the start is to go (null: it stays). */
		onCommit?: (text: string, move: { ms: number; alone: boolean } | null, target: unknown) => void;
		onCancel?: (target: unknown) => void;
		onKeep?: (target: unknown) => void;
	} = $props();

	// the label it opens with; a new insertion is a new popup (the page keys it), so this is read once
	// what this popup is for, fixed when it opens: the page's own state may have moved on by the time a blur ends it (a click on another
	// lane clears the item being named), and what was typed must still go where it was typed
	const mounted = untrack(() => target);
	const text0 = untrack(() => text);
	const time0 = untrack(() => time);
	const linked0 = untrack(() => linked);
	let draft = $state(untrack(() => text));
	let timeDraft = $state(untrack(() => time?.text ?? ''));
	let withLinked = $state(true);
	let root = $state<HTMLElement | null>(null);
	let problem = $state<string | null>(null);
	let finished = false;
	let field = $state<HTMLInputElement | null>(null);
	let w = $state(0);
	let h = $state(0);

	// Where it goes (tiers/popupplace.ts): above the lane, centred on the cursor; below it when there is no room above.
	let place = $derived(placePopup(anchor, { width: w, height: h }, { width: typeof window === 'undefined' ? 1024 : window.innerWidth, height: typeof window === 'undefined' ? undefined : window.innerHeight }));

	// The keyboard goes into the field, with the label selected, once it is there to be typed in.
	let focused = false;
	$effect(() => {
		if (focused || !field) return;
		focused = true;
		field.focus();
		field.select();
	});

	function finish(commit: boolean) {
		if (finished) return;
		if (!commit) {
			finished = true;
			onCancel(mounted);
			return;
		}
		const typed = draft.trim();
		const labelChanged = typed !== text0;
		let move: { ms: number; alone: boolean } | null = null;
		if (time0 && !time0.locked && timeDraft.trim() !== time0.text) {
			const ms = Number(timeDraft.trim().replace(',', '.'));
			if (timeDraft.trim() === '' || !Number.isFinite(ms)) {
				problem = 'The time is not a number (in ms)';
				return;
			}
			const alone = linked0 > 0 && !withLinked;
			const why = timeProblemOf(ms, alone, mounted);
			if (why) {
				problem = why;
				return;
			}
			move = { ms, alone };
		}
		if (!labelChanged && !move) {
			finished = true;
			onKeep(mounted);
			return;
		}
		if (labelChanged) {
			const why = problemOf(typed, mounted);
			if (why) {
				problem = why;
				return;
			}
		}
		finished = true;
		onCommit(typed, move, mounted);
	}

	function key(event: KeyboardEvent) {
		if (event.key === 'Enter') {
			event.preventDefault();
			finish(true);
		} else if (event.key === 'Escape') {
			event.preventDefault();
			event.stopPropagation();
			finish(false);
		}
	}

	// Moving between the popup's own fields is not leaving it, and nor is a press on its caption or its frame (the popup takes the focus
	// then: it has a tabindex). Leaving it keeps what is good, and leaves what is not as it was: a good label with a bad place, or a good
	// place with an empty label, keeps the one that is good. Nothing typed is not a label to keep (making a stretch unlabeled takes
	// Enter, never just clicking away).
	function leave(event: FocusEvent) {
		if (root && event.relatedTarget instanceof Node && root.contains(event.relatedTarget)) return;
		if (finished) return;
		const typed = draft.trim();
		const label = typed !== '' && !problemOf(typed, mounted) ? typed : text0;
		let move: { ms: number; alone: boolean } | null = null;
		if (time0 && !time0.locked && timeDraft.trim() !== time0.text) {
			const ms = Number(timeDraft.trim().replace(',', '.'));
			const alone = linked0 > 0 && !withLinked;
			if (timeDraft.trim() !== '' && Number.isFinite(ms) && !timeProblemOf(ms, alone, mounted)) move = { ms, alone };
		}
		finished = true;
		if (label === text0 && !move) onKeep(mounted);
		else onCommit(label, move, mounted);
	}
</script>

<div
	class="popup"
	class:below={!place.above}
	role="dialog"
	tabindex="-1"
	aria-label={title}
	style="left: {place.left}px; top: {place.top}px; opacity: {w > 0 && h > 0 ? 1 : 0}"
	bind:offsetWidth={w}
	bind:offsetHeight={h}
	bind:this={root}
	onfocusout={leave}
>
	<span class="arrow" style="left: {place.arrow}px" aria-hidden="true"></span>
	<div class="head"><strong>{title}</strong> <span class="at">{at}</span></div>
	<label class="row">
		<span class="name">Label</span>
		<input
			bind:this={field}
			bind:value={draft}
			type="text"
			class="label-field"
			autocomplete="off"
			spellcheck="false"
			aria-label="Label of {what}"
			aria-invalid={problem ? 'true' : undefined}
			aria-describedby={problem ? `${uid}-problem` : undefined}
			oninput={() => (problem = null)}
			onkeydown={key}
		/>
	</label>
	{#if time}
		<label class="row">
			<span class="name">Time</span>
			<input
				type="text"
				class="time-field"
				inputmode="decimal"
				autocomplete="off"
				spellcheck="false"
				bind:value={timeDraft}
				disabled={!!time.locked}
				title={time.locked ?? 'Where it starts, in ms'}
				aria-label="Start of {what}, in ms"
				oninput={() => (problem = null)}
				onkeydown={key}
			/>
			<span class="unit">ms</span>
		</label>
		{#if linked > 0 && !time.locked}
			<label class="check"><input type="checkbox" bind:checked={withLinked} onkeydown={key} /> with the {linked} {linked === 1 ? 'boundary' : 'boundaries'} at the same instant in other lanes</label>
		{/if}
	{/if}
	{#if problem}<div id="{uid}-problem" class="problem" role="alert">{problem}</div>{:else}<div class="hint"><kbd>Enter</kbd> keeps it · <kbd>Esc</kbd> {fresh ? 'drops what was inserted' : 'leaves it as it was'}</div>{/if}
</div>

<style>
	.popup:focus {
		outline: none;
	}
	.popup {
		position: fixed;
		z-index: 1000;
		box-sizing: border-box;
		width: 19rem;
		max-width: calc(100vw - 16px);
		padding: 0.5rem 0.65rem 0.55rem;
		border: 2px solid var(--edited);
		border-radius: 8px;
		background: var(--surface);
		color: var(--text);
		box-shadow: 0 6px 22px rgb(0 0 0 / 0.28);
		font-size: 0.85rem;
	}
	/* the arrow: a square turned, with the popup's own edge, pointing at the cursor in the lane */
	.arrow {
		position: absolute;
		bottom: -7px;
		width: 10px;
		height: 10px;
		margin-left: -6px;
		border-right: 2px solid var(--edited);
		border-bottom: 2px solid var(--edited);
		background: var(--surface);
		transform: rotate(45deg);
	}
	.below .arrow {
		top: -7px;
		bottom: auto;
		border: 0;
		border-left: 2px solid var(--edited);
		border-top: 2px solid var(--edited);
	}
	.head {
		display: flex;
		justify-content: space-between;
		gap: 0.5rem;
		margin-bottom: 0.35rem;
	}
	.head strong {
		color: var(--edited);
	}
	.at {
		color: var(--muted);
		font-variant-numeric: tabular-nums;
	}
	.row {
		display: flex;
		align-items: center;
		gap: 0.5rem;
	}
	.name {
		flex: none;
		color: var(--muted);
		font-size: 0.75rem;
		letter-spacing: 0.05em;
		text-transform: uppercase;
	}
	.label-field {
		flex: 1;
		min-width: 0;
		box-sizing: border-box;
		padding: 0.3rem 0.5rem;
		border: 2px solid var(--accent);
		border-radius: 4px;
		background: var(--surface);
		color: var(--text);
		font-family: var(--font-annotation);
		font-size: 0.95rem;
	}
	.label-field:focus-visible {
		outline: none;
	}
	.label-field[aria-invalid='true'] {
		border-color: var(--danger);
	}
	.time-field {
		width: 7rem;
		box-sizing: border-box;
		padding: 0.25rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: 4px;
		background: var(--surface);
		color: var(--text);
		font-variant-numeric: tabular-nums;
		font-size: 0.9rem;
	}
	.time-field:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
	}
	.time-field:disabled {
		color: var(--faint);
	}
	.unit,
	.check {
		color: var(--muted);
		font-size: 0.75rem;
	}
	.row + .row,
	.check {
		margin-top: 0.3rem;
	}
	.check {
		display: flex;
		align-items: center;
		gap: 0.4rem;
	}
	.hint,
	.problem {
		margin-top: 0.3rem;
		font-size: 0.75rem;
	}
	.hint {
		color: var(--muted);
	}
	.problem {
		color: var(--danger);
	}
	kbd {
		padding: 0 0.25rem;
		border: 1px solid var(--border);
		border-radius: 3px;
		background: var(--surface-sunken);
		font: inherit;
		font-family: var(--font-code);
		font-size: 0.7rem;
	}
</style>

<script lang="ts">
	import { onDestroy, untrack } from 'svelte';
	import { placePopup, type PopupAnchor } from '../tiers/popupplace';
	import { carriesAudioHint } from '../audio/hint';
	import DialogActions from './DialogActions.svelte';
	import SoundReset from './SoundReset.svelte';

	type Side = 'left' | 'right' | 'across';

	/**
	 * The label of what Insert has just made: a landmark at the cursor, or the interval that starts at a new boundary.
	 *
	 * A popup over the page, not a field over the lane: it sits above the lane being edited with an arrow down to the cursor, so
	 * the lane stays in view with the cursor (drawn heavier by the lane while this is open) and what was just inserted. When there
	 * is no room above the lane it opens below it. It says what is being named and where, and has one field, "Label".
	 *
	 * It decides nothing: Enter keeps what was typed (or, when nothing was changed, leaves the label as it was), Escape drops what
	 * was inserted, and leaving the popup keeps a good label and leaves a bad or empty one as it was, as the field over a lane does.
	 * It names, and nothing else: the place, the other edge and the snaps are the Properties dialog's, which "More…" opens.
	 * Where it is comes from the page, measured: the cursor's x and the lane's top and bottom, in window coordinates.
	 *
	 * With `left` it names both sides of a new boundary (design 22): two cards laid out as the intervals are in the lane, the one that
	 * ends here on the left and the one that starts here on the right, with the boundary and its time between them. One card has the
	 * focus at a time (Tab, Shift+Tab or a click moves it); the focus starts on the first empty one, left first. Enter keeps both, as
	 * the page's one step with the insertion; leaving the popup keeps each side that is good. It has no More…: it plays and moves the
 * boundary itself, and Properties is a double or right click away once the boundary is kept (W149).
	 *
	 * Each card plays its own side, and Play across plays both (W147): the page plays them (`onPlay`) and says which is playing
	 * (`playing`, which turns that button into Stop) and what went wrong (`sound`). Alt+P plays the focused side, Alt+A both: the
	 * fields keep every plain key for typing. Whatever plays stops when the popup goes (`onStop`).
	 *
	 * The boundary itself moves from the popup (design 22 step 3): ‹ and › on the spine, or Alt+, and Alt+., move it 1 ms (10 with Shift)
	 * through `onMove`; `boundary` says which way it still can go (a way it cannot is a button dimmed, as a drag stops there: dimmed, not disabled, so that a press on it still leaves the focus in the field).
	 */
	// `readOnly` (W150, a boundary opened in View): the two labels are shown, not typed, and the popup only plays; Close, Escape or
	// leaving it closes it, and nothing is changed.
	// Unique to this instance: with several views on the page, a fixed id would be on the page twice.
	const uid = $props.id();
	let {
		title,
		at,
		what,
		text,
		fresh = true,
		anchor,
		target = null,
		problemOf = (_text: string, _target: unknown): string | null => null,
		left = null,
		span = '',
		playing = null,
		sound = null,
		onPlay = (_which: Side) => {},
		onStop = () => {},
		onSoundReset = (_text: string, _ok: boolean) => {},
		boundary = null,
		onSide = (_side: 'left' | 'right' | null) => {},
		readOnly = false,
		onMove = (_ms: number) => {},
		onCommit = (_text: string, _target: unknown, _left?: string) => {},
		onMore = (_text: string, _target: unknown) => {},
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
		/** What it is the label of, as the page says: handed back to every callback, as it was when the popup opened. */
		target?: unknown;
		/** What is wrong with a label, or null (both sides' labels, when there are two). */
		problemOf?: (text: string, target: unknown) => string | null;
		/** The interval that ends at the new boundary, for a second card on the left: its label now, and where it runs ("0–312 ms · 312 ms"). */
		left?: { text: string; span: string } | null;
		/** Where the interval being named runs, written on its card when there are two. */
		span?: string;
		/** What is playing: a side, both (across), or nothing. */
		playing?: Side | null;
		/** What the page has to say about the sound: a failure (with the shell's hint, under WSLg), or a note. */
		sound?: { text: string; failed: boolean } | null;
		/** A Play (or, on the one playing, Stop) was pressed. */
		onPlay?: (which: Side) => void;
		/** The popup is gone: what it played must stop. */
		onStop?: () => void;
		/** What Reset sound said, and whether it went well. */
		onSoundReset?: (text: string, ok: boolean) => void;
		/** Whether the boundary can still go earlier and later, when it can be moved from here (null: it cannot). */
		boundary?: { earlier: boolean; later: boolean } | null;
		/** Only plays: the labels are shown, not fields (View, W150). With two cards only. */
		readOnly?: boolean;
		/** Which side is being named (the card with the focus), for the page to light it; null with one card. */
		onSide?: (side: 'left' | 'right' | null) => void;
		/** Move the boundary by this many ms (negative: earlier). */
		onMove?: (ms: number) => void;
		/** The label, and the left card's when there is one and it was changed (undefined: leave it as it is). */
		onCommit?: (text: string, target: unknown, left?: string) => void;
		/** The label, kept, and the Properties dialog is wanted for the rest (one card only). */
		onMore?: (text: string, target: unknown) => void;
		onCancel?: (target: unknown) => void;
		onKeep?: (target: unknown) => void;
	} = $props();

	// the label it opens with; a new insertion is a new popup (the page keys it), so this is read once
	// what this popup is for, fixed when it opens: the page's own state may have moved on by the time a blur ends it (a click on another
	// lane clears the item being named), and what was typed must still go where it was typed
	const mounted = untrack(() => target);
	const text0 = untrack(() => text);
	// compared trimmed, as what is typed is (and as the left card's is): a label read with a space at an end is not changed by being left alone
	const text0t = text0.trim();
	let draft = $state(untrack(() => text));
	let root = $state<HTMLElement | null>(null);
	let problem = $state<string | null>(null);
	let finished = false;
	let field = $state<HTMLInputElement | null>(null);
	// the second card's, when the popup names both sides of a boundary; fixed when it opens, as the rest is
	const twoSided = untrack(() => left !== null);
	const viewOnly = untrack(() => readOnly && left !== null);
	// compared trimmed, as what is typed is: a label read from a file with a space at an end is not changed by being left alone
	const left0 = untrack(() => (left?.text ?? '').trim());
	let leftDraft = $state(untrack(() => left?.text ?? ''));
	let leftProblem = $state<string | null>(null);
	let leftField = $state<HTMLInputElement | null>(null);
	// the card that has the focus: the side being named
	let side = $state<'left' | 'right'>(untrack(() => (left !== null && left.text.trim() === '' ? 'left' : 'right')));
	let w = $state(0);
	let h = $state(0);

	// Where it goes (tiers/popupplace.ts): above the lane, centred on the cursor; below it when there is no room above.
	let place = $derived(placePopup(anchor, { width: w, height: h }, { width: typeof window === 'undefined' ? 1024 : window.innerWidth, height: typeof window === 'undefined' ? undefined : window.innerHeight }));

	// The keyboard goes into the field, with the label selected, once it is there to be typed in.
	let focused = false;
	// With two cards, the first empty one, left first: the first boundary of an empty lane names the silence, then the word.
	$effect(() => {
		if (viewOnly) {
			// nothing to type: the popup itself has the keyboard, for Alt+P, Alt+A and Escape
			if (focused || !root) return;
			focused = true;
			root.focus();
			return;
		}
		const first = untrack(() => side) === 'left' ? leftField : field;
		if (focused || !first) return;
		focused = true;
		first.focus();
		first.select();
	});

	$effect(() => {
		const now = twoSided ? side : null;
		untrack(() => onSide(now));
	});

	const fieldOf = (which: 'left' | 'right') => (which === 'left' ? leftField : field);

	function finish(commit: boolean, more = false) {
		if (finished) return;
		if (viewOnly) {
			finished = true;
			onKeep(mounted);
			return;
		}
		if (!commit) {
			finished = true;
			onCancel(mounted);
			return;
		}
		const typed = draft.trim();
		const labelChanged = typed !== text0t;
		if (labelChanged) {
			const why = problemOf(typed, mounted);
			if (why) {
				problem = why;
				if (twoSided) fieldOf('right')?.focus();
				return;
			}
		}
		const leftTyped = leftDraft.trim();
		const leftChanged = twoSided && leftTyped !== left0;
		if (leftChanged) {
			const why = problemOf(leftTyped, mounted);
			if (why) {
				leftProblem = why;
				fieldOf('left')?.focus();
				return;
			}
		}
		finished = true;
		const leftOut = leftChanged ? leftTyped : undefined;
		if (more) onMore(labelChanged ? typed : text0, mounted);
		else if (!labelChanged && !leftChanged) onKeep(mounted);
		else onCommit(labelChanged ? typed : text0, mounted, leftOut);
	}

	// A press on a button must not take the focus from the field (some browsers focus a button on a press, some do not): leaving the
	// popup keeps what was typed, and a press on Cancel or the close mark is not that.
	function holdFocus(event: Event) {
		event.preventDefault();
	}

	// Escape means Cancel wherever the focus is in the popup (on a button too); Enter is the fields' (on a button it presses the button).
	function escape(event: KeyboardEvent) {
		// with nothing to type in (View), the popup's own keys are taken here: Alt+P the chosen side, Alt+A both, Enter closes
		if (viewOnly && !event.defaultPrevented) {
			if (event.altKey && !event.ctrlKey && !event.metaKey && !event.shiftKey && (event.code === 'KeyP' || event.code === 'KeyA')) {
				event.preventDefault();
				event.stopPropagation();
				onPlay(event.code === 'KeyA' ? 'across' : side);
				return;
			}
			if (event.key === 'Enter' && !(event.target instanceof HTMLButtonElement)) {
				event.preventDefault();
				finish(true);
				return;
			}
		}
		if (event.key !== 'Escape' || event.defaultPrevented) return;
		event.preventDefault();
		event.stopPropagation();
		finish(false);
	}

	onDestroy(() => onStop());

	// A move asked for that cannot be made is not made: the page would refuse it too, but the button says so first.
	function move(later: boolean, ten: boolean) {
		if (!boundary || !(later ? boundary.later : boundary.earlier)) return;
		onMove((ten ? 10 : 1) * (later ? 1 : -1));
	}

	function key(event: KeyboardEvent) {
		// Alt+, and Alt+. move the boundary (with Shift, 10 ms): by the key, as for Alt+P, since Shift and Alt change the character
		if (twoSided && event.altKey && !event.ctrlKey && !event.metaKey && (event.code === 'Comma' || event.code === 'Period')) {
			event.preventDefault();
			event.stopPropagation();
			move(event.code === 'Period', event.shiftKey);
			return;
		}
		// Alt+P plays the side being named, Alt+A both: by the key, not the character (Alt+P types π on a Mac)
		if (twoSided && event.altKey && !event.ctrlKey && !event.metaKey && !event.shiftKey && (event.code === 'KeyP' || event.code === 'KeyA')) {
			event.preventDefault();
			event.stopPropagation();
			onPlay(event.code === 'KeyA' ? 'across' : event.currentTarget === leftField ? 'left' : 'right');
			return;
		}
		// Tab goes to the other side's field, and back with Shift+Tab; past it, the buttons, as anywhere
		if (twoSided && event.key === 'Tab' && !event.altKey && !event.ctrlKey && !event.metaKey) {
			const from = event.currentTarget === leftField ? 'left' : 'right';
			if ((from === 'left') !== event.shiftKey) {
				event.preventDefault();
				const to = fieldOf(from === 'left' ? 'right' : 'left');
				to?.focus();
				to?.select();
			}
			return;
		}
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
		if (viewOnly) {
			finished = true;
			onKeep(mounted);
			return;
		}
		const typed = draft.trim();
		const label = typed !== '' && !problemOf(typed, mounted) ? typed : text0;
		const leftTyped = leftDraft.trim();
		const leftLabel = twoSided && leftTyped !== '' && !problemOf(leftTyped, mounted) ? leftTyped : left0;
		finished = true;
		if (label.trim() === text0t && leftLabel === left0) onKeep(mounted);
		else onCommit(label, mounted, leftLabel === left0 ? undefined : leftLabel);
	}

	// A press on a card, away from its field and buttons, gives that side the focus (and does not take it from the popup).
	function pick(which: 'left' | 'right', event: PointerEvent | MouseEvent) {
		if (event.target instanceof Element && event.target.closest('input, button')) return;
		event.preventDefault();
		if (viewOnly) {
			side = which;
			root?.focus();
			return;
		}
		fieldOf(which)?.focus();
	}
</script>

{#snippet playButton(which: Side, what: string)}
	<button
		type="button"
		class="play play-{which}"
		aria-pressed={playing === which}
		title="{playing === which ? 'Stop' : 'Play'} {what} ({which === 'across' ? 'Alt+A' : 'Alt+P with this side focused'})"
		onpointerdown={holdFocus}
		onmousedown={holdFocus}
		onclick={() => onPlay(which)}
		><span class="glyph" aria-hidden="true">{playing === which ? '■' : '▶'}</span>{playing === which ? 'Stop' : which === 'across' ? 'Play across' : 'Play'}</button
	>
{/snippet}

<div
	class="popup label-popup"
	class:two={twoSided}
	class:view-only={viewOnly}
	class:below={!place.above}
	role="dialog"
	tabindex="-1"
	aria-label={title}
	style="left: {place.left}px; top: {place.top}px; opacity: {w > 0 && h > 0 ? 1 : 0}"
	bind:offsetWidth={w}
	bind:offsetHeight={h}
	bind:this={root}
	onfocusout={leave}
	onkeydown={escape}
>
	<span class="arrow" style="left: {place.arrow}px" aria-hidden="true"></span>
	<div class="head">
		<strong>{title}</strong>
		{#if !twoSided}<span class="at">{at}</span>{/if}
		<button type="button" class="x" title={viewOnly ? 'Close (Esc)' : fresh ? 'Close (Esc): discard the insert' : 'Close (Esc): keep it unchanged'} aria-label="Close" tabindex="-1" onpointerdown={holdFocus} onmousedown={holdFocus} onclick={() => finish(false)}>✕</button>
	</div>
	{#if twoSided}
		<div class="sides">
			<!-- svelte-ignore a11y_no_noninteractive_element_interactions (a press on the card is a shortcut for its field, which takes the keyboard) -->
			<div class="card left-card" role="group" aria-label="Ends here" class:focus={side === 'left'} onfocusin={() => (side = 'left')} onpointerdown={(e) => pick('left', e)} onmousedown={(e) => pick('left', e)}>
				{#if viewOnly}
					<span class="side-name">◂ Ends here</span>
					<span class="side-text left-text" class:none={!left?.text.trim()}>{left?.text.trim() || 'no label'}</span>
				{:else}
				<label class="side-name" for="{uid}-left">◂ Ends here</label>
				<input
					id="{uid}-left"
					bind:this={leftField}
					bind:value={leftDraft}
					type="text"
					class="left-field"
					autocomplete="off"
					spellcheck="false"
					aria-label="Label of the interval that ends here"
					aria-invalid={leftProblem ? 'true' : undefined}
					aria-describedby={leftProblem ? `${uid}-left-problem` : undefined}
					oninput={() => (leftProblem = null)}
					onkeydown={key}
				/>
				{/if}
				<div class="play-row">
					{@render playButton('left', 'the interval that ends here')}
					<span class="span">{left?.span}</span>
				</div>
				{#if leftProblem}<div id="{uid}-left-problem" class="problem" role="alert">{leftProblem}</div>{/if}
			</div>
			<div class="spine">
				<span class="time">{at}</span>
				{#if boundary}
					<div class="nudge" role="group" aria-label="Move the boundary">
						<button type="button" class="earlier" title="Earlier by 1 ms (Alt+,; with Shift, 10 ms)" aria-label="Move the boundary earlier" aria-disabled={!boundary.earlier} onpointerdown={holdFocus} onmousedown={holdFocus} onclick={(e) => move(false, e.shiftKey)}>‹</button><button
							type="button"
							class="later"
							title="Later by 1 ms (Alt+.; with Shift, 10 ms)"
							aria-label="Move the boundary later"
							aria-disabled={!boundary.later}
							onpointerdown={holdFocus}
							onmousedown={holdFocus}
							onclick={(e) => move(true, e.shiftKey)}>›</button
						>
					</div>
				{/if}
			</div>
			<!-- svelte-ignore a11y_no_noninteractive_element_interactions (as for the left card) -->
			<div class="card right-card" role="group" aria-label="Starts here" class:focus={side === 'right'} onfocusin={() => (side = 'right')} onpointerdown={(e) => pick('right', e)} onmousedown={(e) => pick('right', e)}>
				{#if viewOnly}
					<span class="side-name">Starts here ▸</span>
					<span class="side-text right-text" class:none={!text.trim()}>{text.trim() || 'no label'}</span>
				{:else}
				<label class="side-name" for="{uid}-right">Starts here ▸</label>
				<input
					id="{uid}-right"
					bind:this={field}
					bind:value={draft}
					type="text"
					class="label-field right-field"
					autocomplete="off"
					spellcheck="false"
					aria-label="Label of {what}"
					aria-invalid={problem ? 'true' : undefined}
					aria-describedby={problem ? `${uid}-problem` : undefined}
					oninput={() => (problem = null)}
					onkeydown={key}
				/>
				{/if}
				<div class="play-row">
					<span class="span">{span}</span>
					{@render playButton('right', 'the interval that starts here')}
				</div>
				{#if problem}<div id="{uid}-problem" class="problem" role="alert">{problem}</div>{/if}
			</div>
		</div>
		{#if sound}
			<div class="sound" class:problem={sound.failed} role={sound.failed ? 'alert' : 'status'}>
				{sound.text}
				{#if sound.failed && carriesAudioHint(sound.text)}<SoundReset onReset={onSoundReset} />{/if}
			</div>
		{/if}
		{#if viewOnly}
		<div class="hint">
			Click a card to choose its side · <kbd>Alt</kbd>+<kbd>P</kbd> play it · <kbd>Alt</kbd>+<kbd>A</kbd> play across · <kbd>Esc</kbd> closes · in Edit, the
			labels and the place can be changed
		</div>
		{:else}
		<div class="hint">
			<kbd>Tab</kbd> other side · <kbd>Alt</kbd>+<kbd>P</kbd> play this side · <kbd>Alt</kbd>+<kbd>A</kbd> play across ·{#if boundary}
				<kbd>Alt</kbd>+<kbd>,</kbd> <kbd>Alt</kbd>+<kbd>.</kbd> move 1 ms (<kbd>Shift</kbd> 10) ·{/if}
			<kbd>Enter</kbd> keeps both · <kbd>Esc</kbd>
			{fresh ? 'drops the boundary' : 'leaves them as they were'}
		</div>
		{/if}
	{:else}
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
		{#if problem}<div id="{uid}-problem" class="problem" role="alert">{problem}</div>{:else}<div class="hint"><kbd>Enter</kbd> keeps it · <kbd>Esc</kbd> {fresh ? 'drops what was inserted' : 'leaves it as it was'}</div>{/if}
	{/if}
	<DialogActions>
		{#if twoSided}{@render playButton('across', 'both intervals, from the start of the left one to the end of the right one')}{/if}
		<!-- not with two cards: the popup plays and moves the boundary itself, and Properties is a double or right click away once it is kept (W149) -->
		{#if !twoSided}<button type="button" class="more" title="Open Properties: edit times, snap to a parent" onpointerdown={holdFocus} onmousedown={holdFocus} onclick={() => finish(true, true)}>More…</button>{/if}
		{#if viewOnly}
			<button type="button" class="primary close" onpointerdown={holdFocus} onmousedown={holdFocus} onclick={() => finish(true)}>Close</button>
		{:else}
			<button type="button" class="cancel" onpointerdown={holdFocus} onmousedown={holdFocus} onclick={() => finish(false)}>Cancel</button>
			<button type="button" class="primary ok" onpointerdown={holdFocus} onmousedown={holdFocus} onclick={() => finish(true)}>OK</button>
		{/if}
	</DialogActions>
</div>

<style>
	.popup:focus {
		outline: none;
	}
	/* two cards: about twice as wide, and stacked when the window has no room for them side by side */
	.popup.two {
		width: 36rem;
	}
	.sides {
		display: grid;
		grid-template-columns: 1fr auto 1fr;
		align-items: stretch;
		gap: 0.4rem;
	}
	.card {
		display: flex;
		flex-direction: column;
		gap: 0.3rem;
		min-width: 0;
		padding: 0.45rem 0.55rem 0.5rem;
		border: 2px solid var(--border);
		border-radius: 6px;
		background: var(--surface-sunken);
		cursor: text;
	}
	.card.focus {
		border-color: var(--lane-focus);
		background: var(--surface);
		box-shadow: 0 0 0 3px color-mix(in srgb, var(--lane-focus) 18%, transparent);
	}
	.card .label-field,
	.card .left-field {
		flex: none;
		width: 100%;
		border-color: var(--border);
	}
	.card.focus .label-field,
	.card.focus .left-field {
		border-color: var(--lane-focus);
	}
	.card .label-field[aria-invalid='true'],
	.card .left-field[aria-invalid='true'] {
		border-color: var(--danger);
	}
	.side-name {
		color: var(--muted);
		font-size: 0.72rem;
		font-weight: 600;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}
	.card.focus .side-name {
		color: var(--lane-focus);
	}
	.right-card .side-name {
		text-align: right;
	}
	/* a label shown, not typed (View): as large as the field it stands for */
	.side-text {
		padding: 0.3rem 0;
		font-family: var(--font-annotation);
		font-size: 0.95rem;
		overflow-wrap: anywhere;
	}
	.side-text.none {
		color: var(--muted);
		font-style: italic;
	}
	.view-only .card {
		cursor: pointer;
	}
	.span {
		color: var(--muted);
		font-size: 0.75rem;
		font-variant-numeric: tabular-nums;
	}
	.play-row {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.5rem;
	}
	.play {
		display: inline-flex;
		align-items: center;
		gap: 0.3rem;
		padding: 0.15rem 0.6rem;
		border: 1px solid var(--border);
		border-radius: 999px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
		font-size: 0.8rem;
		cursor: pointer;
	}
	.play:hover {
		background: var(--surface-hover);
	}
	.card.focus .play {
		border-color: var(--lane-focus);
		color: var(--lane-focus);
	}
	.play[aria-pressed='true'] {
		border-color: var(--lane-focus);
		background: var(--lane-focus);
		color: var(--surface);
	}
	.play .glyph {
		font-size: 0.7em;
	}
	/* Play across, at the start of the foot, away from the answers */
	.play.play-across {
		margin-right: auto;
		padding: 0.2rem 0.75rem;
		border-radius: 999px;
	}
	.sound {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.4rem;
		margin-top: 0.4rem;
		color: var(--muted);
		font-size: 0.78rem;
	}
	.sound.problem {
		color: var(--danger);
	}
	/* the boundary itself, between the two sides, with its time */
	.spine {
		display: flex;
		flex-direction: column;
		gap: 0.35rem;
		align-items: center;
		justify-content: center;
		min-width: 1.5rem;
		background: linear-gradient(var(--edited), var(--edited)) center / 2px 100% no-repeat;
	}
	.spine .time {
		padding: 0.1rem 0.35rem;
		border-radius: 4px;
		background: var(--edited);
		color: var(--surface);
		font-size: 0.75rem;
		font-weight: 600;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
	}
	.nudge {
		display: flex;
		gap: 3px;
	}
	.nudge button {
		width: 1.5rem;
		height: 1.4rem;
		padding: 0;
		border: 1px solid var(--border);
		border-radius: 4px;
		background: var(--surface);
		color: var(--edited);
		font: inherit;
		font-size: 0.85rem;
		font-weight: 700;
		line-height: 1;
		cursor: pointer;
	}
	.nudge button:hover:not([aria-disabled='true']) {
		border-color: var(--edited);
		background: var(--surface-hover);
	}
	.nudge button[aria-disabled='true'] {
		opacity: 0.4;
		cursor: default;
	}
	@media (max-width: 34rem) {
		.sides {
			grid-template-columns: 1fr;
		}
		.spine {
			flex-direction: row;
			justify-content: center;
			min-height: 1.4rem;
			background-size: 100% 2px;
		}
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
	.head .x {
		flex: none;
		margin: -0.2rem -0.3rem 0 0;
		padding: 0 0.3rem;
		border: 0;
		background: none;
		color: var(--muted);
		font: inherit;
		cursor: pointer;
	}
	.head .x:hover {
		color: var(--text);
	}
	.at {
		margin-left: auto;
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
	/* the label of what was inserted (the right card's, when there are two), and the left card's */
	.label-field,
	.left-field {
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
	.label-field:focus-visible,
	.left-field:focus-visible {
		outline: none;
	}
	.label-field[aria-invalid='true'],
	.left-field[aria-invalid='true'] {
		border-color: var(--danger);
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

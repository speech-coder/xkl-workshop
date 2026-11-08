<script lang="ts">
	import type { Query } from '$lib/tiers/search';
	import type { ReplaceScope } from '$lib/tiers/replacewide';

	/**
	 * Find in the text labels: the text, how it is matched, where, and a step to the previous and next match.
	 *
	 * A bar above the lanes and not a dialog, so the lanes stay in view while the reader steps through them.
	 * It holds no search state of its own: the query is the page's, and so are the matches and which one is the
	 * current (this only shows them).
	 */
	let {
		query = $bindable(),
		lanes,
		summary,
		problem = null,
		zoom = $bindable(false),
		editing = false,
		replacement = $bindable(''),
		scope = $bindable<ReplaceScope>('lane'),
		annotations = 1,
		onReplace = () => {},
		onReplaceAll = () => {},
		onDelete = () => {},
		onDeleteAll = () => {},
		onStep = (_direction: 1 | -1) => {},
		onClose = () => {}
	}: {
		query: Query;
		/** The names of the text lanes of the level on screen, for "search in". */
		lanes: string[];
		/** "3 of 14", "No matches". */
		summary: string;
		/** Why the query is not one (a regular expression that does not parse); shown instead of the summary. */
		problem?: string | null;
		/** Zoom to each match as it is stepped to; off, the view only moves to show it. */
		zoom?: boolean;
		/** Edit mode. Replacing changes labels, so it is offered only while editing; Viewing shows it unavailable. */
		editing?: boolean;
		/** What the matches are replaced with. */
		replacement?: string;
		/** Where "Replace all" works: the lane being edited, every lane of this annotation, or every annotation of the recording. */
		scope?: ReplaceScope;
		/** How many annotations the recording has on this page: with one, "every annotation" is the same as "this annotation". */
		annotations?: number;
		/** Replace the current match, and go on to the next. */
		onReplace?: () => void;
		onReplaceAll?: () => void;
		/** Delete the current match (asks first), then go on to the next. */
		onDelete?: () => void;
		/** Delete every match in the lane being edited (asks first). */
		onDeleteAll?: () => void;
		onStep?: (direction: 1 | -1) => void;
		onClose?: () => void;
	} = $props();

	let field = $state<HTMLInputElement | null>(null);

	/** Takes the keyboard to the text field, with what is there selected, so typing replaces it. */
	export function focus() {
		field?.focus();
		field?.select();
	}

	function keydown(event: KeyboardEvent) {
		if (event.key === 'Enter') {
			event.preventDefault();
			onStep(event.shiftKey ? -1 : 1);
		} else if (event.key === 'Escape') {
			event.preventDefault();
			event.stopPropagation();
			onClose();
		}
	}

	function replaceKeydown(event: KeyboardEvent) {
		if (event.key === 'Enter') {
			event.preventDefault();
			onReplace();
		} else if (event.key === 'Escape') {
			event.preventDefault();
			event.stopPropagation();
			onClose();
		}
	}

	/** After a mouse press, give the keyboard back to the page (as StepButtons does): a focused button would end every shortcut. */
	function release(event: MouseEvent & { currentTarget: HTMLElement }) {
		if (event.detail > 0) event.currentTarget.blur();
	}
</script>

<div class="search" role="search" aria-label="Find in labels">
	<input
		bind:this={field}
		type="text"
		class="text"
		placeholder="Find in labels"
		aria-label="Text to find"
		spellcheck="false"
		autocomplete="off"
		bind:value={query.text}
		onkeydown={keydown}
	/>
	<button type="button" class="toggle" aria-pressed={query.caseSensitive} title="Match case" onclick={(e) => { query.caseSensitive = !query.caseSensitive; release(e); }}>Aa</button>
	<button type="button" class="toggle" aria-pressed={query.wholeLabel} title="The whole label, not part of it" onclick={(e) => { query.wholeLabel = !query.wholeLabel; release(e); }}>Whole</button>
	<button type="button" class="toggle" aria-pressed={query.regex} title="The text is a regular expression" onclick={(e) => { query.regex = !query.regex; release(e); }}>.*</button>
	<select aria-label="Search in" value={query.lane ?? ''} onchange={(e) => { query.lane = e.currentTarget.value || null; e.currentTarget.blur(); }}>
		<option value="">All text tiers</option>
		{#each lanes as name (name)}
			<option value={name}>{name} only</option>
		{/each}
	</select>
	<button type="button" title="Previous match (Shift+Enter)" aria-label="Previous match" onclick={(e) => { onStep(-1); release(e); }}>↑</button>
	<button type="button" title="Next match (Enter)" aria-label="Next match" onclick={(e) => { onStep(1); release(e); }}>↓</button>
	<span class="summary" class:problem={!!problem} role="status">{problem ?? summary}</span>
	<label class="zoom" title="Zoom to each match as it is stepped to; otherwise the view only moves to show it">
		<input type="checkbox" bind:checked={zoom} onchange={(e) => e.currentTarget.blur()} /> Zoom to match
	</label>
	<button type="button" class="close" title="Close (Esc)" aria-label="Close search" onclick={(e) => { onClose(); release(e); }}>✕</button>
	<div class="replace" role="group" aria-label="Replace and delete">
		<input
			type="text"
			class="text with"
			placeholder="Replace with"
			aria-label="Text to replace with"
			spellcheck="false"
			autocomplete="off"
			disabled={!editing}
			bind:value={replacement}
			onkeydown={replaceKeydown}
		/>
		<button type="button" disabled={!editing} title={editing ? 'Replace in the current match and go to the next (Enter in this field)' : 'Switch to Edit mode to replace'} onclick={(e) => { onReplace(); release(e); }}>Replace</button>
		<select class="scope" aria-label="Where Replace all works" title="Where Replace all works. Replace, Delete and Delete all work on the lane being edited." disabled={!editing} value={scope} onchange={(e) => (scope = e.currentTarget.value as ReplaceScope)}>
			<option value="lane" selected={scope === 'lane'}>in the lane being edited</option>
			<option value="annotation" selected={scope === 'annotation'}>in every lane of this annotation</option>
			{#if annotations > 1}<option value="recording" selected={scope === 'recording'}>in all {annotations} annotations of this recording</option>{/if}
		</select>
		<button type="button" disabled={!editing} title={editing ? `Replace in every match ${scope === 'lane' ? 'in the lane being edited' : scope === 'annotation' ? 'in this annotation' : 'in every annotation of this recording'} (asks first)` : 'Switch to Edit mode to replace'} onclick={(e) => { onReplaceAll(); release(e); }}>Replace all</button>
		<button type="button" class="delete" disabled={!editing} title={editing ? 'Delete the current match: its interval or landmark (asks first)' : 'Switch to Edit mode to delete'} onclick={(e) => { onDelete(); release(e); }}>Delete</button>
		<button type="button" class="delete" disabled={!editing} title={editing ? 'Delete every match in the lane being edited (asks first)' : 'Switch to Edit mode to delete'} onclick={(e) => { onDeleteAll(); release(e); }}>Delete all</button>
		{#if !editing}<span class="hint">Replacing and deleting are available in Edit mode.</span>{/if}
	</div>
</div>

<style>
	.search {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.4rem;
		margin-bottom: 0.4rem;
		color: var(--muted);
		font-size: 0.85rem;
	}
	.text {
		width: 14rem;
		padding: 0.1rem 0.4rem;
		border: 1px solid var(--border);
		border-radius: 4px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
		font-family: var(--font-annotation);
	}
	button,
	select {
		padding: 0.1rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: 4px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
		cursor: pointer;
	}
	.toggle[aria-pressed='true'] {
		border-color: var(--edited);
		color: var(--edited);
		font-weight: 700;
	}
	.summary {
		min-width: 6rem;
	}
	.summary.problem {
		color: var(--edited);
	}
	.replace {
		display: flex;
		flex-basis: 100%;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.4rem;
	}
	.hint {
		color: var(--faint);
	}
	button:disabled,
	.text:disabled {
		opacity: 0.5;
		cursor: default;
	}
	.zoom {
		display: inline-flex;
		align-items: center;
		gap: 0.25rem;
	}
</style>

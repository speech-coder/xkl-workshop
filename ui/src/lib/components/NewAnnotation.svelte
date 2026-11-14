<script lang="ts">
	import { untrack } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import type { AnnotationSchema, NewAnnotation } from '../api/client';
	import ModalDialog from './ModalDialog.svelte';
	import DialogActions from './DialogActions.svelte';
	import { allLanes, fileNameOf, lanesProblem, lanesToSend, variantProblem } from '../tiers/newannotation';

	/**
	 * Starts an annotation of a recording from a schema (design 13 §4): which schema, which of its lanes, and the name it is
	 * saved under. It says the file it will write, and why the button is off when it is. It makes nothing itself: the page
	 * asks the server, and shows what the server said in `error`.
	 */
	// Unique to this instance: with several views on the page, a fixed id would be on the page twice.
	const uid = $props.id();
	let {
		schemas,
		recording,
		taken = [],
		busy = false,
		error = null,
		hasAnnotation = false,
		onCreate = (_: NewAnnotation) => {},
		onCancel = null
	}: {
		schemas: AnnotationSchema[];
		/** The recording's name, no folder and no extension: what the file name begins with. */
		recording: string;
		/** The variants the recording already has. */
		taken?: string[];
		busy?: boolean;
		/** What the server said when it refused. */
		error?: string | null;
		/** The recording has an annotation already: the form says "another", and can be put away. */
		hasAnnotation?: boolean;
		onCreate?: (req: NewAnnotation) => void;
		onCancel?: (() => void) | null;
	} = $props();

	// A dialog over the page, in the middle, with the page behind it out of reach: when it can be put away (it has a Cancel). One that
	// cannot is a card in the page, where the recording's lanes would be. Escape and a click outside cancel it, unless it is making the annotation.
	let asDialog = $derived(onCancel !== null);
	function leave() {
		if (!busy) onCancel?.();
	}

	let chosen = $state(0);
	// an index into the list, kept inside it when the list changes
	let at = $derived(Math.min(Math.max(chosen, 0), schemas.length - 1));
	let schema = $derived(schemas[at]);
	const ticked = new SvelteSet<string>();
	// the name the person typed, or null while they have not: then it is the schema's own short name
	let typed = $state<string | null>(null);
	let variant = $derived(typed ?? schema?.short_name ?? '');

	// choosing a schema starts from all of its lanes, and a name of its own. What counts as choosing is a different
	// schema (or one whose lanes changed), not a new object for the same one: the page reads the schemas again every
	// few seconds, and each reading is new objects, which must not undo the lanes the person has just unticked.
	let schemaKey = $derived(schema ? [schema.id, schema.revision, schema.hash ?? '', [...allLanes(schema)].join('\u0000')].join('|') : '');
	$effect(() => {
		void schemaKey;
		untrack(() => {
			ticked.clear();
			if (schema) for (const name of allLanes(schema)) ticked.add(name);
			typed = null;
		});
	});

	let why = $derived(!schema ? 'There is no schema to make an annotation from.' : variantProblem(variant, taken) ?? lanesProblem(schema, ticked));

	function toggle(name: string) {
		if (ticked.has(name)) ticked.delete(name);
		else ticked.add(name);
	}

	function submit(event: Event) {
		event.preventDefault();
		if (why || busy || !schema) return;
		onCreate({ schema: schema.short_name, lanes: lanesToSend(schema, ticked), variant });
	}
</script>

{#snippet body()}
<form class="new-annotation" class:inline={!asDialog} onsubmit={submit} aria-labelledby="{uid}-title">
	<h2 id="{uid}-title">{hasAnnotation ? 'Another annotation of this recording' : 'This recording has no annotation yet'}</h2>
	<p class="what">Make one from a schema: the lanes you tick, one empty interval over the whole recording in each interval lane, to be cut and labelled.</p>

	{#if schemas.length === 0}
		<p class="problem" role="alert">No annotation schema is available.</p>
	{:else}
		<label class="row">
			<span>Schema</span>
			<select value={at} onchange={(e) => (chosen = Number(e.currentTarget.value))} aria-label="Annotation schema">
				{#each schemas as s, i (s.id)}
					<option value={i} selected={i === at}>{s.name}</option>
				{/each}
			</select>
		</label>
		{#if schema?.description}<p class="hint">{schema.description}</p>{/if}

		<fieldset class="lanes">
			<legend>Lanes</legend>
			{#each schema.lanes as l (l.name)}
				<label class="lane">
					<input type="checkbox" checked={ticked.has(l.name)} onchange={() => toggle(l.name)} data-lane={l.name} />
					<span class="name">{l.name}</span>
					<span class="kind">{l.kind === 'point' ? 'landmarks' : 'intervals'}</span>
					{#if l.description}<span class="desc">{l.description}</span>{/if}
				</label>
			{/each}
		</fieldset>

		<label class="row">
			<span>Name</span>
			<input type="text" value={variant} oninput={(e) => (typed = e.currentTarget.value)} aria-label="Name of the annotation" spellcheck="false" autocomplete="off" />
		</label>
		<p class="file">It will be saved as <code>{fileNameOf(recording, variant)}</code>, beside the recording.</p>

		{#if why}<p class="problem" role="note">{why}</p>{/if}
		{#if error}<p class="problem" role="alert">{error}</p>{/if}

		<DialogActions>
			{#if onCancel}<button type="button" class="cancel" disabled={busy} onclick={leave}>Cancel</button>{/if}
			<button type="submit" class="primary" disabled={why !== null || busy}>{busy ? 'Making it…' : 'Create'}</button>
		</DialogActions>
	{/if}
</form>
{/snippet}

{#if asDialog}
	<ModalDialog labelledBy="{uid}-title" onClose={leave} {busy} size="lg">
		{@render body()}
	</ModalDialog>
{:else}
	{@render body()}
{/if}

<style>
	/* Alone in the page it is a card; in a dialog the frame is the card. */
	.new-annotation {
		display: flex;
		flex-direction: column;
		gap: 0.6rem;
	}
	.new-annotation.inline {
		max-width: 44rem;
		padding: 1rem 1.25rem;
		border: 1px solid var(--border);
		border-radius: 6px;
		background: var(--surface);
	}
	h2 {
		margin: 0;
		font-size: 1.05rem;
	}
	p {
		margin: 0;
	}
	.what,
	.hint {
		color: var(--muted);
	}
	.row {
		display: flex;
		gap: 0.75rem;
		align-items: center;
	}
	.row span {
		min-width: 4.5rem;
	}
	fieldset.lanes {
		border: 1px solid var(--border);
		border-radius: 4px;
		padding: 0.4rem 0.75rem 0.6rem;
		display: grid;
		gap: 0.2rem;
	}
	.lane {
		display: grid;
		grid-template-columns: auto 12rem 6rem 1fr;
		gap: 0.5rem;
		align-items: baseline;
	}
	.lane .kind,
	.lane .desc {
		color: var(--muted);
		font-size: 0.85em;
	}
	.problem {
		color: var(--danger);
	}
</style>

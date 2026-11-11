<script lang="ts">
	import type { SchemaLane } from '../api/client';
	import { laneNameProblem, noRelations, type Relations } from '../tiers/lanes';

	/**
	 * Adds a lane, or shows a lane's properties (design 13 §7). Adding asks for a name, a kind and a place, and offers the lanes
	 * of the annotation's schema that it lacks, so one is a click. Properties today are the lane's name (its kind is shown, and
	 * cannot change: an interval lane cannot become a landmark lane without losing what it is). It makes nothing: it says what
	 * was chosen, and the page asks the server.
	 */
	// Unique to this instance: with several views on the page, a fixed id would be on the page twice.
	const uid = $props.id();
	let {
		open = false,
		mode = 'add',
		lanes = [],
		own = null,
		ownKind = null,
		suggestions = [],
		ruleNotice = [],
		nesting = null,
		schemaLane = null,
		error = null,
		busy = false,
		onSubmit = (_: { name: string; kind: 'interval' | 'point'; before: string; role?: string; modifies?: string; relations?: Relations; inSchema?: boolean }) => {},
		onOpenFile = () => {},
		onClose = () => {}
	}: {
		open?: boolean;
		mode?: 'add' | 'properties';
		/** The lanes the annotation has, in order. */
		lanes?: string[];
		/** For properties: the lane, and its kind. */
		own?: string | null;
		ownKind?: 'interval' | 'point' | null;
		/** Lanes of the schema that could be added. */
		suggestions?: SchemaLane[];
		/** For properties: the rules of the schema that name this lane, which a new name would no longer meet. */
		ruleNotice?: string[];
		/**
		 * For properties of a lane of an annotation made under a schema: what the schema's file says of the lane's relations, the
		 * lanes they can name (interval lanes for a parent or a container, any other for a sibling), and where a change is written.
		 * None for an annotation with no schema (imported from a TextGrid): there is no file to write.
		 */
		nesting?: { relations: Relations; schemaName: string; where: string; intervalLanes: string[]; otherLanes: string[] } | null;
		/**
		 * For an annotation made under a schema: its name, the lanes the schema has, and the lanes its file names anywhere (in its
		 * lanes or its rules). With it, adding a lane the schema lacks, and renaming one it names, offer to do the same to the
		 * schema's file; nothing is written there unless the box is ticked.
		 */
		schemaLane?: { schemaName: string; lanes: string[]; mentioned: string[] } | null;
		/** What the server said when it refused. */
		error?: string | null;
		busy?: boolean;
		onSubmit?: (r: { name: string; kind: 'interval' | 'point'; before: string; role?: string; modifies?: string; relations?: Relations; inSchema?: boolean }) => void;
		/** Opens the schema's file in an editor; the page does it. */
		onOpenFile?: () => void;
		onClose?: () => void;
	} = $props();

	let dialog = $state<HTMLDialogElement | null>(null);
	let field = $state<HTMLInputElement | null>(null);
	let name = $state('');
	let kind = $state<'interval' | 'point'>('interval');
	let before = $state('');
	// the suggested lane the person took, whose role and modifies go with it only while the name and kind are still its own
	let taken = $state<SchemaLane | null>(null);
	// the lanes as they were when it opened: a save that succeeds refreshes `lanes` before the dialog closes
	let present = $state<string[]>([]);
	let parent = $state('');
	let siblings = $state<string[]>([]);
	let inside = $state<string[]>([]);
	let inSchema = $state(false);

	$effect(() => {
		if (!dialog) return;
		if (open && !dialog.open) {
			name = mode === 'properties' ? (own ?? '') : '';
			kind = mode === 'properties' ? (ownKind ?? 'interval') : 'interval';
			before = '';
			taken = null;
			present = [...lanes];
			const r = nesting?.relations ?? noRelations();
			parent = r.parent;
			siblings = [...r.siblings];
			inside = [...r.inside];
			inSchema = false;
			dialog.showModal();
			field?.focus();
			field?.select();
		} else if (!open && dialog.open) {
			dialog.close();
		}
	});

	let why = $derived(laneNameProblem(name, present, mode === 'properties' ? own : null));
	let suggested = $derived(taken && taken.name === name && taken.kind === kind ? taken : null);
	let relations = $derived<Relations>({ parent, siblings, inside });
	let relationsChanged = $derived(
		nesting !== null &&
			(parent !== nesting.relations.parent ||
				siblings.length !== nesting.relations.siblings.length ||
				!siblings.every((x) => nesting.relations.siblings.includes(x)) ||
				inside.length !== nesting.relations.inside.length ||
				!inside.every((x) => nesting.relations.inside.includes(x)))
	);
	// the box is there only where it means something: a new lane the schema lacks, a lane the schema names with a new name
	let schemaOffer = $derived(
		schemaLane === null || why !== null || name === ''
			? null
			: mode === 'add'
				? schemaLane.lanes.includes(name)
					? null
					: `Also add it to the schema ${schemaLane.schemaName}, so that annotations made from it have this lane`
				: name !== own && own !== null && schemaLane.mentioned.includes(own) && !schemaLane.lanes.includes(name)
					? `Also rename it in the schema ${schemaLane.schemaName}, wherever its file names ${own}`
					: null
	);
	let unchanged = $derived(mode === 'properties' && name === own && !relationsChanged);
	function tick(list: string[], lane: string): string[] {
		return list.includes(lane) ? list.filter((x) => x !== lane) : [...list, lane];
	}

	function take(l: SchemaLane) {
		name = l.name;
		kind = l.kind;
		taken = l;
	}

	function submit(event: Event) {
		event.preventDefault();
		if (why || busy || unchanged) return;
		onSubmit({ name, kind, before, ...(suggested?.role ? { role: suggested.role } : {}), ...(suggested?.modifies ? { modifies: suggested.modifies } : {}), ...(mode === 'properties' && relationsChanged ? { relations } : {}), ...(schemaOffer && inSchema ? { inSchema: true } : {}) });
	}
</script>

<dialog bind:this={dialog} aria-labelledby="{uid}-title" oncancel={(e) => (e.preventDefault(), onClose())}>
	<form onsubmit={submit}>
		<h2 id="{uid}-title">{mode === 'add' ? 'Add a lane' : `Properties of the lane ${own}`}</h2>

		{#if mode === 'add' && suggestions.length > 0}
			<div class="suggest">
				<span>Lanes of its schema that this annotation lacks:</span>
				{#each suggestions as l (l.name)}
					<button type="button" class="chip" data-suggest={l.name} title={l.description ?? ''} onclick={() => take(l)}>{l.name} <small>{l.kind === 'point' ? 'landmarks' : 'intervals'}</small></button>
				{/each}
			</div>
		{/if}

		<label class="row">
			<span>Name</span>
			<input type="text" bind:this={field} bind:value={name} aria-label="Name of the lane" spellcheck="false" autocomplete="off" />
		</label>

		<fieldset class="row kinds" disabled={mode === 'properties'}>
			<legend>Kind</legend>
			<label><input type="radio" name="lane-kind" value="interval" bind:group={kind} /> intervals (labels over stretches)</label>
			<label><input type="radio" name="lane-kind" value="point" bind:group={kind} /> landmarks (marks at instants)</label>
		</fieldset>
		{#if mode === 'properties' && ruleNotice.length > 0}
			<p class="warn" role="note">Rules of the schema name this lane: {ruleNotice.join('; ')}. A new name would no longer meet them, and nothing else is changed.</p>
		{/if}
		{#if mode === 'properties' && nesting}
			<fieldset class="nesting">
				<legend>Nesting, in {nesting.schemaName}</legend>
				<label class="row">
					<span>Nests in</span>
					<select value={parent} onchange={(e) => (parent = e.currentTarget.value)} aria-label="The lane it nests in">
						<option value="" selected={parent === ''}>none</option>
						{#each nesting.intervalLanes as l (l)}<option value={l} selected={parent === l}>{l}</option>{/each}
					</select>
				</label>
				<div class="checks" role="group" aria-label="Lanes it is one segmentation with">
					<span>Siblings with</span>
					{#each nesting.otherLanes as l (l)}
						<label><input type="checkbox" checked={siblings.includes(l)} data-sibling={l} onchange={() => (siblings = tick(siblings, l))} /> {l}</label>
					{/each}
				</div>
				<div class="checks" role="group" aria-label="Lanes it lies inside">
					<span>Lies inside</span>
					{#each nesting.intervalLanes as l (l)}
						<label><input type="checkbox" checked={inside.includes(l)} data-inside={l} onchange={() => (inside = tick(inside, l))} /> {l}</label>
					{/each}
				</div>
				<p class="hint">{nesting.where}</p>
				<button type="button" class="open-file" data-open-schema disabled={busy} onclick={onOpenFile}>Open the schema file in an editor</button>
			</fieldset>
		{/if}
		{#if mode === 'properties'}<p class="hint">The kind of a lane is fixed: an interval lane cannot become a landmark lane without losing what it holds.</p>{/if}

		{#if mode === 'add'}
			<label class="row">
				<span>Place</span>
				<select value={before} onchange={(e) => (before = e.currentTarget.value)} aria-label="Where the lane goes">
					<option value="" selected={before === ''}>At the end</option>
					{#each present as l (l)}<option value={l} selected={before === l}>Before {l}</option>{/each}
				</select>
			</label>
		{/if}

		{#if schemaOffer}
			<label class="schema-offer"><input type="checkbox" data-in-schema bind:checked={inSchema} /> {schemaOffer}.</label>
		{/if}

		{#if why && name !== ''}<p class="problem" role="note">{why}</p>{/if}
		{#if error}<p class="problem" role="alert">{error}</p>{/if}

		<div class="buttons">
			<button type="submit" class="primary" disabled={why !== null || busy || unchanged}>{busy ? 'Working…' : mode === 'add' ? 'Add' : 'Rename'}</button>
			<button type="button" class="cancel" onclick={onClose}>Cancel</button>
		</div>
	</form>
</dialog>

<style>
	dialog {
		min-width: 24rem;
		max-width: min(36rem, 92vw);
		padding: 1rem 1.25rem;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--surface);
		color: var(--text);
	}
	dialog::backdrop {
		background: rgb(0 0 0 / 0.35);
	}
	form {
		display: flex;
		flex-direction: column;
		gap: 0.6rem;
	}
	h2 {
		margin: 0;
		font-size: 1.05rem;
	}
	.row {
		display: flex;
		gap: 0.75rem;
		align-items: center;
	}
	.row > span,
	.kinds legend {
		min-width: 4rem;
	}
	.kinds {
		border: 0;
		padding: 0;
		flex-direction: column;
		align-items: flex-start;
		gap: 0.2rem;
	}
	.suggest {
		display: flex;
		flex-wrap: wrap;
		gap: 0.3rem;
		align-items: center;
		color: var(--muted);
	}
	.chip {
		padding: 0.1rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: 999px;
		background: var(--surface-sunken);
		color: var(--text);
		font: inherit;
		cursor: pointer;
	}
	.nesting {
		border: 1px solid var(--border);
		border-radius: 4px;
		padding: 0.4rem 0.75rem 0.6rem;
		display: flex;
		flex-direction: column;
		gap: 0.4rem;
	}
	.checks {
		display: flex;
		flex-wrap: wrap;
		gap: 0.2rem 0.9rem;
		align-items: baseline;
	}
	.checks > span {
		min-width: 6rem;
	}
	.hint,
	.problem {
		margin: 0;
	}
	.hint {
		color: var(--muted);
	}
	.problem,
	.warn {
		color: var(--danger);
	}
	.schema-offer {
		display: block;
	}
	.buttons {
		display: flex;
		gap: 0.5rem;
	}
	button.primary {
		font-weight: 600;
	}
</style>

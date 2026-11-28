<script lang="ts">
	import Icon, { type IconName } from './Icon.svelte';
	import type { Tool } from '../tiers/toolbar';
	import { TOOL_IDS, type ToolId } from '../tiers/tools';
	import { TOOL_KEYS, type ToolKey } from '../tiers/toolkeys';

	/**
	 * The command bar and the status strip over the annotation lanes (design 16): what you can do, and what is true.
	 *
	 * Row 1 is controls only: the View | Edit switch, the tools grouped by what they do (shown in Edit mode), Find, Nesting and
	 * Save. Row 2 is state: the lane being edited, whether there is anything unsaved, the last thing that happened, and the checks
	 * that have something to say. It decides nothing and holds no editing state: it draws what it is given and says what was
	 * clicked, as the lanes do (W17: everything arrives through `$props()`, nothing from SvelteKit). What it does own is its
	 * own view state: which popup is open, and which control the arrow keys are on.
	 *
	 * A command that cannot act is dimmed, drawn with a dashed edge as well, and keeps its tooltip with the reason: it stays in
	 * the keyboard's reach (`aria-disabled`, not `disabled`, which a keyboard cannot focus and a tooltip cannot reach).
	 */
	let {
		editMode,
		readOnly = '',
		bare = null,
		saving = false,
		canUndo,
		canRedo,
		tools,
		palette = null,
		activeTool = 'select',
		dirty,
		editCount,
		saveNote = null,
		autosave,
		laneName = null,
		runSize = 0,
		findOpen = false,
		newAnnotation = null,
		nestingOpen = false,
		nestingPairs = 0,
		nestingCount = 0,
		outside = [],
		unreadable = [],
		settingsError = null,
		popupOpen = $bindable(false),
		onMode = (_: boolean) => {},
		onUndo = () => {},
		onRedo = () => {},
		onTool = (_: ToolId) => {},
		onLabel = () => {},
		onMerge = () => {},
		onCut = () => {},
		onCopy = () => {},
		onPaste = () => {},
		onFind = () => {},
		onNew = () => {},
		onNesting = () => {},
		onSave = () => {},
		onGoTo = (_: number) => {}
	}: {
		editMode: boolean;
		/** Why this annotation cannot be edited, or '' when it can. */
		readOnly?: string;
		/** Why there is nothing to edit (no annotation, or no lanes): the bar then says so, Edit is off, and making an annotation is what it offers. */
		bare?: string | null;
		saving?: boolean;
		canUndo: boolean;
		canRedo: boolean;
		/** The editing tools (design 18): each on or dimmed with its reason; null: no palette (the page has none to offer). */
		palette?: Record<ToolId, Tool> | null;
		/** The tool chosen, which a click and the Alt keys change. */
		activeTool?: ToolId;
		tools: { label: Tool; merge: Tool; cut: Tool; copy: Tool; paste: Tool };
		dirty: boolean;
		editCount: number;
		/** The last thing that happened, and whether it went wrong. */
		saveNote?: { text: string; failed: boolean } | null;
		autosave: { enabled: boolean; seconds: number };
		/** The lane being edited, in Edit mode. */
		laneName?: string | null;
		/** How many labels are selected as a run (design 18, T5): said beside the tool. */
		runSize?: number;
		findOpen?: boolean;
		/** Making another annotation of this recording: null when it cannot be done here (the recording has none yet, or the corpus is read-only), else whether the form is open now. */
		newAnnotation?: { open: boolean } | null;
		nestingOpen?: boolean;
		/** How many pairs of nested lanes there are: none, and there is no Nesting button. */
		nestingPairs?: number;
		/** How many disagreements those pairs have now. */
		nestingCount?: number;
		/** The items outside the lane they must be in, as the page words them (time in ms). */
		outside?: { lane: string; label: string; ms: number; reason: string }[];
		/** The schema's containment rules that could not be read, by number (from 1). */
		unreadable?: number[];
		settingsError?: string | null;
		/** A popup of this toolbar is open: the page leaves its own keys alone while one is. */
		popupOpen?: boolean;
		onMode?: (edit: boolean) => void;
		onUndo?: () => void;
		onRedo?: () => void;
		onTool?: (id: ToolId) => void;
		onLabel?: () => void;
		onMerge?: () => void;
		onCut?: () => void;
		onCopy?: () => void;
		onPaste?: () => void;
		onFind?: () => void;
		/** Open the form that makes another annotation of the recording. */
		onNew?: () => void;
		onNesting?: () => void;
		onSave?: () => void;
		/** Choose the n-th of `outside`: the page goes to it. */
		onGoTo?: (index: number) => void;
	} = $props();

	const K = TOOL_KEYS;
	const TOOL_NAMES: Record<ToolId, string> = { select: 'Select', insert: 'Insert', delete: 'Delete' };
	const TOOL_ICON: Record<ToolId, IconName> = { select: 'pointer', insert: 'plus', delete: 'trash' };
	const TOOL_KEY: Record<ToolId, ToolKey> = { select: 'toolSelect', insert: 'toolInsert', delete: 'toolDelete' };
	// what a command that waits for a save says: one sentence, so the commands cannot drift apart
	const WAIT_SAVING = 'Wait: the edits are being saved';
	const MAX_LISTED = 8;

	let open = $state<'checks' | 'more' | null>(null);
	// A popup whose button has gone (Edit left, or the last item outside its lane put right) is closed: nothing else would, and the page
	// leaves its own keys alone while one is open.
	$effect(() => {
		if ((open === 'more' && !editMode) || (open === 'checks' && outside.length === 0)) open = null;
	});
	$effect(() => {
		const now = open !== null;
		if (popupOpen !== now) popupOpen = now;
	});
	let root = $state<HTMLElement | null>(null);

	// What each command can do now. Everything that changes the annotations waits while a save is under way (what is being
	// saved is the edits as they were when it began); Copy changes nothing and does not wait.
	const on = (t: Tool, waits = true) => t.enabled && !(waits && saving);
	const why = (t: Tool, waits = true) => (waits && saving && t.enabled ? WAIT_SAVING : t.title);
	let undoOn = $derived(canUndo && !saving);
	let redoOn = $derived(canRedo && !saving);
	const history = (can: boolean, what: string, key: string) => (saving ? WAIT_SAVING : can ? `${what} (${key})` : `Nothing to ${what.toLowerCase()}`);

	// Save is shown when there is something to save or it went wrong, in either mode.
	let failed = $derived(!!saveNote?.failed);
	let showSave = $derived(editMode || dirty || saving || failed);
	let editOff = $derived(saving || bare !== null || (!editMode && readOnly !== ''));
	let editWhy = $derived(bare !== null ? `${bare}: make one with New annotation` : editMode ? 'Back to viewing: nothing can be changed by accident' : readOnly ? `This annotation cannot be edited: ${readOnly}` : 'Edit the labels and boundaries of one lane');
	// Making another annotation waits while a save is under way, like every command that changes the annotations: it switches to the new one.
	let newOff = $derived(saving || !!newAnnotation?.open);
	let setup = $derived(unreadable.length > 0 || !!settingsError);

	function run(enabled: boolean, f: () => void) {
		if (enabled) f();
	}
	function choose(f: () => void) {
		open = null;
		f();
	}

	// One control of the bar is in the Tab order, and the arrow keys move between the rest: a toolbar is one stop for Tab.
	let bar = $state<HTMLElement | null>(null);
	// the bar's own controls: not the rows of a menu, which have their own arrow keys and come and go
	const controls = () => Array.from(bar?.querySelectorAll<HTMLElement>('button') ?? []).filter((b) => !b.closest('[data-popup-body]'));
	const stops = () => controls().filter((b) => b.offsetParent !== null || b.getClientRects().length > 0);
	function rove(to?: HTMLElement) {
		const all = controls();
		const shown = stops();
		const at = to && shown.includes(to) ? to : (shown.find((b) => b.tabIndex === 0) ?? shown.find((b) => b.getAttribute('aria-pressed') === 'true') ?? shown[0]);
		for (const b of all) b.tabIndex = b === at ? 0 : -1;
	}
	$effect(() => {
		// after anything that adds or takes away a control
		void [editMode, showSave, nestingPairs, saving, dirty, failed, open, !!newAnnotation];
		queueMicrotask(() => rove());
	});
	// A control that is hidden when the bar narrows (the clipboard group folds into the menu) may be the one that had the Tab stop.
	function resized() {
		if (open === 'more') open = null; // the menu's button is gone, or has come back, and the menu goes with it
		queueMicrotask(() => rove());
	}
	// A button pressed with the mouse does not keep the keyboard: the arrows then move the page's window and cursor, as they do before the
	// bar was touched, and not along the bar. (Pressed with the keyboard, a button keeps it: the arrows then do move along the bar.)
	function releaseFocus(e: MouseEvent) {
		if (e.detail === 0) return;
		const b = (e.target as Element | null)?.closest('button');
		if (b && bar?.contains(b)) queueMicrotask(() => b.blur());
	}
	function barKey(e: KeyboardEvent) {
		if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(e.key)) return;
		const all = stops();
		const at = all.indexOf(document.activeElement as HTMLElement);
		if (at < 0) return;
		e.preventDefault();
		e.stopPropagation(); // the arrows move along the bar; they do not also move the cursor of the page behind it
		const next = e.key === 'Home' ? 0 : e.key === 'End' ? all.length - 1 : (at + (e.key === 'ArrowRight' ? 1 : -1) + all.length) % all.length;
		rove(all[next]);
		all[next].focus();
	}

	function popupKey(e: KeyboardEvent) {
		if (e.key === 'Escape' && open) {
			e.preventDefault();
			e.stopPropagation();
			const was = open;
			open = null;
			root?.querySelector<HTMLElement>(`[data-popup="${was}"]`)?.focus();
		}
	}
	// Opening a popup puts the keyboard in it.
	$effect(() => {
		if (open) queueMicrotask(() => root?.querySelector<HTMLElement>(`[data-popup-body="${open}"] button`)?.focus());
	});
	function menuKey(e: KeyboardEvent) {
		if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
		e.preventDefault();
		const items = Array.from(root?.querySelectorAll<HTMLElement>('[data-popup-body="more"] button') ?? []);
		const at = items.indexOf(document.activeElement as HTMLElement);
		items[(at + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length]?.focus();
	}
</script>

<svelte:window
	onpointerdown={(e) => {
		// a press anywhere but in the popup, or on its own button (which toggles it), closes it
		const t = e.target as Element | null;
		if (open && !(t?.closest?.('[data-popup-body]') || t?.closest?.('[data-popup]'))) open = null;
	}}
	onresize={resized}
/>

{#snippet tool(id: ToolKey, icon: IconName, label: string, can: boolean, title: string, go: () => void, danger = false)}
	<button
		type="button"
		class="xk-button tbtn"
		class:danger={danger && can}
		data-tool={id}
		aria-label={label}
		aria-disabled={can ? undefined : 'true'}
		{title}
		onclick={() => run(can, go)}
	>
		<Icon name={icon} />
	</button>
{/snippet}

<div class="toolbar" class:edit={editMode} bind:this={root} onkeydown={popupKey} role="presentation">
	<div class="bar" role="toolbar" aria-label="Editing annotations" tabindex="-1" bind:this={bar} onkeydown={barKey} onclick={releaseFocus} onfocusin={(e) => rove(e.target as HTMLElement)}>
		<span class="switch" role="group" aria-label="Mode">
			<button type="button" class="mode" data-mode="view" aria-pressed={!editMode} title="Viewing: nothing can be changed by accident" onclick={() => editMode && onMode(false)}>View</button>
			<button
				type="button"
				class="mode"
				data-mode="edit"
				aria-pressed={editMode}
				aria-disabled={editOff ? 'true' : undefined}
				title={editWhy}
				onclick={() => !editMode && !editOff && onMode(true)}
			>
				<Icon name="pencil" /> Edit
			</button>
		</span>

		{#if editMode}
			<span class="group" role="group" aria-label="History">
				{@render tool('undo', 'undo', 'Undo', undoOn, history(canUndo, 'Undo', K.undo), onUndo)}
				{@render tool('redo', 'redo', 'Redo', redoOn, history(canRedo, 'Redo', K.redo), onRedo)}
			</span>
			{#if palette}
				<span class="group tools" role="radiogroup" aria-label="Editing tool">
					{#each TOOL_IDS as id (id)}
						{@const t = palette[id]}
						{@const chosen = activeTool === id}
						<button
							type="button"
							class="xk-button tbtn palette"
							class:danger={id === 'delete' && t.enabled}
							role="radio"
							aria-checked={chosen}
							aria-disabled={t.enabled ? undefined : 'true'}
							aria-label="{TOOL_NAMES[id]} tool"
							data-palette={id}
							title={`${t.title} (${K[TOOL_KEY[id]]})`}
							onclick={() => run(t.enabled && !chosen, () => onTool(id))}
						>
							<Icon name={TOOL_ICON[id]} /><span class="words"> {TOOL_NAMES[id]}</span>
						</button>
					{/each}
				</span>
			{/if}
			<span class="group" role="group" aria-label="Create">
				{@render tool('merge', 'merge', 'Merge', on(tools.merge), why(tools.merge), onMerge)}
				{@render tool('label', 'tag', 'Label', on(tools.label), why(tools.label), onLabel)}
			</span>
			<span class="group wide" role="group" aria-label="Clipboard">
				{@render tool('cut', 'cut', 'Cut', on(tools.cut), why(tools.cut), onCut)}
				{@render tool('copy', 'copy', 'Copy', on(tools.copy, false), why(tools.copy, false), onCopy)}
				{@render tool('paste', 'paste', 'Paste', on(tools.paste), why(tools.paste), onPaste)}
			</span>
			<span class="more" role="group" aria-label="More">
				<button
					type="button"
					class="xk-button tbtn"
					data-popup="more"
					aria-label="More commands"
					aria-haspopup="menu"
					aria-expanded={open === 'more'}
					title="Cut, copy and paste"
					onclick={() => (open = open === 'more' ? null : 'more')}
				>
					<Icon name="more" />
				</button>
				{#if open === 'more'}
					<div class="xk-menu popup" role="menu" aria-label="Cut, copy, paste" data-popup-body="more" onkeydown={menuKey} tabindex="-1">
						{#each [['cut', 'cut', 'Cut', tools.cut, true, onCut], ['copy', 'copy', 'Copy', tools.copy, false, onCopy], ['paste', 'paste', 'Paste', tools.paste, true, onPaste]] as const as [id, icon, label, t, waits, go] (id)}
							<button
								type="button"
								role="menuitem"
								class="xk-menu-item"
								class:danger={id === 'delete' && on(t, waits)}
								aria-disabled={on(t, waits) ? undefined : 'true'}
								title={why(t, waits)}
								onclick={() => on(t, waits) && choose(go)}
							>
								<Icon name={icon} />
								<span class="grow">{label}</span>
								<span class="key">{K[id]}</span>
							</button>
						{/each}
					</div>
				{/if}
			</span>
		{:else}
			<span class="hint">{bare !== null ? `${bare}.` : readOnly ? `Read-only: ${readOnly}.` : 'Read-only. Switch to Edit to change labels and boundaries.'}</span>
		{/if}

		<span class="spacer"></span>

		{#if newAnnotation}
			<button
				type="button"
				class="xk-button tbtn new"
				aria-label="New annotation"
				aria-disabled={newOff ? 'true' : undefined}
				title={saving ? WAIT_SAVING : newAnnotation.open ? 'The form that makes another annotation is open' : 'Make another annotation of this recording from a schema'}
				onclick={() => run(!newOff, onNew)}
			>
				<Icon name="plus" /><span class="words"> New annotation…</span>
			</button>
		{/if}
		{#if bare === null}
			<button
				type="button"
				class="xk-button tbtn find"
				aria-label="Find"
				aria-pressed={findOpen}
				title="Find in the labels ({K.find})"
				onclick={onFind}
			>
				<Icon name="search" />
			</button>
		{/if}
		{#if nestingPairs > 0}
			<button
				type="button"
				class="xk-button tbtn nesting"
				class:warn={nestingCount > 0}
				aria-pressed={nestingOpen}
				title="Where nested lanes disagree: a boundary of the parent lane with none of its child lane near it ({K.nesting}: next)"
				onclick={onNesting}
			>
				<Icon name="nesting" /> Nesting{#if nestingCount > 0}<span class="badge" aria-label="{nestingCount} disagreements">{nestingCount}</span>{/if}
			</button>
		{/if}

		{#if showSave}
			<button
				type="button"
				class="xk-button save"
				class:busy={saving}
				class:failed={failed && !saving}
				class:done={!dirty && !saving && !failed}
				aria-label={saving ? 'Saving…' : failed ? 'Retry save' : dirty ? 'Save' : 'Saved'}
				aria-disabled={saving || (!dirty && !failed) ? 'true' : undefined}
				title={saving ? 'Saving…' : failed ? 'Try the save again' : dirty ? `Save (${K.save})` : 'Nothing to save'}
				onclick={() => run(!saving && (dirty || failed), onSave)}
			>
				{#if saving}<Icon name="spinner" /> <span class="label">Saving…</span>{:else if failed}<Icon name="save" /> <span class="label">Retry save</span>{:else if dirty}<Icon name="save" /> <span class="label">Save</span> <span class="key">Ctrl S</span>{:else}<Icon name="check" /> <span class="label">Saved</span>{/if}
			</button>
		{/if}
	</div>

	<div class="strip">
		<div class="status" role="status" class:failed>
			{#if editMode && laneName}
				<span class="lane"><Icon name="pencil" size="0.9em" /> Lane <strong>{laneName}</strong>{#if palette}&nbsp;·&nbsp;<span class="toolchip" data-tool-chip={activeTool}>{TOOL_NAMES[activeTool]}</span>{/if}{#if runSize > 1}&nbsp;·&nbsp;<span class="toolchip" data-run-chip title="{runSize} labels are selected: Ctrl+J merges them, Ctrl+← and Ctrl+→ move them 1 ms (Shift: 10 ms), p plays them, Escape gives the run up">{runSize} labels</span>{/if}</span>
			{/if}
			<span class="state" class:dirty class:failed>
				<span class="dot" aria-hidden="true"></span>
				{#if saving}<strong>Saving {editCount} {editCount === 1 ? 'edit' : 'edits'}…</strong>{:else if dirty}<strong>{editCount} unsaved {editCount === 1 ? 'edit' : 'edits'}</strong>{:else}No changes{/if}
			</span>
			{#if autosave.enabled}
				<span class="autosave" title="Saves {autosave.seconds} s after the last change, where it was already settled how to save this recording">Autosave on</span>
			{/if}
			{#if saveNote}
				<span class="note" class:failed={saveNote.failed} title={saveNote.text}>{#if saveNote.failed}<Icon name="warn" size="0.95em" /> {/if}{saveNote.text}</span>
			{/if}
		</div>

		<div class="chips">
			{#if setup}
				{#if settingsError}<span class="chip setup" title={settingsError}><Icon name="warn" size="0.95em" /> settings file not used</span>{/if}
				{#if unreadable.length > 0}
					<span class="chip setup" title="The schema's contain rules number {unreadable.join(', ')} could not be read, and are not checked"><Icon name="warn" size="0.95em" /> {unreadable.length} containment {unreadable.length === 1 ? 'rule' : 'rules'} could not be read</span>
				{/if}
			{/if}
			{#if outside.length}
				<span class="checks">
					<button
						type="button"
						class="chip outside"
						data-popup="checks"
						aria-haspopup="dialog"
						aria-expanded={open === 'checks'}
						title="Items outside the lane that must contain them: choose one to go to it"
						onclick={() => (open = open === 'checks' ? null : 'checks')}
					>
						<Icon name="warn" size="0.95em" /> <span class="count">{outside.length}</span> <span class="words">outside {outside.length === 1 ? 'its' : 'their'} parent lane</span> <Icon name="chevron" size="0.9em" />
					</button>
					{#if open === 'checks'}
						<div class="xk-menu popup list" role="dialog" aria-label="Items outside their parent lane" data-popup-body="checks">
							<div class="xk-menu-heading" role="presentation">{outside.length} {outside.length === 1 ? 'item' : 'items'} outside {outside.length === 1 ? 'its' : 'their'} parent lane</div>
							{#each outside.slice(0, MAX_LISTED) as v, i (i)}
								<button type="button" class="xk-menu-item row" onclick={() => choose(() => onGoTo(i))}>
									<span class="lanename">{v.lane}</span>
									<span class="what">"{v.label}"</span>
									<span class="at">{v.ms.toFixed(0)} ms</span>
									<span class="reason">{v.reason}</span>
								</button>
							{/each}
							{#if outside.length > MAX_LISTED}<div class="more-items" role="presentation">and {outside.length - MAX_LISTED} more</div>{/if}
						</div>
					{/if}
				</span>
			{/if}
		</div>
	</div>
</div>

<style>
	.toolbar {
		container: toolbar / inline-size;
		display: flex;
		flex-direction: column;
		gap: 0.4rem;
		margin-bottom: 0.4rem;
		color: var(--muted);
		font-size: 0.85rem;
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.3rem 0.4rem;
		padding: 0.3rem;
		border: 1px solid var(--border);
		border-radius: 10px;
		background: var(--surface);
	}
	/* Edit mode is the whole bar outlined in the colour of the lane being edited */
	.edit .bar {
		border-color: var(--edited);
		box-shadow: 0 0 0 3px color-mix(in srgb, var(--edited) 18%, transparent);
	}
	.spacer {
		flex: 1;
	}
	.hint {
		flex: 0 1 auto;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.switch {
		display: inline-flex;
		padding: 2px;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--surface-sunken);
	}
	.mode {
		display: inline-flex;
		align-items: center;
		gap: 0.3rem;
		padding: 0.2rem 0.7rem;
		border: 1px solid transparent;
		border-radius: 6px;
		background: transparent;
		color: var(--muted);
		font: inherit;
		white-space: nowrap;
		cursor: pointer;
	}
	.mode[aria-pressed='true'] {
		border-color: var(--border);
		background: var(--surface);
		color: var(--text);
	}
	.mode[data-mode='edit'][aria-pressed='true'] {
		color: var(--edited);
		font-weight: 600;
	}
	.mode[aria-disabled='true'] {
		color: var(--faint);
		cursor: default;
	}
	.mode:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
	}

	.group {
		display: inline-flex;
		align-items: center;
		gap: 0.15rem;
	}
	.group + .group,
	.switch + .group {
		padding-left: 0.4rem;
		border-left: 1px solid var(--border);
	}
	.more {
		display: none;
		position: relative;
	}

	/* the tools: no edge until they are pointed at, so the bar reads as a few groups and not a row of boxes */
	.tbtn {
		display: inline-flex;
		align-items: center;
		gap: 0.3rem;
		padding: 0.25rem 0.45rem;
		border-color: transparent;
		background: transparent;
	}
	.tbtn:hover:not([aria-disabled='true']) {
		border-color: var(--border);
	}
	.tbtn[aria-disabled='true'] {
		border-color: var(--border);
		background: transparent;
	}
	.tbtn[aria-pressed='true'],
	.tbtn[aria-checked='true'] {
		border-color: var(--accent);
		background: var(--accent-soft);
		color: var(--accent-text);
	}
	.tbtn.danger {
		color: var(--danger);
	}
	.badge {
		min-width: 1.2em;
		padding: 0 0.3em;
		border-radius: 999px;
		background: var(--surface-sunken);
		color: var(--text);
		font-size: 0.75rem;
		text-align: center;
	}
	.warn .badge {
		background: color-mix(in srgb, var(--danger) 18%, var(--surface));
		color: var(--danger);
	}

	/* Save is the one filled button, and says what state it is in */
	.save {
		display: inline-flex;
		align-items: center;
		gap: 0.35rem;
		padding: 0.3rem 0.8rem;
		border-color: var(--text);
		background: var(--text);
		color: var(--surface);
		font-weight: 600;
	}
	.save:hover:not([aria-disabled='true']) {
		background: var(--text);
		opacity: 0.88;
	}
	.save .key {
		color: inherit;
		opacity: 0.7;
		font-weight: 400;
	}
	.save.busy {
		opacity: 0.7;
	}
	.save.failed {
		border-color: var(--danger);
		background: var(--danger);
	}
	.save.done {
		border-color: var(--border);
		background: transparent;
		color: var(--muted);
		font-weight: 400;
	}

	/* the status strip */
	.strip {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.5rem 1rem;
		flex-wrap: wrap;
		padding: 0 0.2rem;
	}
	.status {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 0.3rem 0.9rem;
		min-width: 0;
		flex: 1;
	}
	.toolchip {
		font-weight: 600;
	}
	.toolchip[data-tool-chip='delete'] {
		color: var(--danger);
	}
	.lane {
		display: inline-flex;
		align-items: center;
		gap: 0.3rem;
		padding: 0.1rem 0.6rem;
		border-radius: 999px;
		background: color-mix(in srgb, var(--edited) 6%, var(--surface));
		color: var(--edited);
	}
	.state {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
	}
	.state strong {
		color: var(--text);
	}
	.dot {
		width: 0.55em;
		height: 0.55em;
		border-radius: 50%;
		background: var(--faint);
	}
	.state.dirty .dot {
		background: var(--edited);
	}
	.state.failed .dot {
		background: var(--danger);
	}
	.note {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.note.failed {
		color: var(--danger);
	}
	.chips {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 0.3rem 0.5rem;
	}
	.chip {
		display: inline-flex;
		align-items: center;
		gap: 0.3rem;
		padding: 0.1rem 0.6rem;
		border: 0;
		border-radius: 999px;
		background: color-mix(in srgb, var(--danger) 12%, var(--surface));
		color: var(--danger);
		font: inherit;
		white-space: nowrap;
	}
	button.chip {
		cursor: pointer;
	}
	button.chip:hover {
		background: color-mix(in srgb, var(--danger) 20%, var(--surface));
	}
	button.chip:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
	}
	.checks {
		position: relative;
	}

	/* popups open under what opened them: the menu from the left of its button, the list from the right of its chip */
	.popup {
		top: calc(100% + 0.3rem);
	}
	.more .popup {
		left: 0;
	}
	.checks .popup {
		right: 0;
	}
	.list {
		min-width: 22rem;
		max-width: min(32rem, 90vw);
	}
	.row {
		display: grid;
		grid-template-columns: 6rem 1fr auto;
		gap: 0 0.6rem;
		text-align: left;
	}
	.row .lanename {
		color: var(--muted);
		font-size: 0.75rem;
		letter-spacing: 0.04em;
		text-transform: uppercase;
	}
	.row .at {
		color: var(--muted);
	}
	.row .reason {
		grid-column: 2 / 4;
		color: var(--danger);
	}
	.more-items {
		padding: 0.3rem 0.6rem 0.1rem;
		border-top: 1px solid var(--border);
		color: var(--muted);
	}
	.grow {
		flex: 1;
	}
	.key {
		color: var(--muted);
		font-size: 0.75rem;
	}
	.xk-menu-item.danger {
		color: var(--danger);
	}
	.xk-menu-item[aria-disabled='true'] {
		color: var(--faint);
		cursor: default;
	}

	/* narrow: the clipboard and Delete fold into a menu, and the chip is its count */
	@container toolbar (max-width: 520px) {
		.wide {
			display: none;
		}
		.more {
			display: inline-flex;
		}
		.chip .words,
		.palette .words,
		.new .words {
			display: none;
		}
		.save .key,
		.save .label {
			display: none;
		}
		.tbtn {
			padding: 0.25rem 0.35rem;
		}
		.mode {
			padding: 0.2rem 0.5rem;
		}
		.mode :global(.icon) {
			display: none;
		}
		.group + .group,
		.switch + .group {
			padding-left: 0.25rem;
		}
		.bar {
			gap: 0.3rem 0.25rem;
		}
	}
	@container toolbar (max-width: 340px) {
		.autosave,
		.note {
			display: none;
		}
	}
</style>

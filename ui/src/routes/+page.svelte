<script lang="ts">
	import { tick, untrack } from 'svelte';
	import { SvelteMap } from 'svelte/reactivity';
	import ViewCard from '$lib/components/ViewCard.svelte';
	import ChoiceDialog from '$lib/components/ChoiceDialog.svelte';
	import AppBar from '$lib/components/AppBar.svelte';
	import KeyHelp from '$lib/components/KeyHelp.svelte';
	import { csvName, CSV_MIME, exportRows, toCsv } from '$lib/export/csv';
	import { saveFile } from '$lib/export/save';
	import { getWorkspace, putWorkspace } from '$lib/api/client';
	import { fromNames } from '$lib/tracks/tracks';
	import { sourceOfRef } from '$lib/tiers/source';
	import { columnsFromText, DEFAULT_NAME, fromWire, toWire, type Snapshot } from '$lib/workspace/snapshot';
	import { AppContext } from '$lib/view/app.svelte';
	import { ViewController } from '$lib/view/controller.svelte';
	import { columnsFor, MAX_CARDS, nextActive, type Columns } from '$lib/view/cards';

	/**
	 * The page hosts the views (design 15, WS1): it makes what they share (the theme, the preferences, the recordings, the shell), makes the
	 * views, and decides which one the keyboard acts on and how they are laid out. Each view is a controller and a card.
	 */
	const app = new AppContext();

	// A view has effects (its requests, its timers, its listeners), which need a scope that lives as long as the view does: made here, not
	// in the component that draws it, and stopped when the view is closed (a click handler is not a place where an effect can be made).
	const stops = new SvelteMap<ViewController, () => void>();
	function makeView(): ViewController {
		let view!: ViewController;
		const stop = $effect.root(() => {
			view = new ViewController(app);
		});
		stops.set(view, stop);
		return view;
	}

	// The views' effects outlive the page's own (they are in roots of their own): stop what is left when the page goes (a hot reload, a route change).
	$effect(() => () => stops.forEach((stop) => stop()));

	// The views are put back from the workspace once it and the list of recordings have been read; until then there are none to draw. With
	// nothing kept (a first start, a browser, a workspace that cannot be read) it is the page as it always was: one view.
	let cards = $state<ViewController[]>([]);
	let restoring = $state(true);
	let activeIndex = $state(0);
	let columns = $state<Columns>('auto');
	let workspaceName = DEFAULT_NAME;
	/** The server keeps a workspace (the desktop's does). */
	let kept = $state(false);
	const asked = getWorkspace();
	let restoreStarted = false;

	async function putBack() {
		const got = await asked;
		kept = got?.enabled === true;
		const snap: Snapshot | null = kept ? fromWire(got?.workspace) : null;
		if (snap && snap.cards.length > 0) {
			workspaceName = snap.name;
			columns = columnsFromText(snap.columns);
			// a view on another source needs that source's recordings listed before it can be put back
			const names = new Set(snap.cards.map((c) => sourceOfRef(c.recording)).filter((n) => n !== ''));
			await Promise.all([...names].map((n) => app.loadSource(n)));
			const have = new Set([app.items, ...[...names].map((n) => app.itemsOf(n))].flat().map((i) => i.id));
			const made = snap.cards.map((c) => {
				const v = makeView();
				v.shown = fromNames(c.tracks);
				v.tracksDefaulted = true; // the view's own choice is not the settings file's to replace
				// a folder that could not be listed (a drive not plugged in) says nothing of its recordings: the view keeps its recording
				if (c.recording !== null && (app.itemsError || app.sourceErrors[sourceOfRef(c.recording)] || have.has(c.recording))) {
					v.putBack(c);
				} else if (c.recording !== null) {
					// not in the folder any more: the view keeps its place, empty, and says which recording it was on
					v.missing = c.recording;
				}
				return v;
			});
			cards = made;
			activeIndex = snap.active;
		} else {
			cards = [makeView()];
		}
		restoring = false;
	}
	$effect(() => {
		if (!restoreStarted && (app.itemsLoaded || app.itemsError)) {
			restoreStarted = true;
			untrack(() => void putBack());
		}
	});

	/** What the workspace would be if it were kept now. */
	let wire = $derived(restoring || !kept ? null : JSON.stringify(toWire(workspaceName, columns, activeIndex, cards.map((c) => c.cardState()))));
	let keptWire = '';
	const SETTLE_MS = 800;
	let retry: ReturnType<typeof setTimeout> | undefined;
	async function keep(json: string, keepalive = false) {
		clearTimeout(retry);
		const r = await putWorkspace(json, keepalive);
		if (r.kept) keptWire = json;
		else if (r.refused) kept = false;
		// not kept, and not for want of a place to keep it (a full disk, a server that was restarting): again in a few seconds, even if
		// nothing changes, so that the last state is not lost for want of one more change
		else retry = setTimeout(() => wire !== null && wire !== keptWire && void keep(wire), 5000);
	}
	// kept when the state has settled (a short while after the last change), not on every move of the cursor
	$effect(() => {
		const json = wire;
		if (json === null || json === keptWire) return;
		const timer = setTimeout(() => void keep(json), SETTLE_MS);
		return () => clearTimeout(timer);
	});
	app.flushWorkspace = async () => {
		if (wire !== null && wire !== keptWire) await keep(wire);
	};
	let innerWidth = $state(1200);
	let askCloseView = $state<ViewController | null>(null);

	let active = $derived(cards[Math.min(activeIndex, cards.length - 1)]);
	let dirtyCards = $derived(cards.filter((c) => c.dirty));
	/** While printing, the layout is the one on screen, held (the sheet's width must not re-flow the lanes): its width and its columns. */
	let printLayout = $state<{ width: number; cols: number } | null>(null);
	let cols = $derived(printLayout?.cols ?? columnsFor(cards.length, columns, innerWidth));

	$effect(() => {
		app.cards = cards;
	});

	/** Another view of the recording that is on show: the same tracks, a fresh timeline, no cursor, to be moved to somewhere else. */
	function addView() {
		if (cards.length >= MAX_CARDS) return;
		const next = makeView();
		next.selected = active.selected;
		next.shown = new Set(active.shown);
		next.tracksDefaulted = true;
		cards = [...cards, next];
		activeIndex = cards.length - 1;
	}

	function removeView(card: ViewController) {
		const i = cards.indexOf(card);
		if (i < 0 || cards.length < 2) return;
		activeIndex = nextActive(activeIndex, i, cards.length);
		cards = cards.filter((c) => c !== card);
		stops.get(card)?.();
		stops.delete(card);
	}

	/** Closing a view with edits not saved asks first, as closing the window does. */
	function closeView(card: ViewController) {
		if (card.dirty) askCloseView = card;
		else removeView(card);
	}

	// The shell asked the window to close: at once if nothing is unsaved, otherwise the question.
	app.onShellClose = () => {
		if (dirtyCards.length === 0) return app.tellShell('/__shell/close');
		app.tellShell('/__shell/ask'); // the reader has it now: no time limit
		app.askClose = true;
	};

	/** Closing or reloading the page with edits unsaved in any view: the browser's own warning, which cannot be worded. */
	function warnBeforeLeaving(event: BeforeUnloadEvent) {
		if (dirtyCards.length === 0) return;
		event.preventDefault();
		event.returnValue = '';
	}

	const plural = (n: number, one: string, many: string) => (n === 1 ? one : many);

	/** What the last Print or Export did, in words, for the bar; it fades after a while. */
	let note = $state<string | null>(null);
	let noteTimer: ReturnType<typeof setTimeout> | undefined;
	function say(text: string) {
		note = text;
		clearTimeout(noteTimer);
		noteTimer = setTimeout(() => (note = null), 12_000);
	}

	/**
	 * The page for the printer: the light theme (the canvases redraw for it), every view as wide as it is on screen but scaled to the sheet
	 * (a zoom on the page, so that no lane changes its width: a canvas that is resized is cleared and not redrawn, and a lane's labels
	 * are placed in the pixels of its width), and under each view its legend. It is put back by `afterprint`; a web view that returns from
	 * `print()` at once, with the dialog still open, is put back when its window is focused again.
	 */
	const PRINT_WIDTH_PX = 960; // a landscape A4 or Letter sheet less its margins, at 96 dpi
	let printedAt = 0;
	async function frames(n: number) {
		for (let i = 0; i < n; i++) await new Promise((done) => requestAnimationFrame(done));
	}
	async function print() {
		if (app.printing) return;
		const width = document.querySelector('main')?.clientWidth ?? 0;
		printLayout = { width, cols };
		app.printing = true;
		document.documentElement.style.zoom = width > PRINT_WIDTH_PX ? String(PRINT_WIDTH_PX / width) : '';
		await tick();
		await frames(3); // the canvases have been redrawn in the light theme
		printedAt = performance.now();
		window.print();
	}
	function endPrint() {
		if (!app.printing) return;
		app.printing = false;
		printLayout = null;
		document.documentElement.style.zoom = '';
	}
	function focusBack() {
		if (app.printing && performance.now() - printedAt > 500) endPrint();
	}
	const isPrintKey = (e: KeyboardEvent) => (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'p';

	/** What every view shows, as one CSV table, to a file: the desktop's Save dialog, or a download in a browser. */
	async function exportCsv() {
		const views = cards.map((c, i) => c.exportSource(i + 1)).filter((v) => v !== null);
		if (views.length === 0) return say('Nothing to export yet: no recording is open.');
		const rows = exportRows(views);
		const what = `${rows.length.toLocaleString()} ${plural(rows.length, 'row', 'rows')} from ${views.length} ${plural(views.length, 'view', 'views')}`;
		try {
			const r = await saveFile(csvName(new Date()), CSV_MIME, toCsv(rows));
			say(r.how === 'cancelled' ? 'Export cancelled.' : r.how === 'shell' ? `Saved ${what} to ${r.path}.` : `Downloaded ${r.name}: ${what}.`);
		} catch (e) {
			say(`The export failed: ${e instanceof Error ? e.message : String(e)}`);
		}
	}
	let totalUnsaved = $derived(dirtyCards.reduce((n, c) => n + c.unsaved, 0));
	let closeBody = $derived(
		dirtyCards.length === 1
			? `${totalUnsaved} ${plural(totalUnsaved, 'edit is', 'edits are')} not saved. Closing the window drops ${plural(totalUnsaved, 'it', 'them')}.`
			: `${totalUnsaved} edits in ${dirtyCards.length} views are not saved. Closing the window drops them.`
	);
	let closeChoices = $derived([
		...(dirtyCards.length === 1
			? [{ value: 'save', label: 'Save first', hint: 'Then close the window again.' }]
			: dirtyCards.map((c, i) => ({ value: `save:${i}`, label: `Save ${c.selected ?? 'the view'}`, hint: `${c.unsaved} ${plural(c.unsaved, 'edit', 'edits')}; then close the window again.` }))),
		{ value: 'discard', label: 'Close without saving' }
	]);
</script>

<svelte:window
	bind:innerWidth
	onkeydown={(e) => {
		if (isPrintKey(e)) {
			e.preventDefault();
			print();
		} else active?.onKeydown(e);
	}}
	onbeforeunload={warnBeforeLeaving}
	onpagehide={() => wire !== null && wire !== keptWire && void keep(wire, true)}
	onafterprint={endPrint}
	onfocus={focusBack}
	onresize={() => cards.forEach((c) => c.labelPopup && c.popupTick++)}
	onscrollcapture={() => cards.forEach((c) => c.labelPopup && c.popupTick++)}
	oncontextmenu={(e) => active?.onContextMenu(e)}
/>

<main style:width={printLayout ? `${printLayout.width}px` : null} style:max-width={printLayout ? 'none' : null}>
	<AppBar
		themeMode={app.themeMode}
		onTheme={app.setTheme}
		bind:columns
		showColumns={cards.length > 1}
		canAdd={!restoring && cards.length < MAX_CARDS}
		onAdd={addView}
		onKeys={() => (app.helpOpen = true)}
		maxViews={MAX_CARDS}
		{note}
		onPrint={print}
		onExport={exportCsv}
	/>

	<div class="cards" style="grid-template-columns: repeat({cols}, minmax(0, 1fr))">
		{#each cards as card, i (card)}
			<ViewCard
				bind:view={cards[i]}
				active={card === active}
				solo={cards.length === 1}
				f0Lane={app.f0Lane}
				boundaryLines={app.boundaryLines}
				durationUnit={app.durationUnit}
				hover={app.hover}
				onActivate={() => (activeIndex = i)}
				onClose={() => closeView(card)}
			/>
		{/each}
	</div>
</main>

<KeyHelp open={app.helpOpen} onClose={() => (app.helpOpen = false)} />
<ChoiceDialog
	open={app.askClose}
	title="Close with unsaved edits?"
	body={closeBody}
	cancelPrimary
	note="Cancel keeps the window open and the edits as they are."
	choices={closeChoices}
	onChoose={(v) => {
		app.askClose = false;
		if (v === 'save') void dirtyCards[0]?.saveEdits();
		else if (v.startsWith('save:')) void dirtyCards[Number(v.slice(5))]?.saveEdits();
		else if (v === 'discard') app.tellShell('/__shell/close');
	}}
	onClose={() => (app.askClose = false)}
/>
<ChoiceDialog
	open={askCloseView !== null}
	title="Close this view with unsaved edits?"
	body={askCloseView ? `${askCloseView.unsaved} ${plural(askCloseView.unsaved, 'edit is', 'edits are')} not saved in this view. Closing it drops ${plural(askCloseView.unsaved, 'it', 'them')}.` : ''}
	cancelPrimary
	note="Cancel keeps the view and the edits as they are."
	choices={[
		{ value: 'save', label: 'Save first', hint: 'Then close the view.' },
		{ value: 'discard', label: 'Close without saving' }
	]}
	onChoose={async (v) => {
		const card = askCloseView;
		askCloseView = null;
		if (!card) return;
		if (v === 'save') {
			await card.saveEdits();
			if (!card.dirty) removeView(card);
		} else if (v === 'discard') removeView(card);
	}}
	onClose={() => (askCloseView = null)}
/>

<style>
	/* The sheet: landscape, since a lane is wide; the margins are the browser's to print inside */
	@page {
		size: landscape;
		margin: 10mm;
	}
	/* The page is as wide as the window, since the lanes want the room; the views are laid out in a grid inside it. */
	main {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
		padding: 1.25rem;
		max-width: 1800px;
		margin: 0 auto;
	}
	@media (max-width: 640px) {
		main {
			padding: 0.6rem;
			gap: 0.5rem;
		}
	}
	/* On paper: the page as it is, without the window's own controls (the bar and the cards mark theirs), as wide as the sheet. */
	@media print {
		main {
			max-width: none;
			padding: 0;
		}
		/* A card whole, whatever the columns were on screen */
		.cards {
			align-items: start;
		}
		.cards {
			gap: 0.75rem;
		}
	}
	.cards {
		display: grid;
		gap: 1.5rem 1.25rem;
		align-items: start;
	}
</style>

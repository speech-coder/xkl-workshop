<script lang="ts">
	import type { ViewController, PopupTarget } from '../view/controller.svelte';
	import WaveformLane from './WaveformLane.svelte';
	import TierLane from './TierLane.svelte';
	import { recordingName } from '../tiers/newannotation';
	import NewAnnotation from './NewAnnotation.svelte';
	import AnnotateDialog from './AnnotateDialog.svelte';
	import Source from './Source.svelte';
	import PropertiesDialog from './PropertiesDialog.svelte';
	import { bareReason, canMakeAnother, newAnnotationButton, toolbarShown } from '../tiers/bare';
	import LaneMenu from './LaneMenu.svelte';
	import LaneDialog from './LaneDialog.svelte';
	import { deleteLaneQuestion, renameLaneQuestion, rulesNaming, suggestions as laneSuggestions } from '../tiers/lanes';
	import PointLane from './PointLane.svelte';
	import TimeLane from './TimeLane.svelte';
	import FormantLane from './FormantLane.svelte';
	import TraceLane from './TraceLane.svelte';
	import { F0_LANE_DEFAULTS, type F0Lane } from '../trace/f0lane';
	import { f0Axis } from '../trace/trace';
	import { trackOffset } from '../tiers/trackoffset';
	import BoundaryLines from './BoundaryLines.svelte';
	import SideShade from './SideShade.svelte';
	import SignalTip from './SignalTip.svelte';
	import { HOVER_DEFAULTS, type HoverSetting } from '../tiers/hoverplace';
	import { spanText as spanOf, type DurationUnit } from '../tiers/duration';
	import { BOUNDARY_LINES_DEFAULTS, type BoundaryLinesSetting } from '../tiers/focuslines';
	import DetailLane from './DetailLane.svelte';
	import TracksMenu from './TracksMenu.svelte';
	import EditToolbar from './EditToolbar.svelte';
	import LabelPopup from './LabelPopup.svelte';
	import AnnotationPane from './AnnotationPane.svelte';
	import { hasFrequencyColumn, toggle as toggleTrack } from '../tracks/tracks';
	import GoToTime from './GoToTime.svelte';
	import SearchBar from './SearchBar.svelte';
	import { position } from '../tiers/search';
	import { wideSummary } from '../tiers/replacewide';
	import { describe as describeIssue } from '../tiers/nesting';
	import CheckBar from './CheckBar.svelte';
	import { linkedChoices, promptFor } from '../tiers/remove';
	import ChoiceDialog from './ChoiceDialog.svelte';
	import { noEdits, canUndo, canRedo, editCount, labelProblem, intervalLabelProblem } from '../tiers/edits';
	import { otherOf } from '../tiers/endmark';
	import SpectrumLane from './SpectrumLane.svelte';
	import { envelopeMode } from '../spectrum/plot';
	import SpectrogramLane from './SpectrogramLane.svelte';
	import PrintLegend from './PrintLegend.svelte';
	import { sampleToMs, sampleToSeconds } from '../timeline/timeline';
	import { audioUrl } from '../api/client';
	import SoundReset from './SoundReset.svelte';
	import { audioHint } from '../audio/hint';
	import { carriesAudioHint } from '../audio/hint';

	/**
	 * One recording's view, as it is today and as it will be several times (design 15, WR2): the header with the recording, the lanes and
	 * the readings, the annotation pane, the popups and the questions it asks. It is given a controller (lib/view/controller.svelte.ts),
	 * which holds all of its state and what is done to it, and draws it; the page that hosts it has nothing else to do.
	 *
	 * It imports nothing from SvelteKit (W17): a component, a controller to draw, and what it needs from the library.
	 */
	// Bindable, because the card binds parts of the controller to the components it draws (`bind:query={view.query}`), and Svelte asks that the
	// owner of what is bound says so: the host binds it (`<ViewCard bind:view />`), and so must a host of several, one binding for each card.
	// The card does not assign `view` itself; a controller is replaced by making another and giving it to a card.

	/** What a blank label is called in a question. */
	const shownLabel = (s: string) => (s === '' ? '(no label)' : s);
	// where an interval runs, on a card of the boundary popup (design 22): "312–2252 ms · 1.94 s", the length as the hover label writes it
	const spanText = (from: number, to: number) => spanOf(from, to, view.timeline.sampleRate, durationUnit);
	/** The delete question's answers: delete (here, or with what is linked in other lanes), and for an interval its merges with the neighbours. */
	function deleteChoices() {
		const ask = view.askDelete;
		if (!ask) return [];
		const linked = linkedChoices(ask.plan);
		const own =
			ask.plan.linked.length > 0
				? [
						{ value: 'linked', label: linked.withLinked.label, hint: linked.withLinked.hint },
						{ value: 'here', label: linked.here.label, hint: linked.here.hint }
					]
				: [{ value: 'here', label: 'Delete', hint: 'One step: Undo puts it back.' }];
		const merge = 'The labels are kept as you choose: you are asked which, if they differ.';
		return [
			...own,
			...(view.mergeSides.before ? [{ value: 'mergeBefore', label: 'Merge with the one before', hint: merge }] : []),
			...(view.mergeSides.after ? [{ value: 'mergeAfter', label: 'Merge with the one after', hint: merge }] : [])
		];
	}

	let {
		view = $bindable(),
		active = true,
		solo = true,
		onActivate = () => {},
		onClose = () => {},
		f0Lane = F0_LANE_DEFAULTS,
		boundaryLines = BOUNDARY_LINES_DEFAULTS,
		durationUnit = 'auto',
		hover = HOVER_DEFAULTS
	}: {
		view: ViewController;
		/** This is the card the keyboard acts on (drawn with a line round it, when there is more than one). */
		active?: boolean;
		/** It is the only card: nothing to close, and no line round it. */
		solo?: boolean;
		/** Something in it was pressed or took the focus: the host makes it the active card. */
		onActivate?: () => void;
		onClose?: () => void;
		/** How tall the F0 lane is and what its axis spans (design 19, §2). */
		f0Lane?: F0Lane;
		/** The lines from the chosen lane's boundaries over the signal (design 19, §1). */
		boundaryLines?: BoundaryLinesSetting;
		/** The unit of an interval's length in the hover label (design 19, §3.1). */
		durationUnit?: DurationUnit;
		/** The tip over the signal and the shade of its span (design 19, §3.2). */
		hover?: HoverSetting;
	} = $props();

	// An annotation area with nothing to edit still has its toolbar, and offers making an annotation.
	let laneCount = $derived(view.labelTiers.length + view.pointTiers.length);
	let bare = $derived(bareReason({ selected: !!view.selected, loaded: view.tiersLoaded, failed: !!view.tiersError, sets: view.tierSets.length, lanes: laneCount }));
	let newButton = $derived(newAnnotationButton({ saving: view.saving, open: view.newOpen }));
	let another = $derived(canMakeAnother({ canCreate: view.canCreate, sets: view.tierSets.length, readOnly: view.setReadOnly }));

	// The card measures its own width, at the boundary: a card narrower than a window reflows by its own width, not the window's. (Not a
	// container query: that makes the card the containing block of everything fixed inside it, the label popup among them.)
	// an edit ends a run: its record and the region it made go (the controller cannot see edits happen, it sees them here)
	$effect(() => view.dropStaleRun());
	// Where the tracks begin inside the signal stack, measured: a lane's name column is its flex-basis plus padding and
	// borders, so it is not GUTTER_PX. The overlays (boundary lines, the span shade) are placed from this, so that they
	// fall on the tracks' own pixels. Re-measured whenever the stack or the track is resized.
	let stackEl = $state<HTMLElement>();
	let trackLeft = $state(view.GUTTER_PX);
	$effect(() => {
		if (!stackEl) return;
		const el = stackEl;
		const measure = () => {
			const left = trackOffset(el);
			if (left !== null && Math.abs(left - trackLeft) > 0.01) trackLeft = left;
		};
		measure();
		// A font size, a zoom, a theme or a card shown again moves the tracks without changing the lane width.
		if (typeof ResizeObserver === 'undefined') return;
		const ro = new ResizeObserver(measure);
		ro.observe(el);
		const track = el.querySelector('[data-signal]');
		if (track) ro.observe(track);
		return () => ro.disconnect();
	});
	let width = $state(0);
	/** Not the card the keyboard acts on, and not alone on the page. */
	let inactive = $derived(!active && !solo);
	/** The press that made this card active is not also a click in its lanes. */
	let swallowed = false;
	/** The press now going on began on a card that was not active. */
	let pressedInactive = false;
	let swallowTimer: ReturnType<typeof setTimeout> | undefined;

	// Under WSLg (the shell gives a hint only there) Reset sound is always at hand: a stuck sound is not always noticed (W157).
	let wslg = $state(false);
	void audioHint().then((hint) => (wslg = hint !== ''));
	const soundReset = (text: string, ok: boolean) => {
		if (ok) view.sayKey(text);
		else view.error = text;
	};
	$effect(() => view.followSoundReset());
</script>


<section class="card" class:active={active && !solo} class:wide={width >= 1100} bind:this={view.root} bind:clientWidth={width} onpointerdowncapture={(e) => {
			pressedInactive = inactive; // before the press makes this the active card
			swallowed = false;
			// closing a card is not working in it: the card that was active stays so
			if ((e.target as Element | null)?.closest?.('.close-view')) return;
			onActivate();
		}} onfocusin={onActivate} aria-label="View of {view.selected ?? 'a recording'}">
	<header>
		<Source items={view.items} selected={view.selected} sources={view.sources} source={view.sourceName} onSource={view.chooseSource} onCancel={view.resetSource} onAdd={view.canAddSource ? view.addFolderFromDialog : null} error={view.sourceError} addError={view.folderError} maxRecordMinutes={view.maxRecordMinutes} onRecordSaved={view.recordingSaved} onChoose={view.chooseRecording} previewUrl={audioUrl} />
		<span class="meta">
			{view.timeline.sampleRate.toLocaleString()} Hz ·
			{sampleToSeconds(view.timeline, view.timeline.totalSamples).toFixed(2)} s ·
			{view.timeline.samplesPerPixel.toFixed(1)} samples/px
		</span>
		<TracksMenu shown={view.shown} bind:open={view.tracksMenuOpen} onToggle={(t) => view.setShown(toggleTrack(view.shown, t))} onPreset={(tracks) => view.setShown(new Set(tracks))} />
		{#if another && view.selected}
			<!-- Making another annotation is about the recording, not about a lane, so it is here and not among the lane's tools -->
			<button
				type="button"
				class="xk-button xk-small new"
				aria-label="New annotation"
				aria-disabled={newButton.off ? 'true' : undefined}
				title={newButton.title}
				onclick={() => !newButton.off && (view.newOpen = true)}
			>
				+ New annotation…
			</button>
		{/if}
		{#if wslg && !(view.shown.has('annotations') && toolbarShown({ lanes: laneCount, bare, canCreate: view.canCreate }))}
			<!-- with no editing toolbar on the page, it is here -->
			<SoundReset onReset={soundReset} />
		{/if}
		{#if !solo}
			<button class="xk-button xk-small close-view" type="button" aria-label="Close this view" title="Close this view" onclick={onClose}>×</button>
		{/if}
	</header>

	<!-- What is said for a while floats over what is below the header: nothing on the page moves for it. -->
	<div class="notices">
		{#if view.error}<p class="error" role="alert">
				{view.error}{#if carriesAudioHint(view.error)}{@const shown = view.error}<SoundReset
						onReset={(text, ok) => {
							// A good reset is news, not an error: it goes where the keys' messages go; a failed one takes the red message's place.
							// Only the message it was pressed on is replaced: one that came meanwhile (a failed save) stays, and the answer passes.
							if (ok || view.error !== shown) {
								if (view.error === shown) view.error = null;
								view.sayKey(text);
							} else view.error = text;
						}}
					/>{/if}<button class="xk-button xk-small dismiss" type="button" aria-label="Dismiss this message" title="Dismiss" onclick={() => (view.error = null)}>×</button>
			</p>{/if}
		{#if view.keyMessage}<p class="hint" role="status" data-key-message>{view.keyMessage}</p>{/if}
	</div>
	{#if view.missing}<p class="hint problem" role="note">The recording {view.missing} is not in the folder any more. Choose another from the list; this view keeps its place until you do.</p>{/if}

	{#if view.selected}
		<!-- One wheel handler for the whole stack: every lane shows the same
		     instant, so every lane should answer the wheel. -->
		<!-- Two columns: time on the left, frequency on the right.
		     They are NOT equal. The left column's lanes are time axes whose
		     resolution IS their width - the spectrogram asks for one frame per
		     pixel - while the right column's plots are frequency against dB
		     and want height instead. Below the breakpoint the grid collapses
		     to one column: at phone width, two of anything is two things too
		     narrow to read.

		     One wheel and one click handler for the whole grid, since every
		     panel shows the same instant. -->
		<!-- With several cards, only the active one answers the wheel and the pointer in its lanes: the first press on another card makes it the
		     active one and does nothing else, so that comparing time slices cannot move the wrong cursor. -->
		<div
			class="workspace"
			class:single={!hasFrequencyColumn(view.shown)}
			onwheel={(e) => !inactive && view.onWheel(e)}
			onpointerdown={(e) => view.notePress(e)}
			onpointerdowncapture={(e) => {
				if (!pressedInactive) return;
				swallowed = true;
				// a press with no click after it (a right button, a drag let go elsewhere) must not eat a later click
				clearTimeout(swallowTimer);
				swallowTimer = setTimeout(() => (swallowed = false), 1000);
				e.stopPropagation();
			}}
			onclickcapture={(e) => {
				if (!swallowed) return;
				// the click of the press that made this the active card: not a click in a lane, nor on a label, a lane's name or its menu
				swallowed = false;
				e.stopPropagation();
				e.preventDefault();
			}}
			onclick={(e) => view.onLaneClick(e)}
			role="presentation"
		>
			<div class="lanes">
				<!-- The signal tracks are one stack, so that the lines from the chosen lane's boundaries are one layer over all of them. -->
				<div class="signal-stack" bind:this={stackEl} onpointermove={view.onSignalMove} onpointerleave={view.onSignalLeave} role="presentation">
						<WaveformLane
						bind:this={view.waveform}
						audioUrl={audioUrl(view.selected)}
						timeline={view.timeline}
						gutter="{view.GUTTER_PX}px"
						themeKey={view.drawKey}
						decoded={view.decoded}
						error={view.decodeError}
						onTrackWidth={view.setLaneWidth}
						onPlayError={view.playError}
						windowSamples={Math.round((view.SLICE_WINDOW_MS * view.timeline.sampleRate) / 1000)}
						cursorSample={view.cursorSample}
						endSample={view.intervalEnd ? otherOf(view.intervalEnd) : null}
						selectionStart={view.selectionStart}
						selectionEnd={view.selectionEnd}
						spanReadout={view.spanReadout}
						onPress={view.pressSpan}
						onDrag={view.dragSpan}
						onRelease={view.releaseSpan}
						onAbort={view.abortSpan}
						onDouble={view.doubleClickWave}
					/>

					<TimeLane
						timeline={view.timeline}
						width={view.laneWidth}
						cursorSample={view.cursorSample}
						endSample={view.intervalEnd ? otherOf(view.intervalEnd) : null}
						gutter="{view.GUTTER_PX}px"
					/>

					{#if view.shown.has('spectrogram')}
						<!-- Not asked before the manifest has set the timeline: its placeholder has a rate of its own, and a request made with it is refused by the service. -->
						<SpectrogramLane
							item={view.pcmRate ? view.selected : null}
							timeline={view.timeline}
							width={view.laneWidth}
							cursorSample={view.cursorSample}
							endSample={view.intervalEnd ? otherOf(view.intervalEnd) : null}
							gutter="{view.GUTTER_PX}px"
							themeKey={view.drawKey}
							rangeDb={view.gramRangeDb}
							windowMs={view.gramWindowMs}
							onGram={view.onGram}
						/>
					{/if}

					{#if view.shown.has('f0')}
						<!-- gapBelow={0}: 0 Hz is UNVOICED, a reading and not a hole.
						     Drawn as a pitch it would sit on the floor of the lane;
						     drawn through, it would connect the pitch before a silence
						     to the pitch after and invent a glide nobody spoke. The
						     line has to break. -->
						<TraceLane
							name="f0"
							layer={view.f0Layer}
							timeline={view.timeline}
							width={view.laneWidth}
							cursorSample={view.cursorSample}
							endSample={view.intervalEnd ? otherOf(view.intervalEnd) : null}
							gutter="{view.GUTTER_PX}px"
							unit="Hz"
							gapBelow={0}
							height={f0Lane.height}
							axis={f0Axis(view.f0Layer?.values ?? [], f0Lane.axis)}
							themeKey={view.drawKey}
							note={view.f0Layer ? null : 'No F0 layer — this DSP service does not offer one.'}
						/>
					{/if}

					{#if view.shown.has('energy')}
						<TraceLane
							name="energy"
							layer={view.energyLayer}
							timeline={view.timeline}
							width={view.laneWidth}
							cursorSample={view.cursorSample}
							endSample={view.intervalEnd ? otherOf(view.intervalEnd) : null}
							gutter="{view.GUTTER_PX}px"
							unit="dB"
							themeKey={view.drawKey}
							note={view.energyLayer ? null : 'No energy layer.'}
						/>
					{/if}

					<BoundaryLines
						samples={view.shown.has('annotations') ? view.chosenSamples : []}
						timeline={view.timeline}
						width={view.laneWidth}
						gutter="{trackLeft}px"
						nearSample={view.cursorSample}
						setting={boundaryLines}
					/>
					{#if view.popupSides}
						<SideShade lit={view.popupSides.lit} dim={view.popupSides.dim} timeline={view.timeline} width={view.laneWidth} gutter="{trackLeft}px" />
					{/if}
					<SignalTip
						item={view.shown.has('annotations') && !inactive ? view.tipItem : null}
						sample={inactive ? null : view.signalSample}
						reading={inactive ? null : view.signalReading}
						pointer={view.signalPointer}
						timeline={view.timeline}
						width={view.laneWidth}
						gutter="{trackLeft}px"
						{durationUnit}
						tip={hover.overSignal}
						shade={hover.shadeSpan && !view.popupSides}
					/>
				</div>

				<!-- Placeholder: labels read from the Praat sidecars for
				     display only. Nothing here mints an identifier - that is
				     the importer's decision (O1), and W8 records that ids
				     cannot be retrofitted. -->
				<AnnotationPane shown={view.shown.has('annotations')}>
					{#snippet toolbar()}
						{#if toolbarShown({ lanes: laneCount, bare, canCreate: view.canCreate })}
					<EditToolbar
							bare={bare}
							onSoundReset={wslg ? soundReset : null}
							editMode={view.editMode && bare === null}
							readOnly={view.setReadOnly}
							saving={view.saving}
							canUndo={canUndo(view.edits)}
							canRedo={canRedo(view.edits)}
							merge={view.merge}
							palette={view.palette}
							activeTool={view.currentTool}
							onTool={view.selectTool}
							dirty={view.dirty}
							editCount={editCount(view.edits)}
							saveNote={view.saveNote}
							autosave={view.autosave}
							laneName={view.editMode && view.editLane !== null ? (view.laneName(view.editLane) ?? null) : null}
							runSize={view.selectedRun?.intervals.length ?? 0}
							findOpen={view.searchOpen}
							nestingOpen={view.nestingOpen}
							nestingPairs={view.nestingPairs}
							nestingCount={view.nestingIssues.length}
							outside={view.outside.map((v) => ({ lane: v.lane, label: v.item.label, ms: v.item.start * 1000, reason: v.reason }))}
							unreadable={view.unreadable.map((i) => i + 1)}
							settingsError={view.settingsError}
							bind:popupOpen={view.toolbarPopupOpen}
							onMode={view.setEditMode}
							onUndo={() => view.undoLabel(false)}
							onRedo={() => view.undoLabel(true)}
							onMerge={view.mergeSelected}
							onFind={() => (view.searchOpen ? view.closeSearch() : view.openSearch())}
							onNesting={() => (view.nestingOpen ? view.closeNesting() : view.openNesting())}
							onSave={() => void view.saveEdits()}
							onGoTo={(i) => view.goToOutside(view.outside[i])}
							lanes={view.shown.has('annotations') ? view.viewLanes : []}
							chosenLane={view.chosenLane}
							onChooseLane={view.chooseViewLane}
						/>
						{/if}
					{/snippet}
					{#snippet bars()}
						{#if view.labelTiers.length || view.pointTiers.length}
					{#if view.nestingOpen && view.nestingPairs > 0}
						<CheckBar
							label="Nesting"
							summary={view.nestingSummary()}
							sentence={view.nestingCurrent ? describeIssue(view.nestingCurrent, view.timeline.sampleRate) : null}
							enforced={view.nestingEnforced}
							bind:zoom={view.nestingZoom}
							onStep={view.stepNesting}
							onClose={view.closeNesting}
						/>
					{/if}
					{#if view.searchOpen}
						<SearchBar
							bind:this={view.searchBar}
							bind:query={view.query}
							bind:zoom={view.searchZoom}
							bind:replacement={view.replacement}
							bind:scope={view.replaceScope}
							annotations={view.tierSets.length}
							editing={view.editMode}
							onReplace={view.replaceOne}
							onReplaceAll={view.replaceAll}
							onDelete={view.deleteMatch}
							onDeleteAll={view.deleteMatches}
							lanes={view.searchLanes.map((l) => l.name)}
							summary={position(view.matches, view.currentKey) + (view.searchNote ? ` · ${view.searchNote}` : '')}
							problem={view.searchProblem}
							onStep={view.stepSearch}
							onClose={view.closeSearch}
						/>
					{/if}
						{/if}
					{/snippet}
					{#snippet lanes()}
					<!-- One scroller for both kinds, sized against the viewport. An arbitrary number of tiers cannot all be on screen at once, and
					     the waveform, the spectrogram and the spectrum are what the page is FOR - so the annotation stack is the part that gives way. -->
					<div class="tiers" data-tier-scroll data-track="annotations">
					{#if view.labelTiers.length}
						<div class="tier-group">
							{#each view.labelTiers as tier, i (tier.name)}
								<TierLane
									name={tier.name}
									intervals={view.shownIntervals(tier)}
									timeline={view.timeline}
									cursorSample={view.cursorSample}
									endSample={view.intervalEnd ? otherOf(view.intervalEnd) : null}
									gutter="{view.GUTTER_PX}px"
									flushTop={i > 0}
									flushBottom={i < view.labelTiers.length - 1}
									active={view.steppingTier === tier.name}
									canStepBack={view.canStep(tier.name, -1)}
									canStepForward={view.canStep(tier.name, 1)}
									onStep={(d) => view.stepTier(tier.name, d, tier.item)}
									onMenu={view.editMode ? (x, y) => view.openLaneMenu(tier.name, x, y) : null}
									onContext={(iv) => view.labelIntervalByMouse(tier, iv)}
									onInsertAt={view.insertClicks && view.editLane === tier.item ? view.insertAtClick : null}
									onInsertSpan={view.insertClicks && view.editLane === tier.item ? view.insertSpan : null}
									onDeleteClick={view.deleteClicks && view.editLane === tier.item ? view.deleteAfterClick : null}
									onBoundaryOpen={(bd) => view.openBoundary(tier, bd.sample)}
									onBoundaryClick={view.deleteClicks && view.editLane === tier.item ? (bd) => view.askBoundary(tier.item, bd.sample) : null}
									onSelect={(iv) => view.selectLabel(tier, iv)}
									sides={view.popupSides?.item === tier.item ? view.popupSides : null}
									hotSample={view.labelPopup?.lane === tier.name ? Math.max(view.labelPopup.sample, Math.ceil(view.timeline.viewStartSample)) : null}
									runIds={view.runIdsOf(tier.item)}
									onRange={view.selectEdits && view.editLane === tier.item ? (a, c) => view.rangeSelect(tier, a, c) : null}
									onExtend={view.selectEdits && view.editLane === tier.item ? (iv) => view.extendRun(tier, iv) : null}
									onEdit={(iv) => view.editLabelByKey(tier, iv)}
									onEditCommit={(iv, text) => view.commitLabel(iv.id, text)}
									onEditCancel={view.cancelIntervalName}
									onEditKeep={view.keepIntervalName}
									onEditUnshown={view.intervalNameUnshown}
									boundaries={view.shownBoundaries(tier)}
									roomFor={view.roomOfBoundary(tier.item)}
									onBoundaryDrag={(bd, sample, alone) => view.dragBoundary(tier.item, bd, sample, alone)}
									locked={view.saving || view.editingId !== null}
									editState={!view.editMode ? 'off' : view.editLane === tier.item ? 'editing' : 'choose'}
									chosen={view.chosenLane === tier.item}
									durationUnit={durationUnit}
									onChoose={view.editMode ? null : () => view.toggleViewLane(tier.item)}
									onChooseEdit={() => view.chooseEditLane(tier.item)}
									onBoundaryMove={(bd, sample, alone) => view.moveTierBoundary(tier.item, bd.bound, sample, alone)}
								/>
							{/each}
						</div>
					{/if}

					<!-- Every point tier of the selected level. These were counted
					     and dropped, which showed two of the ten tiers in the
					     richest LaMIT file - and the eight missing ones are the
					     landmarks. -->
					{#if view.pointTiers.length}
						<div class="tier-group">
							{#each view.pointTiers as tier, i (tier.name)}
								<PointLane
									name={tier.name}
									points={tier.points}
									timeline={view.timeline}
									width={view.laneWidth}
									cursorSample={view.cursorSample}
									endSample={view.intervalEnd ? otherOf(view.intervalEnd) : null}
									gutter="{view.GUTTER_PX}px"
									themeKey={view.drawKey}
									onMenu={view.editMode ? (x, y) => view.openLaneMenu(tier.name, x, y) : null}
									flushTop={i > 0}
									flushBottom={i < view.pointTiers.length - 1}
									active={view.steppingTier === tier.name}
									canStepBack={view.canStep(tier.name, -1)}
									canStepForward={view.canStep(tier.name, 1)}
									onStep={(d) => view.stepTier(tier.name, d, tier.item)}
									onContext={(sample) => view.labelLandmarkByMouse(tier, sample)}
									onSelect={(sample) => {
										view.setActiveTier(tier.name, tier.item);
										view.selectLandmark(tier, sample);
										view.seek(sample);
										// the Delete tool: a click on a landmark of the lane being edited asks (a no-op in any other tool)
										if (view.editLane === tier.item) view.deleteAfterClick();
									}}
									dragLocked={view.deleteClicks}
									handles={view.selectEdits && view.editLane === tier.item ? view.landmarkHandles(tier) : null}
									onPointMoveAt={(index, sample) => view.moveLandmark(tier.item, index, sample)}
									onDouble={view.insertClicks || view.deleteClicks ? null : (sample) => view.labelLandmarkByMouse(tier, sample)}
									editState={!view.editMode ? 'off' : view.editLane === tier.item ? 'editing' : 'choose'}
									chosen={view.chosenLane === tier.item}
									onChoose={view.editMode ? null : () => view.toggleViewLane(tier.item)}
									onChooseEdit={() => view.chooseEditLane(tier.item)}
									selection={view.editLane === tier.item ? view.landmarkSelection(tier) : null}
									hotSample={view.labelPopup?.lane === tier.name ? Math.max(view.labelPopup.sample, Math.ceil(view.timeline.viewStartSample)) : null}
									onPointMove={(sample) => view.selectedPoint && view.moveLandmark(view.selectedPoint.item, view.selectedPoint.index, sample)}
									onPointDrag={(sample) => {
										if (sample === null) return view.restoreCursor();
										view.holdCursor();
										view.seek(sample, true);
									}}
									onEditCommit={(text) => view.selectedPoint && view.commitLandmarkLabel(view.selectedPoint.item, view.selectedPoint.index, text)}
									onEditCancel={view.cancelLandmarkLabel}
									onEditKeep={view.keepLandmarkLabel}
									onEditUnshown={view.landmarkLabelUnshown}
								/>
							{/each}
						</div>
					{/if}

					</div>
					{/snippet}
					{#snippet notes()}

					{#if view.tiersError}
						<p class="hint problem" role="alert">
							The annotations of this recording could not be read: {view.tiersError}
							<button type="button" onclick={() => view.selected && void view.loadTiers(view.selected)}>Try again</button>
						</p>
					{:else if view.selected && view.tiersLoaded && view.tierSets.length === 0 && !view.canCreate}
						<p class="hint" role="note">This recording has no annotation, and annotations cannot be made here: the hosted corpus is read-only.</p>
					{:else if view.selected && view.tiersLoaded && view.newOpen}
						<NewAnnotation
							schemas={view.schemasList}
							recording={recordingName(view.selected)}
							taken={view.tierSets.map((x) => x.variant)}
							busy={view.creating}
							error={view.createError ?? view.schemasError}
							hasAnnotation={view.tierSets.length > 0}
							onCreate={view.makeAnnotation}
							onCancel={() => ((view.newOpen = false), (view.createError = null))}
						/>
					{/if}
					{#if view.setReadOnly}
						<p class="hint readonly" role="note">Read-only: {view.setReadOnly}.</p>
					{/if}
					{#if view.tierSets[view.tierSetIndex]?.notes}
						<details class="hint import-notes">
							<summary>The import of this annotation changed some of it</summary>
							<p>{view.tierSets[view.tierSetIndex].notes}</p>
						</details>
					{/if}
					{#if view.tierSets.length > 1}
						<p class="hint">
							{view.tierSets.length} annotation levels ·
							<select value={view.tierSetIndex} onchange={(e) => { view.chooseSet(Number(e.currentTarget.value)); e.currentTarget.value = String(view.tierSetIndex); }}>
								{#each view.tierSets as set, i (set.source)}
									<option value={i}>{set.variant || set.source}{set.read_only ? ' (read-only)' : ''}</option>
								{/each}
							</select>
							· {view.labelTiers.length + view.pointTiers.length} tiers
						</p>
					{/if}
					{/snippet}
				</AnnotationPane>

				<!-- The readings moved to the right column, above the plot they
				     label. What stays here is how to drive the page, which
				     belongs under the lanes you drive it from - and only until
				     the first click, after which it is stale advice. A failed
				     slice says so in the spectrum panel instead, because that
				     is the analysis that did not happen. -->
				{#if !view.slice && !view.sliceNote}
					<p class="hint">Click a lane, or press <kbd>?</kbd> for the keyboard commands.</p>
				{/if}
			</div>

			{#if hasFrequencyColumn(view.shown)}
				<div class="lanes">
					{#if view.shown.has('formants')}
						<!-- Above the plot, not below the waveform. These numbers ARE
						     the peaks the plot marks - same array, same order, F1..Fn -
						     so reading a label and finding its arrow should not cost a
						     glance across the page. -->
						<!-- Always rendered, never {#if slice}. Vanishing was the
						     largest jump of all: within half a window of either end
						     there is no slice, so moving the cursor there removed the
						     lane and pulled the whole plot up the page. -->
						<FormantLane
							f0Hz={view.slice ? view.slice.f0_hz : null}
							peaks={view.slice?.peaks ?? []}
							rmsDb={view.slice?.rms_db ?? null}
							representation={view.slice?._manifest.representation ?? null}
							note={view.sliceNote}
							gutter="{view.GUTTER_PX}px"
							pinned={view.pinned}
							atMs={view.slice && view.cursorSample !== null ? sampleToMs(view.timeline, view.cursorSample) : null}
							onPin={view.togglePin}
							onClear={view.clearPins}
						/>
					{/if}

					{#if view.shown.has('slice')}
						<SpectrumLane
							dft={view.dftSlice?.spectrum ?? null}
							smoothed={view.smoothedSlice?.spectrum ?? null}
							lpc={view.lpcSlice?.spectrum ?? null}
							showSmoothed={view.envelopeShown.smoothed}
							showLpc={view.envelopeShown.lpc}
							onToggle={(which, on) => {
								// Two switches in, one mode out - through the same
								// mapping the flags came from, so the boxes and the
								// fetch can never disagree about what is on screen.
								view.mode = envelopeMode(
									which === 'smoothed' ? on : view.envelopeShown.smoothed,
									which === 'lpc' ? on : view.envelopeShown.lpc
								);
								view.refreshSlice();
							}}
							annotations={view.sliceCaptions}
							lpcCoefficients={view.lpcSlice ? view.lpcCoefficients : 0}
							peaksOn={view.lpcSlice ? 'lpc' : view.smoothedSlice ? 'smoothed' : 'none'}
							peaks={view.mode === 'none' ? [] : (view.slice?.peaks ?? [])}
							f0Hz={view.slice?.f0_hz ?? 0}
							pins={view.mode === 'none' ? view.pins.filter((p) => p.label === 'F0') : view.pins}
							sampleRate={view.timeline.sampleRate}
							windowMs={view.SLICE_WINDOW_MS}
							gutter="{view.GUTTER_PX}px"
							themeKey={view.drawKey}
							note={view.dftSlice ? null : (view.sliceNote ?? 'Click a lane to analyse that instant.')}
						/>
					{/if}

					{#if view.shown.has('detail')}
						<DetailLane
							decoded={view.decoded}
							sampleRate={view.timeline.sampleRate}
							totalSamples={view.timeline.totalSamples}
							cursorSample={view.cursorSample}
							windowSamples={Math.round((view.SLICE_WINDOW_MS * view.timeline.sampleRate) / 1000)}
							pins={view.pins}
							gutter="{view.GUTTER_PX}px"
							themeKey={view.drawKey}
						/>
					{/if}
				</div>
			{/if}
		</div>
	{/if}

	<!-- The name of what Insert just made, above the lane being edited, pointing at the cursor in it. -->
	{#if view.labelPopup && view.popupAnchor}
		{#key `${view.labelPopup.lane}:${view.labelPopup.target.kind}:${view.labelPopup.target.id}:${view.labelPopup.target.index}:${view.popupSerial}`}
			<LabelPopup
				title={view.labelPopup.title}
				at="{sampleToMs(view.timeline, view.labelPopup.sample).toFixed(0)} ms"
				what={view.labelPopup.what}
				text={view.labelPopup.text}
				fresh={view.labelPopup.fresh}
				anchor={view.popupAnchor}
				target={view.labelPopup.target}
				left={view.labelPopup.left ? { text: view.labelPopup.left.text, span: spanText(view.labelPopup.left.start, view.labelPopup.sample) } : null}
				span={view.labelPopup.left ? spanText(view.labelPopup.sample, view.labelPopup.end) : ''}
				problemOf={(text, t) => ((t as PopupTarget).kind === 'interval' ? intervalLabelProblem(text) : labelProblem(text))}
				playing={view.popupPlaying}
				sound={view.popupSound}
				onPlay={(which) => view.playPopup(view.labelPopup!.target, which)}
				onStop={view.popupClosed}
				onSide={view.setPopupSide}
				onSoundReset={view.popupSoundReset}
				boundary={view.popupBoundary}
				onMove={(ms) => view.movePopupBoundary(view.labelPopup!.target, ms)}
				onCommit={(text, t, left) => view.commitPopup(text, t as PopupTarget, left)}
				onMore={(text, t) => view.popupMore(text, t as PopupTarget)}
				readOnly={view.labelPopup.readOnly}
				onCancel={(t) => view.cancelPopup(t as PopupTarget)}
				onKeep={(t) => view.keepPopup(t as PopupTarget)}
			/>
		{/key}
	{/if}

	<!-- under the figure, on paper only -->
	<PrintLegend data={view.printing ? view.legendSource() : null} />
</section>

<ChoiceDialog
	open={view.askHide !== null}
	title="There are pending annotations"
	body="{view.unsaved} {view.unsaved === 1 ? 'edit is' : 'edits are'} not saved in this view, and hiding the annotation track takes their toolbar, with its Save, off the page."
	cancelPrimary
	note="Cancel keeps the annotation track and the edits as they are."
	choices={[{ value: 'undo', label: 'Undo the pending changes and hide the annotation track' }]}
	onChoose={(v) => (v === 'undo' ? view.confirmHide() : (view.askHide = null))}
	onClose={() => (view.askHide = null)}
/>
<ChoiceDialog
	open={view.askConflict !== null}
	title="The annotation was changed"
	body={view.askConflict
		? `${view.askConflict.source} is at revision ${view.askConflict.current} now: it was changed since this page read it (by another program, or by hand). Your edits were made on the older one and were not saved.`
		: ''}
	cancelPrimary
	note="Cancel keeps your edits; saving stays refused until you reload."
	choices={[{ value: 'reload', label: 'Reload it', hint: 'Reads the annotation as it is now and drops your unsaved edits to it.' }]}
	onChoose={(v) => {
		const ask = view.askConflict;
		view.askConflict = null;
		if (v === 'reload' && ask) void view.reloadAnnotation(ask.source);
	}}
	onClose={() => (view.askConflict = null)}
/>
{#if view.laneMenu && view.laneCommands}
	<LaneMenu lane={view.laneMenu.name} x={view.laneMenu.x} y={view.laneMenu.y} tools={view.laneCommands} onChoose={view.chooseLaneCommand} onClose={() => (view.laneMenu = null)} />
{/if}
<PropertiesDialog
	open={view.properties !== null}
	subject={view.properties?.subject ?? null}
	view={view.properties?.view ?? null}
	onBoundary={view.viewBoundary}
	waiting={view.saving ? 'Saving your edits. Try again in a moment.' : null}
	error={view.propertiesError}
	onEdit={() => (view.propertiesError = null)}
	onSubmit={view.commitProperties}
	onPlay={view.playAnnotate}
	onClose={view.closeProperties}
/>
<AnnotateDialog
	open={view.annotate !== null}
	gesture={view.annotate?.kind ?? 'span'}
	beginMs={view.annotate ? (view.annotate.begin / (view.timeline.sampleRate || 1)) * 1000 : 0}
	endMs={view.annotate ? (view.annotate.end / (view.timeline.sampleRate || 1)) * 1000 : 0}
	totalMs={(view.timeline.totalSamples / (view.timeline.sampleRate || 1)) * 1000}
	choices={view.annotateChoices}
	waiting={view.saving ? 'Saving your edits. Try again in a moment.' : null}
	blocked={view.laneBlocked}
	error={view.annotateError}
	busy={view.annotateBusy}
	onEdit={view.clearAnnotateError}
	onMarks={view.moveAnnotateMarks}
	onPlay={view.playAnnotate}
	onSubmit={view.submitAnnotate}
	onClose={view.closeAnnotate}
/>

<LaneDialog
	open={view.laneDialog !== null}
	mode={view.laneDialog?.mode ?? 'add'}
	lanes={view.allLanes.map((l) => l.name)}
	own={view.laneDialog?.name ?? null}
	ownKind={view.allLanes.find((l) => l.name === view.laneDialog?.name)?.kind ?? null}
	suggestions={laneSuggestions(
		view.schemasList.find((x) => x.id === view.tierSets[view.tierSetIndex]?.schema_id),
		view.allLanes.map((l) => l.name)
	)}
	nesting={view.laneDialog?.mode === 'properties' ? view.nestingFor(view.laneDialog.name) : null}
	schemaLane={view.schemaLaneFor(view.currentSchema)}
	ruleNotice={view.laneDialog?.mode === 'properties' ? rulesNaming(view.tierSets[view.tierSetIndex]?.rules, view.laneDialog.name ?? '') : []}
	error={view.laneError}
	busy={view.laneBusy}
	onSubmit={(r) => {
		const d = view.laneDialog;
		if (!d) return;
		// a rename is always asked about first, and says that it may break existing annotations
		if (d.mode === 'properties' && r.name !== (d.name ?? '')) {
			view.askRename = { r, from: d.name ?? '' };
			return;
		}
		void view.submitLane(r);
	}}
	onOpenFile={() => void view.openSchemaInEditor()}
	onClose={() => ((view.laneDialog = null), (view.laneError = null))}
/>
<ChoiceDialog
	open={view.askRename !== null}
	title={view.askRename ? renameLaneQuestion(view.askRename.from, view.askRename.r.name, view.askRename.r.inSchema ? (view.currentSchema?.name ?? null) : null).title : ''}
	body={view.askRename ? renameLaneQuestion(view.askRename.from, view.askRename.r.name, view.askRename.r.inSchema ? (view.currentSchema?.name ?? null) : null).body : ''}
	cancelPrimary
	note="Cancel keeps the name."
	choices={[{ value: 'rename', label: 'Rename the lane', hint: 'Saved at once; the annotation as it was is kept in its history.' }]}
	onChoose={(v) => {
		const a = view.askRename;
		view.askRename = null;
		if (v === 'rename' && a) void view.submitLane(a.r);
	}}
	onClose={() => (view.askRename = null)}
/>
<ChoiceDialog
	open={view.askLaneDelete !== null}
	title={view.askLaneDelete ? deleteLaneQuestion(view.askLaneDelete.name, view.askLaneDelete.kind, view.askLaneDelete.items, view.askLaneDelete.labelled).title : ''}
	body={view.askLaneDelete ? deleteLaneQuestion(view.askLaneDelete.name, view.askLaneDelete.kind, view.askLaneDelete.items, view.askLaneDelete.labelled).body : ''}
	cancelPrimary
	note="Cancel keeps the lane."
	choices={[{ value: 'delete', label: 'Delete the lane', hint: 'Saved at once; the annotation as it was is kept in its history.' }]}
	onChoose={(v) => {
		const a = view.askLaneDelete;
		view.askLaneDelete = null;
		if (v === 'delete' && a) void view.runLaneOp({ op: 'delete', name: a.name });
	}}
	onClose={() => (view.askLaneDelete = null)}
/>
<ChoiceDialog
	open={view.askMerge !== null}
	title={view.askMerge?.confirm ? `Merge "${shownLabel(view.askMerge.first)}" and "${shownLabel(view.askMerge.second)}"?` : 'Merge: which label is kept?'}
	body={view.askMerge?.confirm ? 'The boundary between them goes, and they are one interval.' : view.askMerge ? `The two intervals have different labels: "${view.askMerge.first}" and "${view.askMerge.second}".` : ''}
	choices={view.askMerge?.confirm
		? [{ value: 'first', label: 'Merge', hint: `One interval${view.askMerge.first || view.askMerge.second ? `, labelled "${view.askMerge.first || view.askMerge.second}"` : ', with no label'}. One step: Undo puts both back.` }]
		: view.askMerge
		? [
				{ value: 'first', label: `Keep "${view.askMerge.first}"`, hint: 'The label of the first interval.' },
				{ value: 'second', label: `Keep "${view.askMerge.second}"`, hint: 'The label of the second interval.' },
				...(view.askMerge.join ? [{ value: 'join', label: `Join: "${view.askMerge.first} ${view.askMerge.second}"`, hint: 'Both, with a space between.' }] : [])
			]
		: []}
	cancelPrimary
	note="One step: Undo puts both intervals back. Cancel changes nothing."
	onChoose={(v) => {
		const ask = view.askMerge;
		view.askMerge = null;
		if (ask && (v === 'first' || v === 'second' || v === 'join')) view.doMerge(ask.index, ask.item, v, { first: ask.first, second: ask.second });
	}}
	onClose={() => (view.askMerge = null)}
/>
<ChoiceDialog
	open={view.askMergeRun !== null}
	title={view.askMergeRun ? `Merge ${view.askMergeRun.count} labels into one?` : ''}
	body={view.askMergeRun ? (view.askMergeRun.labels.length > 1 ? `They have different labels: ${view.askMergeRun.labels.map((l) => `"${l}"`).join(', ')}. Which is kept?` : 'The boundaries between them go, and they are one interval.') : ''}
	choices={view.askMergeRun
		? view.askMergeRun.labels.length > 1
			? [
					{ value: 'first', label: `Keep "${view.askMergeRun.labels[0]}"`, hint: 'The first label.' },
					{ value: 'last', label: `Keep "${view.askMergeRun.labels[view.askMergeRun.labels.length - 1]}"`, hint: 'The last label.' },
					...(view.askMergeRun.join ? [{ value: 'join', label: `Join: "${view.askMergeRun.labels.join(' ')}"`, hint: 'All of them, with a space between.' }] : [])
				]
			: [{ value: 'first', label: 'Merge', hint: `One interval${view.askMergeRun.labels.length ? `, labelled "${view.askMergeRun.labels[0]}"` : ', with no label'}. One step: Undo puts them all back.` }]
		: []}
	cancelPrimary
	note="One step: Undo puts the labels back. Cancel changes nothing."
	onChoose={(v) => {
		const ask = view.askMergeRun;
		view.askMergeRun = null;
		if (ask && (v === 'first' || v === 'last' || v === 'join')) view.doMergeRun(v, ask);
	}}
	onClose={() => (view.askMergeRun = null)}
/>
<ChoiceDialog
	open={view.askReplace !== null}
	title={view.askReplace ? `Replace in ${view.askReplace.changes.length} ${view.askReplace.changes.length === 1 ? 'label' : 'labels'}?` : ''}
	body={view.askReplace ? view.replacePrompt(view.askReplace) : ''}
	choices={view.askReplace
		? [
				{ value: 'replace', label: `Replace in ${view.askReplace.changes.length} ${view.askReplace.changes.length === 1 ? 'label' : 'labels'}`, hint: 'One step: Undo puts them all back.' }
			]
		: []}
	cancelPrimary
	note="Cancel changes nothing."
	onChoose={(v) => {
		if (v === 'replace') view.doReplaceAll();
		else view.askReplace = null;
	}}
	onClose={() => (view.askReplace = null)}
/>
<ChoiceDialog
	open={view.askWide !== null}
	title={view.askWide ? `Replace in ${view.askWide.changes.length} ${view.askWide.changes.length === 1 ? 'label' : 'labels'}${wideSummary(view.askWide).length > 1 ? `, in ${wideSummary(view.askWide).length} annotations` : ''}?` : ''}
	body={view.askWide ? view.widePrompt(view.askWide) : ''}
	choices={view.askWide
		? [{ value: 'replace', label: `Replace in ${view.askWide.changes.length} ${view.askWide.changes.length === 1 ? 'label' : 'labels'}`, hint: 'One step: Undo puts them all back. Nothing is saved until you save.' }]
		: []}
	cancelPrimary
	note="Cancel changes nothing."
	onChoose={(v) => {
		if (v === 'replace') view.doReplaceWide();
		else view.askWide = null;
	}}
	onClose={() => (view.askWide = null)}
/>
<ChoiceDialog
	open={view.askDelete !== null}
	title={view.askDelete ? promptFor(view.askDelete.plan, view.askDelete.otherLanes).title : ''}
	body={view.askDelete ? promptFor(view.askDelete.plan, view.askDelete.otherLanes).body : ''}
	choices={deleteChoices()}
	cancelPrimary
	note="Cancel changes nothing."
	onChoose={(v) => {
		if (v === 'linked') view.doDelete(true);
		else if (v === 'here') view.doDelete(false);
		else if (v === 'mergeBefore') view.mergeFromDelete('before');
		else if (v === 'mergeAfter') view.mergeFromDelete('after');
		else view.askDelete = null;
	}}
	onClose={() => (view.askDelete = null)}
/>
<ChoiceDialog
	open={view.askNesting !== null}
	title="Save with nesting disagreements?"
	body={`${view.askNesting?.count ?? 0} ${view.askNesting?.count === 1 ? 'place where' : 'places where'} nested lanes disagree ${view.askNesting?.count === 1 ? 'is' : 'are'} left (the schema asks before saving a file with one).`}
	choices={[
		{ value: 'show', label: 'Go to the first', hint: 'Open the check at the first disagreement; nothing is saved.' },
		{ value: 'save', label: 'Save anyway', hint: 'The disagreements stay in the file as they are.' }
	]}
	cancelPrimary
	note="Cancel saves nothing."
	onChoose={(v) => {
		const source = view.askNesting?.source ?? null;
		view.askNesting = null;
		if (v === 'save') void view.saveEdits(source);
		else if (v === 'show') {
			// The check goes through the lanes on show: bring up the file the save was waiting on.
			const at = view.tierSets.findIndex((x) => x.source === source);
			if (at >= 0) view.tierSetIndex = at;
			view.nestingAt = null;
			view.openNesting();
		}
	}}
	onClose={() => (view.askNesting = null)}
/>
<ChoiceDialog
	open={view.askDiscard !== null}
	title="Unsaved edits"
	body={`${editCount(view.edits)} label ${editCount(view.edits) === 1 ? 'edit is' : 'edits are'} not saved. Opening ${view.askDiscard ?? ''} drops ${editCount(view.edits) === 1 ? 'it' : 'them'}.`}
	cancelPrimary
	note="Cancel stays on this recording, with the edits."
	choices={[{ value: 'discard', label: 'Discard the edits and open it' }]}
	onChoose={(v) => {
		const next = view.askDiscard;
		view.askDiscard = null;
		if (v === 'discard' && next) {
			view.edits = noEdits();
			view.selected = next;
		}
	}}
	onClose={() => (view.askDiscard = null)}
/>
<GoToTime
	open={view.gotoOpen}
	durationMs={view.timeline.sampleRate > 0 && view.timeline.totalSamples > 0
		? (view.timeline.totalSamples / view.timeline.sampleRate) * 1000
		: null}
	onGo={view.goToTime}
	onClose={() => (view.gotoOpen = false)}
/>

<style>
	/* One recording's view. The page's own padding and width are the host's; a card is as wide as the place it is given. */
	.card {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
		min-width: 0;
		border-radius: 10px;
	}
	/* On paper: the view as it is, whole, without the controls of the window (its buttons, the Show menu, the editing toolbar). */
	@media print {
		.card,
		.card.active {
			break-inside: avoid;
			outline: none !important;
		}
		header button,
		header :global(.tracks),
		.card :global(.toolbar),
		.card :global(.name button),
		.card :global(.name input),
		.card :global(.name label),
		.card :global(p.hint),
		.notices .dismiss {
			display: none !important;
		}
		/* the recording's name, as text rather than a control */
		header :global(.source-open) {
			border: none;
			background: none;
			padding-left: 0;
			font-weight: 600;
		}
		header :global(.source-open .caret) {
			display: none;
		}
		/* every tier, not the six that fit the window */
		.tiers {
			max-height: none !important;
			overflow: visible !important;
		}
	}
	/* the active one of several: a thin line in the accent, as the lane being edited is marked */
	.card.active {
		outline: 2px solid var(--accent);
		outline-offset: 6px;
	}
	.close-view {
		font-size: 1rem;
		line-height: 1;
	}
	/* One row, every item centred on it (not on a text baseline: the select, the buttons and the wordmark differ in
	   height). When the window is too narrow the items wrap as whole items, rather than being squeezed until a
	   button's label breaks onto two lines. */
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem 1rem;
	}
	header > :global(*) {
		flex: none;
	}
	/* The recording's name gives way first: it may be a long path, and it is the one item that can be cut short. */
	header :global(.source-open) {
		flex: 1 1 12rem;
		justify-content: space-between;
		min-width: 0;
		max-width: 42rem;
	}
	.meta {
		white-space: nowrap;
		color: var(--muted);
		font-size: 0.8rem;
		font-variant-numeric: tabular-nums;
		margin-right: auto;
	}
	select {
		background: var(--surface);
		color: inherit;
		border: 1px solid var(--border);
		border-radius: 4px;
		padding: 0.25rem 0.5rem;
	}
	.error {
		color: var(--danger);
		font-size: 0.85rem;
	}
	/* A line of no height under the header (its negative margin takes back the card's gap): the messages hang from it. */
	.notices {
		position: relative;
		z-index: 20;
		height: 0;
		margin-top: -0.75rem;
	}
	.notices > p {
		width: fit-content;
		max-width: 100%;
		margin: 0 0 0.25rem;
		padding: 0.4rem 0.75rem;
		border: 1px solid var(--border);
		border-radius: 6px;
		background: var(--surface);
		box-shadow: 0 4px 14px rgb(0 0 0 / 0.25);
	}
	.notices .dismiss {
		margin-left: 0.75rem;
	}
	/* On paper nothing can be dismissed: a message takes its own room rather than lie over the view. After the rules it undoes. */
	@media print {
		.notices {
			height: auto;
			margin-top: 0;
		}
		.notices > p {
			box-shadow: none;
		}
	}
	/* Two columns above the breakpoint, one below it. minmax(0, …) rather
	   than a bare fraction: without it a canvas refuses to shrink past its
	   intrinsic width and the grid overflows the page instead of dividing it,
	   which is the usual way a responsive grid fails on a phone. */
	/* Sized against the VIEWPORT, not against a tier count: the corpus decides
	   how many tiers a file has and the window decides how much room there is,
	   and only one of those is knowable here. The floor keeps three rows
	   usable on a short window; the ceiling stops a tall one handing the
	   annotation more space than the spectrogram. */
	.tiers {
		max-height: clamp(6.5rem, 32vh, 24rem);
		overflow-y: auto;
		overscroll-behavior: contain;
		display: flex;
		flex-direction: column;
		gap: 0.35rem;
	}
	.workspace {
		display: grid;
		gap: 0.75rem;
		grid-template-columns: minmax(0, 1fr);
	}
	/* wide enough for two columns (the card's own width, measured): with no frequency track the time tracks take the whole width */
	.card.wide .workspace:not(.single) {
		grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
		align-items: start;
	}
	.signal-stack {
		position: relative;
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
		min-width: 0;
	}
	.lanes {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
		min-width: 0;
	}
	/* Annotation tiers of one file are one object seen at several levels -
	   words above their phonemes - so they stack flush and share a border
	   rather than floating apart as separate panels. */
	.tier-group {
		display: flex;
		flex-direction: column;
		gap: 0;
	}
	.hint {
		color: var(--muted);
		font-size: 0.85rem;
	}
	/* Above the lanes: the mode, undo and redo, save, and what is unsaved and which lane is being edited. */
	.hint kbd {
		padding: 0.05rem 0.3rem;
		border: 1px solid var(--border);
		border-radius: 3px;
		background: var(--surface-sunken);
		font: inherit;
		font-family: var(--font-code);
		font-size: 0.75rem;
	}
</style>

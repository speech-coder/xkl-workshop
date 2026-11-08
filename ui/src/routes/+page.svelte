<script lang="ts">
	import { untrack } from 'svelte';
	import WaveformLane from '$lib/components/WaveformLane.svelte';
	import TierLane, { type Boundary } from '$lib/components/TierLane.svelte';
	import { linksOf, roomOf, type LaneBounds, type Link } from '$lib/tiers/links';
	import { checkContain, unreadableRules, type CLane, type Violation } from '$lib/tiers/contain';
	import { insertProblem, landmarkRoom, lastSampleInside } from '$lib/tiers/landmarks';
	import { autosaveTarget, NO_AUTOSAVE } from '$lib/tiers/autosave';
	import { tiersToSave } from '$lib/tiers/document';
	import { mergeSets } from '$lib/tiers/sets';
	import { recordingName } from '$lib/tiers/newannotation';
	import { copyTool, cutTool, deleteTool, insertTool, labelTool, mergeTool, pasteTool, type Selection, type ToolbarState } from '$lib/tiers/toolbar';
	import NewAnnotation from '$lib/components/NewAnnotation.svelte';
	import LaneMenu from '$lib/components/LaneMenu.svelte';
	import LaneDialog from '$lib/components/LaneDialog.svelte';
	import type { Relations } from '$lib/tiers/lanes';
	import { deleteLaneQuestion, renameLaneQuestion, laneTools, moveTarget, noRelations, relationEdits, relationsOf, rulesNaming, suggestions as laneSuggestions } from '$lib/tiers/lanes';
	import { schemaChangeNote } from '$lib/tiers/schemawatch';
	import PointLane from '$lib/components/PointLane.svelte';
	import { stops as tierStops, step as stepStops, spanAt } from '$lib/tiers/step';
	import { resolveTierName } from '$lib/tiers/names';
	import { sliceCaption } from '$lib/tiers/caption';
	import { defaultSetIndex } from '$lib/tiers/default';
	import { at as pointAt } from '$lib/tiers/points';
	import { ownsWheel } from '$lib/tiers/scroll';
	import TimeLane from '$lib/components/TimeLane.svelte';
	import FormantLane from '$lib/components/FormantLane.svelte';
	import TraceLane from '$lib/components/TraceLane.svelte';
	import DetailLane from '$lib/components/DetailLane.svelte';
	import TracksMenu from '$lib/components/TracksMenu.svelte';
	import EditToolbar from '$lib/components/EditToolbar.svelte';
	import LabelPopup from '$lib/components/LabelPopup.svelte';
	import { allTracks, cannotHide, fromNames, hasFrequencyColumn, keyNote, needsSlice, toggle as toggleTrack, type Shown, type Track } from '$lib/tracks/tracks';
	import KeyHelp from '$lib/components/KeyHelp.svelte';
	import GoToTime from '$lib/components/GoToTime.svelte';
	import SearchBar from '$lib/components/SearchBar.svelte';
	import { findMatches, compile, matchKey, noQuery, position, replaceIn, stepMatch, type Match, type SearchLane } from '$lib/tiers/search';
	import { planReplace, type ReplacePlan } from '$lib/tiers/replace';
	import { planWide, wideSummary, type ReplaceScope, type WidePlan } from '$lib/tiers/replacewide';
	import { strandRoom } from '$lib/tiers/strand';
	import { describe as describeIssue, disagreements, issueKey, pairsOf, type CheckLane, type Disagreement } from '$lib/tiers/nesting';
	import CheckBar from '$lib/components/CheckBar.svelte';
	import { applyDelete, linkedChoices, planDelete, promptFor, type DeleteContext, type DeletePick, type DeletePlan } from '$lib/tiers/remove';
	import ChoiceDialog from '$lib/components/ChoiceDialog.svelte';
	import {
		noEdits,
		setLabel,
		setLabels,
		undo as undoEdit,
		redo as redoEdit,
		canUndo,
		canRedo,
		labelOf,
		isEdited,
		isMoved,
		moveBoundaries,
		movePoint,
		pointOf,
		isPointMoved,
		editCount,
		sourcesEdited,
		dropSource,
		labelProblem,
		liveIntervals,
		insertPoint,
		insertedPoints,
		inTimeOrder,
		nextInsertIndex,
		nameInserted,
		cancelInserted,
		splitInterval,
		splitProblem,
		minPieceSeconds,
		isDeleted,
		joinSteps,
		intervalLabelProblem,
		type Ref
	} from '$lib/tiers/edits';
	import { mergedLabel, mergeIntervals, needsChoice, pairAfter, type MergeHow } from '$lib/tiers/merge';
	import { copyInterval, copyPoint, cutInterval, cutPoint, pasteInterval, type Clip } from '$lib/tiers/clipboard';
	import { zoomAroundPoint, zoomToInterval } from '$lib/timeline/focus';
	import { endMarkAfterMove, followInterval, otherOf, type EndMark } from '$lib/tiers/endmark';
	import SpectrumLane from '$lib/components/SpectrumLane.svelte';
	import { envelopeFlags, envelopeMode, type EnvelopeMode } from '$lib/spectrum/plot';
	import SpectrogramLane from '$lib/components/SpectrogramLane.svelte';
	import { DEFAULT_WINDOW_MS, nextWindowMs } from '$lib/spectrogram/gram';
	import { wheelPixels } from '$lib/waveform/render';
	import { decodeAtRate, type DecodedAudio } from '$lib/waveform/decode';
	import ThemeToggle from '$lib/theme/ThemeToggle.svelte';
	import { BRAND_NAME, WORDMARK } from '$lib/brand';
	import {
		gotoMs,
		handleKey,
		moveCursorSamples,
		wheelStepSamples,
		type NavState
	} from '$lib/timeline/keys';
	import { apply, readStoredMode, storeMode, type ThemeMode } from '$lib/theme/theme';
	import { onFontsLoaded } from '$lib/theme/fonts';
	import { latestOnly } from '$lib/api/latest';
	import { emptyName, emptyWord } from '$lib/tiers/empty';
	import { applyFontSize } from '$lib/theme/fontsize';
	import {
		clampScroll,
		clampZoom,
		createTimeline,
		scrollBySamples,
		sampleToMs,
		sampleToX,
		sampleToSeconds,
		xToSample,
		type TimelineState
	} from '$lib/timeline/timeline';
	import {
		analyze,
		ApiError,
		audioUrl,
		listCorpus,
		userSettings,
		sliceWindowFits,
		spectralSlice,
		ConflictError,
		tiersFor,
		saveTiers,
		annotationSchemas,
		openSchemaFile,
		changeLanes,
		editSchema,
		type SchemaEdit,
		createAnnotation,
		type LaneOp,
		type AnnotationSchema,
		type NewAnnotation as NewAnnotationRequest,
		type CorpusItem,
		type Layer,
		type TierSet
	} from '$lib/api/client';

	/**
	 * The route owns the TimelineState. Lanes receive it and report
	 * interactions back through callbacks; none of them mutates it.
	 *
	 * That one-way flow is what stops wavesurfer's internal zoom and ours from
	 * chasing each other, and it is why every lane on the page is looking at
	 * the same numbers rather than each deriving its own.
	 *
	 * Routes may import $lib and $app freely — the restriction is on
	 * components (W17), so that they can be lifted out of SvelteKit entirely.
	 */

	/**
	 * Every lane reserves the same name column, so sampleToX(t, n) lands on the
	 * same screen pixel in all of them. Wide enough for the time lane's
	 * "TIME: 5400000 ms" at its longest, since that column is a readout and
	 * not only a label. Held here rather than in the lanes
	 * because it is a property of the page, not of any one lane, and getting it
	 * wrong misaligns the time axis from the waveform it is labelling.
	 */
	const GUTTER_PX = 148;

	let items = $state<CorpusItem[]>([]);
	let selected = $state<string | null>(null);
	let error = $state<string | null>(null);

	// Measured by the lane itself, not derived from the page.
	//
	// This used to be main.clientWidth - GUTTER_PX - 2, which was 40px too
	// large: clientWidth includes main's 1.25rem padding, while the lanes fill
	// its content box. A width that is too large corrupts clampScroll's limit
	// and nothing else, so the lanes agreed with the waveform everywhere
	// except at the end of the signal - which is exactly how it showed up.
	//
	// 900 is only a placeholder for the first frame, before the lane has been
	// laid out and can report.
	let laneWidth = $state(900);

	let timeline = $state<TimelineState>(createTimeline(16000, 16000, 1000));
	/** The manifest's rate, kept apart from the timeline so the decode effect
	 *  does not re-run when the view moves. */
	let pcmRate = $state(0);
	let cursorSample = $state<number | null>(null);

	// w and e in the original: the ends of the selected region.
	let selectionStart = $state<number | null>(null);
	let selectionEnd = $state<number | null>(null);
	let helpOpen = $state(false);

	/**
	 * The tracks shown (design 15, §4): the waveform always, and any of the rest. A hidden track is not drawn and does
	 * not ask for anything (the energy and F0 contours below, the slice in seek, the spectrogram by not being there).
	 * It starts as the settings file says and is the person's after that; for now it is the page's, and later the view's.
	 */
	let shown = $state<Shown>(allTracks());
	let tracksMenuOpen = $state(false);
	/** A popup of the toolbar is open: its keys (Escape, the arrows) are the popup's, not the page's. */
	let toolbarPopupOpen = $state(false);
	/** The settings default is applied once, so a later read of the file (when focus returns) does not undo a choice. */
	let tracksDefaulted = false;
	/** What a key that needed a hidden track said, until the next key or a few seconds. */
	let keyMessage = $state<string | null>(null);
	let keyMessageTimer: ReturnType<typeof setTimeout> | null = null;
	function sayKey(text: string | null) {
		if (keyMessageTimer !== null) clearTimeout(keyMessageTimer);
		keyMessage = text;
		keyMessageTimer = text ? setTimeout(() => (keyMessage = null), 6000) : null;
	}
	/** What the menu dims: the annotations while they are being edited (tracks/tracks.ts says why). */
	let trackReasons = $derived.by<Partial<Record<Track, string>>>(() => ({ annotations: (shown.has('annotations') && cannotHide('annotations', editMode)) || undefined }));
	const showTrack = (track: Track) => {
		if (!shown.has(track)) shown = toggleTrack(shown, track);
	};
	/**
	 * Spectrogram contrast, the same three knobs the original exposes through
	 * its '8' dialog, plus one it does not.
	 *
	 *   rangeDb   how many dB are shaded: the window's WIDTH (maxmag - minmag)
	 *   shiftDb   where that window sits: ',' and '.' slide it, as xkl does
	 *   levels    grey steps. 9 is xkl's numcol and gives its stylised look;
	 *             0 is a smooth ramp, which no version of xkl could draw.
	 */
	let gramRangeDb = $state(50);
	let gramShiftDb = $state(0);
	let gramLevels = $state(0);
	let gramGamma = $state(1);
	const LEVEL_CYCLE = [0, 9, 5, 3];
	const GRAM_DEFAULTS = { rangeDb: 50, shiftDb: 0, levels: 0, gamma: 1 };
	/** 'u' cycles wideband and narrowband; see WINDOWS_MS. */
	let gramWindowMs = $state(DEFAULT_WINDOW_MS);
	let waveform = $state<ReturnType<typeof WaveformLane> | null>(null);

	/**
	 * The energy contour, drawn as a line by TraceLane.
	 *
	 * It used to be decimated into text boxes - every twenty-fifth frame,
	 * labelled in dB - which showed no contour at all and put a number on the
	 * screen that was right for one instant in every twenty-five. The layer
	 * was always fetched whole; only the drawing threw it away.
	 */
	let energyLayer = $state<Layer | null>(null);

	/**
	 * The F0 contour.
	 *
	 * Fetched SEPARATELY from energy, and that is deliberate. F0 is a newer
	 * analyzer than this page: a service that does not offer it must cost us
	 * the pitch lane and nothing else, where one combined request would take
	 * the energy lane down with it. The extra round trip is nearly free -
	 * xkl-ws caches decoded PCM by digest, so the second request does no
	 * decoding at all.
	 *
	 * Zero is a reading (unvoiced), never a gap in the data, which is why the
	 * lane is given gapBelow={0} rather than the layer being filtered here.
	 */
	let f0Layer = $state<Layer | null>(null);

	/**
	 * Annotation tiers, read from the Praat sidecars for display.
	 *
	 * A PLACEHOLDER: no identifiers are minted anywhere on this path, because
	 * deciding them is O1 and W8 records that they cannot be retrofitted. The
	 * keys below are array positions, good enough for a keyed each and
	 * deliberately not an identity.
	 */
	let tierSets = $state<TierSet[]>([]);
	let tierSetIndex = $state(0);
	/** The annotations of the recording have been read (so "none" means none, not "not yet"). */
	let tiersLoaded = $state(false);
	/** Why the annotations could not be read, while that is so. */
	let tiersError = $state<string | null>(null);
	/** The schemas a new annotation can be made from. */
	let schemasList = $state<AnnotationSchema[]>([]);
	let schemasError = $state<string | null>(null);
	/** Schema files in the person's folder that cannot be used, as the server last said. */
	let schemasProblems = $state<string[]>([]);
	/** Raised each time the list is set by anything but the watcher, so a reading that was already under way is not taken over it. */
	let schemasGen = 0;
	/** This server makes annotations (the hosted corpus is read-only and does not). */
	let canCreate = $state(true);
	/** The "new annotation" form is open on a recording that has annotations already. */
	let newOpen = $state(false);
	let creating = $state(false);
	let createError = $state<string | null>(null);

	// The lane commands (design 13 §7): the menu of a lane, the dialog to add one or see its properties, the question before deleting.
	let laneMenu = $state<{ name: string; x: number; y: number } | null>(null);
	let laneDialog = $state<{ mode: 'add' | 'properties'; name: string | null } | null>(null);
	let laneError = $state<string | null>(null);
	let laneBusy = $state(false);
	/** A rename the person has asked for and has not yet confirmed. */
	let askRename = $state<{ r: LaneSubmit; from: string } | null>(null);
	let askLaneDelete = $state<{ name: string; kind: 'interval' | 'point'; items: number; labelled: number } | null>(null);
	/** Why the annotation on screen cannot be edited (a folder that cannot be written to, the hosted corpus), or ''. */
	let setReadOnly = $derived(tierSets[tierSetIndex]?.read_only ?? '');

	/**
	 * Label edits not yet saved (tiers/edits.ts), with their undo and redo. They are kept per annotation file, so
	 * switching the level on screen does not lose them, and they are gone when the recording changes (asked first).
	 */
	let edits = $state(noEdits());
	/** The interval whose label is being typed over, by the lane's id. */
	let editingId = $state<string | null>(null);
	let saving = $state(false);
	/** What the last save did, or why not. */
	let saveNote = $state<{ text: string; failed: boolean } | null>(null);
	/** The annotation that was changed since the page read it (409), while the reader is asked what to do. */
	let askConflict = $state<{ source: string; current: number } | null>(null);
	/** The recording the reader asked for while edits were unsaved, until they decide. */
	let askDiscard = $state<string | null>(null);
	/** The desktop window was asked to close while edits were unsaved: the question is open. */
	let askClose = $state(false);
	let dirty = $derived(editCount(edits) > 0);
	/**
	 * Edit mode. In View mode (the default) nothing can be changed by a stray click or key. In Edit mode ONE lane
	 * is the one being edited, drawn so (TierLane.svelte): its labels and boundaries are the ones that can be
	 * changed; clicking another lane's name, or a label in it, makes that the one. `editLaneRaw` is the tier's
	 * number in its file; `editLane` is it only while it is a lane of the level on screen (another level may
	 * have other lanes), else the first.
	 */
	let editMode = $state(false);
	let editLaneRaw = $state<number | null>(null);
	/** The landmark selected in a point lane (the file's tier and point numbers), and whether its label is being typed over. */
	let selectedPoint = $state<{ item: number; index: number } | null>(null);
	let editingPoint = $state(false);
	// A landmark added and not yet saved is selected by its number below zero. When the addition is gone (undone, or
	// saved, which gives it a number of the file's), the selection is of nothing, and an F2 or Delete must not act on it.
	$effect(() => {
		const sel = selectedPoint;
		if (!sel || sel.index >= 0) return;
		const set = tierSets[tierSetIndex];
		if (!set || !insertedPoints(edits, set.source, sel.item).some((a) => a.index === sel.index)) {
			selectedPoint = null;
			editingPoint = false;
		}
	});
	// Which landmark is selected means something only in the level it was picked in: another level's file may
	// have a point with the same tier and index.
	$effect(() => {
		void tierSetIndex;
		selectedPoint = null;
		editingPoint = false;
	});

	/**
	 * The decoded PCM, owned here rather than by a lane.
	 *
	 * It used to live in WaveformLane, whose decode effect depended on
	 * timeline.sampleRate - and the timeline object is replaced on every zoom,
	 * scroll and cursor move, so the file was refetched and re-decoded far
	 * more often than it changed: four times in ten seconds of ordinary use.
	 * Owning it here also means the detail panel shares one decode rather than
	 * fetching the same file a second time.
	 */
	let decoded = $state<DecodedAudio | null>(null);
	let decodeError = $state<string | null>(null);

	$effect(() => {
		// Depends on the ITEM and the manifest rate, not on the timeline -
		// that is the whole point.
		const id = selected;
		const rate = pcmRate;
		if (!id || !rate) return;
		const ac = new AbortController();
		decoded = null;
		decodeError = null;
		decodeAtRate(audioUrl(id), rate, ac.signal)
			.then((got) => (decoded = got))
			.catch((e) => {
				if (!ac.signal.aborted) decodeError = String(e);
			});
		return () => ac.abort();
	});
	let slice = $state<Awaited<ReturnType<typeof spectralSlice>> | null>(null);
	/**
	 * The raw DFT, fetched alongside the envelope so the two can be drawn
	 * together as the Motif "Smoothed spectrum + DFT" view does. A second
	 * request rather than a second field, because the service returns one
	 * representation per call - and at 17 KB and 20 ms, debounced, that is
	 * cheaper than widening its contract.
	 */
	let dftSlice = $state<Awaited<ReturnType<typeof spectralSlice>> | null>(null);
	/**
	 * Which envelope(s) are drawn over the DFT.
	 *
	 * 'none' is the original's 'd' - the DFT alone. 'smoothed' and 'lpc' are
	 * its 's' and 'l'. 'both' is NOT in the original, whose spectrum window
	 * holds one representation at a time; it is the view where the smoothed
	 * spectrum and the pole model can be compared, which is where the model's
	 * decisions actually show.
	 */
	let mode = $state<EnvelopeMode>('smoothed');
	let envelopeShown = $derived(envelopeFlags(mode));

	/**
	 * The LPC order: params[NC], "# of coefficients in analysis for LPC".
	 *
	 * Bounds and default are the original's own parameter table (xkl.c:224),
	 * not a guess - 2 to 20, default 14. It is the predictor order, so it sets
	 * how many resonances the envelope can have, roughly one per pair. Lowering
	 * it is how an analyst asks the model to commit to fewer formants.
	 */
	const LPC_MIN = 2;
	const LPC_MAX = 20;
	let lpcCoefficients = $state(14);

	/**
	 * The two envelopes, held separately so both can be drawn at once.
	 *
	 * `slice` still points at whichever of them owns the peaks, because the
	 * formant lane and the peak markers must describe one reading rather than
	 * a mixture of two.
	 */
	let smoothedSlice = $state<Awaited<ReturnType<typeof spectralSlice>> | null>(null);
	let lpcSlice = $state<Awaited<ReturnType<typeof spectralSlice>> | null>(null);
	/** Why there is no slice, when that is an ordinary fact rather than a fault. */
	let sliceNote = $state<string | null>(null);

	/** The slice window, in one place: the readout and the fit test must agree. */
	const SLICE_WINDOW_MS = 25.6;

	// ssr = false, so this runs in the browser and can read storage directly:
	// the mode is known before the first render rather than corrected after it.
	// The inline script in app.html has already stamped the same value on
	// <html>, which is what stops a flash of the wrong theme.
	let themeMode = $state<ThemeMode>(readStoredMode());
	// What makes a canvas lane redraw that is not data: the theme, and a font face arriving
	// (text drawn before it did is still in the fallback until something redraws it).
	let fontsLoaded = $state(0);
	const drawKey = $derived(`${themeMode}:${fontsLoaded}`);
	$effect(() => onFontsLoaded(() => fontsLoaded++));

	// No live system-following any more: with the mode always an explicit
	// ground rather than "whatever the system says", a preference that changed
	// underneath a chosen theme would be overriding a decision the viewer made.
	// The system still picks the first view, in readStoredMode().
	$effect(() => {
		apply(themeMode);
	});

	function setTheme(mode: ThemeMode) {
		themeMode = mode;
		storeMode(mode);
		// Applied HERE as well as in the effect below, and synchronously.
		// A canvas reads its colours with getComputedStyle at draw time, and
		// effects across components are not ordered - so the spectrogram could
		// redraw before <html data-theme> had changed and paint itself in the
		// theme being left. Stamping the attribute in the handler means it is
		// already true by the time any effect runs.
		apply(mode);
	}

	/** Reads the schemas a new annotation can be made from, and whether this server makes annotations at all. */
	async function loadSchemas() {
		schemasError = null;
		try {
			const got = await annotationSchemas();
			schemasGen++;
			schemasList = got.schemas;
			canCreate = got.canCreate;
			schemasProblems = got.problems;
		} catch (e) {
			schemasList = [];
			schemasError = `The annotation schemas could not be read: ${e instanceof Error ? e.message : String(e)}`;
		}
	}
	$effect(() => {
		void loadSchemas();
	});
	// A list that could not be read is asked for once more when the form is wanted, not only at the start
	let schemasRetried = false;
	$effect(() => {
		if (selected && tiersLoaded && (tierSets.length === 0 || newOpen) && schemasList.length === 0 && !schemasRetried) {
			schemasRetried = true;
			void loadSchemas();
		}
	});

	$effect(() => {
		listCorpus()
			.then((got) => {
				items = got;
				if (!selected && got.length > 0) selected = got[0].id;
			})
			.catch((e) => (error = String(e)));
	});

	// When a file is chosen, ask the service what it actually is. The client
	// never assumes a rate or a length: the manifest says, and section 4.3
	// exists so a client does not derive frame positions itself.
	$effect(() => {
		if (!selected) return;
		error = null;
		slice = null;
		dftSlice = null;
		smoothedSlice = null;
		lpcSlice = null;
		sliceNote = null;
		energyLayer = null;
		f0Layer = null;
		tierSets = [];
		tierSetIndex = 0;
		tiersLoaded = false;
		tiersError = null;
		newOpen = false;
		createError = null;
		edits = noEdits();
		editingId = null;
		editMode = false;
		dragging = null;
		selectedRef = null;
		selectedPoint = null;
		editingPoint = false;
		saveNote = null;
		cursorSample = null;
		selectionStart = null;
		selectionEnd = null;
		void loadTiers(selected);

		energyAsked = null;
		f0Asked = null;
		// The manifest says what the file is, and the timeline comes from it; the energy request is the one that has
		// always carried it. With the energy track shown it is that request, whole, as before. With it hidden it is
		// the same request over the first 10 ms, which answers with the same manifest and one frame (checked against
		// the service), and the whole contour is asked for if the track is shown later.
		const item = selected;
		const wantEnergy = untrack(() => shown.has('energy'));
		if (wantEnergy) loadEnergy(item, true);
		else
			analyze(item, [{ type: 'energy' }], { t0_ms: 0, t1_ms: 10 })
				.then((res) => item === selected && applyManifest(res._manifest))
				.catch((e) => (error = String(e)));
	});

	function applyManifest(m: { pcm_sample_rate: number; pcm_duration_samples: number }) {
		pcmRate = m.pcm_sample_rate;
		timeline = createTimeline(m.pcm_sample_rate, m.pcm_duration_samples, laneWidth);
	}

	/** The items whose whole energy and F0 contours have been asked for, so that showing a track asks once. */
	let energyAsked: string | null = null;
	let f0Asked: string | null = null;

	function loadEnergy(item: string, withManifest: boolean) {
		energyAsked = item;
		analyze(item, [{ type: 'energy' }])
			.then((res) => {
				if (item !== selected) return;
				// By type, not by position: the service is free to return
				// layers in any order, and reading index 0 is a bug that only
				// appears once a second analysis is added to the request.
				energyLayer = res.layers.find((l) => l.type === 'energy') ?? null;
				if (withManifest) applyManifest(res._manifest);
			})
			.catch((e) => {
				energyAsked = null;
				error = String(e);
			});
	}

	// Showing the energy or the F0 track asks for its contour; hiding one asks for nothing and keeps what it had.
	$effect(() => {
		if (selected && shown.has('energy') && energyAsked !== selected) loadEnergy(selected, false);
	});
	$effect(() => {
		const item = selected;
		if (!item || !shown.has('f0') || f0Asked === item) return;
		f0Asked = item;
		// Optional, and failing quietly on purpose: an older DSP service does
		// not have this analyzer, and the right outcome there is a page
		// missing one lane rather than a red error over a page that otherwise
		// works. W22 - what a service can do is discovered, not assumed.
		analyze(item, [{ type: 'f0' }])
			.then((res) => {
				if (item !== selected) return;
				f0Layer = res.layers.find((l) => l.type === 'f0') ?? null;
			})
			.catch(() => (f0Layer = null));
	});

	/**
	 * Editing a label.
	 *
	 * Enter or F2 on a focused label edits that one; F2 anywhere edits the interval last selected in the
	 * stepping tier. The field is the lane's (TierLane.svelte); what comes back is applied to `edits`, which
	 * is all that changes until a save.
	 */
	/**
	 * The interval or landmark that was just added, while its name is being typed. Escape drops what was just added; on
	 * anything else (a rename of one added earlier, named or not) it only closes the field. Set where Insert makes one
	 * and cleared wherever a name field closes or another one is opened by any other way.
	 */
	let justAdded = $state<{ kind: 'interval' | 'point'; item: number; index: number } | null>(null);
	const isJustAdded = (kind: 'interval' | 'point', ref: { item: number; index: number }) =>
		justAdded !== null && justAdded.kind === kind && justAdded.item === ref.item && justAdded.index === ref.index;

	function editInterval(id: string, fresh = false) {
		if (saving) return; // what is being saved is the edits as they were when it began
		saveNote = null;
		if (!fresh) justAdded = null;
		editingId = id;
	}

	/**
	 * Change the label of the selected interval or landmark. It is the selection that is changed, wherever the cursor is: the
	 * cursor does not have to be on the item (the end mark that selecting an interval draws goes as soon as the cursor moves, the
	 * selection does not).
	 */
	function editSelected() {
		if (selectedPoint) {
			requestEditLandmark();
			return;
		}
		const picked = selectedRef ? labelTiers.find((t) => t.item === selectedRef!.item) : undefined;
		const byRef = picked ? [...picked.intervals, ...picked.empties].find((x) => x.id === selectedRef!.id) : undefined;
		// no selection kept (a stepping tier's, as before): the interval whose end mark is drawn
		const lane = picked ?? labelTiers.find((t) => t.name === steppingTier);
		const sel = intervalEnd;
		const iv = byRef ?? (lane && sel ? [...lane.intervals, ...lane.empties].find((x) => x.start_sample === sel.start && x.end_sample === sel.end) : undefined);
		if (!iv || !lane) {
			saveNote = { text: 'Click a label first, then press F2 (or Enter on it) to edit it.', failed: false };
			return;
		}
		requestEdit(lane.item, iv.id);
	}

	/**
	 * Edit mode, for what needs it. A right click on a label says what is wanted, so it is entered if it is not on, unless the annotation
	 * cannot be edited (then the reason is said).
	 */
	function openForEditing(): boolean {
		if (editMode) return true;
		if (setReadOnly) {
			saveNote = { text: `This annotation cannot be edited: ${setReadOnly}.`, failed: false };
			return false;
		}
		setEditMode(true);
		return editMode;
	}

	/** A right click inside an interval: its label in the popup. The cursor stays where it is, as it does for F2 and the toolbar's Label. */
	function labelIntervalByMouse(tier: (typeof labelTiers)[number], iv: { id: string; start_sample: number; end_sample: number }) {
		if (saving || !openForEditing()) return;
		activeTier = tier.name;
		intervalEnd = { start: iv.start_sample, end: iv.end_sample };
		selectedRef = { item: tier.item, id: iv.id };
		selectedPoint = null;
		editingPoint = false;
		requestEdit(tier.item, iv.id);
	}

	/** A right click on a landmark: its label in the popup, the cursor where it was. */
	function labelLandmarkByMouse(tier: (typeof pointTiers)[number], sample: number) {
		if (saving || !openForEditing()) return;
		activeTier = tier.name;
		selectLandmark(tier, sample);
		intervalEnd = null;
		requestEditLandmark();
	}

	/**
	 * The browser's own context menu ("Inspect element", "Reload"...) is not this page's: it is left out everywhere but in a field where text
	 * can be typed (copy and paste), and Shift + right-click still brings it up for whoever is developing the page. A right click on a label
	 * or a landmark is the lanes' own, and has already been taken by then.
	 */
	function onContextMenu(event: MouseEvent) {
		if (event.shiftKey || event.defaultPrevented) return;
		const el = event.target as HTMLElement | null;
		if (el?.closest?.('input, textarea, select, [contenteditable="true"]')) return;
		event.preventDefault();
	}

	/** The label of the selected landmark: in Edit mode, in its lane. */
	function requestEditLandmark() {
		if (!selectedPoint) return;
		if (!editMode) {
			saveNote = { text: 'Switch to Edit mode (the Edit switch above the lanes) to change a label.', failed: false };
			return;
		}
		if (saving) return;
		editLaneRaw = selectedPoint.item;
		saveNote = null;
		justAdded = null; // a name asked for is a rename, not the naming of what was just added
		editingPoint = true;
	}

	/** Edit a label: in Edit mode, and then that lane is the one being edited. */
	function requestEdit(item: number, id: string) {
		if (!editMode) {
			saveNote = { text: 'Switch to Edit mode (the Edit switch above the lanes) to change a label.', failed: false };
			return;
		}
		if (saving) return;
		editLaneRaw = item;
		editInterval(id);
	}

	// Moving to an annotation that cannot be edited (another level, a folder that cannot be written to) ends Edit mode.
	$effect(() => {
		if (setReadOnly && editMode) setEditMode(false);
	});

	function setEditMode(on: boolean) {
		if (on === editMode || saving) return;
		if (on && setReadOnly) {
			saveNote = { text: `This annotation cannot be edited: ${setReadOnly}.`, failed: false };
			return;
		}
		editMode = on;
		editingId = null;
		editingPoint = false;
		dragging = null;
		saveNote = null;
		// Editing is of the lanes: they are shown for it (and cannot be hidden while it lasts).
		if (on) showTrack('annotations');
		if (on) {
			// The lane the reader is at: the selected label's, else the stepping tier's, else the first.
			const here =
				selectedRef?.item ??
				selectedPoint?.item ??
				labelTiers.find((t) => t.name === steppingTier)?.item ??
				pointTiers.find((t) => t.name === steppingTier)?.item;
			editLaneRaw = here ?? null;
		}
	}

	function chooseEditLane(item: number) {
		if (saving || editingId !== null || editingPoint) return;
		editLaneRaw = item;
	}

	function commitLabel(id: string, text: string) {
		const meta = labelMeta[id];
		editingId = null;
		justAdded = null;
		if (!meta || saving) return;
		// the name of an interval just cut is part of cutting it
		edits = meta.ref.index < 0 ? nameInserted(edits, meta.ref, text) : setLabel(edits, meta.ref, meta.original, text);
	}

	/** Escape on a name: an interval just cut is not cut after all, as for a landmark just added; any other, only closes. */
	function cancelIntervalName() {
		const id = editingId;
		editingId = null;
		const meta = id ? labelMeta[id] : undefined;
		const fresh = meta !== undefined && isJustAdded('interval', meta.ref);
		justAdded = null;
		if (meta && fresh && !saving) {
			edits = cancelInserted(edits, meta.ref);
			selectedRef = null;
			intervalEnd = null;
		}
	}

	/** The name was left as it was (nothing typed, or clicked away from): the interval stays, unlabeled if it was. */
	function keepIntervalName() {
		editingId = null;
		justAdded = null;
	}

	/** The name could not be typed because the interval is out of view: one just cut stays, unlabeled, and the reader is told. */
	function intervalNameUnshown() {
		const id = editingId;
		editingId = null;
		const meta = id ? labelMeta[id] : undefined;
		if (meta && isJustAdded('interval', meta.ref)) {
			saveNote = { text: 'The interval was cut and has no label: it is out of view; scroll to it, click it and press F2 to name it.', failed: false };
		}
		justAdded = null;
	}

	/** The rules of the level on screen, for what moves with a boundary (null: none loaded, one lane at a time). */
	let linkRules = $derived(tierSets[tierSetIndex]?.rules ?? null);
	const linksFor = (item: number, bound: number) => linksOf(laneBounds, linkRules, item, bound, timeline.sampleRate);

	/** A boundary being dragged, and the boundaries of other lanes that go with it, shown where they will be. */
	let dragging = $state<{ item: number; bound: number; sample: number; links: Link[] } | null>(null);
	function dragBoundary(item: number, bd: Boundary | null, sample: number, alone = false) {
		const links = alone || !bd ? [] : linksFor(item, bd.bound);
		if (!bd) {
			dragging = null;
			restoreCursor();
		} else {
			dragging = { item, bound: bd.bound, sample, links };
			holdCursor();
			followBoundary(item, bd.bound, sample, true);
		}
	}
	// The purple cursor goes with what is being moved, so the spectral slice and the formants are those at the
	// boundary (or landmark) as it moves; the white mark shows the interval's other edge. Letting go keeps them
	// there; a drag that is dropped puts the cursor and the mark back.
	let beforeHold: { cursor: number | null; mark: EndMark | null } | null = null;
	function holdCursor() {
		beforeHold ??= { cursor: cursorSample, mark: intervalEnd };
	}
	function restoreCursor() {
		const b = beforeHold;
		beforeHold = null;
		if (!b) return;
		intervalEnd = b.mark;
		if (b.cursor !== null) seek(b.cursor);
	}
	/** The cursor to `sample`, where boundary `bound` of lane `item` is; the mark too if it is an edge of the selected interval. */
	function followBoundary(item: number, bound: number, sample: number, live: boolean) {
		const ref = selectedRef;
		let mark: EndMark | null = null;
		if (ref && ref.item === item) {
			const iv = shownIntervals(labelTiers.find((t) => t.item === item)).find((x) => x.id === ref.id);
			if (iv && bound === iv.startBound) mark = { start: sample, end: iv.end_sample };
			else if (iv && bound === iv.endBound) mark = { start: iv.start_sample, end: sample, edge: 'end' };
		}
		intervalEnd = mark;
		seek(sample, live);
	}

	/** The lane's boundaries, with those that go with a drag in another lane at the dragged place. */
	function shownBoundaries(tier: { item: number; boundaries: Boundary[]; intervals?: { id: string; startBound: number | null; endBound: number | null }[]; empties?: { id: string; startBound: number | null; endBound: number | null }[] }): Boundary[] {
		if (editLane === tier.item) {
			// Only the two boundaries of the selected interval are tab stops: hundreds of them would make the
			// Tab key useless, and the interval the reader is at is where they want to be (select one by keys).
			const sel = selectedRef?.item === tier.item ? [...(tier.intervals ?? []), ...(tier.empties ?? [])].find((x) => x.id === selectedRef!.id) : undefined;
			return tier.boundaries.map((b) => (sel && (b.bound === sel.startBound || b.bound === sel.endBound) ? { ...b, reachable: true } : b));
		}
		// A lane that is not being edited has no handles, but shows what changed in it, and what goes with a drag.
		const d = dragging;
		const l = d && d.item !== tier.item ? d.links.find((x) => x.item === tier.item) : undefined;
		return tier.boundaries.flatMap((b) => {
			if (d && l && b.bound === l.bound) return [{ ...b, sample: d.sample, linked: true, passive: true }];
			return b.moved ? [{ ...b, passive: true }] : [];
		});
	}
	const roomOfBoundary = (item: number) => (bd: Boundary) => roomOf(bd, linksFor(item, bd.bound));

	/**
	 * A boundary put at `sample` in a tier of the level on screen, and with it the boundaries of other lanes
	 * that are at the same instant (tiers/links.ts): all to the one time, as one step to undo.
	 */
	function moveTierBoundary(item: number, bound: number, sample: number, alone = false, follow = true) {
		const set = tierSets[tierSetIndex];
		if (!set || saving || !timeline.sampleRate) return;
		const rate = timeline.sampleRate;
		const group = [{ item, bound }, ...(alone ? [] : linksFor(item, bound))];
		const moves = group.flatMap((g) => {
			// a boundary made by cutting an interval has no place in the file: where it is now is all it has
			const original = g.bound < 0 ? 0 : set.tiers.find((t) => t.item === g.item)?.intervals[g.bound - 1]?.t1_s;
			if (original === undefined) return [];
			// Back on the file's own sample is no move, and takes the file's own time (not a rounding of it).
			const t = g.bound > 0 && sample === Math.round(original * rate) ? original : sample / rate;
			return [{ ref: { source: set.source, item: g.item, index: g.bound }, original, t }];
		});
		if (moves.length === 0) return;
		edits = moveBoundaries(edits, moves);
		beforeHold = null; // the move is made: the cursor stays where it went
		if (follow) followBoundary(item, bound, sample, false);
	}

	// Landmarks. One is selected by clicking its tick; in the lane being edited it then has a handle, and F2 types over
	// its label. How far it may go is its neighbours' and the containment rules' (tiers/landmarks.ts).
	function selectLandmark(tier: { item: number; points: { index: number; t_s: number }[] }, sample: number) {
		const rate = timeline.sampleRate;
		const p = tier.points.find((x) => Math.round(x.t_s * rate) === sample);
		selectedPoint = p ? { item: tier.item, index: p.index } : null;
		selectedRef = null;
		editingPoint = false;
		if (editMode) chooseEditLane(tier.item);
	}

	function landmarkSelection(tier: { item: number; name: string; points: { index: number; t_s: number; text: string }[] }) {
		const sel = selectedPoint;
		const at = sel && sel.item === tier.item ? tier.points.findIndex((x) => x.index === sel.index) : -1;
		const p = at >= 0 ? tier.points[at] : undefined;
		const set = tierSets[tierSetIndex];
		if (!sel || !p || !set || !timeline.sampleRate) return null;
		const rate = timeline.sampleRate;
		const room = landmarkRoom({
			rules: linkRules,
			lanes: containLanes,
			lane: tier.name,
			index: at,
			sampleRate: rate,
			endSample: Math.round(set.xmax_s * rate)
		});
		return { sample: Math.round(p.t_s * rate), text: p.text, ...room };
	}

	function moveLandmark(item: number, index: number, sample: number, follow = true) {
		const set = tierSets[tierSetIndex];
		// a landmark that was added has no place in the file: its own is where it is now
		const original = index < 0 ? 0 : set?.point_tiers.find((t) => t.item === item)?.points[index - 1]?.t_s;
		if (!set || original === undefined || saving || !timeline.sampleRate) return;
		const rate = timeline.sampleRate;
		const t = index > 0 && sample === Math.round(original * rate) ? original : sample / rate;
		edits = movePoint(edits, { source: set.source, item, index }, original, t);
		beforeHold = null;
		if (follow) seek(sample);
	}

	function commitLandmarkLabel(item: number, index: number, text: string) {
		const set = tierSets[tierSetIndex];
		const original = index < 0 ? '' : set?.point_tiers.find((t) => t.item === item)?.points[index - 1]?.text;
		editingPoint = false;
		justAdded = null;
		if (!set || original === undefined || saving) return;
		const ref = { source: set.source, item, index };
		edits = index < 0 ? nameInserted(edits, ref, text) : setLabel(edits, ref, original, text);
	}

	/** The name could not be typed because the landmark is out of view: one just added stays, as "?", and the reader is told. */
	function landmarkLabelUnshown() {
		editingPoint = false;
		if (selectedPoint && isJustAdded('point', selectedPoint)) {
			saveNote = { text: 'The landmark was added as "?", out of view: scroll to it, click it and press F2 to name it.', failed: false };
		}
		justAdded = null;
	}

	/** The name was left as it was: the landmark stays. */
	function keepLandmarkLabel() {
		editingPoint = false;
		justAdded = null;
	}

	/** Escape on a name: a landmark just added is not added after all; any other only closes the field. */
	function cancelLandmarkLabel() {
		editingPoint = false;
		const sel = selectedPoint;
		const set = tierSets[tierSetIndex];
		const fresh = sel !== null && isJustAdded('point', sel);
		justAdded = null;
		if (sel && set && fresh && !saving) {
			edits = cancelInserted(edits, { source: set.source, item: sel.item, index: sel.index });
			selectedPoint = null;
		}
	}

	/**
	 * The label being typed, in a popup above its lane (components/LabelPopup.svelte): of what Insert has just made (a landmark at
	 * the cursor, the interval that starts at a new boundary), or of an interval or landmark that was already there (F2, Enter on a
	 * label, the toolbar's Label). It points at the item's own start, so the cursor does not have to be moved to it, and the lane
	 * stays in view. Null when no label is being typed.
	 */
	let labelPopup = $derived.by(() => {
		const rate = timeline.sampleRate;
		if (!rate) return null;
		if (editingId !== null) {
			const meta = labelMeta[editingId];
			if (!meta) return null;
			const tier = labelTiers.find((t) => t.item === meta.ref.item);
			const iv = tier && [...tier.intervals, ...tier.empties].find((x) => x.id === editingId);
			if (!tier || !iv) return null;
			const fresh = isJustAdded('interval', meta.ref);
			// the place of its start: the boundary between it and the one before, with the room dragging gives it, and the boundaries of other
			// lanes at the same instant that go with it. The first interval starts where the recording does.
			const bd = iv.startBound === null ? undefined : tier.boundaries.find((b) => b.bound === iv.startBound);
			const links = bd ? linksFor(tier.item, bd.bound) : [];
			return {
				kind: 'interval' as const, fresh, lane: tier.name, sample: iv.start_sample, end: iv.end_sample, text: iv.label,
				title: fresh ? `New boundary in ${tier.name}` : `Label of the interval in ${tier.name}`,
				what: fresh ? 'the interval that starts here' : 'the interval',
				item: tier.item, bound: iv.startBound, index: 0,
				time: { text: ((iv.start_sample / rate) * 1000).toFixed(2), locked: bd ? null : iv.startBound === null ? 'This is the start of the recording: it cannot move' : 'This boundary cannot be moved here' },
				linked: links.length,
				room: bd ? { lo: bd.lo, hi: bd.hi } : { lo: iv.start_sample, hi: iv.start_sample },
				roomLinked: bd ? roomOf(bd, links) : { lo: iv.start_sample, hi: iv.start_sample },
				target: { kind: 'interval' as const, item: tier.item, id: editingId, index: 0, bound: iv.startBound, fresh, linked: links.length, room: bd ? { lo: bd.lo, hi: bd.hi } : { lo: iv.start_sample, hi: iv.start_sample }, roomLinked: bd ? roomOf(bd, links) : { lo: iv.start_sample, hi: iv.start_sample } }
			};
		}
		if (!editingPoint || !selectedPoint) return null;
		const tier = pointTiers.find((t) => t.item === selectedPoint!.item);
		const p = tier?.points.find((x) => x.index === selectedPoint!.index);
		if (!tier || !p) return null;
		const fresh = isJustAdded('point', selectedPoint);
		const sel = landmarkSelection(tier);
		const room = sel ? { lo: sel.lo, hi: sel.hi } : { lo: Math.round(p.t_s * rate), hi: Math.round(p.t_s * rate) };
		return {
			kind: 'point' as const, fresh, lane: tier.name, sample: Math.round(p.t_s * rate), end: Math.round(p.t_s * rate), text: p.text,
			title: fresh ? `New landmark in ${tier.name}` : `Label of the landmark in ${tier.name}`,
			what: 'the landmark',
			item: tier.item, bound: null as number | null, index: p.index,
			time: { text: ((p.t_s) * 1000).toFixed(2), locked: sel ? null : 'This landmark cannot move' },
			linked: 0, room, roomLinked: room,
			target: { kind: 'point' as const, item: tier.item, id: '', index: p.index, bound: null as number | null, fresh, linked: 0, room, roomLinked: room }
		};
	});

	// Where the popup goes, measured from the page: the cursor's x in the lane being edited (the timeline's, W6, on the lane's
	// own track) and the lane's top and bottom. It follows the lane when the view is zoomed or scrolled or the window resized. The
	// lane is brought into view first, since the popup is of no use if the lane it names is not on the screen.
	let popupAnchor = $state<{ x: number; laneTop: number; laneBottom: number } | null>(null);
	let popupTick = $state(0);
	let popupScrolledTo: string | null = null;
	let popupRevealedFor: string | null = null;
	$effect(() => {
		const p = labelPopup;
		void [timeline.viewStartSample, timeline.samplesPerPixel, laneWidth, popupTick];
		if (!p) {
			popupAnchor = null;
			popupScrolledTo = null;
			popupRevealedFor = null;
			return;
		}
		const lane = document.querySelector<HTMLElement>(`[data-tier="${CSS.escape(p.lane)}"]`);
		const track = lane?.querySelector<HTMLElement>('.track');
		const key = `${p.lane}:${p.sample}`;
		if (lane && popupScrolledTo !== key) {
			popupScrolledTo = key;
			lane.scrollIntoView({ block: 'nearest', inline: 'nearest' });
		}
		// Some of the item is in view (an interval whose start is off the left edge still is): the popup points at the edge of what is
		// seen, and the view is left alone. None of it in view (a landmark off the screen, an interval beyond an edge): the view is moved to
		// it, once (not the cursor, which stays where it is). If it is still not there, or is scrolled away again while the name is being
		// typed, the popup stays and points at the edge of the lane the place is beyond: the naming is not given up.
		const viewEnd = timeline.viewStartSample + laneWidth * timeline.samplesPerPixel;
		const inView = p.end >= timeline.viewStartSample && p.sample <= viewEnd;
		if (lane && track && !inView && popupRevealedFor !== key && timeline.sampleRate) {
			popupRevealedFor = key;
			const into = p.sample - (timeline.viewStartSample + (laneWidth * timeline.samplesPerPixel) / 4);
			timeline = scrollBySamples(timeline, into, laneWidth);
			return;
		}
		if (lane && track) {
			const t = track.getBoundingClientRect();
			const x = t.left + Math.min(Math.max(sampleToX(timeline, p.sample), 0), t.width);
			const l = lane.getBoundingClientRect();
			popupAnchor = { x, laneTop: l.top, laneBottom: l.bottom };
			return;
		}
		// no such lane on the page: nothing to point at, so it is left as it is made (as a name asked for out of view always was)
		popupAnchor = null;
		untrack(() => (p.kind === 'interval' ? intervalNameUnshown() : landmarkLabelUnshown()));
	});


	/**
	 * What the popup is the label of, as it was when it opened, with the room the item has. A blur can end the popup after the page has
	 * moved on (a click on another lane clears the item that was being named), and what was typed must still go where it was typed, and
	 * be judged by the room it had then.
	 */
	type PopupTarget = {
		kind: 'interval' | 'point';
		item: number;
		id: string;
		index: number;
		bound: number | null;
		fresh: boolean;
		linked: number;
		room: { lo: number; hi: number };
		roomLinked: { lo: number; hi: number };
	};

	/** Why a place typed in the popup (ms) is not one the item may have, or null: it stops at its neighbours, as dragging does. */
	function timeProblemFor(ms: number, alone: boolean, t: PopupTarget): string | null {
		const rate = timeline.sampleRate;
		if (!rate) return null;
		const sample = Math.round((ms * rate) / 1000);
		const room = alone ? t.room : t.roomLinked;
		if (sample >= room.lo && sample <= room.hi) return null;
		const ms2 = (n: number) => ((n / rate) * 1000).toFixed(2);
		return `It can go from ${ms2(room.lo)} to ${ms2(room.hi)} ms: it stops at its neighbours${!alone && t.linked > 0 ? ' and those of the boundaries that go with it' : ''}`;
	}

	/**
	 * The popup's Enter: the label, and where the start goes if it was changed, as ONE step to undo. The cursor stays where it is (a
	 * drag moves it to the boundary; typing a place in a popup does not). It works from what the popup was opened for, not from the
	 * page's state now.
	 */
	function commitPopup(text: string, move: { ms: number; alone: boolean } | null, t: PopupTarget) {
		const rate = timeline.sampleRate;
		if (!rate) return;
		const before = edits;
		if (t.kind === 'interval') commitLabel(t.id, text);
		else commitLandmarkLabel(t.item, t.index, text);
		if (move) {
			const afterLabel = edits;
			const sample = Math.round((move.ms * rate) / 1000);
			if (t.kind === 'interval' && t.bound !== null) moveTierBoundary(t.item, t.bound, sample, move.alone, false);
			else if (t.kind === 'point') moveLandmark(t.item, t.index, sample, false);
			// asked for and not done (saving, or nothing found to move): say so, rather than close with the old place and no word
			if (edits === afterLabel) saveNote = { text: 'The place typed was not changed: nothing could be moved there now.', failed: true };
		}
		edits = joinSteps(before, edits, t.fresh);
	}

	/** Put the cursor in view, so that what is inserted at it can be seen and named. */
	function keepCursorInView() {
		if (cursorSample === null) return;
		const before: NavState = { timeline, cursorSample, selectionStart, selectionEnd };
		applyNav(moveCursorSamples(before, 0, laneWidth), cursorSample);
	}

	function undoLabel(redo: boolean) {
		if (saving) return;
		edits = redo ? redoEdit(edits) : undoEdit(edits);
	}

	/** The annotation files with unsaved edits, saved one after another; the first that cannot be asked about waits. */
	async function saveEdits(nestingAccepted: string | null = null) {
		if (saving || !selected || !dirty) return;
		const source = sourcesEdited(edits)[0];
		// The schema asks before a file with a place where nested lanes disagree is saved: the file being saved, which
		// is not always the one on show, and each file in its turn (the reader's "save anyway" is for one file).
		if (nestingEnforced && source !== nestingAccepted) {
			const n = nestingIssuesFor(source).length;
			if (n > 0) {
				askNesting = { source, count: n };
				return;
			}
		}
		return saveTo(source);
	}

	/** Saves the annotation `source` (its edited tiers, whole) as its next revision. */
	async function saveTo(source: string, andTheRest = true) {
		const item = selected;
		if (!item || saving) return;
		const set = tierSets.find((x) => x.source === source);
		if (!set || set.read_only) {
			saveNote = { text: `Not saved: ${set?.read_only || `${source} is not one of this recording's annotations`}.`, failed: true };
			return;
		}
		saving = true;
		saveNote = null;
		let saved = false;
		try {
			const res = await saveTiers(item, source, set.revision, tiersToSave(edits, source, set.tiers, set.point_tiers, set.sample_rate));
			if (item !== selected) return;
			const { sets } = await tiersFor(item);
			if (item !== selected) return;
			edits = dropSource(edits, source);
			tierSets = mergeSets(tierSets, sets, sourcesEdited(edits));
			const at = sets.findIndex((x) => x.source === res.saved);
			tierSetIndex = at >= 0 ? at : defaultSetIndex(sets);
			saveNote = { text: `Saved ${res.saved} (revision ${res.revision}).`, failed: false };
			saved = true;
		} catch (e) {
			if (e instanceof ConflictError) askConflict = { source, current: e.current };
			saveNote = { text: `Not saved: ${e instanceof Error ? e.message : String(e)}`, failed: true };
		} finally {
			saving = false;
		}
		// Edits in another file wait their turn: after `saving` is cleared, which the next save needs.
		// (An autosave leaves it: the next file is the effect's to take, so a failure stops it.)
		if (saved && dirty && andTheRest) await saveEdits();
	}

	/**
	 * Reads the annotations of a recording. A slower answer for a recording the reader has already left is ignored, whether
	 * it succeeded or failed. A failure is said, with a way to try again: it is not "no annotations", which would offer to
	 * make one for a recording that has them.
	 */
	async function loadTiers(wanted: string, select: string | null = null) {
		tiersError = null;
		try {
			const { sets, skipped } = await tiersFor(wanted);
			if (wanted !== selected) return;
			tierSets = sets;
			const at = select ? sets.findIndex((x) => x.source === select) : -1;
			tierSetIndex = at >= 0 ? at : defaultSetIndex(sets);
			tiersLoaded = true;
			const why = sets.find((x) => x.rules_error)?.rules_error;
			const notes: string[] = [];
			if (why) notes.push(`The annotation schema did not load, so a boundary moves alone, in its own lane: ${why}`);
			if (skipped.length > 0) {
				// never just missing: which TextGrid, and why it could not be made an annotation
				const list = skipped.slice(0, 3).map((x) => `${x.source} (${x.reason})`).join('; ');
				notes.push(`Not shown: ${list}${skipped.length > 3 ? ` and ${skipped.length - 3} more` : ''}.`);
			}
			if (notes.length > 0) saveNote = { text: notes.join(' '), failed: true };
		} catch (e) {
			if (wanted !== selected) return;
			tierSets = [];
			tiersLoaded = false;
			tiersError = e instanceof Error ? e.message : String(e);
		}
	}

	/** The schema the annotation on screen was made under, when it is one the server has. */
	let currentSchema = $derived(schemasList.find((x) => x.id === tierSets[tierSetIndex]?.schema_id));

	/** What the Properties dialog of a lane shows of its nesting, and where a change is written. */
	function nestingFor(lane: string | null) {
		const sch = currentSchema;
		if (!sch || lane === null) return null;
		return {
			relations: relationsOf(sch, lane),
			schemaName: sch.name,
			where:
				sch.source === 'user'
					? `A change is written to ${sch.path}, with its comments kept.`
					: 'A change is written to your copy of this schema, made in your schemas folder with the first change; the shipped schema is not touched.',
			intervalLanes: allLanes.filter((l) => l.kind === 'interval' && l.name !== lane).map((l) => l.name),
			otherLanes: allLanes.filter((l) => l.name !== lane).map((l) => l.name)
		};
	}

	/** What the dialog needs to offer the same change to the schema: the lanes it has, and every lane its file names. */
	function schemaLaneFor(sch: AnnotationSchema | undefined) {
		if (!sch || sch.source === undefined) return null;
		return { schemaName: sch.name, lanes: sch.lanes.map((l) => l.name), mentioned: sch.mentioned ?? sch.lanes.map((l) => l.name) };
	}

	/** Opens the annotation's schema file in the person's editor; a shipped schema is copied first. */
	async function openSchemaInEditor() {
		const sch = currentSchema;
		if (!sch) return;
		laneError = null;
		try {
			const got = await openSchemaFile(sch.id);
			await loadSchemas();
			saveNote = {
				text: got.copied
					? `Made your copy of ${sch.name} (${got.path}) and opened it. Changes you save in the editor are read here within a few seconds.`
					: `Opened ${got.path}. Changes you save in the editor are read here within a few seconds.`,
				failed: false
			};
		} catch (e) {
			// a shipped schema was copied before the editor was tried: the list is read again, so it shows the copy
			await loadSchemas().catch(() => {});
			laneError = e instanceof Error ? e.message : String(e);
		}
	}

	/**
	 * The schema files are read again every few seconds while the page is shown, since a person may change one in an editor. A
	 * reading that differs from the last is said, and the rules of the annotations on screen are read again. Nothing is read
	 * while something is being saved or a dialog is changing the schema itself: its own writes report themselves.
	 */
	const SCHEMA_WATCH_MS = 2000;
	$effect(() => {
		if (!canCreate) return;
		let stop = false;
		const tick = async () => {
			if (stop || document.visibilityState !== 'visible' || laneBusy || saving) return;
			const gen = schemasGen;
			let got;
			try {
				got = await annotationSchemas();
			} catch {
				return; // the next one tries again; a failure to read is not a change
			}
			if (stop || laneBusy || saving || gen !== schemasGen) return;
			const note = schemaChangeNote(currentSchema, got.schemas, schemasProblems, got.problems);
			const changed = JSON.stringify(got.schemas.map((x) => [x.id, x.hash, x.source])) !== JSON.stringify(schemasList.map((x) => [x.id, x.hash, x.source]));
			schemasList = got.schemas;
			schemasProblems = got.problems;
			if (changed) await refreshRules().catch(() => {});
			if (note) saveNote = note;
		};
		const timer = setInterval(() => void tick(), SCHEMA_WATCH_MS);
		return () => {
			stop = true;
			clearInterval(timer);
		};
	});

	/** Rules are read again for the annotations on screen (the schema or a rule file changed), without touching what is in them. */
	async function refreshRules() {
		const item = selected;
		if (!item) return;
		const { sets } = await tiersFor(item);
		if (item !== selected) return;
		tierSets = tierSets.map((s) => {
			const f = sets.find((x) => x.source === s.source);
			return f ? { ...s, rules: f.rules, rules_error: f.rules_error } : s;
		});
	}

	/** Writes changes to a lane's relations into the annotation's schema file, one after another, on the hash each leaves. */
	async function runSchemaEdits(lane: string, edits: SchemaEdit[], saying?: { done: string; copied: string; unwritten: string }): Promise<boolean> {
		const sch = currentSchema;
		if (!sch || edits.length === 0) return true;
		laneError = null;
		laneBusy = true; // the dialog and the schema poll wait for it
		let hash = sch.hash;
		let copied = false;
		let where = sch.path ?? '';
		const written: string[] = [];
		const what = (e: SchemaEdit) =>
			e.op === 'set_parent' ? 'what it nests in' : e.op === 'set_siblings' ? 'its siblings' : e.op === 'set_inside' ? 'what it lies inside' : e.op === 'add_lane' ? 'the new lane' : 'the new name';
		try {
			for (const e of edits) {
				const got = await editSchema(sch.id, e, hash);
				hash = got.schema.hash;
				copied = copied || got.copied;
				where = got.path;
				written.push(what(e));
			}
			await loadSchemas();
			await refreshRules();
			saveNote = {
				text: copied
					? `Made your copy of ${sch.name} (${where}) and wrote ${saying?.copied ?? `the nesting of ${lane}`} to it. The shipped schema is not touched.`
					: `Wrote ${saying?.done ?? `the nesting of ${lane}`} to ${where}.`,
				failed: false
			};
			return true;
		} catch (e) {
			await loadSchemas().catch(() => {});
			laneError = e instanceof Error ? e.message : String(e);
			// what was written before the failure is in the file, and is said
			const before = written.length > 0 ? `Wrote ${written.join(' and ')} to ${where}, but not the rest: ` : (saying?.unwritten ?? 'Not changed: ');
			saveNote = { text: `${before}${laneError}`, failed: true };
			return false;
		} finally {
			laneBusy = false;
		}
	}

	type LaneSubmit = { name: string; kind: 'interval' | 'point'; before: string; role?: string; modifies?: string; relations?: Relations; inSchema?: boolean };

	/** What the lane dialog asked for, once it is asked and confirmed where that is needed. */
	async function submitLane(r: LaneSubmit) {
		const d = laneDialog;
		if (!d) return;
		let done: boolean;
		if (d.mode === 'add') {
			done = await runLaneOp({ op: 'add', name: r.name, kind: r.kind, ...(r.before ? { before: r.before } : {}), ...(r.role ? { role: r.role } : {}), ...(r.modifies ? { modifies: r.modifies } : {}) });
			// asked first: only with the box ticked does the schema get the lane too, before the schema's own lane that this one goes before
			if (done && r.inSchema) {
				const at = currentSchema?.lanes.some((l) => l.name === r.before) ? r.before : '';
				// the lane is in the annotation whatever the schema says, so the dialog closes either way (a retry would add it twice);
				// the status line says whether the schema took it
				await runSchemaEdits(r.name, [{ op: 'add_lane', lane: r.name, kind: r.kind, ...(at ? { before: at } : {}) }], { done: `the lane ${r.name}`, copied: `the lane ${r.name}`, unwritten: `The lane ${r.name} is in the annotation; the schema was not changed: ` });
			}
		} else {
			const own = d.name ?? '';
			const renamed = r.name !== own;
			done = renamed ? await runLaneOp({ op: 'rename', name: own, new_name: r.name }) : true;
			// the lane has its new name now, whatever happens next: a retry is of the relations, not of the rename
			if (done && renamed) laneDialog = { mode: 'properties', name: r.name };
			// asked first: the schema's file follows the rename only with the box ticked, and then carries the lane's relations along
			let followed = false;
			if (done && renamed && r.inSchema) {
				done = await runSchemaEdits(r.name, [{ op: 'rename_lane', lane: own, new_name: r.name }], { done: `${r.name} in place of ${own}`, copied: `${r.name} in place of ${own}`, unwritten: `${own} is renamed ${r.name} in the annotation; the schema was not changed: ` });
				followed = done;
				// the annotation has its new name, so the dialog does not stay on a rename it cannot repeat: the status line says what is where
				if (!done) laneDialog = null;
			}
			if (done && r.relations) {
				// a lane with a new name has no entries under it in the schema unless the rename was followed into it: everything it
				// is given is written for the new name
				const before = renamed && !followed ? noRelations() : relationsOf(currentSchema, r.name);
				done = await runSchemaEdits(r.name, relationEdits(r.name, before, r.relations));
			}
		}
		if (done) laneDialog = null;
	}

	function openLaneMenu(name: string, x: number, y: number) {
		laneMenu = { name, x, y };
	}

	function chooseLaneCommand(command: 'add' | 'properties' | 'up' | 'down' | 'delete') {
		const m = laneMenu;
		laneMenu = null;
		if (!m) return;
		laneError = null;
		const lane = allLanes.find((l) => l.name === m.name);
		const set = tierSets[tierSetIndex];
		if (!lane || !set) return;
		if (command === 'add') laneDialog = { mode: 'add', name: null };
		else if (command === 'properties') laneDialog = { mode: 'properties', name: m.name };
		else if (command === 'up' || command === 'down') {
			const to = moveTarget(allLanes.map((l) => l.name), m.name, command === 'up' ? -1 : 1);
			if (to !== null) void runLaneOp({ op: 'move', name: m.name, to });
		} else {
			const tier = lane.kind === 'interval' ? set.tiers.find((t) => t.name === m.name) : undefined;
			const point = lane.kind === 'point' ? set.point_tiers.find((t) => t.name === m.name) : undefined;
			askLaneDelete = {
				name: m.name,
				kind: lane.kind,
				items: tier ? tier.intervals.length : (point?.points.length ?? 0),
				labelled: tier ? tier.intervals.filter((iv) => iv.text.trim() !== '').length : 0
			};
		}
	}

	/** Changes the lanes of the annotation on screen (saved at once as its next revision), and shows it as it now is. */
	async function runLaneOp(change: LaneOp): Promise<boolean> {
		const item = selected;
		const set = tierSets[tierSetIndex];
		if (!item || !set || laneBusy || saving || laneBlocked) return false;
		// busy for the page as a whole until the new lanes are read back: an edit made against the old numbering would be
		// kept by mergeSets against the old lanes, and its save would name the wrong ones
		laneBusy = true;
		saving = true;
		laneError = null;
		try {
			await changeLanes(item, set.source, set.revision, change);
			if (item !== selected) return true;
			const { sets } = await tiersFor(item);
			if (item !== selected) return true;
			tierSets = mergeSets(tierSets, sets, sourcesEdited(edits));
			const at = sets.findIndex((x) => x.source === set.source);
			if (at >= 0) tierSetIndex = at;
			selectedRef = null;
			selectedPoint = null;
			intervalEnd = null;
			editingId = null;
			editingPoint = false;
			justAdded = null;
			// the lane just made, renamed or moved is the one being edited, by its place now; after a delete, none is chosen
			const name = change.op === 'rename' ? change.new_name : change.op === 'delete' ? null : change.name;
			const now = tierSets[tierSetIndex];
			editLaneRaw = name && now ? ([...now.tiers, ...(now.point_tiers ?? [])].find((t) => t.name === name)?.item ?? null) : null;
			saveNote = {
				text:
					change.op === 'add' ? `Added the lane ${change.name}.` : change.op === 'move' ? `Moved the lane ${change.name}.` : change.op === 'rename' ? `Renamed ${change.name} to ${change.new_name}.` : `Deleted the lane ${change.name}. The annotation as it was is in its history.`,
				failed: false
			};
			return true;
		} catch (e) {
			if (e instanceof ConflictError) askConflict = { source: set.source, current: e.current };
			laneError = e instanceof Error ? e.message : String(e);
			saveNote = { text: `Not changed: ${laneError}`, failed: true };
			return false;
		} finally {
			laneBusy = false;
			saving = false;
		}
	}

	/** Makes the annotation of the recording from the schema the reader chose, and opens it for editing. */
	async function makeAnnotation(req: NewAnnotationRequest) {
		const item = selected;
		if (!item || creating) return;
		creating = true;
		createError = null;
		try {
			const made = await createAnnotation(item, req);
			if (item !== selected) return;
			newOpen = false; // it exists now, whatever happens next: the form is not for it again
			try {
				const { sets } = await tiersFor(item);
				if (item !== selected) return;
				tierSets = mergeSets(tierSets, sets, sourcesEdited(edits));
				const at = sets.findIndex((x) => x.source === made.source);
				tierSetIndex = at >= 0 ? at : defaultSetIndex(sets);
				tiersLoaded = true;
				saveNote = { text: `Made ${made.source}: one empty interval in each interval lane, to be cut and labelled.`, failed: false };
				setEditMode(true);
			} catch (e) {
				// made, but not read back: say so, and offer to read again (the form would only meet "that name exists")
				tiersLoaded = false;
				tiersError = `${made.source} was made, but its lanes could not be read: ${e instanceof Error ? e.message : String(e)}`;
			}
		} catch (e) {
			createError = e instanceof Error ? e.message : String(e);
		} finally {
			creating = false;
		}
	}

	/** The reader chose to reload an annotation that changed under them: its edits are dropped, its new content read. */
	async function reloadAnnotation(source: string) {
		const item = selected;
		if (!item || saving) return;
		try {
			const { sets } = await tiersFor(item);
			if (item !== selected) return;
			edits = dropSource(edits, source);
			tierSets = mergeSets(tierSets, sets, sourcesEdited(edits));
			const at = sets.findIndex((x) => x.source === source);
			tierSetIndex = at >= 0 ? at : defaultSetIndex(sets);
			saveNote = { text: `Reloaded ${source}; your edits to it were dropped.`, failed: false };
		} catch (e) {
			saveNote = { text: `Not reloaded: ${e instanceof Error ? e.message : String(e)}`, failed: true };
		}
	}

	// Autosave (the settings file, opt-in): a while after the last change, and only where the destination is already
	// settled (tiers/autosave.ts), never while something is half done or a question is open. A save that failed is not
	// tried again until something changes, or it would fail every few seconds for ever.
	let autosave = $state(NO_AUTOSAVE);
	let settingsError = $state<string | null>(null);
	let autosaveFailedFor: unknown = null;
	// Read at the start and whenever focus returns to the window, so a change to the file needs no restart.
	const beginSettingsAsk = latestOnly();
	function loadSettings() {
		const current = beginSettingsAsk();
		void userSettings().then((r) => {
			// Focus can come twice in a moment: only the answer to the latest ask is the file as it is now.
			if (!r || !current()) return;
			autosave = r.settings.autosave;
			applyFontSize(r.settings.ui?.font_size ?? 0);
			if (!tracksDefaulted) {
				tracksDefaulted = true;
				shown = fromNames(r.settings.ui?.tracks);
			}
			settingsError = r.error ?? null;
		});
	}
	$effect(() => {
		loadSettings();
		window.addEventListener('focus', loadSettings);
		return () => window.removeEventListener('focus', loadSettings);
	});
	$effect(() => {
		const cfg = autosave;
		const e = edits;
		const item = selected;
		const busy =
			saving ||
			editingId !== null ||
			editingPoint ||
			dragging !== null ||
			askConflict !== null ||
			askDiscard !== null ||
			askClose ||
			askMerge !== null ||
			askNesting !== null ||
			askReplace !== null ||
			askWide !== null ||
			askDelete !== null ||
			askRename !== null ||
			askLaneDelete !== null;
		if (!cfg.enabled || !item || !dirty || busy || e === autosaveFailedFor) return;
		const target = autosaveTarget(
			sourcesEdited(e),
			tierSets.filter((x) => x.read_only).map((x) => x.source)
		);
		if (!target) return;
		// The schema asks first, and an autosave asks nothing: a file with a disagreement is left for the reader to save.
		if (nestingEnforced && nestingIssuesFor(target).length > 0) return;
		const timer = setTimeout(async () => {
			await saveTo(target, false);
			if (saveNote?.failed) autosaveFailedFor = edits;
		}, cfg.seconds * 1000);
		return () => clearTimeout(timer);
	});

	/** Choosing another recording with edits unsaved asks first; the list is put back where it was. */
	function chooseRecording(next: string, select: HTMLSelectElement) {
		if (next === selected) return;
		if (dirty) {
			select.value = selected ?? '';
			askDiscard = next;
			return;
		}
		selected = next;
	}

	/** Closing or reloading the page with edits unsaved: the browser's own warning, which cannot be worded. */
	/**
	 * The desktop window refuses to close until this page says to (desktop/closeguard.go), because only the page
	 * knows whether edits would be lost. Nothing unsaved: close at once. Otherwise the reader is asked, and
	 * closing is only ever the answer "close without saving"; Escape and "keep editing" leave the window as it is.
	 */
	const tellShell = (route: string) => void fetch(route, { method: 'POST' }).catch(() => {});
	function closeRequested() {
		if (!dirty) return tellShell('/__shell/close');
		tellShell('/__shell/ask'); // the reader has it now: no time limit
		askClose = true;
	}
	// The shell tells the page by answering a request the page keeps waiting on. In a browser there is no such
	// route (a 404, or the site's own page, which is not the word "close"), and the page stops asking.
	$effect(() => {
		let alive = true;
		(async () => {
			while (alive) {
				try {
					const r = await fetch('/__shell/wait');
					if (!alive) return;
					if (r.status === 204) continue;
					if (!r.ok || (await r.text()) !== 'close') return;
					closeRequested();
				} catch {
					await new Promise((done) => setTimeout(done, 1000));
				}
			}
		})();
		return () => {
			alive = false;
		};
	});

	function warnBeforeLeaving(event: BeforeUnloadEvent) {
		if (!dirty) return;
		event.preventDefault();
		event.returnValue = '';
	}

	/**
	 * Keyboard navigation, the Motif xkl bindings. The decisions all live in
	 * keys.ts; this only supplies the current state, applies what comes back,
	 * and performs the few actions a pure function cannot - a dialog, and the
	 * audio element.
	 */
	function onKeydown(event: KeyboardEvent) {
		// A question is open (a native modal dialog): the page's own shortcuts wait for the answer. Otherwise Ctrl+Z, Ctrl+S,
		// Ctrl+J, Insert or Delete would change the annotations behind a question that is about how they were.
		if (document.querySelector('dialog[open]')) return;
		// A lane's menu is open: the keys are the menu's (Escape, the arrows, Enter), not the annotation's behind it.
		if (laneMenu || tracksMenuOpen || toolbarPopupOpen) return;
		// Never steal a keystroke aimed at a control. Without this, choosing a
		// file with the keyboard would zoom the waveform instead.
		if ((event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey && event.key.toLowerCase() === 'f' && (labelTiers.length || pointTiers.length)) {
			event.preventDefault();
			openSearch();
			return;
		}
		const el = event.target as HTMLElement | null;
		if (el && (el.tagName === 'INPUT' || el.tagName === 'SELECT' || el.tagName === 'TEXTAREA' || el.isContentEditable)) {
			return;
		}
		if (event.ctrlKey || event.metaKey) {
			const k = event.key.toLowerCase();
			if (k === 's' && !event.altKey) {
				event.preventDefault();
				void saveEdits();
			} else if (k === 'z' && !event.altKey) {
				event.preventDefault();
				undoLabel(event.shiftKey);
			} else if (k === 'y' && !event.altKey && !event.shiftKey) {
				event.preventDefault();
				undoLabel(true);
			} else if (k === 'j' && !event.altKey && !event.shiftKey && editMode) {
				event.preventDefault();
				mergeSelected();
			} else if (k === 'c' && !event.altKey && !event.shiftKey && (selectedRef || selectedPoint) && !window.getSelection()?.toString()) {
				// text selected on the page is the browser's to copy; otherwise a selected label or landmark is ours
				event.preventDefault();
				copySelected();
			} else if (k === 'x' && !event.altKey && !event.shiftKey && canChangeNow() && (selectedRef || selectedPoint) && !window.getSelection()?.toString()) {
				event.preventDefault();
				cutSelected();
			} else if (k === 'v' && !event.altKey && !event.shiftKey && editMode && clip) {
				event.preventDefault();
				pasteHere();
			}
			return;
		}
		if (event.altKey) return;
		if (event.key === 'F8' && selected && nestingPairs > 0) {
			event.preventDefault();
			if (!nestingOpen) nestingOpen = true;
			stepNesting(event.shiftKey ? -1 : 1);
			return;
		}
		if (event.key === 'Insert' && selected && editMode) {
			event.preventDefault();
			insertHere();
			return;
		}
		if (event.key === 'Delete' && selected && editMode) {
			event.preventDefault();
			deleteSelected();
			return;
		}
		if (event.key === 'F2' && selected) {
			event.preventDefault();
			editSelected();
			return;
		}

		if (event.key === 'Escape' && helpOpen) {
			helpOpen = false;
			event.preventDefault();
			return;
		}
		if (!selected) return;

		const before: NavState = {
			timeline,
			cursorSample: cursorSample ?? 0,
			selectionStart,
			selectionEnd
		};
		const result = handleKey(before, event.key, laneWidth);
		if (!result) return; // not ours; leave the browser its shortcuts
		event.preventDefault();
		applyNav(result.state, before.cursorSample);

		// A key for a track that is hidden says so rather than doing nothing (design 15, §4.3).
		const hidden = keyNote(result.request?.kind, shown);
		if (hidden) {
			sayKey(hidden);
			return;
		}
		sayKey(null);
		switch (result.request?.kind) {
			case 'goto-time':
				promptForTime();
				break;
			case 'play-region':
				if (selectionStart !== null && selectionEnd !== null) {
					waveform?.playRegion(
						Math.min(selectionStart, selectionEnd),
						Math.max(selectionStart, selectionEnd)
					);
				} else {
					error = 'No region selected - set w and e first.';
				}
				break;
			case 'play-all':
				waveform?.playAll();
				break;
			case 'play-pause':
				waveform?.playPause();
				break;
			case 'stop-audio':
				waveform?.stop();
				break;
			case 'help':
				helpOpen = !helpOpen;
				break;
			// The original moves minmag and maxmag TOGETHER by 2 dB
			// (xkl.c:2647): lighten raises the window so less of the signal
			// clears it, darken lowers it so more does. Sliding, not widening.
			case 'lighten':
				gramShiftDb = Math.min(40, gramShiftDb + 2);
				break;
			case 'darken':
				gramShiftDb = Math.max(-40, gramShiftDb - 2);
				break;
			case 'contrast-more':
				gramRangeDb = Math.max(10, gramRangeDb - 5);
				break;
			case 'contrast-less':
				gramRangeDb = Math.min(90, gramRangeDb + 5);
				break;
			case 'cycle-levels':
				gramLevels =
					LEVEL_CYCLE[(LEVEL_CYCLE.indexOf(gramLevels) + 1) % LEVEL_CYCLE.length];
				break;
			// Multiplicative, so each press is the same proportional change
			// whichever end of the range it starts from - a fixed step would
			// be coarse near 0.3 and imperceptible near 3.
			case 'gamma-down':
				gramGamma = Math.max(0.3, Math.round((gramGamma / 1.25) * 100) / 100);
				break;
			case 'gamma-up':
				gramGamma = Math.min(3, Math.round(gramGamma * 1.25 * 100) / 100);
				break;
			case 'spectrum-dft':
				mode = 'none';
				refreshSlice();
				break;
			case 'spectrum-smoothed':
				mode = 'smoothed';
				refreshSlice();
				break;
			case 'spectrum-lpc':
				mode = 'lpc';
				refreshSlice();
				break;
			case 'tier-back':
				stepTier(steppingTier, -1);
				break;
			case 'tier-forward':
				stepTier(steppingTier, 1);
				break;
			case 'spectrum-both':
				mode = 'both';
				refreshSlice();
				break;
			// Only worth a round trip if an LPC curve is actually on screen.
			case 'lpc-fewer':
				lpcCoefficients = Math.max(LPC_MIN, lpcCoefficients - 1);
				if (envelopeShown.lpc) refreshSlice();
				break;
			case 'lpc-more':
				lpcCoefficients = Math.min(LPC_MAX, lpcCoefficients + 1);
				if (envelopeShown.lpc) refreshSlice();
				break;
			case 'reset-gram':
				({
					rangeDb: gramRangeDb,
					shiftDb: gramShiftDb,
					levels: gramLevels,
					gamma: gramGamma
				} = GRAM_DEFAULTS);
				break;
			case 'cycle-window':
				gramWindowMs = nextWindowMs(gramWindowMs);
				break;
		}
	}

	function applyNav(next: NavState, previousCursor: number) {
		timeline = next.timeline;
		selectionStart = next.selectionStart;
		selectionEnd = next.selectionEnd;
		if (next.cursorSample !== previousCursor || cursorSample === null) {
			// Moving the cursor re-analyses the slice at that instant, which is
			// what makes b/f/arrow navigation useful rather than merely visual.
			seek(next.cursorSample);
		}
	}

	/**
	 * The wheel, moving the cursor the way every other control does - but
	 * bounded to 5..200 ms, so a notch is neither most of a second when zoomed
	 * out nor a tenth of a millisecond when zoomed in. Panning (shift) stays
	 * unbounded: crossing a long file a fifth of a second at a time would be
	 * useless, and the cursor is not moving anyway.
	 */
	function nudgeCursor(deltaSamples: number) {
		const step = wheelStepSamples(deltaSamples, timeline);
		const before: NavState = {
			timeline,
			cursorSample: cursorSample ?? 0,
			selectionStart,
			selectionEnd
		};
		applyNav(moveCursorSamples(before, step, laneWidth), before.cursorSample);
	}

	/**
	 * The wheel, over ANY lane.
	 *
	 * Bound to the stack rather than to the waveform, because the lanes are
	 * one picture of one signal: a pointer resting over the spectrogram or the
	 * energy row is looking at the same instant, and having only one of them
	 * respond is an accident of which lane was built first. Bound in ONE
	 * place, so a notch cannot be counted twice by a lane and its container.
	 */
	function onWheel(event: WheelEvent) {
		if (event.ctrlKey || event.metaKey) return; // the browser's page zoom

		// The one exception to "every lane answers the wheel" (W23): a tier
		// stack with a scrollbar that ignored the wheel would be broken by
		// every expectation a reader brings to a page.
		//
		// It owns the wheel COMPLETELY while it has a scrollbar. Absorbing it
		// only while there was room left to scroll meant that reaching the
		// bottom of the list and carrying on handed the same gesture to the
		// cursor - so the time line jumped mid-scroll, which is a worse
		// surprise than a wheel that does nothing at the end of a list.
		const box = (event.target as HTMLElement | null)?.closest?.('[data-tier-scroll]');
		if (box instanceof HTMLElement && ownsWheel(box)) return;
		// deltaY is not pixels until wheelPixels says what it is.
		const px = wheelPixels(event, laneWidth || 1);
		if (px === 0) return;
		event.preventDefault();
		const samples = Math.round(px * timeline.samplesPerPixel);
		if (event.shiftKey) {
			// Panning is unbounded; only the cursor step is.
			timeline = scrollBySamples(timeline, samples, laneWidth);
		} else {
			nudgeCursor(samples);
		}
	}

	/**
	 * A click anywhere on a lane moves the cursor to that instant.
	 *
	 * Like the wheel, bound once on the stack rather than per lane. Two things
	 * it has to get right:
	 *
	 *   The x is measured against the TRACK the pointer is over, found through
	 *   the DOM rather than by subtracting a gutter and a border from the
	 *   stack's own edge. That arithmetic is what got the lane width wrong
	 *   once already, and it is not stable under a style change.
	 *
	 *   Only tracks marked data-timeline answer. The formant lane's track is a
	 *   readout, not a time axis, and a click there would otherwise seek to
	 *   wherever a dB label happened to sit.
	 */
	function onLaneClick(event: MouseEvent) {
		const el = event.target as HTMLElement | null;
		if (!el) return;
		// A control is its own affordance: an interval button seeks to the
		// boundary it names, and neither it nor the theme toggle should also
		// be read as a point on the time axis.
		if (el.closest('button, a, input, select, textarea')) return;

		const track = el.closest('[data-timeline]');
		if (!track) return;
		const rect = track.getBoundingClientRect();
		seek(xToSample(timeline, event.clientX - rect.left));
	}

	/** Re-ask for the slice at the current cursor, after changing what is shown. */
	function refreshSlice() {
		if (cursorSample !== null) seek(cursorSample);
	}

	/**
	 * The end of the interval last selected on a tier, drawn in the waveform and the spectrogram beside
	 * the cursor at its start. It lives only while the cursor stays where the selection put it: any
	 * other move of the cursor drops it (tiers/endmark.ts).
	 */
	let intervalEnd = $state<EndMark | null>(null);
	$effect(() => {
		const kept = endMarkAfterMove(intervalEnd, cursorSample);
		if (kept !== intervalEnd) intervalEnd = kept;
	});

	/**
	 * Which interval that mark is of. A boundary moved, or a move undone, changes where the interval is; the
	 * mark and the cursor at its start follow it, or the selection would name an interval that is no longer
	 * there (and F2 would not find it).
	 */
	let selectedRef = $state<{ item: number; id: string } | null>(null);
	$effect(() => {
		const ref = selectedRef;
		if (!ref) return;
		const iv = shownIntervals(labelTiers.find((t) => t.item === ref.item)).find((x) => x.id === ref.id);
		const mark = untrack(() => intervalEnd);
		const cursor = untrack(() => cursorSample);
		const next = followInterval(mark, cursor, iv ? { start: iv.start_sample, end: iv.end_sample } : null);
		if (next.mark !== mark) intervalEnd = next.mark;
		if (next.cursor !== cursor && next.cursor !== null) seek(next.cursor);
	});

	/** The "Go to time" dialog of the page's own (GoToTime.svelte); the engine's prompt cannot be titled. */
	let gotoOpen = $state(false);

	function promptForTime() {
		gotoOpen = true;
	}

	function goToTime(ms: number) {
		gotoOpen = false;
		const before: NavState = { timeline, cursorSample: cursorSample ?? 0, selectionStart, selectionEnd };
		applyNav(gotoMs(before, ms, laneWidth), before.cursorSample);
	}

	/**
	 * The chosen annotation set, as lanes.
	 *
	 * Seconds become samples HERE, where the manifest rate is known - the
	 * reader returns the TextGrid's own unit and does not guess at a rate.
	 * Empty intervals are kept as gaps rather than drawn: Praat writes silence
	 * as an unlabelled interval, and drawing those would fill the lane with
	 * empty boxes that look like annotations.
	 */
	function labelTiersFor(set: (typeof tierSets)[number] | undefined) {
		if (!set || !timeline.sampleRate) return [];
		const rate = timeline.sampleRate;
		// Every lane's intervals that are left (some may be deleted), where each is now, with the label as edited.
		const lives = new Map(set.tiers.map((t) => [t.item, liveIntervals(edits, set.source, t)]));
		// What else may hold a landmark, for a boundary that would leave one (tiers/strand.ts): the labelled intervals of
		// every lane, at the samples the containment rules see them at.
		const snap = (t: number) => Math.round(t * rate) / rate;
		const intervalLanes: CLane[] = set.tiers.map((t) => ({
			name: t.name,
			items: lives.get(t.item)!.filter((iv) => iv.text.trim() !== '').map((iv) => ({ start: snap(iv.t0), end: snap(iv.t1), label: iv.text }))
		}));
		return set.tiers.map((tier) => {
			const ref = (index: number) => ({ source: set.source, item: tier.item, index });
			const live = lives.get(tier.item)!;
			const shown = (iv: { text: string }) => (iv.text.trim() === '' ? emptyName(emptyWord(linkRules, tier.name)) : iv.text.trim());
			const interval = (iv: (typeof live)[number], j: number) => {
				const lref = ref(iv.index);
				const was = iv.index > 0 ? tier.intervals[iv.index - 1] : undefined; // one cut from another is not in the file
				return {
					// The file's own numbers: which tier, which interval. A save names them, and unlike a
					// position in this filtered list they do not move when the empty ones are left out.
					id: `${set.source}:${tier.item}:${iv.index}`,
					start_sample: Math.round(iv.t0 * rate),
					end_sample: Math.round(iv.t1 * rate),
					label: iv.text,
					// Its label changed, or it was made longer by a deletion next to it.
					edited: isEdited(edits, lref) || !was || iv.t0 !== was.t0_s || iv.t1 !== was.t1_s,
					// The boundaries at its two ends, by their numbers; none at the tier's own ends.
					startBound: iv.startBound,
					endBound: j < live.length - 1 ? live[j + 1].startBound : null
				};
			};
			return {
				name: tier.name,
				item: tier.item,
				intervals: live.flatMap((iv, j) => (iv.text.trim() === '' ? [] : [interval(iv, j)])),
				// The ones with no label: not drawn, except in the lane being edited, where they can be named,
				// deleted, or have their boundaries moved. They are not annotations, and no rule counts them.
				empties: live.flatMap((iv, j) => (iv.text.trim() === '' ? [{ ...interval(iv, j), empty: emptyWord(linkRules, tier.name) }] : [])),
				// Where the tier starts and ends, and how many intervals it has: what the nesting check needs of it.
				// (A tier with no intervals is valid, and has no extent: the check leaves it out.)
				edges: (live.length > 0 ? [Math.round(live[0].t0 * rate), Math.round(live[live.length - 1].t1 * rate)] : [0, 0]) as [number, number],
				count: live.length,
				// Every boundary that is left, the empty intervals' included: how far each may go is up to the
				// intervals either side of it, drawn or not.
				boundaries: live.slice(1).map((next, j) => {
					const prev = live[j];
					const k = next.startBound as number;
					const sample = Math.round(prev.t1 * rate);
					// the neighbours either side, and the landmarks the schema says an interval must hold: the boundary
					// stops at one rather than leave it outside (tiers/strand.ts)
					const keep = strandRoom({
						rules: linkRules,
						landmarks: landmarkLanes,
						lanes: intervalLanes,
						lane: tier.name,
						prev: { start: snap(prev.t0), end: snap(prev.t1), label: prev.text },
						next: { start: snap(next.t0), end: snap(next.t1), label: next.text }
					});
					const lo = Math.round(prev.t0 * rate) + 1;
					const hi = Math.round(next.t1 * rate) - 1;
					return {
						id: `${set.source}:${tier.item}:b${k}`,
						bound: k,
						sample,
						// never a room that leaves out the place it is at
						lo: Math.min(keep ? Math.max(lo, Math.ceil(keep.lo * rate - 1e-6)) : lo, sample),
						hi: Math.max(keep ? Math.min(hi, Math.floor(keep.hi * rate + 1e-6)) : hi, sample),
						moved: isMoved(edits, ref(k)),
						label: `${shown(prev)} and ${shown(next)}`
					};
				})
			};
		});
	}
	let labelTiers = $derived(labelTiersFor(tierSets[tierSetIndex]));

	/**
	 * The intervals a lane draws: its labelled ones, and, in Edit mode in the lane being edited, those with no label too, so
	 * they can be named, deleted, or have their boundaries taken hold of. Nothing else (stepping, search, the rules) sees them.
	 */
	function shownIntervals(tier: (typeof labelTiers)[number] | undefined): (typeof labelTiers)[number]['intervals'][number][] {
		if (!tier) return [];
		// editLane is null outside Edit mode
		return editLane === tier.item ? [...tier.intervals, ...tier.empties] : tier.intervals;
	}

	/** Every lane as the containment rules see it (contain.ts), with the edits made. */
	let containLanes = $derived.by((): CLane[] => {
		const rate = timeline.sampleRate;
		if (!rate) return [];
		return [
			...labelTiers.map((t) => ({
				name: t.name,
				items: t.intervals.map((iv) => ({ start: iv.start_sample / rate, end: iv.end_sample / rate, label: iv.label }))
			})),
			...pointTiers.map((t) => ({
				name: t.name,
				items: t.points.map((p) => {
					const at = Math.round(p.t_s * rate) / rate;
					return { start: at, end: at, label: p.text, point: true };
				})
			}))
		];
	});
	/**
	 * Annotations that break the schema's containment rules (contain.ts) as they stand now, edits included: a
	 * landmark outside its phone, a phone sticking out of its word. Said in the toolbar, not forbidden: a person
	 * mid-edit passes through states that are wrong.
	 */
	let outside = $derived.by(() => {
		const rules = linkRules;
		if (!rules?.contain?.length || !timeline.sampleRate) return [];
		return checkContain(rules, containLanes);
	});

	/** Rules this page cannot run (contain.ts): said, never skipped in silence. */
	let unreadable = $derived(linkRules ? unreadableRules(linkRules) : []);
	let editLane = $derived.by(() => {
		if (!editMode) return null;
		const known = labelTiers.some((t) => t.item === editLaneRaw) || pointTiers.some((t) => t.item === editLaneRaw);
		return known ? editLaneRaw : (labelTiers[0]?.item ?? pointTiers[0]?.item ?? null);
	});
	const laneName = (item: number | null) => labelTiers.find((t) => t.item === item)?.name ?? pointTiers.find((t) => t.item === item)?.name;
	/** Where every lane's boundaries are now, for finding which ones go together (tiers/links.ts). */
	let laneBounds = $derived<LaneBounds[]>(labelTiers.map((t) => ({ name: t.name, item: t.item, bounds: t.boundaries })));

	/**
	 * What the lane's interval ids stand for: the file's reference to it, and its label in the file. Held apart
	 * from the lane's own interval, which is what is drawn.
	 */
	let labelMeta = $derived.by(() => {
		const out: Record<string, { ref: Ref; original: string }> = {};
		const set = tierSets[tierSetIndex];
		if (!set) return out;
		for (const tier of set.tiers) {
			tier.intervals.forEach((iv, k) => {
				out[`${set.source}:${tier.item}:${k + 1}`] = {
					ref: { source: set.source, item: tier.item, index: k + 1 },
					original: iv.text
				};
			});
			// intervals cut from these and not yet saved: they have no label in the file, and a number below zero
			for (const c of insertedPoints(edits, set.source, tier.item)) {
				out[`${set.source}:${tier.item}:${c.index}`] = { ref: { source: set.source, item: tier.item, index: c.index }, original: '' };
			}
		}
		return out;
	});

	/**
	 * The point tiers of the selected level.
	 *
	 * Times arrive in SECONDS (the TextGrid's own unit) and are converted here,
	 * because this is where the manifest's sample rate is known. No identifier
	 * is minted, for the same reason the interval tiers mint none: that is the
	 * importer's decision (O1) and W8 records it cannot be retrofitted.
	 */
	let pointTiers = $derived.by(() => {
		const set = tierSets[tierSetIndex];
		if (!set || !timeline.sampleRate) return [];
		// A landmark lane with nothing in it is not drawn while viewing (a level nobody used on this recording is noise), but
		// while editing it is: there is nowhere else to add its first landmark, and a new annotation starts with every
		// landmark lane empty. One that has a landmark added and not yet saved is drawn in either mode.
		return (set.point_tiers ?? [])
			.filter((t) => t.points.length > 0 || editMode || insertedPoints(edits, set.source, t.item).length > 0)
			.map((t) => ({
				...t,
				// With the edits: where a landmark is now and what it is called, and which are not yet saved.
				// The landmarks that are left, each with its number in the file (a deleted one is not here, so the
				// position in this list is not that number).
				points: inTimeOrder([
					...t.points.flatMap((p, k) => {
						const ref = { source: set.source, item: t.item, index: k + 1 };
						if (isDeleted(edits, ref)) return [];
						return [
							{
								index: k + 1,
								t_s: pointOf(edits, ref, p.t_s),
								text: labelOf(edits, ref, p.text),
								edited: isEdited(edits, ref) || isPointMoved(edits, ref)
							}
						];
					}),
					// landmarks added and not yet saved: they have a number of their own, below zero
					...insertedPoints(edits, set.source, t.item).map((a) => ({ index: a.index, t_s: a.t, text: a.text, edited: true }))
				])
			}));
	});

	/** The landmark lanes as the containment rules see them: every item a point, where it is now. */
	let landmarkLanes = $derived.by((): CLane[] => {
		const rate = timeline.sampleRate;
		if (!rate) return [];
		return pointTiers.map((t) => ({
			name: t.name,
			items: t.points.map((p) => {
				const at = Math.round(p.t_s * rate) / rate;
				return { start: at, end: at, label: p.text, point: true };
			})
		}));
	});

	// Find in the labels. The query, matches and current place are the page's; SearchBar only shows them.
	let searchOpen = $state(false);
	let searchBar = $state<{ focus: () => void } | null>(null);
	let query = $state(noQuery());
	let searchZoom = $state(false);
	let searchNote = $state<string | null>(null);

	/** The text lanes of the level on screen, with the labels as they now read (unsaved edits included). */
	let searchLanes = $derived.by((): SearchLane[] => [
		...labelTiers.map((t) => ({
			name: t.name,
			item: t.item,
			kind: 'interval' as const,
			entries: t.intervals.map((iv) => ({ id: iv.id, label: iv.label, start: iv.start_sample, end: iv.end_sample, index: 0 }))
		})),
		...pointTiers.map((t) => ({
			name: t.name,
			item: t.item,
			kind: 'point' as const,
			entries: t.points.map((p) => ({
				id: String(p.index),
				label: p.text,
				start: Math.round(p.t_s * timeline.sampleRate),
				end: null,
				index: p.index
			}))
		}))
	]);
	// A lane the level on screen does not have is not one to search in.
	$effect(() => {
		if (query.lane !== null && !searchLanes.some((l) => l.name === query.lane)) query.lane = null;
	});
	let matches = $derived(findMatches(searchLanes, query));
	let searchProblem = $derived.by(() => {
		const c = compile(query);
		return c && !c.ok ? c.error : null;
	});
	/** The match the selection is on, if the selected label is one. */
	let currentKey = $derived(
		selectedRef
			? matchKey({ kind: 'interval', item: selectedRef.item, id: selectedRef.id })
			: selectedPoint
				? matchKey({ kind: 'point', item: selectedPoint.item, id: String(selectedPoint.index) })
				: null
	);
	$effect(() => {
		void query.text;
		void query.caseSensitive;
		void query.wholeLabel;
		void query.regex;
		void query.lane;
		searchNote = null;
	});

	function openSearch() {
		showTrack('annotations'); // Find goes to what it finds, and a hidden lane cannot show it
		searchOpen = true;
		queueMicrotask(() => searchBar?.focus());
	}

	function closeSearch() {
		searchOpen = false;
		searchNote = null;
	}

	/** Select a match as a click on it would, and show it: the cursor goes to its start, so the slice is read there. */
	function goToMatch(m: Match) {
		activeTier = m.lane;
		if (m.kind === 'interval' && m.end !== null) {
			intervalEnd = { start: m.start, end: m.end };
			selectedRef = { item: m.item, id: m.id };
			selectedPoint = null;
		} else {
			selectedPoint = { item: m.item, index: m.index };
			selectedRef = null;
			intervalEnd = null;
		}
		editingPoint = false;
		if (editMode) chooseEditLane(m.item);
		let tl = timeline;
		if (searchZoom) tl = m.end !== null ? zoomToInterval(tl, m.start, m.end, laneWidth) : zoomAroundPoint(tl, m.start, laneWidth);
		const before: NavState = { timeline, cursorSample: cursorSample ?? 0, selectionStart, selectionEnd };
		// Not zoomed to it, the view only moves as far as it takes to show the match.
		applyNav(moveCursorSamples({ ...before, timeline: tl, cursorSample: m.start }, 0, laneWidth), before.cursorSample);
	}

	/** An item the containment check lists (the toolbar's popup): the page goes to it as it goes to a find result. */
	function goToOutside(v: Violation | undefined) {
		if (!v) return;
		const rate = timeline.sampleRate;
		const start = Math.round(v.item.start * rate);
		const interval = labelTiers.find((t) => t.name === v.lane);
		const iv = interval?.intervals.find((x) => x.start_sample === start && x.label === v.item.label);
		if (interval && iv) {
			goToMatch({ lane: v.lane, item: interval.item, kind: 'interval', id: iv.id, index: 0, start: iv.start_sample, end: iv.end_sample, label: iv.label });
			return;
		}
		const points = pointTiers.find((t) => t.name === v.lane);
		const p = points?.points.find((x) => Math.round(x.t_s * rate) === start && x.text === v.item.label);
		if (points && p) {
			goToMatch({ lane: v.lane, item: points.item, kind: 'point', id: '', index: p.index, start, end: null, label: p.text });
			return;
		}
		// it was changed since the list was drawn: say so rather than do nothing
		saveNote = { text: `"${v.item.label}" in ${v.lane} is not where it was: the list has changed, open it again.`, failed: false };
	}

	// Replace. Only in Edit mode, and only in the lane being edited (the one-lane rule of Edit mode).
	let replacement = $state('');
	let askReplace = $state<ReplacePlan | null>(null);
	/** Where Replace all works, and (for more than the lane being edited) what it would do, asked about first. */
	let replaceScope = $state<ReplaceScope>('lane');
	let askWide = $state<WidePlan | null>(null);
	// a recording with one annotation has no "all annotations"
	$effect(() => {
		if (replaceScope === 'recording' && tierSets.length < 2) replaceScope = 'annotation';
	});

	/** The file's reference to a matched label, and what the file has there. */
	function labelTarget(m: Match): { ref: Ref; original: string } | null {
		if (m.kind === 'interval') return labelMeta[m.id] ?? null;
		const set = tierSets[tierSetIndex];
		const original = m.index < 0 ? m.label : set?.point_tiers.find((t) => t.item === m.item)?.points[m.index - 1]?.text;
		return set && original !== undefined ? { ref: { source: set.source, item: m.item, index: m.index }, original } : null;
	}

	function canReplaceNow(): boolean {
		return editMode && !saving && editingId === null && !editingPoint && askReplace === null && askWide === null;
	}

	/** Replace in the current match and go on to the next. With no match selected it only goes to the next one. */
	function replaceOne() {
		if (!canReplaceNow()) return;
		const here = matches.find((m) => matchKey(m) === currentKey);
		if (here) {
			const text = replaceIn(here.label, query, replacement);
			const target = labelTarget(here);
			if (here.item !== editLane) {
				saveNote = { text: 'Choose that lane to edit first (click its name).', failed: false };
				return;
			}
			if (text !== null && text !== here.label && target) {
				const problem = labelProblem(text);
				if (problem) {
					saveNote = { text: `Not replaced: ${problem}`, failed: true };
					return;
				}
				edits = setLabels(edits, [{ ...target, text }]);
				saveNote = null;
			}
		}
		stepSearch(1);
	}

	function replaceAll() {
		if (!canReplaceNow()) return;
		if (replaceScope !== 'lane') return replaceWide(replaceScope);
		const plan = planReplace(matches, query, replacement, editLane);
		if (plan.changes.length === 0) {
			const why = plan.invalid > 0 ? `${plan.invalid} would be left invalid: ${plan.invalidWhy}` : plan.otherLanes > 0 ? `the ${plan.otherLanes} ${plan.otherLanes === 1 ? 'match is' : 'matches are'} in other lanes: click a lane's name to edit it` : 'nothing matches';
			saveNote = { text: `Nothing to replace in ${laneName(editLane) ?? 'this lane'}: ${why}.`, failed: false };
			return;
		}
		saveNote = null;
		askReplace = plan;
	}

	function replaceWide(scope: Exclude<ReplaceScope, 'lane'>) {
		const plan = planWide(tierSets, tierSetIndex, edits, query, replacement, scope);
		if (plan.changes.length === 0) {
			const why =
				plan.invalid > 0
					? `${plan.invalid} would be left invalid: ${plan.invalidWhy}`
					: plan.readOnly.length > 0
						? `the matches are in ${plan.readOnly.map((r) => `${r.name} (${r.why})`).join(', ')}, which cannot be changed`
						: 'nothing matches';
			saveNote = { text: `Nothing to replace ${scope === 'annotation' ? 'in this annotation' : 'in this recording'}: ${why}.`, failed: false };
			return;
		}
		saveNote = null;
		askWide = plan;
	}

	function doReplaceWide() {
		const plan = askWide;
		askWide = null;
		if (!plan || saving) return;
		edits = setLabels(edits, plan.changes.map((c) => ({ ref: c.ref, original: c.original, text: c.text })));
	}

	/** What the question says: how many labels, in which annotations and lanes, and what is left alone. */
	function widePrompt(plan: WidePlan): string {
		const sum = wideSummary(plan);
		const lines = [`"${query.text}" becomes "${replacement}" in ${plan.changes.length === 1 ? '1 label' : `${plan.changes.length} labels`}: ${sum.map((v) => `${v.name} (${v.lanes.map((l) => `${l.lane} ${l.n}`).join(', ')})`).join('; ')}.`];
		for (const r of plan.readOnly) lines.push(`${r.matches} ${r.matches === 1 ? 'match' : 'matches'} in ${r.name} ${r.matches === 1 ? 'is' : 'are'} not changed: ${r.why}.`);
		if (plan.invalid > 0) lines.push(`${plan.invalid} would be left invalid (${plan.invalidWhy}) and ${plan.invalid === 1 ? 'is' : 'are'} not changed.`);
		if (sum.length > 1) lines.push('Each annotation is saved by itself when you save.');
		return lines.join(' ');
	}

	function doReplaceAll() {
		const plan = askReplace;
		askReplace = null;
		if (!plan || saving) return;
		const items = plan.changes.flatMap((c) => {
			const t = labelTarget(c.match);
			return t ? [{ ...t, text: c.text }] : [];
		});
		edits = setLabels(edits, items);
	}

	function replacePrompt(plan: ReplacePlan) {
		const n = plan.changes.length;
		const lane = laneName(editLane) ?? 'this lane';
		const lines = [`In ${lane}, "${query.text}" becomes "${replacement}" in ${n} ${n === 1 ? 'label' : 'labels'}.`];
		if (plan.otherLanes > 0) lines.push(`${plan.otherLanes} more ${plan.otherLanes === 1 ? 'match is' : 'matches are'} in other lanes and ${plan.otherLanes === 1 ? 'is' : 'are'} not changed: only the lane being edited can be.`);
		if (plan.invalid > 0) lines.push(`${plan.invalid} would be left invalid (${plan.invalidWhy}) and ${plan.invalid === 1 ? 'is' : 'are'} not changed.`);
		return lines.join(' ');
	}

	// Delete. Always asked first; only in Edit mode and only in the lane being edited. An interval goes and the one
	// before it takes its place (the first: the next); other lanes' boundaries at the same instant are the reader's
	// to decide on; landmarks inside what goes are named (tiers/remove.ts).
	let askDelete = $state<{ plan: DeletePlan; otherLanes: number; step: { after: string | null } | null } | null>(null);

	function deleteContext(): DeleteContext | null {
		const set = tierSets[tierSetIndex];
		if (!set) return null;
		return {
			source: set.source,
			edits,
			tiers: set.tiers,
			emptyWord: (lane) => emptyWord(linkRules, lane),
			landmarks: pointTiers.map((t) => ({ item: t.item, name: t.name, points: t.points })),
			linked: (item, bound) => linksFor(item, bound).map((l) => ({ item: l.item, bound: l.bound }))
		};
	}

	// Insert: in the lane being edited, at the cursor. A landmark lane gets a landmark; an interval lane has the interval
	// under the cursor cut in two there. The first part keeps its label, the second is new and unlabeled, and its name is
	// typed straight away (Escape cuts nothing). A place that cannot be cut is refused with the reason. A cut makes a
	// boundary in this lane only: another lane's boundary at the same instant is not made.
	function insertHere() {
		if (pointTiers.some((t) => t.item === editLane)) insertLandmark();
		else splitIntervalHere();
	}

	function splitIntervalHere() {
		if (!editMode || saving || editingId !== null || editingPoint || askReplace !== null || askWide !== null || askDelete !== null || askMerge !== null) return;
		const set = tierSets[tierSetIndex];
		const lane = labelTiers.find((t) => t.item === editLane);
		const file = set?.tiers.find((t) => t.item === editLane);
		if (!set || !lane || !file) {
			saveNote = { text: 'Choose the lane to cut in first (click its name), then put the cursor where the new boundary goes.', failed: false };
			return;
		}
		if (cursorSample === null) {
			saveNote = { text: 'Click in the waveform to put the cursor where the new boundary goes.', failed: false };
			return;
		}
		keepCursorInView();
		const rate = timeline.sampleRate;
		const t = cursorSample / rate;
		const minGap = minPieceSeconds(rate); // a part is at least a sample long
		const cut = splitInterval(edits, set.source, file, t, minGap);
		if (!cut) {
			saveNote = { text: `Not cut: ${splitProblem(edits, set.source, file, t, minGap) ?? 'there is nothing to cut here.'}`, failed: true };
			return;
		}
		saveNote = null;
		edits = cut.edits;
		const piece = liveIntervals(cut.edits, set.source, file).find((x) => x.index === cut.ref.index);
		const id = `${set.source}:${file.item}:${cut.ref.index}`;
		activeTier = lane.name;
		selectedPoint = null;
		editingPoint = false;
		selectedRef = { item: file.item, id };
		intervalEnd = piece ? { start: cursorSample, end: Math.round(piece.t1 * rate) } : null;
		justAdded = { kind: 'interval', item: file.item, index: cut.ref.index };
		editInterval(id, true);
	}

	// Merge: the selected interval, in the lane being edited, with the one after it. The boundary between them goes and
	// they are one step to undo. With one label, or two that read the same, that is the label; with two that differ the
	// reader chooses (tiers/merge.ts). Only this lane changes.
	let askMerge = $state<{ item: number; index: number; first: string; second: string; join: boolean } | null>(null);

	function canChangeNow(): boolean {
		return editMode && !saving && editingId === null && !editingPoint && askReplace === null && askWide === null && askDelete === null && askMerge === null && askConflict === null;
	}

	function mergeSelected() {
		if (!canChangeNow()) return;
		const set = tierSets[tierSetIndex];
		const file = set?.tiers.find((t) => t.item === editLane);
		if (!set || !file) {
			saveNote = { text: 'Choose the lane to merge in first (click its name), then click the interval.', failed: false };
			return;
		}
		if (!selectedRef || selectedRef.item !== file.item) {
			saveNote = { text: 'Click the interval in the lane being edited first: it is merged with the one after it.', failed: false };
			return;
		}
		const index = Number(selectedRef.id.split(':').pop());
		const pair = pairAfter(edits, set.source, file, index);
		if (!pair) {
			saveNote = { text: 'Not merged: there is no interval after this one.', failed: true };
			return;
		}
		saveNote = null;
		if (needsChoice(pair)) {
			askMerge = { item: file.item, index, first: pair.first.text.trim(), second: pair.second.text.trim(), join: intervalLabelProblem(mergedLabel(pair, 'join')) === null };
			return;
		}
		doMerge(index, file.item, 'first');
	}

	function doMerge(index: number, item: number, how: MergeHow, asked?: { first: string; second: string }) {
		const set = tierSets[tierSetIndex];
		const file = set?.tiers.find((t) => t.item === item);
		if (!set || !file || saving) return;
		// What the reader answered is about the two labels they were shown: if the pair has changed since, say so.
		const now = pairAfter(edits, set.source, file, index);
		if (asked && (!now || now.first.text.trim() !== asked.first || now.second.text.trim() !== asked.second)) {
			saveNote = { text: 'Not merged: the two intervals have changed since you were asked.', failed: true };
			return;
		}
		const merged = mergeIntervals(edits, set.source, file, index, how);
		if (!merged) return;
		edits = merged;
		// the interval stays selected, now as long as both were
		const iv = liveIntervals(merged, set.source, file).find((x) => x.index === index);
		const rate = timeline.sampleRate;
		selectedPoint = null;
		editingPoint = false;
		intervalEnd = iv ? { start: Math.round(iv.t0 * rate), end: Math.round(iv.t1 * rate) } : null;
	}

	// Copy and paste (tiers/clipboard.ts). The page's own clipboard: a label, and for an interval how long it was. Copy
	// works in View mode too; paste is Edit mode, in the lane being edited, and only of the same kind (an interval into an
	// interval lane, a landmark into a landmark lane). A landmark goes in at the cursor, as Insert adds one. An interval
	// goes into the selected one (else the one under the cursor): a labelled one takes the label only; one with no label
	// takes the label and the copied length, the rest left unlabeled. One step to undo; this lane only.
	let clip = $state<Clip | null>(null);

	/** What kind of lane is being edited: the toolbar offers what that kind can do. */
	let editKind = $derived(editLane === null ? null : pointTiers.some((t) => t.item === editLane) ? ('point' as const) : labelTiers.some((t) => t.item === editLane) ? ('interval' as const) : null);

	/** The selected label or landmark, for the tools that act on it. */
	let selection = $derived.by((): Selection | null => {
		if (selectedRef) {
			const tier = labelTiers.find((t) => t.item === selectedRef!.item);
			const iv = tier && [...tier.intervals, ...tier.empties].find((x) => x.id === selectedRef!.id);
			if (tier && iv) return { item: tier.item, lane: tier.name, kind: 'interval', label: iv.label, empty: 'empty' in iv ? (iv.empty as string) : undefined };
		}
		if (selectedPoint) {
			const tier = pointTiers.find((t) => t.item === selectedPoint!.item);
			const p = tier?.points.find((x) => x.index === selectedPoint!.index);
			if (tier && p) return { item: tier.item, lane: tier.name, kind: 'point', label: p.text };
		}
		return null;
	});

	/** The lanes of the annotation on screen, interval and landmark together, in the order of the file. */
	let allLanes = $derived.by(() => {
		const set = tierSets[tierSetIndex];
		if (!set) return [] as { item: number; name: string; kind: 'interval' | 'point'; modifies?: string }[];
		return [
			...set.tiers.map((t) => ({ item: t.item, name: t.name, kind: 'interval' as const, modifies: t.modifies })),
			...(set.point_tiers ?? []).map((t) => ({ item: t.item, name: t.name, kind: 'point' as const, modifies: t.modifies }))
		].sort((a, b) => a.item - b.item);
	});
	/** Why no lane of this annotation can be changed now, or null: lane changes are saved at once, and name lanes by their place. */
	let laneBlocked = $derived(
		setReadOnly
			? `This annotation cannot be changed: ${setReadOnly}`
			: tierSets[tierSetIndex] && sourcesEdited(edits).includes(tierSets[tierSetIndex].source)
				? 'Save or undo your edits to this annotation first: lane changes are saved at once'
				: null
	);
	let laneCommands = $derived.by(() => {
		if (!laneMenu) return null;
		const modifiedBy: Record<string, string[]> = {};
		for (const l of allLanes) if (l.modifies) (modifiedBy[l.modifies] ??= []).push(l.name);
		return laneTools({ names: allLanes.map((l) => l.name), lane: laneMenu.name, modifiedBy, blocked: laneBlocked });
	});

	// The tools say what they will do, and when they cannot, why: dimmed, not hidden (lib/tiers/toolbar.ts).
	let tool = $derived.by(() => {
		const st: ToolbarState = { editMode, editKind, editLane, editLaneName: editLane === null ? null : (laneName(editLane) ?? null), selection, clipLabel: clip?.label ?? null };
		return { label: labelTool(st), insert: insertTool(st), merge: mergeTool(st), cut: cutTool(st), copy: copyTool(st), paste: pasteTool(st), del: deleteTool(st) };
	});

	/** The selected interval or landmark, as something to copy (View mode too, in any lane). */
	function copySelected() {
		const set = tierSets[tierSetIndex];
		if (!set) return;
		const rate = timeline.sampleRate;
		let made: Clip | { problem: string } | null = null;
		if (selectedRef) {
			const tier = labelTiers.find((t) => t.item === selectedRef!.item);
			const iv = tier && [...tier.intervals, ...tier.empties].find((x) => x.id === selectedRef!.id);
			if (iv) made = copyInterval({ t0: iv.start_sample / rate, t1: iv.end_sample / rate, text: iv.label });
		} else if (selectedPoint) {
			const p = pointTiers.find((t) => t.item === selectedPoint!.item)?.points.find((x) => x.index === selectedPoint!.index);
			if (p) made = copyPoint(p.text);
		}
		if (!made) {
			saveNote = { text: 'Click a label or a landmark first, then copy it.', failed: false };
			return;
		}
		if ('problem' in made) {
			saveNote = { text: `Not copied: ${made.problem}`, failed: true };
			return;
		}
		clip = made;
		saveNote = { text: made.kind === 'interval' ? `Copied "${made.label}" (${(made.duration * 1000).toFixed(0)} ms).` : `Copied the landmark "${made.label}".`, failed: false };
	}

	/** Ctrl+X: the selected label or landmark, in the lane being edited, is copied and taken out of it (one Undo). */
	function cutSelected() {
		if (!canChangeNow()) return;
		const set = tierSets[tierSetIndex];
		if (!set) return;
		const pick = selectedRef ? { item: selectedRef.item } : selectedPoint ? { item: selectedPoint.item } : null;
		if (!pick) {
			saveNote = { text: 'Click a label or a landmark first, then cut it.', failed: false };
			return;
		}
		if (pick.item !== editLane) {
			saveNote = { text: 'Choose that lane to edit first (click its name).', failed: false };
			return;
		}
		if (selectedRef) {
			const file = set.tiers.find((t) => t.item === selectedRef!.item);
			if (!file) return;
			const done = cutInterval(edits, set.source, file, Number(selectedRef.id.split(':').pop()));
			if ('problem' in done) {
				saveNote = { text: `Not cut: ${done.problem}`, failed: true };
				return;
			}
			clip = done.clip;
			edits = done.edits;
			justAdded = null;
			saveNote = { text: `Cut "${done.clip.label}" (${(done.clip.duration * 1000).toFixed(0)} ms): the interval stays, with no label.`, failed: false };
			return;
		}
		const lane = pointTiers.find((t) => t.item === selectedPoint!.item);
		const p = lane?.points.find((x) => x.index === selectedPoint!.index);
		if (!lane || !p) return;
		const done = cutPoint(edits, { source: set.source, item: lane.item, index: p.index }, p.text);
		if ('problem' in done) {
			saveNote = { text: `Not cut: ${done.problem}`, failed: true };
			return;
		}
		clip = done.clip;
		edits = done.edits;
		justAdded = null;
		selectedPoint = null;
		editingPoint = false;
		saveNote = { text: `Cut the landmark "${done.clip.label}".`, failed: false };
	}

	function pasteHere() {
		if (!canChangeNow()) return;
		const set = tierSets[tierSetIndex];
		if (!set) return;
		if (!clip) {
			saveNote = { text: 'Nothing copied yet: click a label or a landmark and copy it (Ctrl+C).', failed: false };
			return;
		}
		const rate = timeline.sampleRate;
		if (clip.kind === 'point') {
			const lane = pointTiers.find((t) => t.item === editLane);
			if (!lane) {
				saveNote = { text: 'A copied landmark goes into a landmark lane: click the name of one, then put the cursor where it goes.', failed: false };
				return;
			}
			if (cursorSample === null) {
				saveNote = { text: 'Click in the waveform to put the cursor where the landmark goes.', failed: false };
				return;
			}
			const why =
				labelProblem(clip.label) ??
				insertProblem({ rules: linkRules, lanes: containLanes, lane: lane.name, sample: cursorSample, sampleRate: rate, endSample: lastSampleInside(set.xmax_s, rate) });
			if (why) {
				saveNote = { text: `Not pasted: ${why}`, failed: true };
				return;
			}
			const ref = { source: set.source, item: lane.item, index: nextInsertIndex(edits, set.source, lane.item) };
			edits = insertPoint(edits, ref, cursorSample / rate, clip.label);
			justAdded = null;
			selectedRef = null;
			intervalEnd = null;
			selectedPoint = { item: lane.item, index: ref.index };
			saveNote = { text: `Pasted the landmark "${clip.label}".`, failed: false };
			return;
		}
		const lane = labelTiers.find((t) => t.item === editLane);
		const file = set.tiers.find((t) => t.item === editLane);
		if (!lane || !file) {
			saveNote = { text: 'A copied interval goes into an interval lane: click the name of one, then the interval to paste into.', failed: false };
			return;
		}
		// the selected interval if it is in this lane, else the one under the cursor
		const all = [...lane.intervals, ...lane.empties];
		if (selectedRef && selectedRef.item !== lane.item) {
			saveNote = { text: 'The selected interval is in another lane: click the interval to paste into in the lane being edited.', failed: false };
			return;
		}
		const here =
			(selectedRef ? all.find((x) => x.id === selectedRef!.id) : undefined) ??
			(cursorSample === null ? undefined : all.find((x) => x.start_sample <= cursorSample! && cursorSample! < x.end_sample));
		if (!here) {
			saveNote = { text: 'Click the interval to paste into, or put the cursor in it.', failed: false };
			return;
		}
		const index = Number(here.id.split(':').pop());
		const done = pasteInterval(edits, set.source, file, index, clip, rate);
		if ('problem' in done) {
			saveNote = { text: `Not pasted: ${done.problem}`, failed: true };
			return;
		}
		if (done.edits === edits) {
			saveNote = { text: `Nothing pasted: that interval is already labelled "${clip.label}".`, failed: false };
			return;
		}
		edits = done.edits;
		justAdded = null;
		const iv = liveIntervals(done.edits, set.source, file).find((x) => x.index === index);
		activeTier = lane.name;
		selectedPoint = null;
		editingPoint = false;
		selectedRef = { item: lane.item, id: here.id };
		intervalEnd = iv ? { start: Math.round(iv.t0 * rate), end: Math.round(iv.t1 * rate) } : null;
		const what = done.how === 'label' ? 'the label' : done.how === 'label and length' ? `the label and its length (${(clip.duration * 1000).toFixed(0)} ms), the rest left unlabeled` : 'the label (the interval is no longer than the copy)';
		saveNote = { text: `Pasted "${clip.label}": ${what}.`, failed: false };
	}

	// Insert a landmark. In Edit mode, in the landmark lane being edited, at the cursor; its name is typed straight
	// away (Escape drops the landmark again), and a place the rules forbid is refused with the reason.
	function insertLandmark() {
		if (!editMode || saving || editingId !== null || editingPoint || askReplace !== null || askWide !== null || askDelete !== null || askMerge !== null) return;
		const set = tierSets[tierSetIndex];
		const lane = pointTiers.find((t) => t.item === editLane);
		if (!set || !lane) {
			saveNote = { text: 'Choose a landmark lane to edit first (click its name), then put the cursor where the landmark goes.', failed: false };
			return;
		}
		if (cursorSample === null) {
			saveNote = { text: 'Click in the waveform to put the cursor where the landmark goes.', failed: false };
			return;
		}
		const rate = timeline.sampleRate;
		const why = insertProblem({ rules: linkRules, lanes: containLanes, lane: lane.name, sample: cursorSample, sampleRate: rate, endSample: lastSampleInside(set.xmax_s, rate) });
		if (why) {
			saveNote = { text: `Not added: ${why}`, failed: true };
			return;
		}
		saveNote = null;
		keepCursorInView();
		const ref = { source: set.source, item: lane.item, index: nextInsertIndex(edits, set.source, lane.item) };
		edits = insertPoint(edits, ref, cursorSample / rate, '?');
		selectedRef = null;
		intervalEnd = null;
		selectedPoint = { item: lane.item, index: ref.index };
		justAdded = { kind: 'point', item: lane.item, index: ref.index };
		editingPoint = true;
	}

	function canDeleteNow(): boolean {
		return editMode && !saving && editingId === null && !editingPoint && askReplace === null && askWide === null && askDelete === null && askMerge === null && askConflict === null;
	}

	/** Ask whether to delete these (in the lane being edited); `otherLanes` matches elsewhere are left, and said so. */
	function requestDelete(picks: DeletePick[], otherLanes = 0, step: { after: string | null } | null = null) {
		if (!canDeleteNow()) return;
		const ctx = deleteContext();
		if (!ctx) return;
		const plan = planDelete(ctx, picks);
		if (plan.targets.length === 0) {
			saveNote = { text: plan.refused > 0 ? 'Nothing deleted: the last interval of a lane cannot be, nor one that is gone.' : 'Nothing to delete.', failed: false };
			return;
		}
		saveNote = null;
		askDelete = { plan, otherLanes, step };
	}

	function doDelete(withLinked: boolean) {
		const ask = askDelete;
		askDelete = null;
		const ctx = deleteContext();
		if (!ask || !ctx || saving) return;
		edits = applyDelete(ctx, ask.plan, withLinked);
		// what was selected may be gone: nothing is selected, and the cursor stays where it was
		selectedRef = null;
		selectedPoint = null;
		intervalEnd = null;
		editingPoint = false;
		if (ask.step) stepFrom(ask.step.after);
	}

	/** The selected interval or landmark (Delete key). */
	function deleteSelected() {
		if (!canDeleteNow()) return;
		const pick: DeletePick | null = selectedRef
			? { item: selectedRef.item, kind: 'interval', index: Number(selectedRef.id.split(':').pop()) }
			: selectedPoint
				? { item: selectedPoint.item, kind: 'point', index: selectedPoint.index }
				: null;
		if (!pick) {
			saveNote = { text: 'Click a label or a landmark first, then press Delete.', failed: false };
			return;
		}
		if (pick.item !== editLane) {
			saveNote = { text: 'Choose that lane to edit first (click its name).', failed: false };
			return;
		}
		requestDelete([pick]);
	}

	const pickOf = (m: Match): DeletePick => ({ item: m.item, kind: m.kind, index: m.kind === 'interval' ? Number(m.id.split(':').pop()) : m.index });

	/** The find bar's Delete: the current match, then on to the next. */
	function deleteMatch() {
		if (!canDeleteNow()) return;
		const here = matches.find((m) => matchKey(m) === currentKey);
		if (!here) {
			saveNote = { text: 'Step to a match first.', failed: false };
			return;
		}
		if (here.item !== editLane) {
			saveNote = { text: 'Choose that lane to edit first (click its name).', failed: false };
			return;
		}
		// on to the match after it, which is the one after the match before it once this one is gone (the cursor
		// cannot say: the next match may begin at the same instant, in another lane)
		const at = matches.findIndex((m) => matchKey(m) === currentKey);
		requestDelete([pickOf(here)], 0, { after: at > 0 ? matchKey(matches[at - 1]) : null });
	}

	/** The find bar's Delete all: every match in the lane being edited. */
	function deleteMatches() {
		if (!canDeleteNow()) return;
		const mine = matches.filter((m) => m.item === editLane);
		if (mine.length === 0) {
			saveNote = { text: matches.length > 0 ? `Nothing to delete in ${laneName(editLane) ?? 'this lane'}: the ${matches.length} ${matches.length === 1 ? 'match is' : 'matches are'} in other lanes: click a lane's name to edit it.` : 'Nothing matches.', failed: false };
			return;
		}
		requestDelete(mine.map(pickOf), matches.length - mine.length);
	}

	/** Go to the match after the one with this key (null: the first match), as a step forward from it would. */
	function stepFrom(after: string | null) {
		const r = after === null ? (matches.length > 0 ? { match: matches[0], wrapped: false } : null) : stepMatch(matches, { key: after, sample: cursorSample ?? 0 }, 1);
		if (!r) return;
		searchNote = r.wrapped ? 'started again from the beginning' : null;
		goToMatch(r.match);
	}

	// Where nested lanes disagree (tiers/nesting.ts): a word boundary with no phone boundary of its lane near it. Said, not
	// forbidden; gone through with a step to the next and the previous as search results are. The schema's `nesting_check`
	// decides whether a save then asks first.
	let nestingOpen = $state(false);
	let nestingZoom = $state(false);
	/** The file a save is waiting on, and how many disagreements it has. */
	let askNesting = $state<{ source: string; count: number } | null>(null);
	/** The finding the reader is at, by lane and boundary: stepping goes on from it while it is still a finding. */
	let nestingAt = $state<string | null>(null);

	const checkLanesOf = (tiers: typeof labelTiers): CheckLane[] =>
		tiers.map((t) => ({
			name: t.name,
			edges: t.edges,
			count: t.count,
			labelled: t.intervals.map((iv) => ({ start: iv.start_sample, end: iv.end_sample })),
			boundaries: t.boundaries.map((b) => ({ bound: b.bound, sample: b.sample, label: b.label }))
		}));
	function issuesOf(lanes: CheckLane[]): Disagreement[] {
		const rules = linkRules;
		const rate = timeline.sampleRate;
		if (!rules || !rate || lanes.length < 2) return [];
		const tol = Math.round((rules.same_instant_ms / 1000) * rate);
		return disagreements(pairsOf({ bases: rules.bases, nests: rules.nests, siblings: rules.siblings, infer: rules.infer }, lanes, tol), lanes, tol);
	}
	let checkLanes = $derived(checkLanesOf(labelTiers));
	let nestingIssues = $derived(issuesOf(checkLanes));
	/** The disagreements of one annotation file, as its edits leave it: the file a save is for, which may not be on show. */
	function nestingIssuesFor(source: string): Disagreement[] {
		const set = tierSets.find((x) => x.source === source);
		if (!set) return [];
		return set === tierSets[tierSetIndex] ? nestingIssues : issuesOf(checkLanesOf(labelTiersFor(set)));
	}
	let nestingPairs = $derived.by(() => {
		const rules = linkRules;
		const rate = timeline.sampleRate;
		if (!rules || !rate || checkLanes.length < 2) return 0;
		return pairsOf({ bases: rules.bases, nests: rules.nests, siblings: rules.siblings, infer: rules.infer }, checkLanes, Math.round((rules.same_instant_ms / 1000) * rate)).length;
	});
	let nestingEnforced = $derived(linkRules?.nesting_check === 'enforced');
	const issueAsMatch = (d: Disagreement): Match => ({
		lane: d.parent,
		item: labelTiers.find((t) => t.name === d.parent)?.item ?? 0,
		kind: 'interval',
		id: issueKey(d),
		index: 0,
		start: d.sample,
		end: null,
		label: d.label
	});
	let nestingMatches = $derived(nestingIssues.map(issueAsMatch));
	let nestingCurrent = $derived(nestingIssues.find((d) => issueKey(d) === nestingAt) ?? null);

	function openNesting() {
		nestingOpen = true;
		if (nestingAt === null && nestingIssues.length > 0) stepNesting(1);
	}

	function closeNesting() {
		nestingOpen = false;
	}

	/** Go to a disagreement as to a search result: the interval after its boundary is selected, the cursor is on the boundary. */
	function goToIssue(d: Disagreement) {
		const tier = labelTiers.find((t) => t.name === d.parent);
		const iv = tier ? [...tier.intervals, ...tier.empties].find((x) => x.startBound === d.bound) : undefined;
		nestingAt = issueKey(d);
		activeTier = d.parent;
		selectedPoint = null;
		editingPoint = false;
		if (tier && iv) {
			selectedRef = { item: tier.item, id: iv.id };
			intervalEnd = { start: d.sample, end: iv.end_sample };
			if (editMode) chooseEditLane(tier.item);
		}
		let tl = timeline;
		if (nestingZoom) tl = zoomAroundPoint(tl, d.sample, laneWidth, 0.1);
		const before: NavState = { timeline, cursorSample: cursorSample ?? 0, selectionStart, selectionEnd };
		applyNav(moveCursorSamples({ ...before, timeline: tl, cursorSample: d.sample }, 0, laneWidth), before.cursorSample);
	}

	function stepNesting(direction: 1 | -1) {
		if (editingId !== null || editingPoint) {
			saveNote = { text: 'Finish the label being edited first.', failed: false };
			return;
		}
		const r = stepMatch(nestingMatches, { key: nestingAt === null ? null : matchKey({ kind: 'interval', item: nestingMatches.find((m) => m.id === nestingAt)?.item ?? 0, id: nestingAt }), sample: cursorSample ?? 0 }, direction);
		if (!r) return;
		const d = nestingIssues.find((x) => issueKey(x) === r.match.id);
		if (d) goToIssue(d);
	}

	function nestingSummary(): string {
		const n = nestingIssues.length;
		if (n === 0) return 'Nested lanes agree.';
		const i = nestingCurrent ? nestingIssues.indexOf(nestingCurrent) + 1 : 0;
		return i > 0 ? `${i} of ${n} disagreements` : `${n} ${n === 1 ? 'disagreement' : 'disagreements'}`;
	}

	function stepSearch(direction: 1 | -1) {
		if (editingId !== null || editingPoint) {
			saveNote = { text: 'Finish the label being edited first.', failed: false };
			return;
		}
		const r = stepMatch(matches, { key: currentKey, sample: cursorSample ?? 0 }, direction);
		if (!r) return;
		searchNote = r.wrapped ? (direction === 1 ? 'started again from the beginning' : 'started again from the end') : null;
		goToMatch(r.match);
	}

	/**
	 * The tier the keyboard steps, named rather than indexed.
	 *
	 * Ten lanes can be on screen, so "which one does < move" cannot be
	 * guessed; the active one is marked. A name survives switching annotation
	 * level, where a position would silently point at a different tier.
	 */
	let activeTier = $state<string | null>(null);

	/**
	 * Every tier's step positions, by name.
	 *
	 * Interval tiers offer their STARTS and point tiers their marks - "the
	 * next annotation" means the next thing that begins, in both cases, which
	 * is why one function serves both lanes.
	 */
	// A plain record rather than a Map: this is rebuilt whole on every change
	// and never mutated, which a Map cannot express to Svelte's reactivity
	// lint - and reaching for SvelteMap to satisfy it would add reactivity
	// that nothing here needs.
	let tierStopsByName = $derived.by(() => {
		const out: Record<string, number[]> = {};
		for (const t of labelTiers) {
			out[t.name] = tierStops(t.intervals.map((iv) => iv.start_sample));
		}
		for (const t of pointTiers) {
			out[t.name] = tierStops(t.points.map((p) => p.t_s * timeline.sampleRate));
		}
		return out;
	});

	/** Falls back to the first tier, so the keys work before anything is picked. */
	let steppingTier = $derived(
		(activeTier ? resolveTierName(Object.keys(tierStopsByName), activeTier) : null) ??
			labelTiers[0]?.name ??
			pointTiers[0]?.name ??
			null
	);

	/**
	 * What the ACTIVE tier says about the instant under the cursor.
	 *
	 * Shown beside the spectrum, because stepping a tier re-analyses the slice
	 * and the question that follows is always "of what?". Without it the plot
	 * changes and the reader has to look back up the stack to find out which
	 * annotation they landed on.
	 *
	 * Only the active tier: ten lanes can be on screen, and naming all of them
	 * here would be a second copy of the stack rather than a caption for it.
	 */
	let cursorAnnotation = $derived.by(() => {
		if (!steppingTier || cursorSample === null) return null;
		const span = labelTiers.find((t) => t.name === steppingTier);
		if (span) {
			const iv = spanAt(span.intervals, cursorSample);
			return iv ? { tier: span.name, text: iv.label } : null;
		}
		const marks = pointTiers.find((t) => t.name === steppingTier);
		if (marks) {
			const p = pointAt(marks.points, timeline, cursorSample);
			return p ? { tier: marks.name, text: p.text } : null;
		}
		return null;
	});

	/**
	 * What to say beside the spectrum about the instant under the cursor: the word, the smallest
	 * label that contains it, and the stepped tier when that is neither (tiers/caption.ts).
	 *
	 * The stepped tier only when the reader chose one. Until then the keys fall back to the first
	 * tier, which in TIMIT is the whole sentence, and naming that beside every slice would say
	 * nothing the reader asked for.
	 */
	let sliceCaptions = $derived(
		cursorSample === null
			? []
			: sliceCaption(labelTiers, cursorSample, activeTier ? cursorAnnotation : null)
	);

	/**
	 * Keep the stepped tier on screen.
	 *
	 * The scroller made a hole: with ten tiers and six visible, pressing < on
	 * a tier scrolled out of view moved the cursor and showed nothing at all.
	 * `block: 'nearest'` scrolls the minimum, so a lane already visible does
	 * not jump to the middle on every step.
	 *
	 * Keyed on the tier NAME rather than on the cursor: this must fire when
	 * the active tier changes, not on every step within one.
	 */
	let scrolledTo = $state<string | null>(null);
	$effect(() => {
		const name = steppingTier;
		if (!name || name === scrolledTo) return;
		scrolledTo = name;
		const el = document.querySelector(`[data-tier="${CSS.escape(name)}"]`);
		el?.scrollIntoView({ block: 'nearest' });
	});

	function stepTier(name: string | null, direction: number) {
		if (!name) return;
		activeTier = name;
		const target = stepStops(tierStopsByName[name] ?? [], cursorSample ?? -1, direction);
		if (target !== null) seek(target);
	}

	/** Whether a tier can move from where the cursor is, for the button state. */
	function canStep(name: string, direction: number): boolean {
		return stepStops(tierStopsByName[name] ?? [], cursorSample ?? -1, direction) !== null;
	}

	/**
	 * Adopt a measured width, and keep the view valid against it.
	 *
	 * Re-clamping matters on a resize: a window made narrower leaves
	 * viewStartSample past the new maximum, and without this the view would
	 * sit beyond the end of the signal until the next scroll nudged it back.
	 */
	function setLaneWidth(px: number) {
		if (px <= 0 || px === laneWidth) return;

		// A view that was showing the whole signal should still be showing the
		// whole signal afterwards. Re-clamping alone would not do that: it
		// only lowers the zoom cap, so a wider lane would leave the old,
		// tighter samples-per-pixel in place and quietly stop showing the end.
		// This also covers the first measurement, when the analysis may have
		// landed while the lane was still the placeholder width.
		const spanned = timeline.samplesPerPixel * laneWidth;
		const wasWhole =
			timeline.viewStartSample === 0 && spanned >= timeline.totalSamples;

		laneWidth = px;
		timeline = wasWhole
			? createTimeline(timeline.sampleRate, timeline.totalSamples, px)
			: clampScroll(clampZoom(timeline, px), px);
	}

	/**
	 * Move the cursor, and analyse the slice under it.
	 *
	 * The cursor moves at once; the request is deferred. A held arrow key
	 * repeats about thirty times a second, and one spectral-slice POST per
	 * repeat would flood the work pool - which is bounded, so it would answer
	 * 503 and the display would fill with errors while the service was doing
	 * exactly what it should. Only the instant the cursor comes to rest on is
	 * actually interesting.
	 */
	let sliceTimer: ReturnType<typeof setTimeout> | null = null;
	let sliceToken = 0;

	/** While a boundary or landmark is being held, the readouts follow at most this often (and always end on the last place). */
	const LIVE_SLICE_MS = 100;
	let lastSliceAt = 0;

	function seek(sample: number, live = false) {
		cursorSample = sample;
		if (!selected) return;
		// No track reads the slice: nothing is asked for (and a track shown later asks, see below).
		if (!needsSlice(shown)) return;

		// The window must lie entirely inside the signal. Within half a window
		// of either end there is simply no spectrum - the Motif xkl declined
		// the same way - so say so quietly instead of spending a round trip to
		// be told, and instead of dressing an ordinary edge as a red error.
		// This is how the arrow keys surfaced it: they step by a whole window
		// and land exactly on the ends.
		if (!sliceWindowFits(sample, SLICE_WINDOW_MS, timeline.sampleRate, timeline.totalSamples)) {
			if (sliceTimer !== null) clearTimeout(sliceTimer);
			sliceToken++;
			slice = null;
			sliceNote = `No spectrum within ${(SLICE_WINDOW_MS / 2).toFixed(1)} ms of either end — the ${SLICE_WINDOW_MS} ms window would run off the signal.`;
			return;
		}

		if (sliceTimer !== null) clearTimeout(sliceTimer);
		const wait = live ? Math.max(0, LIVE_SLICE_MS - (performance.now() - lastSliceAt)) : 120;
		sliceTimer = setTimeout(() => requestSlice(sample), wait);
	}

	// Hiding the last track that reads the slice drops what was asked for and was not yet answered, and what had been
	// answered, which would be stale when it is shown again; showing one asks for the instant the cursor is on.
	$effect(() => {
		const need = needsSlice(shown);
		untrack(() => {
			if (need) {
				if (cursorSample !== null) seek(cursorSample);
				return;
			}
			if (sliceTimer !== null) clearTimeout(sliceTimer);
			sliceToken++;
			slice = null;
			dftSlice = null;
			smoothedSlice = null;
			lpcSlice = null;
			sliceNote = null;
		});
	});

	async function requestSlice(sample: number) {
		if (!selected) return;
		// Responses can arrive out of order; only the newest may be shown, or
		// a slow early request would overwrite a fast later one and the
		// readout would disagree with the cursor.
		const token = ++sliceToken;
		lastSliceAt = performance.now();
		const ms = sampleToMs(timeline, sample);
		const want = (representation: string, extra: Record<string, unknown> = {}) =>
			spectralSlice(selected!, ms, {
				window_ms: SLICE_WINDOW_MS,
				representation,
				...extra
			});
		try {
			// Every curve for one cursor position, in parallel. The service
			// returns one representation per call, and at 17 KB and 20 ms,
			// debounced, three requests are cheaper than widening its contract
			// - and it decodes the PCM once, cached by digest, so only the
			// analysis is repeated.
			const showSmoothed = envelopeShown.smoothed;
			const showLpc = envelopeShown.lpc;
			const [smoothed, lpc, dft] = await Promise.all([
				showSmoothed ? want('smoothed') : Promise.resolve(null),
				showLpc ? want('lpc', { lpc_coefficients: lpcCoefficients }) : Promise.resolve(null),
				want('dft')
			]);
			if (token === sliceToken) {
				// One curve is the authority on peaks, f0 and rms; the DFT
				// call returns no peaks at all. With both envelopes up it is
				// the LPC one, because the pole model's maxima ARE its formant
				// estimates - that is what you turned it on to read - and the
				// formant lane says which representation it listed.
				slice = lpc ?? smoothed ?? dft;
				smoothedSlice = smoothed;
				lpcSlice = lpc;
				dftSlice = dft;
				sliceNote = null;
				error = null;
			}
		} catch (e) {
			if (token !== sliceToken) return;
			slice = null;
			// The service remains the authority on what it will analyse. If
			// its rule and ours ever drift, a 400 degrades to the quiet note
			// rather than to a red error.
			if (e instanceof ApiError && e.status === 400) {
				sliceNote = e.message.replace(/^400:\s*/, '');
				error = null;
			} else {
				sliceNote = null;
				error = String(e);
			}
		}
	}
</script>

<svelte:window onkeydown={onKeydown} onbeforeunload={warnBeforeLeaving} onresize={() => labelPopup && popupTick++} onscrollcapture={() => labelPopup && popupTick++} oncontextmenu={onContextMenu} />

<main>
	<header>
		<!-- aria-label carries the word; the spans are one letter each and a
		     screen reader given them bare can spell it out. -->
		<h1 aria-label={BRAND_NAME}>
			{#each WORDMARK as { letter, token }, i (i)}<span aria-hidden="true" style:color="var({token})"
					>{letter}</span
				>{/each}
		</h1>
		<select value={selected} onchange={(e) => chooseRecording(e.currentTarget.value, e.currentTarget)}>
			{#each items as item (item.id)}
				<option value={item.id}>{item.id}</option>
			{/each}
		</select>
		<span class="meta">
			{timeline.sampleRate.toLocaleString()} Hz ·
			{sampleToSeconds(timeline, timeline.totalSamples).toFixed(2)} s ·
			{timeline.samplesPerPixel.toFixed(1)} samples/px
		</span>
		<TracksMenu {shown} reasons={trackReasons} bind:open={tracksMenuOpen} onToggle={(t) => (shown = toggleTrack(shown, t))} onPreset={(tracks) => (shown = new Set(tracks))} />
		<button class="help xk-button xk-small" type="button" onclick={() => (helpOpen = true)}>? keys</button>
		<ThemeToggle mode={themeMode} onChange={setTheme} />
	</header>

	{#if error}<p class="error">{error}</p>{/if}
	{#if keyMessage}<p class="hint" role="status" data-key-message>{keyMessage}</p>{/if}

	{#if selected}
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
		<div class="workspace" class:single={!hasFrequencyColumn(shown)} onwheel={onWheel} onclick={onLaneClick} role="presentation">
			<div class="lanes">
					<WaveformLane
					bind:this={waveform}
					audioUrl={audioUrl(selected)}
					{timeline}
					gutter="{GUTTER_PX}px"
					themeKey={drawKey}
					{decoded}
					error={decodeError}
					onTrackWidth={setLaneWidth}
					windowSamples={Math.round((SLICE_WINDOW_MS * timeline.sampleRate) / 1000)}
					{cursorSample}
					endSample={intervalEnd ? otherOf(intervalEnd) : null}
					{selectionStart}
					{selectionEnd}
				/>

				{#if shown.has('spectrogram')}
					<SpectrogramLane
						item={selected}
						{timeline}
						width={laneWidth}
						{cursorSample}
						endSample={intervalEnd ? otherOf(intervalEnd) : null}
						gutter="{GUTTER_PX}px"
						themeKey={drawKey}
						rangeDb={gramRangeDb}
						windowMs={gramWindowMs}
					/>
				{/if}

				<TimeLane
					{timeline}
					width={laneWidth}
					{cursorSample}
					endSample={intervalEnd ? otherOf(intervalEnd) : null}
					gutter="{GUTTER_PX}px"
				/>

				{#if shown.has('energy')}
					<TraceLane
						name="energy"
						layer={energyLayer}
						{timeline}
						width={laneWidth}
						{cursorSample}
						endSample={intervalEnd ? otherOf(intervalEnd) : null}
						gutter="{GUTTER_PX}px"
						unit="dB"
						themeKey={drawKey}
						note={energyLayer ? null : 'No energy layer.'}
					/>
				{/if}

				{#if shown.has('f0')}
					<!-- gapBelow={0}: 0 Hz is UNVOICED, a reading and not a hole.
					     Drawn as a pitch it would sit on the floor of the lane;
					     drawn through, it would connect the pitch before a silence
					     to the pitch after and invent a glide nobody spoke. The
					     line has to break. -->
					<TraceLane
						name="f0"
						layer={f0Layer}
						{timeline}
						width={laneWidth}
						{cursorSample}
						endSample={intervalEnd ? otherOf(intervalEnd) : null}
						gutter="{GUTTER_PX}px"
						unit="Hz"
						gapBelow={0}
						themeKey={drawKey}
						note={f0Layer ? null : 'No F0 layer — this DSP service does not offer one.'}
					/>
				{/if}

				<!-- Placeholder: labels read from the Praat sidecars for
				     display only. Nothing here mints an identifier - that is
				     the importer's decision (O1), and W8 records that ids
				     cannot be retrofitted. -->
				{#if (labelTiers.length || pointTiers.length) && (shown.has('annotations') || dirty)}
					<EditToolbar
						{editMode}
						readOnly={setReadOnly}
						{saving}
						canUndo={canUndo(edits)}
						canRedo={canRedo(edits)}
						tools={tool}
						{dirty}
						editCount={editCount(edits)}
						{saveNote}
						{autosave}
						laneName={editMode && editLane !== null ? (laneName(editLane) ?? null) : null}
						findOpen={searchOpen}
						{nestingOpen}
						{nestingPairs}
						nestingCount={nestingIssues.length}
						outside={outside.map((v) => ({ lane: v.lane, label: v.item.label, ms: v.item.start * 1000, reason: v.reason }))}
						unreadable={unreadable.map((i) => i + 1)}
						{settingsError}
						bind:popupOpen={toolbarPopupOpen}
						onMode={setEditMode}
						onUndo={() => undoLabel(false)}
						onRedo={() => undoLabel(true)}
						onLabel={editSelected}
						onInsert={insertHere}
						onMerge={mergeSelected}
						onCut={cutSelected}
						onCopy={copySelected}
						onPaste={pasteHere}
						onDelete={deleteSelected}
						onFind={() => (searchOpen ? closeSearch() : openSearch())}
						onNesting={() => (nestingOpen ? closeNesting() : openNesting())}
						onSave={() => void saveEdits()}
						onGoTo={(i) => goToOutside(outside[i])}
					/>
					{#if nestingOpen && nestingPairs > 0}
						<CheckBar
							label="Nesting"
							summary={nestingSummary()}
							sentence={nestingCurrent ? describeIssue(nestingCurrent, timeline.sampleRate) : null}
							enforced={nestingEnforced}
							bind:zoom={nestingZoom}
							onStep={stepNesting}
							onClose={closeNesting}
						/>
					{/if}
					{#if searchOpen}
						<SearchBar
							bind:this={searchBar}
							bind:query
							bind:zoom={searchZoom}
							bind:replacement
							bind:scope={replaceScope}
							annotations={tierSets.length}
							editing={editMode}
							onReplace={replaceOne}
							onReplaceAll={replaceAll}
							onDelete={deleteMatch}
							onDeleteAll={deleteMatches}
							lanes={searchLanes.map((l) => l.name)}
							summary={position(matches, currentKey) + (searchNote ? ` · ${searchNote}` : '')}
							problem={searchProblem}
							onStep={stepSearch}
							onClose={closeSearch}
						/>
					{/if}
				{/if}

				<!-- One scroller for both kinds, sized against the viewport.
				     An arbitrary number of tiers cannot all be on screen at
				     once, and the waveform, the spectrogram and the spectrum
				     are what the page is FOR - so the annotation stack is the
				     part that gives way. -->
				{#if shown.has('annotations')}
					<div class="tiers" data-tier-scroll data-track="annotations">
					{#if labelTiers.length}
						<div class="tier-group">
							{#each labelTiers as tier, i (tier.name)}
								<TierLane
									name={tier.name}
									intervals={shownIntervals(tier)}
									{timeline}
									{cursorSample}
									endSample={intervalEnd ? otherOf(intervalEnd) : null}
									gutter="{GUTTER_PX}px"
									flushTop={i > 0}
									flushBottom={i < labelTiers.length - 1}
									active={steppingTier === tier.name}
									canStepBack={canStep(tier.name, -1)}
									canStepForward={canStep(tier.name, 1)}
									onStep={(d) => stepTier(tier.name, d)}
									onMenu={editMode ? (x, y) => openLaneMenu(tier.name, x, y) : null}
									onContext={(iv) => labelIntervalByMouse(tier, iv)}
									onSelect={(iv) => {
										activeTier = tier.name;
										intervalEnd = { start: iv.start_sample, end: iv.end_sample };
										selectedRef = { item: tier.item, id: iv.id };
										selectedPoint = null;
										editingPoint = false;
										if (editMode) chooseEditLane(tier.item);
										seek(iv.start_sample);
									}}
									onZoom={(iv) => (timeline = zoomToInterval(timeline, iv.start_sample, iv.end_sample, laneWidth))}
									hotSample={labelPopup?.lane === tier.name ? Math.max(labelPopup.sample, Math.ceil(timeline.viewStartSample)) : null}
									onEdit={(iv) => {
										activeTier = tier.name;
										intervalEnd = { start: iv.start_sample, end: iv.end_sample };
										selectedRef = { item: tier.item, id: iv.id };
										requestEdit(tier.item, iv.id);
									}}
									onEditCommit={(iv, text) => commitLabel(iv.id, text)}
									onEditCancel={cancelIntervalName}
									onEditKeep={keepIntervalName}
									onEditUnshown={intervalNameUnshown}
									boundaries={shownBoundaries(tier)}
									roomFor={roomOfBoundary(tier.item)}
									onBoundaryDrag={(bd, sample, alone) => dragBoundary(tier.item, bd, sample, alone)}
									locked={saving || editingId !== null}
									editState={!editMode ? 'off' : editLane === tier.item ? 'editing' : 'choose'}
									onChooseEdit={() => chooseEditLane(tier.item)}
									onBoundaryMove={(bd, sample, alone) => moveTierBoundary(tier.item, bd.bound, sample, alone)}
								/>
							{/each}
						</div>
					{/if}

					<!-- Every point tier of the selected level. These were counted
					     and dropped, which showed two of the ten tiers in the
					     richest LaMIT file - and the eight missing ones are the
					     landmarks. -->
					{#if pointTiers.length}
						<div class="tier-group">
							{#each pointTiers as tier, i (tier.name)}
								<PointLane
									name={tier.name}
									points={tier.points}
									{timeline}
									width={laneWidth}
									{cursorSample}
									endSample={intervalEnd ? otherOf(intervalEnd) : null}
									gutter="{GUTTER_PX}px"
									themeKey={drawKey}
									onMenu={editMode ? (x, y) => openLaneMenu(tier.name, x, y) : null}
									flushTop={i > 0}
									flushBottom={i < pointTiers.length - 1}
									active={steppingTier === tier.name}
									canStepBack={canStep(tier.name, -1)}
									canStepForward={canStep(tier.name, 1)}
									onStep={(d) => stepTier(tier.name, d)}
									onContext={(sample) => labelLandmarkByMouse(tier, sample)}
									onSelect={(sample) => {
										activeTier = tier.name;
										selectLandmark(tier, sample);
										seek(sample);
									}}
									onZoom={(sample) => (timeline = zoomAroundPoint(timeline, sample, laneWidth))}
									editState={!editMode ? 'off' : editLane === tier.item ? 'editing' : 'choose'}
									onChooseEdit={() => chooseEditLane(tier.item)}
									selection={editLane === tier.item ? landmarkSelection(tier) : null}
									hotSample={labelPopup?.lane === tier.name ? Math.max(labelPopup.sample, Math.ceil(timeline.viewStartSample)) : null}
									onPointMove={(sample) => selectedPoint && moveLandmark(selectedPoint.item, selectedPoint.index, sample)}
									onPointDrag={(sample) => {
										if (sample === null) return restoreCursor();
										holdCursor();
										seek(sample, true);
									}}
									onEditCommit={(text) => selectedPoint && commitLandmarkLabel(selectedPoint.item, selectedPoint.index, text)}
									onEditCancel={cancelLandmarkLabel}
									onEditKeep={keepLandmarkLabel}
									onEditUnshown={landmarkLabelUnshown}
								/>
							{/each}
						</div>
					{/if}

					</div>

					{#if tiersError}
						<p class="hint problem" role="alert">
							The annotations of this recording could not be read: {tiersError}
							<button type="button" onclick={() => selected && void loadTiers(selected)}>Try again</button>
						</p>
					{:else if selected && tiersLoaded && tierSets.length === 0 && !canCreate}
						<p class="hint" role="note">This recording has no annotation, and annotations cannot be made here: the hosted corpus is read-only.</p>
					{:else if selected && tiersLoaded && (tierSets.length === 0 || newOpen)}
						<NewAnnotation
							schemas={schemasList}
							recording={recordingName(selected)}
							taken={tierSets.map((x) => x.variant)}
							busy={creating}
							error={createError ?? schemasError}
							hasAnnotation={tierSets.length > 0}
							onCreate={makeAnnotation}
							onCancel={tierSets.length > 0 ? () => ((newOpen = false), (createError = null)) : null}
						/>
					{/if}
					{#if setReadOnly}
						<p class="hint readonly" role="note">Read-only: {setReadOnly}.</p>
					{/if}
					{#if tierSets[tierSetIndex]?.notes}
						<details class="hint import-notes">
							<summary>The import of this annotation changed some of it</summary>
							<p>{tierSets[tierSetIndex].notes}</p>
						</details>
					{/if}
					{#if tierSets.length > 1}
						<p class="hint">
							{tierSets.length} annotation levels ·
							<select bind:value={tierSetIndex}>
								{#each tierSets as set, i (set.source)}
									<option value={i}>{set.variant || set.source}{set.read_only ? ' (read-only)' : ''}</option>
								{/each}
							</select>
							· {labelTiers.length + pointTiers.length} tiers
						</p>
					{/if}
					{#if tierSets.length > 0 && !newOpen && !setReadOnly && canCreate}
						<p class="hint">
							<button type="button" class="new-annotation" onclick={() => (newOpen = true)} title="Make another annotation of this recording from a schema">New annotation…</button>
						</p>
					{/if}
				{/if}

				<!-- The readings moved to the right column, above the plot they
				     label. What stays here is how to drive the page, which
				     belongs under the lanes you drive it from - and only until
				     the first click, after which it is stale advice. A failed
				     slice says so in the spectrum panel instead, because that
				     is the analysis that did not happen. -->
				{#if !slice && !sliceNote}
					<p class="hint">Click a lane, or press <kbd>?</kbd> for the keyboard commands.</p>
				{/if}
			</div>

			{#if hasFrequencyColumn(shown)}
				<div class="lanes">
					{#if shown.has('formants')}
						<!-- Above the plot, not below the waveform. These numbers ARE
						     the peaks the plot marks - same array, same order, F1..Fn -
						     so reading a label and finding its arrow should not cost a
						     glance across the page. -->
						<!-- Always rendered, never {#if slice}. Vanishing was the
						     largest jump of all: within half a window of either end
						     there is no slice, so moving the cursor there removed the
						     lane and pulled the whole plot up the page. -->
						<FormantLane
							f0Hz={slice ? slice.f0_hz : null}
							peaks={slice?.peaks ?? []}
							rmsDb={slice?.rms_db ?? null}
							representation={slice?._manifest.representation ?? null}
							note={sliceNote}
							gutter="{GUTTER_PX}px"
						/>
					{/if}

					{#if shown.has('slice')}
						<SpectrumLane
							dft={dftSlice?.spectrum ?? null}
							smoothed={smoothedSlice?.spectrum ?? null}
							lpc={lpcSlice?.spectrum ?? null}
							showSmoothed={envelopeShown.smoothed}
							showLpc={envelopeShown.lpc}
							onToggle={(which, on) => {
								// Two switches in, one mode out - through the same
								// mapping the flags came from, so the boxes and the
								// fetch can never disagree about what is on screen.
								mode = envelopeMode(
									which === 'smoothed' ? on : envelopeShown.smoothed,
									which === 'lpc' ? on : envelopeShown.lpc
								);
								refreshSlice();
							}}
							annotations={sliceCaptions}
							lpcCoefficients={lpcSlice ? lpcCoefficients : 0}
							peaksOn={lpcSlice ? 'lpc' : smoothedSlice ? 'smoothed' : 'none'}
							peaks={mode === 'none' ? [] : (slice?.peaks ?? [])}
							f0Hz={slice?.f0_hz ?? 0}
							sampleRate={timeline.sampleRate}
							windowMs={SLICE_WINDOW_MS}
							gutter="{GUTTER_PX}px"
							themeKey={drawKey}
							note={dftSlice ? null : (sliceNote ?? 'Click a lane to analyse that instant.')}
						/>
					{/if}

					{#if shown.has('detail')}
						<DetailLane
							{decoded}
							sampleRate={timeline.sampleRate}
							totalSamples={timeline.totalSamples}
							{cursorSample}
							windowSamples={Math.round((SLICE_WINDOW_MS * timeline.sampleRate) / 1000)}
							gutter="{GUTTER_PX}px"
							themeKey={drawKey}
						/>
					{/if}
				</div>
			{/if}
		</div>
	{/if}

	<!-- The name of what Insert just made, above the lane being edited, pointing at the cursor in it. -->
	{#if labelPopup && popupAnchor}
		{#key `${labelPopup.lane}:${labelPopup.sample}`}
			<LabelPopup
				title={labelPopup.title}
				at="{sampleToMs(timeline, labelPopup.sample).toFixed(0)} ms"
				what={labelPopup.what}
				text={labelPopup.text}
				fresh={labelPopup.fresh}
				anchor={popupAnchor}
				time={labelPopup.time}
				linked={labelPopup.linked}
				target={labelPopup.target}
				timeProblemOf={(ms, alone, t) => timeProblemFor(ms, alone, t as PopupTarget)}
				problemOf={(text, t) => ((t as PopupTarget).kind === 'interval' ? intervalLabelProblem(text) : labelProblem(text))}
				onCommit={(text, move, t) => commitPopup(text, move, t as PopupTarget)}
				onCancel={(t) => ((t as PopupTarget).kind === 'interval' ? cancelIntervalName() : cancelLandmarkLabel())}
				onKeep={(t) => ((t as PopupTarget).kind === 'interval' ? keepIntervalName() : keepLandmarkLabel())}
			/>
		{/key}
	{/if}
</main>

<ChoiceDialog
	open={askConflict !== null}
	title="The annotation was changed"
	body={askConflict
		? `${askConflict.source} is at revision ${askConflict.current} now: it was changed since this page read it (by another program, or by hand). Your edits were made on the older one and were not saved.`
		: ''}
	cancelPrimary
	note="Cancel keeps your edits; saving stays refused until you reload."
	choices={[{ value: 'reload', label: 'Reload it', hint: 'Reads the annotation as it is now and drops your unsaved edits to it.' }]}
	onChoose={(v) => {
		const ask = askConflict;
		askConflict = null;
		if (v === 'reload' && ask) void reloadAnnotation(ask.source);
	}}
	onClose={() => (askConflict = null)}
/>
{#if laneMenu && laneCommands}
	<LaneMenu lane={laneMenu.name} x={laneMenu.x} y={laneMenu.y} tools={laneCommands} onChoose={chooseLaneCommand} onClose={() => (laneMenu = null)} />
{/if}
<LaneDialog
	open={laneDialog !== null}
	mode={laneDialog?.mode ?? 'add'}
	lanes={allLanes.map((l) => l.name)}
	own={laneDialog?.name ?? null}
	ownKind={allLanes.find((l) => l.name === laneDialog?.name)?.kind ?? null}
	suggestions={laneSuggestions(
		schemasList.find((x) => x.id === tierSets[tierSetIndex]?.schema_id),
		allLanes.map((l) => l.name)
	)}
	nesting={laneDialog?.mode === 'properties' ? nestingFor(laneDialog.name) : null}
	schemaLane={schemaLaneFor(currentSchema)}
	ruleNotice={laneDialog?.mode === 'properties' ? rulesNaming(tierSets[tierSetIndex]?.rules, laneDialog.name ?? '') : []}
	error={laneError}
	busy={laneBusy}
	onSubmit={(r) => {
		const d = laneDialog;
		if (!d) return;
		// a rename is always asked about first, and says that it may break existing annotations
		if (d.mode === 'properties' && r.name !== (d.name ?? '')) {
			askRename = { r, from: d.name ?? '' };
			return;
		}
		void submitLane(r);
	}}
	onOpenFile={() => void openSchemaInEditor()}
	onClose={() => ((laneDialog = null), (laneError = null))}
/>
<ChoiceDialog
	open={askRename !== null}
	title={askRename ? renameLaneQuestion(askRename.from, askRename.r.name, askRename.r.inSchema ? (currentSchema?.name ?? null) : null).title : ''}
	body={askRename ? renameLaneQuestion(askRename.from, askRename.r.name, askRename.r.inSchema ? (currentSchema?.name ?? null) : null).body : ''}
	cancelPrimary
	note="Cancel keeps the name."
	choices={[{ value: 'rename', label: 'Rename the lane', hint: 'Saved at once; the annotation as it was is kept in its history.' }]}
	onChoose={(v) => {
		const a = askRename;
		askRename = null;
		if (v === 'rename' && a) void submitLane(a.r);
	}}
	onClose={() => (askRename = null)}
/>
<ChoiceDialog
	open={askLaneDelete !== null}
	title={askLaneDelete ? deleteLaneQuestion(askLaneDelete.name, askLaneDelete.kind, askLaneDelete.items, askLaneDelete.labelled).title : ''}
	body={askLaneDelete ? deleteLaneQuestion(askLaneDelete.name, askLaneDelete.kind, askLaneDelete.items, askLaneDelete.labelled).body : ''}
	cancelPrimary
	note="Cancel keeps the lane."
	choices={[{ value: 'delete', label: 'Delete the lane', hint: 'Saved at once; the annotation as it was is kept in its history.' }]}
	onChoose={(v) => {
		const a = askLaneDelete;
		askLaneDelete = null;
		if (v === 'delete' && a) void runLaneOp({ op: 'delete', name: a.name });
	}}
	onClose={() => (askLaneDelete = null)}
/>
<ChoiceDialog
	open={askMerge !== null}
	title="Merge: which label is kept?"
	body={askMerge ? `The two intervals have different labels: "${askMerge.first}" and "${askMerge.second}".` : ''}
	choices={askMerge
		? [
				{ value: 'first', label: `Keep "${askMerge.first}"`, hint: 'The label of the first interval.' },
				{ value: 'second', label: `Keep "${askMerge.second}"`, hint: 'The label of the second interval.' },
				...(askMerge.join ? [{ value: 'join', label: `Join: "${askMerge.first} ${askMerge.second}"`, hint: 'Both, with a space between.' }] : [])
			]
		: []}
	cancelPrimary
	note="One step: Undo puts both intervals back. Cancel changes nothing."
	onChoose={(v) => {
		const ask = askMerge;
		askMerge = null;
		if (ask && (v === 'first' || v === 'second' || v === 'join')) doMerge(ask.index, ask.item, v, { first: ask.first, second: ask.second });
	}}
	onClose={() => (askMerge = null)}
/>
<ChoiceDialog
	open={askReplace !== null}
	title={askReplace ? `Replace in ${askReplace.changes.length} ${askReplace.changes.length === 1 ? 'label' : 'labels'}?` : ''}
	body={askReplace ? replacePrompt(askReplace) : ''}
	choices={askReplace
		? [
				{ value: 'replace', label: `Replace in ${askReplace.changes.length} ${askReplace.changes.length === 1 ? 'label' : 'labels'}`, hint: 'One step: Undo puts them all back.' }
			]
		: []}
	cancelPrimary
	note="Cancel changes nothing."
	onChoose={(v) => {
		if (v === 'replace') doReplaceAll();
		else askReplace = null;
	}}
	onClose={() => (askReplace = null)}
/>
<ChoiceDialog
	open={askWide !== null}
	title={askWide ? `Replace in ${askWide.changes.length} ${askWide.changes.length === 1 ? 'label' : 'labels'}${wideSummary(askWide).length > 1 ? `, in ${wideSummary(askWide).length} annotations` : ''}?` : ''}
	body={askWide ? widePrompt(askWide) : ''}
	choices={askWide
		? [{ value: 'replace', label: `Replace in ${askWide.changes.length} ${askWide.changes.length === 1 ? 'label' : 'labels'}`, hint: 'One step: Undo puts them all back. Nothing is saved until you save.' }]
		: []}
	cancelPrimary
	note="Cancel changes nothing."
	onChoose={(v) => {
		if (v === 'replace') doReplaceWide();
		else askWide = null;
	}}
	onClose={() => (askWide = null)}
/>
<ChoiceDialog
	open={askDelete !== null}
	title={askDelete ? promptFor(askDelete.plan, askDelete.otherLanes).title : ''}
	body={askDelete ? promptFor(askDelete.plan, askDelete.otherLanes).body : ''}
	choices={askDelete
		? askDelete.plan.linked.length > 0
			? [
					{ value: 'linked', label: linkedChoices(askDelete.plan).withLinked.label, hint: linkedChoices(askDelete.plan).withLinked.hint },
					{ value: 'here', label: linkedChoices(askDelete.plan).here.label, hint: linkedChoices(askDelete.plan).here.hint }
				]
			: [{ value: 'here', label: 'Delete', hint: 'One step: Undo puts it back.' }]
		: []}
	cancelPrimary
	note="Cancel changes nothing."
	onChoose={(v) => {
		if (v === 'linked') doDelete(true);
		else if (v === 'here') doDelete(false);
		else askDelete = null;
	}}
	onClose={() => (askDelete = null)}
/>
<ChoiceDialog
	open={askNesting !== null}
	title="Save with nesting disagreements?"
	body={`${askNesting?.count ?? 0} ${askNesting?.count === 1 ? 'place where' : 'places where'} nested lanes disagree ${askNesting?.count === 1 ? 'is' : 'are'} left (the schema asks before saving a file with one).`}
	choices={[
		{ value: 'show', label: 'Go to the first', hint: 'Open the check at the first disagreement; nothing is saved.' },
		{ value: 'save', label: 'Save anyway', hint: 'The disagreements stay in the file as they are.' }
	]}
	cancelPrimary
	note="Cancel saves nothing."
	onChoose={(v) => {
		const source = askNesting?.source ?? null;
		askNesting = null;
		if (v === 'save') void saveEdits(source);
		else if (v === 'show') {
			// The check goes through the lanes on show: bring up the file the save was waiting on.
			const at = tierSets.findIndex((x) => x.source === source);
			if (at >= 0) tierSetIndex = at;
			nestingAt = null;
			openNesting();
		}
	}}
	onClose={() => (askNesting = null)}
/>
<ChoiceDialog
	open={askClose}
	title="Close with unsaved edits?"
	body={`${editCount(edits)} ${editCount(edits) === 1 ? 'edit is' : 'edits are'} not saved. Closing the window drops ${editCount(edits) === 1 ? 'it' : 'them'}.`}
	cancelPrimary
	note="Cancel keeps the window open and the edits as they are."
	choices={[
		{ value: 'save', label: 'Save first', hint: 'Then close the window again.' },
		{ value: 'discard', label: 'Close without saving' }
	]}
	onChoose={(v) => {
		askClose = false;
		if (v === 'save') void saveEdits();
		else if (v === 'discard') tellShell('/__shell/close');
	}}
	onClose={() => (askClose = false)}
/>
<ChoiceDialog
	open={askDiscard !== null}
	title="Unsaved edits"
	body={`${editCount(edits)} label ${editCount(edits) === 1 ? 'edit is' : 'edits are'} not saved. Opening ${askDiscard ?? ''} drops ${editCount(edits) === 1 ? 'it' : 'them'}.`}
	cancelPrimary
	note="Cancel stays on this recording, with the edits."
	choices={[{ value: 'discard', label: 'Discard the edits and open it' }]}
	onChoose={(v) => {
		const next = askDiscard;
		askDiscard = null;
		if (v === 'discard' && next) {
			edits = noEdits();
			selected = next;
		}
	}}
	onClose={() => (askDiscard = null)}
/>
<KeyHelp open={helpOpen} onClose={() => (helpOpen = false)} />
<GoToTime
	open={gotoOpen}
	durationMs={timeline.sampleRate > 0 && timeline.totalSamples > 0
		? (timeline.totalSamples / timeline.sampleRate) * 1000
		: null}
	onGo={goToTime}
	onClose={() => (gotoOpen = false)}
/>

<style>
	main {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
		padding: 1.25rem;
		/* Was 1100px, which is narrower than the breakpoint the two-column
		   grid needs - the columns could never have appeared. The page is as
		   wide as the window now, since two panels of lanes want the room. */
		max-width: 1800px;
		margin: 0 auto;
	}
	@media (max-width: 640px) {
		main {
			padding: 0.6rem;
			gap: 0.5rem;
		}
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
	header > select {
		flex: 1 1 12rem;
		min-width: 0;
		max-width: 42rem;
	}
	h1 {
		display: flex;
		margin: 0;
		font-size: 1.35rem;
		font-weight: 600;
		letter-spacing: 0.01em;
		/* The letters are the logotype, so they should not be re-flowed or
		   half-selected by a stray drag across the header. */
		user-select: none;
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
	@media (min-width: 1100px) {
		/* with no frequency track the time tracks take the whole width */
		.workspace:not(.single) {
			grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
			align-items: start;
		}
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

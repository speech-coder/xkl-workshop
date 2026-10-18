<script lang="ts">
	import { untrack } from 'svelte';
	import WaveformLane from '$lib/components/WaveformLane.svelte';
	import TierLane, { type Boundary } from '$lib/components/TierLane.svelte';
	import { linksOf, roomOf, type LaneBounds, type Link } from '$lib/tiers/links';
	import { checkContain, unreadableRules, type CLane } from '$lib/tiers/contain';
	import { landmarkRoom } from '$lib/tiers/landmarks';
	import { autosaveTarget, NO_AUTOSAVE } from '$lib/tiers/autosave';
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
	import KeyHelp from '$lib/components/KeyHelp.svelte';
	import GoToTime from '$lib/components/GoToTime.svelte';
	import ChoiceDialog from '$lib/components/ChoiceDialog.svelte';
	import {
		noEdits,
		setLabel,
		undo as undoEdit,
		redo as redoEdit,
		canUndo,
		canRedo,
		labelOf,
		isEdited,
		boundOf,
		isMoved,
		moveBoundaries,
		movePoint,
		pointOf,
		isPointMoved,
		editCount,
		editsFor,
		sourcesEdited,
		dropSource,
		saveModeFor,
		copyName,
		isEditedCopy,
		type Ref
	} from '$lib/tiers/edits';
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
	import {
		clampScroll,
		clampZoom,
		createTimeline,
		scrollBySamples,
		sampleToMs,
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
		tiersFor,
		saveTiers,
		type SaveMode,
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
	/** Which file a "where to save" question is about, while it is open. */
	let askWhere = $state<string | null>(null);
	/** The recording the reader asked for while edits were unsaved, until they decide. */
	let askDiscard = $state<string | null>(null);
	/** A copy that would write over an earlier `_edited` file: which source's, until the reader decides. */
	let askOverwrite = $state<string | null>(null);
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
		const wanted = selected;
		tiersFor(wanted)
			.then((sets) => {
				// A slower answer for a recording the reader has already left must not
				// replace the levels of the one now on screen.
				if (wanted !== selected) return;
				tierSets = sets;
				tierSetIndex = defaultSetIndex(sets);
				const why = sets.find((x) => x.rules_error)?.rules_error;
				if (why) {
					saveNote = { text: `The annotation schema did not load, so a boundary moves alone, in its own lane: ${why}`, failed: true };
				}
			})
			.catch(() => (tierSets = []));

		const item = selected;
		analyze(item, [{ type: 'energy' }])
			.then((res) => {
				const m = res._manifest;
				pcmRate = m.pcm_sample_rate;
				// By type, not by position: the service is free to return
				// layers in any order, and reading index 0 is a bug that only
				// appears once a second analysis is added to the request.
				energyLayer = res.layers.find((l) => l.type === 'energy') ?? null;
				timeline = createTimeline(m.pcm_sample_rate, m.pcm_duration_samples, laneWidth);
			})
			.catch((e) => (error = String(e)));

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
	function editInterval(id: string) {
		if (saving) return; // what is being saved is the edits as they were when it began
		saveNote = null;
		editingId = id;
	}

	function editSelected() {
		const name = steppingTier;
		const marks = pointTiers.find((t) => t.name === name);
		if (marks && selectedPoint?.item === marks.item) {
			requestEditLandmark();
			return;
		}
		const lane = labelTiers.find((t) => t.name === name);
		const sel = intervalEnd;
		const iv = lane && sel ? lane.intervals.find((x) => x.start_sample === sel.start && x.end_sample === sel.end) : undefined;
		if (!iv || !lane) {
			saveNote = { text: 'Click a label first, then press F2 (or Enter on it) to edit it.', failed: false };
			return;
		}
		requestEdit(lane.item, iv.id);
	}

	/** The label of the selected landmark: in Edit mode, in its lane. */
	function requestEditLandmark() {
		if (!selectedPoint) return;
		if (!editMode) {
			saveNote = { text: 'Switch to Edit mode (the Edit button above the lanes) to change a label.', failed: false };
			return;
		}
		if (saving) return;
		editLaneRaw = selectedPoint.item;
		saveNote = null;
		editingPoint = true;
	}

	/** Edit a label: in Edit mode, and then that lane is the one being edited. */
	function requestEdit(item: number, id: string) {
		if (!editMode) {
			saveNote = { text: 'Switch to Edit mode (the Edit button above the lanes) to change a label.', failed: false };
			return;
		}
		if (saving) return;
		editLaneRaw = item;
		editInterval(id);
	}

	function setEditMode(on: boolean) {
		if (on === editMode || saving) return;
		editMode = on;
		editingId = null;
		editingPoint = false;
		dragging = null;
		saveNote = null;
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
		if (meta && !saving) edits = setLabel(edits, meta.ref, meta.original, text);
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
			const at = Number(ref.id.split(':').pop());
			const iv = labelTiers.find((t) => t.item === item)?.intervals.find((x) => x.id === ref.id);
			if (iv && bound === at - 1) mark = { start: sample, end: iv.end_sample };
			else if (iv && bound === at) mark = { start: iv.start_sample, end: sample, edge: 'end' };
		}
		intervalEnd = mark;
		seek(sample, live);
	}

	/** The lane's boundaries, with those that go with a drag in another lane at the dragged place. */
	function shownBoundaries(tier: { item: number; boundaries: Boundary[] }): Boundary[] {
		if (editLane === tier.item) {
			// Only the two boundaries of the selected interval are tab stops: hundreds of them would make the
			// Tab key useless, and the interval the reader is at is where they want to be (select one by keys).
			const at = selectedRef?.item === tier.item ? Number(selectedRef.id.split(':').pop()) : NaN;
			return tier.boundaries.map((b) => (b.bound === at - 1 || b.bound === at ? { ...b, reachable: true } : b));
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
	function moveTierBoundary(item: number, bound: number, sample: number, alone = false) {
		const set = tierSets[tierSetIndex];
		if (!set || saving || !timeline.sampleRate) return;
		const rate = timeline.sampleRate;
		const group = [{ item, bound }, ...(alone ? [] : linksFor(item, bound))];
		const moves = group.flatMap((g) => {
			const original = set.tiers.find((t) => t.item === g.item)?.intervals[g.bound - 1]?.t1_s;
			if (original === undefined) return [];
			// Back on the file's own sample is no move, and takes the file's own time (not a rounding of it).
			const t = sample === Math.round(original * rate) ? original : sample / rate;
			return [{ ref: { source: set.source, item: g.item, index: g.bound }, original, t }];
		});
		if (moves.length === 0) return;
		edits = moveBoundaries(edits, moves);
		beforeHold = null; // the move is made: the cursor stays where it went
		followBoundary(item, bound, sample, false);
	}

	// Landmarks. One is selected by clicking its tick; in the lane being edited it then has a handle, and F2 types over
	// its label. How far it may go is its neighbours' and the containment rules' (tiers/landmarks.ts).
	function selectLandmark(tier: { item: number; points: { t_s: number }[] }, sample: number) {
		const rate = timeline.sampleRate;
		const k = tier.points.findIndex((p) => Math.round(p.t_s * rate) === sample);
		selectedPoint = k < 0 ? null : { item: tier.item, index: k + 1 };
		selectedRef = null;
		editingPoint = false;
		if (editMode) chooseEditLane(tier.item);
	}

	function landmarkSelection(tier: { item: number; name: string; points: { t_s: number; text: string }[] }) {
		const sel = selectedPoint;
		const p = sel && sel.item === tier.item ? tier.points[sel.index - 1] : undefined;
		const set = tierSets[tierSetIndex];
		if (!sel || !p || !set || !timeline.sampleRate) return null;
		const rate = timeline.sampleRate;
		const room = landmarkRoom({
			rules: linkRules,
			lanes: containLanes,
			lane: tier.name,
			index: sel.index - 1,
			sampleRate: rate,
			endSample: Math.round(set.xmax_s * rate)
		});
		return { sample: Math.round(p.t_s * rate), text: p.text, ...room };
	}

	function moveLandmark(item: number, index: number, sample: number) {
		const set = tierSets[tierSetIndex];
		const original = set?.point_tiers.find((t) => t.item === item)?.points[index - 1]?.t_s;
		if (!set || original === undefined || saving || !timeline.sampleRate) return;
		const rate = timeline.sampleRate;
		const t = sample === Math.round(original * rate) ? original : sample / rate;
		edits = movePoint(edits, { source: set.source, item, index }, original, t);
		beforeHold = null;
		seek(sample);
	}

	function commitLandmarkLabel(item: number, index: number, text: string) {
		const set = tierSets[tierSetIndex];
		const original = set?.point_tiers.find((t) => t.item === item)?.points[index - 1]?.text;
		editingPoint = false;
		if (set && original !== undefined && !saving) edits = setLabel(edits, { source: set.source, item, index }, original, text);
	}

	function undoLabel(redo: boolean) {
		if (saving) return;
		edits = redo ? redoEdit(edits) : undoEdit(edits);
	}

	/** Where to save, remembered for the recording: asked once, and again only when the reader clears it. */
	const SAVE_MODE_KEY = 'mxklab.saveMode.';
	function rememberedMode(item: string): SaveMode | null {
		try {
			const v = localStorage.getItem(SAVE_MODE_KEY + item);
			return v === 'copy' || v === 'replace' ? v : null;
		} catch {
			return null;
		}
	}
	function rememberMode(item: string, mode: SaveMode) {
		try {
			localStorage.setItem(SAVE_MODE_KEY + item, mode);
		} catch {
			/* kept for this session only, by asking again */
		}
	}

	/** The annotation files with unsaved edits, saved one after another; the first that cannot be asked about waits. */
	async function saveEdits() {
		if (saving || !selected || !dirty) return;
		const source = sourcesEdited(edits)[0];
		// The working copy is saved in place and a remembered choice is followed; otherwise ask (edits.ts).
		const mode = saveModeFor(source, rememberedMode(selected));
		if (mode) return saveTo(source, mode);
		askWhere = source;
	}

	async function saveTo(source: string, mode: SaveMode, overwriteOk = false, andTheRest = true) {
		const item = selected;
		if (!item || saving) return;
		// A copy is written over an earlier copy of the same file. The lanes may be showing the original, not
		// that copy, so the edits would replace the earlier ones: say so and let the reader decide.
		if (mode === 'copy' && !overwriteOk && !isEditedCopy(source) && tierSets.some((x) => x.source === copyName(source))) {
			askOverwrite = source;
			return;
		}
		saving = true;
		saveNote = null;
		let saved = false;
		try {
			const res = await saveTiers(item, source, mode, editsFor(edits, source));
			if (item !== selected) return;
			const sets = await tiersFor(item);
			if (item !== selected) return;
			edits = dropSource(edits, source);
			tierSets = sets;
			const at = sets.findIndex((x) => x.source === res.saved);
			tierSetIndex = at >= 0 ? at : defaultSetIndex(sets);
			const kept = res.kept ? ` The original was already kept as ${res.kept}.` : '';
			const bak = res.backup ? ` The original is kept as ${res.backup}.` : '';
			saveNote = { text: `Saved ${res.saved}.${bak}${kept}`, failed: false };
			saved = true;
		} catch (e) {
			saveNote = { text: `Not saved: ${e instanceof Error ? e.message : String(e)}`, failed: true };
		} finally {
			saving = false;
		}
		// Edits in another file wait their turn: after `saving` is cleared, which the next save needs.
		// (An autosave leaves it: the next file is the effect's to take if its destination is settled, never a question.)
		if (saved && dirty && andTheRest) await saveEdits();
	}

	// Autosave (the settings file, opt-in): a while after the last change, and only where the destination is already
	// settled (tiers/autosave.ts), never while something is half done or a question is open. A save that failed is not
	// tried again until something changes, or it would fail every few seconds for ever.
	let autosave = $state(NO_AUTOSAVE);
	let settingsError = $state<string | null>(null);
	let autosaveFailedFor: unknown = null;
	// Read at the start and whenever the window is come back to, so a change to the file needs no restart.
	function loadSettings() {
		void userSettings().then((r) => {
			if (!r) return;
			autosave = r.settings.autosave;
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
			askWhere !== null ||
			askDiscard !== null ||
			askOverwrite !== null ||
			askClose;
		if (!cfg.enabled || !item || !dirty || busy || e === autosaveFailedFor) return;
		const target = autosaveTarget(
			sourcesEdited(e),
			rememberedMode(item),
			tierSets.map((x) => x.source)
		);
		if (!target) return;
		const timer = setTimeout(async () => {
			await saveTo(target.source, target.mode, false, false);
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
		// Never steal a keystroke aimed at a control. Without this, choosing a
		// file with the keyboard would zoom the waveform instead.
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
			}
			return;
		}
		if (event.altKey) return;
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
		const iv = labelTiers.find((t) => t.item === ref.item)?.intervals.find((x) => x.id === ref.id);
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
	let labelTiers = $derived.by(() => {
		const set = tierSets[tierSetIndex];
		if (!set || !timeline.sampleRate) return [];
		const rate = timeline.sampleRate;
		return set.tiers.map((tier) => {
			const n = tier.intervals.length;
			const ref = (index: number) => ({ source: set.source, item: tier.item, index });
			// Boundary k is the end of interval k and the start of k + 1; where it is now, in seconds.
			const at = (k: number) => boundOf(edits, ref(k), tier.intervals[k - 1].t1_s);
			const startS = (i: number) => (i === 1 ? tier.intervals[0].t0_s : at(i - 1));
			const endS = (i: number) => (i === n ? tier.intervals[n - 1].t1_s : at(i));
			return {
				name: tier.name,
				item: tier.item,
				intervals: tier.intervals.flatMap((iv, k) => {
					const lref = ref(k + 1);
					const label = labelOf(edits, lref, iv.text);
					if (label.trim() === '') return [];
					return [
						{
							// The file's own numbers: which tier, which interval. A save names them, and unlike a
							// position in this filtered list they do not move when the empty ones are left out.
							id: `${set.source}:${tier.item}:${k + 1}`,
							start_sample: Math.round(startS(k + 1) * rate),
							end_sample: Math.round(endS(k + 1) * rate),
							label,
							edited: isEdited(edits, lref)
						}
					];
				}),
				// Every boundary, the empty intervals' included: how far each may go is up to the intervals
				// either side of it, drawn or not.
				boundaries: Array.from({ length: Math.max(n - 1, 0) }, (_, j) => {
					const k = j + 1;
					const shown = (i: number) => {
						const l = labelOf(edits, ref(i), tier.intervals[i - 1].text).trim();
						return l === '' ? '(empty)' : l;
					};
					return {
						id: `${set.source}:${tier.item}:b${k}`,
						bound: k,
						sample: Math.round(at(k) * rate),
						lo: Math.round(startS(k) * rate) + 1,
						hi: Math.round(endS(k + 1) * rate) - 1,
						moved: isMoved(edits, ref(k)),
						label: `${shown(k)} and ${shown(k + 1)}`
					};
				})
			};
		});
	});

	/** Where every lane's boundaries are now, for finding which ones go together (tiers/links.ts). */
	/**
	 * Annotations that break the schema's containment rules (contain.ts) as they stand now, edits included: a
	 * landmark outside its phone, a phone sticking out of its word. Said in the toolbar, not forbidden: a person
	 * mid-edit passes through states that are wrong.
	 */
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
		return (set.point_tiers ?? [])
			.filter((t) => t.points.length > 0)
			.map((t) => ({
				...t,
				// With the edits: where a landmark is now and what it is called, and which are not yet saved.
				points: t.points.map((p, k) => {
					const ref = { source: set.source, item: t.item, index: k + 1 };
					return {
						t_s: pointOf(edits, ref, p.t_s),
						text: labelOf(edits, ref, p.text),
						edited: isEdited(edits, ref) || isPointMoved(edits, ref)
					};
				})
			}));
	});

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

<svelte:window onkeydown={onKeydown} onbeforeunload={warnBeforeLeaving} />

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
		<button class="help" type="button" onclick={() => (helpOpen = true)}>? keys</button>
		<ThemeToggle mode={themeMode} onChange={setTheme} />
	</header>

	{#if error}<p class="error">{error}</p>{/if}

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
		<div class="workspace" onwheel={onWheel} onclick={onLaneClick} role="presentation">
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

				<TimeLane
					{timeline}
					width={laneWidth}
					{cursorSample}
					endSample={intervalEnd ? otherOf(intervalEnd) : null}
					gutter="{GUTTER_PX}px"
				/>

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

				<!-- Placeholder: labels read from the Praat sidecars for
				     display only. Nothing here mints an identifier - that is
				     the importer's decision (O1), and W8 records that ids
				     cannot be retrofitted. -->
				{#if labelTiers.length}
					<div class="toolbar" role="toolbar" aria-label="Editing annotations">
						<button
							type="button"
							class="mode"
							aria-pressed={editMode}
							disabled={saving}
							title={editMode ? 'Back to viewing: nothing can be changed by accident' : 'Edit the labels and boundaries of one lane'}
							onclick={() => setEditMode(!editMode)}
						>
							{editMode ? 'Editing' : 'Viewing'}
						</button>
						<button type="button" onclick={() => undoLabel(false)} disabled={saving || !canUndo(edits)} title="Undo (Ctrl+Z)">Undo</button>
						<button type="button" onclick={() => undoLabel(true)} disabled={saving || !canRedo(edits)} title="Redo (Ctrl+Shift+Z)">Redo</button>
						<button type="button" onclick={() => void saveEdits()} disabled={saving || !dirty} title="Save (Ctrl+S)">Save</button>
						<span class="status" role="status" class:failed={saveNote?.failed}>
							{#if editMode && editLane !== null}
								<span class="lane">Editing {laneName(editLane)}</span> ·
							{/if}
							{#if dirty}
								<strong>{editCount(edits)} unsaved {editCount(edits) === 1 ? 'edit' : 'edits'}</strong>
							{:else}
								No changes
							{/if}
							{#if autosave.enabled}
								· <span title="Saves {autosave.seconds} s after the last change, where it was already settled how to save this recording">autosave on</span>
							{/if}
							{#if settingsError}
								· <span class="outside" title={settingsError}>settings file not used</span>
							{/if}
							{#if unreadable.length}
								· <span class="outside" title="The schema's contain rules number {unreadable.map((i) => i + 1).join(', ')}">
									{unreadable.length} containment {unreadable.length === 1 ? 'rule' : 'rules'} could not be read
								</span>
							{/if}
							{#if outside.length}
								·
								<span
									class="outside"
									title={outside
										.slice(0, 8)
										.map((v) => `${v.lane} "${v.item.label}" at ${(v.item.start * 1000).toFixed(0)} ms ${v.reason}`)
										.join('\n')}
								>
									{outside.length} outside {outside.length === 1 ? 'its' : 'their'} parent lane
								</span>
							{/if}
							{#if saveNote}· <span class="note">{saveNote.text}</span>{/if}
						</span>
					</div>
				{/if}

				<!-- One scroller for both kinds, sized against the viewport.
				     An arbitrary number of tiers cannot all be on screen at
				     once, and the waveform, the spectrogram and the spectrum
				     are what the page is FOR - so the annotation stack is the
				     part that gives way. -->
				<div class="tiers" data-tier-scroll>
				{#if labelTiers.length}
					<div class="tier-group">
						{#each labelTiers as tier, i (tier.name)}
							<TierLane
								name={tier.name}
								intervals={tier.intervals}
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
								editingId={tier.intervals.some((x) => x.id === editingId) ? editingId : null}
								onEdit={(iv) => {
									activeTier = tier.name;
									intervalEnd = { start: iv.start_sample, end: iv.end_sample };
									selectedRef = { item: tier.item, id: iv.id };
									requestEdit(tier.item, iv.id);
								}}
								onEditCommit={(iv, text) => commitLabel(iv.id, text)}
								onEditCancel={() => (editingId = null)}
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
								flushTop={i > 0}
								flushBottom={i < pointTiers.length - 1}
								active={steppingTier === tier.name}
								canStepBack={canStep(tier.name, -1)}
								canStepForward={canStep(tier.name, 1)}
								onStep={(d) => stepTier(tier.name, d)}
								onSelect={(sample) => {
									activeTier = tier.name;
									selectLandmark(tier, sample);
									seek(sample);
								}}
								onZoom={(sample) => (timeline = zoomAroundPoint(timeline, sample, laneWidth))}
								editState={!editMode ? 'off' : editLane === tier.item ? 'editing' : 'choose'}
								onChooseEdit={() => chooseEditLane(tier.item)}
								selection={editLane === tier.item ? landmarkSelection(tier) : null}
								editingLabel={editingPoint && selectedPoint?.item === tier.item}
								onPointMove={(sample) => selectedPoint && moveLandmark(selectedPoint.item, selectedPoint.index, sample)}
								onPointDrag={(sample) => {
									if (sample === null) return restoreCursor();
									holdCursor();
									seek(sample, true);
								}}
								onEditCommit={(text) => selectedPoint && commitLandmarkLabel(selectedPoint.item, selectedPoint.index, text)}
								onEditCancel={() => (editingPoint = false)}
							/>
						{/each}
					</div>
				{/if}

				</div>

				{#if tierSets.length > 1}
					<p class="hint">
						{tierSets.length} annotation levels ·
						<select bind:value={tierSetIndex}>
							{#each tierSets as set, i (set.source)}
								<option value={i}>{set.source}</option>
							{/each}
						</select>
						· {labelTiers.length + pointTiers.length} tiers
					</p>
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

			<div class="lanes">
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

				<DetailLane
					{decoded}
					sampleRate={timeline.sampleRate}
					totalSamples={timeline.totalSamples}
					{cursorSample}
					windowSamples={Math.round((SLICE_WINDOW_MS * timeline.sampleRate) / 1000)}
					gutter="{GUTTER_PX}px"
					themeKey={drawKey}
				/>
			</div>
		</div>
	{/if}
</main>

<ChoiceDialog
	open={askWhere !== null}
	title="Save the changes"
	body={askWhere ? `Your edits are to ${askWhere}.` : ''}
	choices={askWhere
		? [
				{
					value: 'copy',
					label: 'Save a copy',
					hint: `Writes ${askWhere.replace(/(\.[^./]*)?$/, '_edited$1')} and leaves the original as it is.`,
					primary: true
				},
				{
					value: 'replace',
					label: 'Replace the file',
					hint: `Writes over ${askWhere}; the original is kept as ${askWhere}.bak.`
				}
			]
		: []}
	note="The choice is remembered for this recording."
	onChoose={(mode) => {
		const source = askWhere;
		askWhere = null;
		if (source && selected && (mode === 'copy' || mode === 'replace')) {
			rememberMode(selected, mode);
			void saveTo(source, mode);
		}
	}}
	onClose={() => (askWhere = null)}
/>
<ChoiceDialog
	open={askClose}
	title="Close with unsaved edits?"
	body={`${editCount(edits)} ${editCount(edits) === 1 ? 'edit is' : 'edits are'} not saved. Closing the window drops ${editCount(edits) === 1 ? 'it' : 'them'}.`}
	choices={[
		{ value: 'keep', label: 'Keep editing', hint: 'The window stays open.', primary: true },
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
	choices={[
		{ value: 'keep', label: 'Keep editing', hint: 'Stay on this recording.', primary: true },
		{ value: 'discard', label: 'Discard the edits and open it' }
	]}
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
<ChoiceDialog
	open={askOverwrite !== null}
	title="Replace the earlier copy?"
	body={askOverwrite
		? `${copyName(askOverwrite)} already exists. Saving a copy of ${askOverwrite} writes over it, and its edits are lost unless they are in this file too.`
		: ''}
	choices={[
		{ value: 'keep', label: 'Do not save', hint: 'Keep editing; nothing is written.', primary: true },
		{ value: 'overwrite', label: 'Replace the earlier copy' }
	]}
	onChoose={(v) => {
		const source = askOverwrite;
		askOverwrite = null;
		if (v === 'overwrite' && source) void saveTo(source, 'copy', true);
	}}
	onClose={() => (askOverwrite = null)}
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
	header {
		display: flex;
		align-items: baseline;
		gap: 1rem;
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
		.workspace {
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
	.toolbar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.4rem;
		margin-bottom: 0.4rem;
		color: var(--muted);
		font-size: 0.85rem;
	}
	.toolbar strong {
		color: var(--text);
	}
	.toolbar button {
		padding: 0.1rem 0.7rem;
		border: 1px solid var(--border);
		border-radius: 4px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
		cursor: pointer;
	}
	.toolbar button:disabled {
		color: var(--faint);
		cursor: default;
	}
	.toolbar button.mode[aria-pressed='true'] {
		border: 2px solid var(--edited);
		color: var(--edited);
		font-weight: 700;
		padding: calc(0.1rem - 1px) calc(0.7rem - 1px);
	}
	.toolbar .lane {
		color: var(--edited);
		font-weight: 700;
	}
	.toolbar .outside {
		color: var(--danger);
		text-decoration: underline dotted;
		cursor: help;
	}
	.toolbar .status.failed .note {
		color: var(--danger);
	}
	.hint kbd {
		padding: 0.05rem 0.3rem;
		border: 1px solid var(--border);
		border-radius: 3px;
		background: var(--surface-sunken);
		font: inherit;
		font-family: var(--font-code);
		font-size: 0.75rem;
	}
	.help {
		background: var(--surface);
		color: var(--muted);
		border: 1px solid var(--border);
		border-radius: 6px;
		padding: 0.25rem 0.6rem;
		font: inherit;
		font-size: 0.75rem;
		cursor: pointer;
	}
	.help:hover {
		background: var(--surface-hover);
		color: var(--text);
	}
</style>

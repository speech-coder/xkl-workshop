import { sayWithHint } from '../audio/hint';
import { tick } from 'svelte';
import { mayBeTheSoundServer } from '../audio/playerror';
import { createClipPlayer } from '../audio/clip';
import { onSoundReset } from '../audio/wasreset';
import { SvelteSet } from 'svelte/reactivity';
import { pinsOf } from './pins';
import { untrack } from 'svelte';
import { intervalAt, landmarkAt, type TipItem } from '$lib/tiers/pointertip';
import { NEAR_PX } from '$lib/tiers/focuslines';
import { amplitudeText, energyText, f0Text, gramText, signalTrackFrom, type GramCells, type SignalTrack } from '$lib/trace/readout';
import type { AppContext, CardLike } from './app.svelte';
import type WaveformLane from '$lib/components/WaveformLane.svelte';
import type { Boundary } from '$lib/components/TierLane.svelte';
import { nudgeSample } from '$lib/tiers/bounds';
import { linksOf, roomOf, type LaneBounds, type Link } from '$lib/tiers/links';
import { checkContain, parentOf, unreadableRules, type CLane, type Violation } from '$lib/tiers/contain';
import { insertProblem, landmarkRoom, lastSampleInside } from '$lib/tiers/landmarks';
import { autosaveTarget } from '$lib/tiers/autosave';
import { tiersToSave } from '$lib/tiers/document';
import { mergeSets } from '$lib/tiers/sets';
import { propertiesChange, propertiesProblem, type Subject as PropertiesSubject, type Values as PropertiesValues } from '$lib/tiers/properties';
import { BUILT_TOOLS, DEFAULT_TOOL, paletteButton, resetTool, settleTool, TOOL_IDS, type ToolId } from '$lib/tiers/tools';
import { mergeTool, type Selection, type ToolbarState } from '$lib/tiers/toolbar';
import type { Relations } from '$lib/tiers/lanes';
import { laneTools, moveTarget, noRelations, relationEdits, relationsOf, suggestions as laneSuggestions } from '$lib/tiers/lanes';
import { schemaChangeNote } from '$lib/tiers/schemawatch';
import { stops as tierStops, step as stepStops, spanAt } from '$lib/tiers/step';
import { resolveTierName } from '$lib/tiers/names';
import { sliceCaption } from '$lib/tiers/caption';
import { defaultSetIndex } from '$lib/tiers/default';
import { at as pointAt } from '$lib/tiers/points';
import { ownsWheel } from '$lib/tiers/scroll';
import { allTracks, hidesAnnotations, withAnnotations, keyNote, needsSlice, toggle as toggleTrack, type Shown, type Track } from '$lib/tracks/tracks';
import { findMatches, compile, matchKey, noQuery, replaceIn, stepMatch, type Match, type SearchLane } from '$lib/tiers/search';
import { planReplace, type ReplacePlan } from '$lib/tiers/replace';
import { planWide, wideSummary, type ReplaceScope, type WidePlan } from '$lib/tiers/replacewide';
import { strandRoom } from '$lib/tiers/strand';
import { disagreements, issueKey, pairsOf, type CheckLane, type Disagreement } from '$lib/tiers/nesting';
import { applyDelete, planDelete, type DeleteContext, type DeletePick, type DeletePlan } from '$lib/tiers/remove';
import { noEdits, setLabel, setLabels, undo as undoEdit, redo as redoEdit, labelOf, isEdited, isMoved, moveBoundaries, movePoint, pointOf, isPointMoved, editCount, sourcesEdited, dropSource, labelProblem, liveIntervals, insertPoint, insertedPoints, inTimeOrder, nextInsertIndex, nameInserted, cancelInserted, splitInterval, splitProblem, minPieceSeconds, isDeleted, joinSteps, inOneStep, intervalLabelProblem, type Edits, type Ref } from '$lib/tiers/edits';
import { mergedLabel, mergeIntervals, mergeRun, mergedRunLabel, needsChoice, pairAfter, pairAt, pairBefore, runAt, runLabels, type MergeHow, type RunHow } from '$lib/tiers/merge';
import { copyInterval, copyPoint, cutInterval, cutPoint, pasteInterval, type Clip } from '$lib/tiers/clipboard';
import { zoomAroundPoint, zoomToInterval } from '$lib/timeline/focus';
import { annotateLabelProblem, cutSpan, gestureOf, planAnnotate, planLandmark, spanOf, SPAN_CLICK_PX } from '$lib/tiers/span';
import { laneChoices } from '$lib/tiers/annotatechoices';
import { endMarkAfterMove, followInterval, type EndMark } from '$lib/tiers/endmark';
import { envelopeFlags, type EnvelopeMode } from '$lib/spectrum/plot';
import { DEFAULT_WINDOW_MS, nextWindowMs } from '$lib/spectrogram/gram';
import { wheelPixels } from '$lib/waveform/render';
import { decodeAtRate, type DecodedAudio } from '$lib/waveform/decode';
import { gotoMs, handleKey, moveCursorSamples, wheelStepSamples, type NavState } from '$lib/timeline/keys';
import { emptyName, emptyWord } from '$lib/tiers/empty';
import { sourceOfRef } from '$lib/tiers/source';
import type { CardState } from '$lib/workspace/snapshot';
import { clampScroll, clampZoom, createTimeline, visibleRange, scrollBySamples, sampleToMs, sampleToX, xToSample, type TimelineState } from '$lib/timeline/timeline';
import type { ExportView } from '$lib/export/csv';
import type { LegendData } from '$lib/export/legend';
import { pickFolder } from '$lib/export/folder';
import { analyze, ApiError, audioUrl, sliceWindowFits, spectralSlice, ConflictError, tiersFor, saveTiers, annotationSchemas, openSchemaFile, changeLanes, editSchema, type SchemaEdit, createAnnotation, type LaneOp, type AnnotationSchema, type NewAnnotation as NewAnnotationRequest, type Layer, type TierSet } from '$lib/api/client';

	/**
	 * What the popup is the label of, as it was when it opened. A blur can end the popup after the page has moved on (a click on another
	 * lane clears the item that was being named), and what was typed must still go where it was typed.
	 */
	export type PopupTarget = {
		kind: 'interval' | 'point';
		item: number;
		id: string;
		index: number;
		bound: number | null;
		fresh: boolean;
		/**
		 * The interval that ends at the new boundary, when the popup names both sides of it (design 22): a click with Insert that cut
		 * one interval in two. Null for a landmark, for a drag with Insert (one card), and for a name that is not of a fresh cut.
		 */
		leftId?: string | null;
		/** A boundary that was already there, opened by a double or right click (W150): `pairPopup` holds what it needs. */
		pair?: boolean;
		/** Which opening of it (`popupSerial`): a late blur of one that has gone is not the one open now. */
		serial?: number;
	};

	/** What a Play of the boundary popup plays (design 22): the side that ends at the boundary, the one that starts there, or both. */
	export type PopupSide = 'left' | 'right' | 'across';

	export type LaneSubmit = { name: string; kind: 'interval' | 'point'; before: string; role?: string; modifies?: string; relations?: Relations; inSchema?: boolean };

/**
 * The state of one recording's view: the timeline, the analyses, the annotation sets and their edits, the selection, the searches, the
 * popups, and everything done to them (design 15, WR1). It was the script of the page, and is moved here whole, as one class, so that the
 * page can be a host for a view and a second view can be another instance (WR2, WS1).
 *
 * Every function is a field (an arrow function) so that it can be handed to a component as it stands, and every reactive value is a
 * field with its rune. The effects are in the constructor, in the order they had, and need the component context it is made in.
 */
/** A cut asked of the properties dialog that cannot be made; its message is the reason. */
class CutError extends Error {}

export class ViewController implements CardLike {
	/** What the views share: the theme, the preferences, the recordings, the shell (view/app.svelte.ts). */
	app: AppContext;
	get themeMode() {
		return this.app.themeMode;
	}
	get drawKey() {
		return this.app.drawKey;
	}
	/** The source this view opens its recordings from (design 20, §3.1a): "" is the first. It follows the recording that is open. */
	sourceName = $state('');
	/** The sources to choose from, and whether a folder can be added. */
	get sources() {
		return this.app.sources;
	}
	get canAddSource() {
		return this.app.canAddSource;
	}
	/** Why this view's source could not be listed, or null. */
	get sourceError() {
		return this.app.sourceErrors[this.sourceName] ?? null;
	}
	/** The recordings of this view's source. */
	get items() {
		return this.app.itemsOf(this.sourceName);
	}
	/** The dialog was left with no recording chosen: the view looks in the folder of the recording that is open again. */
	resetSource = () => {
		this.folderError = null;
		this.sourceName = sourceOfRef(this.selected);
	};
	/** The view looks in another source (the Source dialog's first row); the recording that is open stays until another is chosen. */
	chooseSource = (name: string) => {
		this.folderError = null;
		this.sourceName = name;
		if (name !== '') void this.app.loadSource(name);
	};
	/** How long a take may be, in minutes (the settings file). */
	get maxRecordMinutes() {
		return this.app.maxRecordMinutes;
	}
	/** A take was saved by the shell: the folders are listed again, in case it is in one. */
	recordingSaved = () => {
		void this.app.refreshSources();
	};
	/** Why a folder could not be added, or null. */
	folderError = $state<string | null>(null);
	private addingFolder = false;
	/** The person chooses a folder in the system's dialog; it becomes a source, and this view looks in it (design 20, §3.1a). */
	addFolderFromDialog = async () => {
		if (this.addingFolder) return; // the system's dialog is open: asking again would open a second one
		this.addingFolder = true;
		this.folderError = null;
		let got: Awaited<ReturnType<typeof pickFolder>>;
		try {
			got = await pickFolder();
		} finally {
			this.addingFolder = false;
		}
		if (got.how === 'cancelled') return;
		if (got.how === 'none') this.folderError = 'Adding a folder needs the desktop app.';
		else if (got.how === 'failed') this.folderError = got.message;
		else {
			try {
				this.chooseSource(await this.app.addFolder(got.path));
			} catch (e) {
				this.folderError = e instanceof Error ? e.message : String(e);
			}
		}
	};
	get autosave() {
		return this.app.autosave;
	}
	get settingsError() {
		return this.app.settingsError;
	}
	get printing() {
		return this.app.printing;
	}
	get askClose() {
		return this.app.askClose;
	}

	/**
	 * What this view shows, as the export needs it (lib/export/csv.ts): the span in view, and the tracks that are shown (one that is hidden
	 * contributes nothing, as it is not on the page). The annotation is as it is on screen, with the edits not yet saved.
	 */
	exportSource = (n: number): ExportView | null => {
		const t = this.timeline;
		if (!this.selected || !this.pcmRate || !t.sampleRate) return null;
		const { from, to } = visibleRange(t, this.laneWidth);
		const set = this.tierSets[this.tierSetIndex];
		const annotated = this.shown.has('annotations') && !!set;
		const cursor = this.cursorSample;
		return {
			recording: this.selected,
			view: n,
			sampleRate: t.sampleRate,
			from,
			to,
			energy: this.shown.has('energy') ? this.energyLayer : null,
			f0: this.shown.has('f0') ? this.f0Layer : null,
			formants: this.shown.has('formants') && this.slice && cursor !== null ? { sample: cursor, hz: this.slice.peaks.map((p) => p.freq_hz) } : null,
			annotation: annotated ? set.source : '',
			intervalLanes: annotated ? this.labelTiers.map((l) => ({ name: l.name, intervals: l.intervals.map((iv) => ({ start_sample: iv.start_sample, end_sample: iv.end_sample, label: iv.label })) })) : [],
			pointLanes: annotated ? this.pointTiers.map((l) => ({ name: l.name, points: l.points.map((p) => ({ t_s: p.t_s, text: p.text })) })) : []
		};
	};

	/** What the legend printed under this view says (lib/export/legend.ts): what is on show, in words. */
	legendSource = (): LegendData | null => {
		const t = this.timeline;
		if (!this.selected || !this.pcmRate || !t.sampleRate) return null;
		const { from, to } = visibleRange(t, this.laneWidth);
		const set = this.tierSets[this.tierSetIndex];
		const spectrum = this.shown.has('slice') && this.slice && this.cursorSample !== null;
		return {
			recording: this.selected,
			sampleRate: t.sampleRate,
			totalSamples: t.totalSamples,
			from,
			to,
			samplesPerPixel: t.samplesPerPixel,
			cursor: this.cursorSample,
			captions: this.shown.has('annotations') ? this.sliceCaptions.map((c) => ({ tier: c.tier, text: c.text })) : [],
			annotation: this.shown.has('annotations') && set ? { name: set.variant || set.source, tiers: this.labelTiers.length + this.pointTiers.length } : null,
			spectrum:
				spectrum && this.slice
					? { windowMs: this.SLICE_WINDOW_MS, mode: this.mode, lpcOrder: this.lpcCoefficients, f0Hz: this.slice.f0_hz, peaksHz: this.slice.peaks.map((p) => p.freq_hz) }
					: null
		};
	};

	/** The card's own element, for what looks at the page: with several cards, a lookup stays inside its own. */
	root = $state<HTMLElement | null>(null);
	/** Read the annotations of the recording again, as another view saved them (a view with edits of its own is left as it is). */
	reload = () => {
		if (this.selected && !this.saving && !this.dirty) void this.loadTiers(this.selected, this.annotation);
	};
	/** The annotation (its file) that is on show, and how many edits are not saved: what the other views and the close question ask. */
	get annotation() {
		return this.tierSets[this.tierSetIndex]?.source ?? null;
	}
	get unsaved() {
		return editCount(this.edits);
	}


	sayKey = (text: string | null) => {
		if (this.keyMessageTimer !== null) clearTimeout(this.keyMessageTimer);
		this.keyMessage = text;
		this.keyMessageTimer = text ? setTimeout(() => (this.keyMessage = null), 6000) : null;
	};

	/**
	 * Change what is shown. Taking the annotations off the page is allowed when nothing in them is pending (a lane being edited is left
	 * first, and Find and the nesting bar, which are of the lanes, are closed); with edits not saved it is asked, and done only if the
	 * reader chooses to undo them (`confirmHide`). While a save is running, or a label is being typed, the annotations stay, and the rest of
	 * what was asked is done.
	 */
	setShown = (next: Shown) => {
		if (hidesAnnotations(this.shown, next)) {
			const why = this.saving ? 'Saving. Hide the annotations when it is done.' : this.editingId !== null || this.editingPoint || this.dragging !== null ? 'Finish or cancel the label edit first.' : null;
			if (why) {
				this.shown = withAnnotations(next);
				this.sayKey(why);
				return;
			}
			if (this.dirty) {
				this.askHide = next;
				return;
			}
			if (this.editMode) this.setEditMode(false);
			this.closeSearch();
			this.closeNesting();
		}
		this.shown = next;
	};

	/** The tracks asked for, held while the reader is asked about the edits that are pending (null: no question). */
	askHide = $state<Shown | null>(null);

	/** "Undo the pending changes and hide the annotation track": the edits of this view are dropped, Edit mode is left, the tracks are set. */
	confirmHide = () => {
		const next = this.askHide;
		this.askHide = null;
		if (!next) return;
		if (this.saving) return this.sayKey('Saving. Undo and hide when it is done.'); // nothing is dropped under a save in flight
		this.edits = noEdits();
		this.saveNote = null;
		this.setShown(next);
	};

	/** Reads the schemas a new annotation can be made from, and whether this server makes annotations at all. */
	loadSchemas = async () => {
		this.schemasError = null;
		try {
			const got = await annotationSchemas();
			this.schemasGen++;
			this.schemasList = got.schemas;
			this.canCreate = got.canCreate;
			this.schemasProblems = got.problems;
		} catch (e) {
			this.schemasList = [];
			this.schemasError = `Cannot read the annotation schemas: ${e instanceof Error ? e.message : String(e)}`;
		}
	};

	applyManifest = (m: { pcm_sample_rate: number; pcm_duration_samples: number }) => {
		this.pcmRate = m.pcm_sample_rate;
		this.timeline = createTimeline(m.pcm_sample_rate, m.pcm_duration_samples, this.laneWidth);
		// A view put back from the workspace takes its place and zoom once the recording says how long it is (the first manifest; a
		// later one is the view moving on, and is not undone).
		const r = this.restore;
		this.restore = null;
		if (!r) return;
		let t = this.timeline;
		if (r.samplesPerPixel > 0) t = clampZoom({ ...t, samplesPerPixel: r.samplesPerPixel }, this.laneWidth);
		t = clampScroll({ ...t, viewStartSample: r.viewStart }, this.laneWidth);
		this.timeline = t;
		if (r.cursor !== null) this.cursorSample = Math.min(Math.max(0, Math.round(r.cursor)), Math.max(0, t.totalSamples - 1));
	};

	/** What the workspace keeps of this view. */
	cardState = (): CardState => {
		const t = this.timeline;
		// the whole recording is a zoom that depends on the width of the lanes: it is kept as "the whole", not as a number
		const whole = t.viewStartSample === 0 && t.samplesPerPixel * this.laneWidth >= t.totalSamples - 1;
		// A view not yet put back (its recording has not said how long it is, or its annotations have not been read: a slow service, a
		// large file) is still what the workspace had; what it shows now is not its place yet, and must not be kept over it.
		const r = this.restore;
		return {
			recording: this.selected ?? this.missing,
			level: this.annotation ?? (this.tiersLoaded ? null : this.restoredLevel),
			cursor: r ? r.cursor : this.cursorSample,
			viewStart: r ? r.viewStart : whole ? 0 : t.viewStartSample,
			samplesPerPixel: r ? r.samplesPerPixel : whole ? 0 : t.samplesPerPixel,
			tracks: [...this.shown]
		};
	};

	loadEnergy = (item: string, withManifest: boolean) => {
		this.energyAsked = item;
		analyze(item, [{ type: 'energy' }])
			.then((res) => {
				if (item !== this.selected) return;
				// By type, not by position: the service is free to return
				// layers in any order, and reading index 0 is a bug that only
				// appears once a second analysis is added to the request.
				this.energyLayer = res.layers.find((l) => l.type === 'energy') ?? null;
				if (withManifest) this.applyManifest(res._manifest);
			})
			.catch((e) => {
				this.energyAsked = null;
				this.error = String(e);
			});
	};

	editInterval = (id: string, fresh = false) => {
		if (this.saving) return; // what is being saved is the edits as they were when it began
		this.saveNote = null;
		if (!fresh) this.justAdded = null;
		this.editingId = id;
	};

	/**
	 * Change the label of the selected interval or landmark. It is the selection that is changed, wherever the cursor is: the
	 * cursor does not have to be on the item (the end mark that selecting an interval draws goes as soon as the cursor moves, the
	 * selection does not).
	 */
	editSelected = () => {
		if (this.refuseRun('change its label')) return;
		if (this.selectedPoint) {
			this.requestEditLandmark();
			return;
		}
		const hit = this.selectedInterval();
		if (!hit) {
			this.saveNote = { text: 'Click a label, then press F2 (or Enter on it) to edit it.', failed: false };
			return;
		}
		this.requestEdit(hit.lane.item, hit.iv.id);
	};

	/** The interval that is selected: the one clicked, or else the one whose end mark is drawn (a stepping lane keeps no selection). */
	private selectedInterval = () => {
		const picked = this.selectedRef ? this.labelTiers.find((t) => t.item === this.selectedRef!.item) : undefined;
		const byRef = picked ? [...picked.intervals, ...picked.empties].find((x) => x.id === this.selectedRef!.id) : undefined;
		const lane = picked ?? this.labelTiers.find((t) => t.name === this.steppingTier);
		const sel = this.intervalEnd;
		const iv = byRef ?? (lane && sel ? [...lane.intervals, ...lane.empties].find((x) => x.start_sample === sel.start && x.end_sample === sel.end) : undefined);
		return iv && lane ? { lane, iv } : null;
	};

	/**
	 * Which label was selected when the region (w and e, or a drag) was last set: p plays the region while that is still the selected
	 * label, and a label selected since then. Null: none was selected.
	 */
	private regionTag: string | null = null;
	private selectedKey = (): string | null => {
		const hit = this.selectedInterval();
		return hit ? `${hit.lane.item}:${hit.iv.id}` : null;
	};

	/**
	 * p: the selected label, unless the region was set (w and e) with that label already selected, and then the region. With neither, it
	 * says what to do.
	 */
	playSelected = () => {
		this.dropStaleRun();
		const run = this.selectedRun;
		if (run) {
			const [a, b] = [run.intervals[0].start_sample, run.intervals[run.intervals.length - 1].end_sample];
			this.sayKey(`Playing the run of ${run.intervals.length} labels (${this.msOf(a)}\u2013${this.msOf(b)} ms)`);
			this.waveform?.playRegion(a, b);
			return;
		}
		const hit = this.selectedInterval();
		const haveRegion = this.selectionStart !== null && this.selectionEnd !== null;
		if (hit && !(haveRegion && this.regionTag === this.selectedKey())) {
			this.sayKey(`Playing the selected label (${this.msOf(hit.iv.start_sample)}\u2013${this.msOf(hit.iv.end_sample)} ms)`);
			this.waveform?.playRegion(hit.iv.start_sample, hit.iv.end_sample);
		} else if (haveRegion) {
			this.sayKey('Playing the region w\u2192e');
			this.waveform?.playRegion(Math.min(this.selectionStart!, this.selectionEnd!), Math.max(this.selectionStart!, this.selectionEnd!));
		} else {
			this.sayKey('Nothing to play. Select a label, or set a region with w and e.'); // a hint (polite), not a failure (an alert)
		}
	};

	/**
	 * Nothing in View changes the annotation, and nothing but the Edit switch leaves View (W154). False, with the hint
	 * that says where to go, when the annotation is not being edited.
	 */
	private editingOr = (what: string): boolean => {
		if (this.editMode) return true;
		this.saveNote = { text: this.setReadOnly ? `Cannot edit: ${this.setReadOnly}.` : `Click Edit to ${what}.`, failed: false };
		return false;
	};

	/** Enter or F2 on a focused label: it is the selection and is edited, unless a run is selected (the editor is for one label). */
	editLabelByKey = (tier: (ViewController['labelTiers'])[number], iv: { id: string; start_sample: number; end_sample: number }) => {
		if (!this.editMode) return this.viewProperties(tier, iv);
		if (this.refuseRun('change its label')) return;
		this.lookAt(tier.name, tier.item);
		this.intervalEnd = { start: iv.start_sample, end: iv.end_sample };
		this.selectedRef = { item: tier.item, id: iv.id };
		this.requestEdit(tier.item, iv.id);
	};

	/** A right click inside an interval: its label in the popup. The cursor stays where it is, as it does for F2. */
	labelIntervalByMouse = (tier: (ViewController['labelTiers'])[number], iv: { id: string; start_sample: number; end_sample: number }) => {
		if (!this.editMode) return this.viewProperties(tier, iv);
		if (this.saving) return;
		this.lookAt(tier.name, tier.item);
		this.intervalEnd = { start: iv.start_sample, end: iv.end_sample };
		this.selectedRef = { item: tier.item, id: iv.id };
		this.selectedPoint = null;
		this.editingPoint = false;
		this.requestEdit(tier.item, iv.id);
	};

	/**
	 * A double click or a right click on a boundary (W150): the two intervals either side of it, in the two-card popup, as for a boundary
	 * just inserted (design 22, Q1). In Edit both labels and the place can be changed; in View it only plays. True when it was a boundary
	 * (taken, even if it could not open now); false for the edge of the lane, which divides nothing (the label is opened instead).
	 */
	openBoundary = (tier: (ViewController['labelTiers'])[number], sample: number): boolean => {
		const bd = tier.boundaries.find((b) => b.sample === sample);
		const all = [...tier.intervals, ...tier.empties];
		const left = bd && all.find((x) => x.endBound === bd.bound);
		const right = bd && all.find((x) => x.startBound === bd.bound);
		if (!bd || !left || !right) return false;
		const readOnly = !this.editMode;
		if (!readOnly) {
			if (this.refuseRun('open its boundary')) return true;
			if (this.saving || !this.canChangeNow()) {
				this.saveNote = { text: this.saving ? 'Not opened: a save is under way. Open it again in a moment.' : 'Not opened: finish what is open first (a label being named, or a question).', failed: false };
				return true;
			}
			this.editLaneRaw = tier.item;
			this.saveNote = null;
		} else this.lookAt(tier.name, tier.item);
		this.selectedRef = { item: tier.item, id: right.id };
		this.selectedPoint = null;
		this.editingPoint = false;
		this.intervalEnd = { start: right.start_sample, end: right.end_sample };
		this.popupSerial++;
		this.pairPopup = { item: tier.item, bound: bd.bound, leftId: left.id, rightId: right.id, before: this.edits, readOnly, serial: this.popupSerial };
		return true;
	};

	/**
	 * A boundary that was already there, in the two-card popup (W150). `before` is the edits when it opened: what the popup does (both
	 * labels, the moves) is ONE step from there when it is kept, and Escape goes back to it. In View (`readOnly`) it only plays.
	 */
	pairPopup = $state<{ item: number; bound: number; leftId: string; rightId: string; before: Edits; readOnly: boolean; serial: number } | null>(null);

	/** Whether `t` is the popup on a boundary that is open now, and not one that has gone (whose blur can come late). */
	private isOpenPair = (t: PopupTarget) => {
		const p = this.pairPopup;
		return p !== null && t.pair === true && p.rightId === t.id && p.bound === t.bound && p.serial === t.serial;
	};

	/** The popup on a boundary that was there closes: kept (what it changed is one step) or dropped (the edits as they were). */
	private endPair = (keep: boolean) => {
		const p = this.pairPopup;
		if (!p) return;
		this.pairPopup = null;
		// only on the edits it made: ones replaced under it (another recording, a reload) are not its to fold or put back
		const its = this.edits.current === p.before.current || this.edits.undone.includes(p.before.current);
		if (p.readOnly || this.saving || !its) return;
		// moved and moved back is no step
		const same = JSON.stringify(this.edits.current) === JSON.stringify(p.before.current);
		this.edits = keep && !same ? joinSteps(p.before, this.edits) : p.before;
	};

	/** The popup's Enter or OK on a boundary that was there: the labels that changed, with any move, as one step. */
	private commitPair = (text: string, t: PopupTarget, left?: string) => {
		const p = this.pairPopup;
		if (!p || !this.isOpenPair(t)) return; // a late blur of a popup that has gone: nothing is its now
		if (!p.readOnly && !this.saving) {
			const tier = this.labelTiers.find((x) => x.item === p.item);
			const now = tier && [...tier.intervals, ...tier.empties].find((x) => x.id === p.rightId);
			const meta = this.labelMeta[p.rightId];
			if (meta && now && now.label.trim() !== text.trim()) this.edits = setLabel(this.edits, meta.ref, meta.original, text);
			this.labelLeftSide(t, left);
		}
		this.endPair(true); // in View it only closes
	};

	/** Escape or Cancel in the popup: what was inserted is not, and a boundary that was there is as it was. */
	cancelPopup = (t: PopupTarget) => {
		if (t.pair) {
			if (this.isOpenPair(t)) this.endPair(false);
		} else if (t.kind === 'interval') this.cancelIntervalName();
		else this.cancelLandmarkLabel();
	};

	/** The popup was left with nothing typed: what it moved stays (one step), and so does what was inserted. */
	keepPopup = (t: PopupTarget) => {
		if (t.pair) {
			if (this.isOpenPair(t)) this.endPair(true);
		} else if (t.kind === 'interval') this.keepIntervalName();
		else this.keepLandmarkLabel();
	};

	/** A right click on a landmark: its label in the popup, the cursor where it was. */
	labelLandmarkByMouse = (tier: (ViewController['pointTiers'])[number], sample: number) => {
		if (this.saving || !this.editingOr('change a label')) return;
		this.lookAt(tier.name, tier.item);
		this.selectLandmark(tier, sample);
		this.intervalEnd = null;
		this.requestEditLandmark();
	};

	/**
	 * The browser's own context menu ("Inspect element", "Reload"...) is not this page's: it is left out everywhere but in a field where text
	 * can be typed (copy and paste), and Shift + right-click still brings it up for whoever is developing the page. A right click on a label
	 * or a landmark is the lanes' own, and has already been taken by then.
	 */
	onContextMenu = (event: MouseEvent) => {
		if (event.shiftKey || event.defaultPrevented) return;
		const el = event.target as HTMLElement | null;
		if (el?.closest?.('input, textarea, select, [contenteditable="true"]')) return;
		event.preventDefault();
	};

	/** The label of the selected landmark: in Edit mode, in its lane. */
	requestEditLandmark = () => {
		if (!this.selectedPoint) return;
		if (!this.editMode) {
			this.saveNote = { text: 'Click Edit to change a label.', failed: false };
			return;
		}
		if (this.saving || !this.canChangeNow()) return;
		this.editLaneRaw = this.selectedPoint.item;
		this.saveNote = null;
		this.justAdded = null; // a name asked for is a rename, not the naming of what was just added
		this.openProperties(); // one editor for what is already there: the label and the place, in the Properties dialog
	};

	/** Edit a label: in Edit mode, and then that lane is the one being edited. */
	requestEdit = (item: number, id: string) => {
		if (!this.editMode) {
			this.saveNote = { text: 'Click Edit to change a label.', failed: false };
			return;
		}
		if (this.saving || !this.canChangeNow()) return;
		this.editLaneRaw = item;
		this.justAdded = null;
		this.selectedRef = { item, id };
		this.selectedPoint = null;
		this.openProperties(); // one editor for what is already there (the popup is for what was just inserted)
	};

	/** The reader chose another annotation of the recording. While editing, not one that another view is editing (design 15, §5.5). */
	chooseSet = (i: number) => {
		if (i === this.tierSetIndex || !this.tierSets[i]) return;
		if (this.editMode && this.app.editingElsewhere(this, this.tierSets[i].source)) {
			this.saveNote = { text: 'Another view is editing this annotation. Save there, or switch it to View.', failed: true };
			return;
		}
		this.tierSetIndex = i;
	};

	setEditMode = (on: boolean) => {
		if (on === this.editMode || this.saving) return;
		if (on && this.setReadOnly) {
			this.saveNote = { text: `Cannot edit: ${this.setReadOnly}.`, failed: false };
			return;
		}
		// An annotation is edited in one view at a time: the others show it.
		if (on && this.app.editingElsewhere(this)) {
			this.saveNote = { text: 'Another view is editing this annotation. Save there, or switch it to View.', failed: true };
			return;
		}
		// the lane looked at goes with the reader into Edit and back out (design 19, §1.2)
		const looked = this.chosenLane;
		if (on) this.lookedBeforeEdit = looked;
		this.editMode = on;
		// out of Edit the edited lane stays the chosen one, unless the reader was looking at none when they went in
		// through chooseViewLane, so the step keys and the selection follow the lane restored (W139): one lane in View
		if (!on) this.chooseViewLane(this.lookedBeforeEdit === null ? null : looked);
		this.setTool(resetTool('leaveEdit'));
		this.editingId = null;
		this.editingPoint = false;
		this.dragging = null;
		this.saveNote = null;
		// Editing is of the lanes: they are shown for it (hiding them leaves Edit mode, and asks first if edits are pending: setShown).
		if (on) this.showTrack('annotations');
		if (on) {
			// The lane the reader is at: the selected label's, else the stepping tier's, else the first.
			const here =
				this.selectedRef?.item ??
				this.selectedPoint?.item ??
				this.labelTiers.find((t) => t.name === this.steppingTier)?.item ??
				this.pointTiers.find((t) => t.name === this.steppingTier)?.item;
			this.editLaneRaw = looked ?? here ?? null;
		}
	};

	/**
	 * The lane chosen to look at (design 19, §1). In Edit mode it IS the lane being edited; in View mode it is a state of its own,
	 * and, while a lane is chosen, also the lane the step keys go along (W139, `chooseViewLane`, `setActiveTier`). null is no
	 * lane: the default look, with no boundary lines.
	 */
	viewLane = $state<{ source: string; item: number } | null>(null);
	/** What was chosen when Edit was entered, so that coming out of it does not choose a lane the reader never looked at. */
	private lookedBeforeEdit: number | null = null;
	/** Chooses, in View mode, a lane of the annotation on show; null chooses none. A lane's number is its place in ONE file, so the file goes with it. */
	private setViewLane = (item: number | null) => {
		const source = this.annotation;
		this.viewLane = item === null || source === null ? null : { source, item };
	};
	chosenLane = $derived.by((): number | null => {
		if (this.editMode) return this.editLane;
		const v = this.viewLane;
		if (v === null || v.source !== this.annotation) return null;
		return this.labelTiers.some((t) => t.item === v.item) || this.pointTiers.some((t) => t.item === v.item) ? v.item : null;
	});

	/** The number of the lane with this name, interval or landmark lane; null for none. */
	private laneItemOf = (name: string): number | null =>
		this.labelTiers.find((t) => t.name === name)?.item ?? this.pointTiers.find((t) => t.name === name)?.item ?? null;

	/**
	 * The reader chooses a lane in View (W139): by its name, an item in it, `y`/`Y` or the Lines menu; null is none. One lane is
	 * then the lane in every sense: its band and boundary lines are drawn over the signal, the step keys go along it, and a
	 * selection in another lane is let go (its end line with it), so nothing of a lane not chosen stays on screen. The cursor
	 * stays where it is: it is the instant the slice and the formants are read at.
	 */
	chooseViewLane = (item: number | null) => {
		if (this.editMode) return;
		this.setViewLane(item);
		if (item !== null) {
			const name = this.labelTiers.find((t) => t.item === item)?.name ?? this.pointTiers.find((t) => t.item === item)?.name;
			if (name) this.activeTier = name;
		}
		// what is in the lane chosen stays; what is in another goes: a selected interval with its end line and run, a landmark. An end
		// line with no selected interval is no lane's (a region dragged over the signal) and stays with its region.
		if (this.selectedRef && !(item !== null && this.selectedRef.item === item)) {
			this.clearRun();
			this.selectedRef = null;
			this.intervalEnd = null;
		}
		if (this.selectedPoint && this.selectedPoint.item !== item) {
			this.selectedPoint = null;
			this.editingPoint = false;
		}
	};

	/**
	 * The lane the step keys go along. In View with a lane chosen it is the chosen lane, so the two never differ (W139): going
	 * to a lane (a step, a match, a click) moves the choice there. With none chosen it chooses nothing: "none" stays until the
	 * reader chooses. In Edit the lane being edited is chosen by the reader alone, as before.
	 */
	setActiveTier = (name: string | null, item?: number) => {
		this.activeTier = name;
		if (this.editMode || name === null || this.chosenLane === null) return;
		// a step key along the lane the keys go along never moves the choice: that is the chosen lane, or, for a chosen lane with no
		// name, the lane the keys fall back to; and a name alone could be the chosen lane's namesake
		if (item === undefined && name === this.steppingTier) return;
		// by its number where the caller knows it: an interval lane and a landmark lane may share a name
		const lane = item ?? this.laneItemOf(name);
		if (lane !== null && lane !== this.chosenLane) this.chooseViewLane(lane);
	};

	/**
	 * Going to an item of a lane, as a click on it would (a match of Find, a disagreement, a label opened, an item made): in View the
	 * lane is chosen, so a selection is never left in a lane that is not chosen (W139); in Edit only the step keys follow.
	 */
	private lookAt = (name: string, item: number) => {
		if (this.editMode) this.setActiveTier(name, item);
		else this.chooseViewLane(item);
	};

	/** The lanes that can be chosen, in the order they are drawn (`y` goes along the same), for the Lines menu (W139). */
	viewLanes = $derived.by(() => [...this.labelTiers, ...this.pointTiers].map((t) => ({ item: t.item, name: t.name })));

	/** A click on a lane's name in View mode: choose it, or, if it is the chosen one, none. */
	toggleViewLane = (item: number) => {
		if (this.editMode) return;
		this.chooseViewLane(this.chosenLane === item ? null : item);
	};

	/** The `y` key: the next lane, in the order they are drawn, and the first again after the last (`Y` is for none). In Edit it is the lane being edited, and there is always one. */
	nextLane = () => {
		const items = [...this.labelTiers.map((t) => t.item), ...this.pointTiers.map((t) => t.item)];
		if (items.length === 0) return;
		const at = this.chosenLane === null ? -1 : items.indexOf(this.chosenLane);
		const next = items[(at + 1) % items.length];
		if (this.editMode) this.chooseEditLane(next);
		else this.chooseViewLane(next);
	};

	/** The `Y` key: no lane. Not in Edit, where an edit needs a lane. */
	noLane = () => {
		if (this.editMode) {
			this.saveNote = { text: 'Pick a lane to edit, or switch to View.', failed: false };
			return;
		}
		this.chooseViewLane(null);
	};

	/**
	 * Where the pointer is while it is over a signal track (the waveform, the spectrogram, F0, energy): its distance from the
	 * track's left edge, and its place in the window; null anywhere else (design 19, §3.2). The TIME under it is worked out
	 * from the timeline as it is now (`signalSample`), not when the pointer last moved: a zoom or a pan under a still pointer
	 * puts another time under it. Mouse and pen only: a finger has no hover.
	 */
	signalPointer = $state<{ x: number; clientX: number; clientY: number; track?: SignalTrack | null; y?: number; height?: number } | null>(null);
	/** The same, as the one number the tip depends on, so that moving the pointer a pixel inside one sample does not redo the lookup. */
	private signalX = $derived(this.signalPointer?.x ?? null);
	signalSample = $derived(this.signalX === null ? null : xToSample(this.timeline, this.signalX));

	onSignalMove = (event: PointerEvent) => {
		const track = event.pointerType === 'touch' ? null : (event.target as Element | null)?.closest?.('[data-signal]');
		if (!track) {
			if (this.signalPointer) this.signalPointer = null;
			return;
		}
		const rect = track.getBoundingClientRect();
		const x = event.clientX - rect.left;
		if (x < 0 || x > rect.width) {
			if (this.signalPointer) this.signalPointer = null;
			return;
		}
		const kind = signalTrackFrom(track.getAttribute('data-signal'));
		this.signalPointer = { x, clientX: event.clientX, clientY: event.clientY, track: kind, y: event.clientY - rect.top, height: rect.height };
	};

	/**
	 * The spectrogram the lane drew last, with the recording it is of (SpectrogramLane reports it, W137): the tip reads the
	 * cell under the pointer from it. A reply for another recording is never read.
	 */
	gram = $state.raw<{ item: string; cells: GramCells } | null>(null);
	onGram = (item: string | null, cells: GramCells | null) => {
		this.gram = item !== null && cells ? { item, cells } : null;
	};

	/**
	 * What the track under the pointer has at its time (trace/readout.ts, W137): F0 or energy over their lanes, the frequency
	 * and level over the spectrogram, the amplitude over the waveform; null off the data or away from the signal.
	 */
	signalReading = $derived.by((): string | null => {
		const p = this.signalPointer;
		const sample = this.signalSample;
		if (!p || sample === null) return null;
		switch (p.track) {
			case 'f0':
				return f0Text(this.f0Layer, sample);
			case 'energy':
				return energyText(this.energyLayer, sample);
			case 'spectrogram': {
				const g = this.gram;
				// the cell by the pointer's exact place, not the rounded sample: zoomed in, a rounded sample can be in the next cell
				// while the pointer is still inside this one (the time shown stays the rounded sample)
				const exact = this.timeline.viewStartSample + p.x * this.timeline.samplesPerPixel;
				return g && g.item === this.selected ? gramText(g.cells, exact, p.y ?? -1, p.height ?? 0) : null;
			}
			case 'waveform':
				return amplitudeText(this.decoded?.samples ?? null, this.timeline, p.x);
			default:
				return null;
		}
	});

	onSignalLeave = () => {
		this.signalPointer = null;
	};

	/** The chosen landmark lane's landmarks in samples and in order, for the lookup under the pointer. */
	private chosenLandmarks = $derived.by(() => {
		const rate = this.timeline.sampleRate;
		const lane = this.pointTiers.find((t) => t.item === this.chosenLane);
		if (!lane || !rate) return [];
		return lane.points.map((p) => ({ sample: Math.round(p.t_s * rate), label: p.text })).sort((a, b) => a.sample - b.sample);
	});

	/** The chosen lane's intervals in time order: the lane being edited draws its unlabelled ones after the labelled, out of order. */
	private chosenIntervals = $derived.by(() => {
		const tier = this.labelTiers.find((t) => t.item === this.chosenLane);
		return tier ? [...this.shownIntervals(tier)].sort((a, b) => a.start_sample - b.start_sample) : null;
	});

	private lastTip: TipItem | null = null;
	/**
	 * What the chosen lane has at the time under the pointer (tiers/pointertip.ts); null with no lane chosen or nothing there.
	 * The same object again while the item is the same, so that what draws it does not redo its work as the pointer moves.
	 */
	tipItem = $derived.by((): TipItem | null => {
		const sample = this.signalSample;
		let found: TipItem | null = null;
		if (sample !== null && this.chosenLane !== null) {
			const intervals = this.chosenIntervals;
			found = intervals ? intervalAt(intervals, sample) : landmarkAt(this.chosenLandmarks, sample, NEAR_PX * this.timeline.samplesPerPixel);
		}
		const last = this.lastTip;
		if (found && last && found.kind === last.kind && JSON.stringify(found) === JSON.stringify(last)) return last;
		this.lastTip = found;
		return found;
	});

	/** Where the chosen lane's boundaries are, in samples and in order: the lines drawn over the signal tracks (tiers/focuslines.ts). */
	chosenSamples = $derived.by((): number[] => {
		const item = this.chosenLane;
		if (item === null) return [];
		const tier = this.labelTiers.find((t) => t.item === item);
		if (tier) {
			// the edges of what the lane DRAWS (the labelled intervals, and the unlabelled ones too in the lane being edited), once
			// each, and not the edges of the recording
			const total = this.timeline.totalSamples;
			// eslint-disable-next-line svelte/prefer-svelte-reactivity
			const at = new Set<number>();
			for (const iv of this.shownIntervals(tier)) for (const s of [iv.start_sample, iv.end_sample]) if (s > 0 && s < total) at.add(s);
			return [...at].sort((a, b) => a - b);
		}
		const rate = this.timeline.sampleRate;
		const lane = this.pointTiers.find((t) => t.item === item);
		return lane ? lane.points.map((p) => Math.round(p.t_s * rate)).sort((a, b) => a - b) : [];
	});

	chooseEditLane = (item: number) => {
		if (this.saving || this.editingId !== null || this.editingPoint) return;
		this.editLaneRaw = item;
	};

	commitLabel = (id: string, text: string) => {
		const meta = this.labelMeta[id];
		this.editingId = null;
		this.justAdded = null;
		if (!meta || this.saving) return;
		// the name of an interval just cut is part of cutting it
		this.edits = meta.ref.index < 0 ? nameInserted(this.edits, meta.ref, text) : setLabel(this.edits, meta.ref, meta.original, text);
	};

	/** Escape on a name: an interval just cut is not cut after all, as for a landmark just added; any other, only closes. */
	cancelIntervalName = () => {
		const id = this.editingId;
		this.editingId = null;
		const meta = id ? this.labelMeta[id] : undefined;
		const fresh = meta !== undefined && this.isJustAdded('interval', meta.ref);
		const before = this.justAdded?.before && this.edits.undone.length === this.justAdded.before.undone.length + 1 ? this.justAdded.before : undefined; // a drag made two cuts: all of them are undone, if nothing else has changed since
		this.justAdded = null;
		if (meta && fresh && !this.saving) {
			this.edits = before ?? cancelInserted(this.edits, meta.ref);
			this.selectedRef = null;
			this.intervalEnd = null;
		}
	};

	/** The name was left as it was (nothing typed, or clicked away from): the interval stays, unlabeled if it was. */
	keepIntervalName = () => {
		this.editingId = null;
		this.justAdded = null;
	};

	/** The name could not be typed because the interval is out of view: one just cut stays, unlabeled, and the reader is told. */
	intervalNameUnshown = () => {
		const id = this.editingId;
		this.editingId = null;
		const meta = id ? this.labelMeta[id] : undefined;
		if (meta && this.isJustAdded('interval', meta.ref)) {
			this.saveNote = { text: 'The interval is cut but out of view. Scroll to it, click it and press F2 to name it.', failed: false };
		}
		this.justAdded = null;
	};

	dragBoundary = (item: number, bd: Boundary | null, sample: number, alone = false) => {
		const links = alone || !bd ? [] : this.linksFor(item, bd.bound);
		if (!bd) {
			this.dragging = null;
			this.restoreCursor();
		} else {
			this.dragging = { item, bound: bd.bound, sample, links };
			this.holdCursor();
			this.followBoundary(item, bd.bound, sample, true);
		}
	};

	holdCursor = () => {
		this.beforeHold ??= { cursor: this.cursorSample, mark: this.intervalEnd };
	};

	restoreCursor = () => {
		const b = this.beforeHold;
		this.beforeHold = null;
		if (!b) return;
		this.intervalEnd = b.mark;
		if (b.cursor !== null) this.seek(b.cursor);
	};

	/** The cursor to `sample`, where boundary `bound` of lane `item` is; the mark too if it is an edge of the selected interval. */
	followBoundary = (item: number, bound: number, sample: number, live: boolean) => {
		const ref = this.selectedRef;
		let mark: EndMark | null = null;
		if (ref && ref.item === item) {
			const iv = this.shownIntervals(this.labelTiers.find((t) => t.item === item)).find((x) => x.id === ref.id);
			if (iv && bound === iv.startBound) mark = { start: sample, end: iv.end_sample };
			else if (iv && bound === iv.endBound) mark = { start: iv.start_sample, end: sample, edge: 'end' };
		}
		this.intervalEnd = mark;
		this.seek(sample, live);
	};

	/** The lane's boundaries, with those that go with a drag in another lane at the dragged place. */
	shownBoundaries = (tier: { item: number; boundaries: Boundary[]; intervals?: { id: string; startBound: number | null; endBound: number | null }[]; empties?: { id: string; startBound: number | null; endBound: number | null }[] }): Boundary[] => {
		if (this.editLane === tier.item) {
			// Only the two boundaries of the selected interval are tab stops: hundreds of them would make the
			// Tab key useless, and the interval the reader is at is where they want to be (select one by keys).
			const sel = this.selectedRef?.item === tier.item ? [...(tier.intervals ?? []), ...(tier.empties ?? [])].find((x) => x.id === this.selectedRef!.id) : undefined;
			return tier.boundaries.map((b) => (sel && (b.bound === sel.startBound || b.bound === sel.endBound) ? { ...b, reachable: true } : b));
		}
		// A lane that is not being edited has no handles, but shows what changed in it, and what goes with a drag.
		const d = this.dragging;
		const l = d && d.item !== tier.item ? d.links.find((x) => x.item === tier.item) : undefined;
		return tier.boundaries.flatMap((b) => {
			if (d && l && b.bound === l.bound) return [{ ...b, sample: d.sample, linked: true, passive: true }];
			return b.moved ? [{ ...b, passive: true }] : [];
		});
	};

	/** The moves that put boundary `bound` of lane `item` (and, unless `alone`, the boundaries that go with it) at `sample`. */
	private boundaryMoves = (item: number, bound: number, sample: number, alone: boolean) => {
		const set = this.tierSets[this.tierSetIndex];
		if (!set || !this.timeline.sampleRate) return [];
		const rate = this.timeline.sampleRate;
		const group = [{ item, bound }, ...(alone ? [] : this.linksFor(item, bound))];
		return group.flatMap((g) => {
			// a boundary made by cutting an interval has no place in the file: where it is now is all it has
			const original = g.bound < 0 ? 0 : set.tiers.find((t) => t.item === g.item)?.intervals[g.bound - 1]?.t1_s;
			if (original === undefined) return [];
			// Back on the file's own sample is no move, and takes the file's own time (not a rounding of it).
			const t = g.bound > 0 && sample === Math.round(original * rate) ? original : sample / rate;
			return [{ ref: { source: set.source, item: g.item, index: g.bound }, original, t }];
		});
	};

	/**
	 * A boundary put at `sample` in a tier of the level on screen, and with it the boundaries of other lanes
	 * that are at the same instant (tiers/links.ts): all to the one time, as one step to undo.
	 */
	moveTierBoundary = (item: number, bound: number, sample: number, alone = false, follow = true) => {
		const set = this.tierSets[this.tierSetIndex];
		if (!set || this.saving || !this.timeline.sampleRate) return;
		const moves = this.boundaryMoves(item, bound, sample, alone);
		if (moves.length === 0) return;
		this.edits = moveBoundaries(this.edits, moves);
		this.beforeHold = null; // the move is made: the cursor stays where it went
		if (follow) this.followBoundary(item, bound, sample, false);
	};

	// Landmarks. One is selected by clicking its tick; in the lane being edited it then has a handle, and F2 types over
	// its label. How far it may go is its neighbours' and the containment rules' (tiers/landmarks.ts).
	selectLandmark = (tier: { item: number; points: { index: number; t_s: number }[] }, sample: number) => {
		const rate = this.timeline.sampleRate;
		const p = tier.points.find((x) => Math.round(x.t_s * rate) === sample);
		this.selectedPoint = p ? { item: tier.item, index: p.index } : null;
		this.selectedRef = null;
		this.editingPoint = false;
		// in View the lane clicked in is the lane looked at, as in Edit it is the lane edited: its band shows over the signal (W138)
		if (this.editMode) this.chooseEditLane(tier.item);
		else this.chooseViewLane(tier.item);
	};

	/** Landmark `at` (its place in the lane) of a tier, where it is, what it says and how far it may go. */
	private landmarkAt = (tier: { name: string; points: { index: number; t_s: number; text: string }[] }, at: number) => {
		const p = tier.points[at];
		const set = this.tierSets[this.tierSetIndex];
		if (!p || !set || !this.timeline.sampleRate) return null;
		const rate = this.timeline.sampleRate;
		const room = landmarkRoom({
			rules: this.linkRules,
			lanes: this.containLanes,
			lane: tier.name,
			index: at,
			sampleRate: rate,
			endSample: Math.round(set.xmax_s * rate)
		});
		return { sample: Math.round(p.t_s * rate), text: p.text, ...room };
	};

	landmarkSelection = (tier: { item: number; name: string; points: { index: number; t_s: number; text: string }[] }) => {
		const sel = this.selectedPoint;
		const at = sel && sel.item === tier.item ? tier.points.findIndex((x) => x.index === sel.index) : -1;
		return at >= 0 ? this.landmarkAt(tier, at) : null;
	};

	/** Every landmark of a tier with its handle's room, for the Select tool (not only the selected one). */
	landmarkHandles = (tier: { name: string; points: { index: number; t_s: number; text: string }[] }) =>
		tier.points.flatMap((p, at) => {
			const h = this.landmarkAt(tier, at);
			return h ? [{ index: p.index, ...h }] : [];
		});

	moveLandmark = (item: number, index: number, sample: number, follow = true) => {
		const set = this.tierSets[this.tierSetIndex];
		// a landmark that was added has no place in the file: its own is where it is now
		const original = index < 0 ? 0 : set?.point_tiers.find((t) => t.item === item)?.points[index - 1]?.t_s;
		if (!set || original === undefined || this.saving || !this.timeline.sampleRate) return;
		const rate = this.timeline.sampleRate;
		const t = index > 0 && sample === Math.round(original * rate) ? original : sample / rate;
		this.edits = movePoint(this.edits, { source: set.source, item, index }, original, t);
		this.beforeHold = null;
		if (follow) this.seek(sample);
	};

	commitLandmarkLabel = (item: number, index: number, text: string) => {
		const set = this.tierSets[this.tierSetIndex];
		const original = index < 0 ? '' : set?.point_tiers.find((t) => t.item === item)?.points[index - 1]?.text;
		this.editingPoint = false;
		this.justAdded = null;
		if (!set || original === undefined || this.saving) return;
		const ref = { source: set.source, item, index };
		this.edits = index < 0 ? nameInserted(this.edits, ref, text) : setLabel(this.edits, ref, original, text);
	};

	/** The name could not be typed because the landmark is out of view: one just added stays, as "?", and the reader is told. */
	landmarkLabelUnshown = () => {
		this.editingPoint = false;
		if (this.selectedPoint && this.isJustAdded('point', this.selectedPoint)) {
			this.saveNote = { text: 'The landmark is added as "?", out of view. Scroll to it, click it and press F2 to name it.', failed: false };
		}
		this.justAdded = null;
	};

	/** The name was left as it was: the landmark stays. */
	keepLandmarkLabel = () => {
		this.editingPoint = false;
		this.justAdded = null;
	};

	/** Escape on a name: a landmark just added is not added after all; any other only closes the field. */
	cancelLandmarkLabel = () => {
		this.editingPoint = false;
		const sel = this.selectedPoint;
		const set = this.tierSets[this.tierSetIndex];
		const fresh = sel !== null && this.isJustAdded('point', sel);
		this.justAdded = null;
		if (sel && set && fresh && !this.saving) {
			this.edits = cancelInserted(this.edits, { source: set.source, item: sel.item, index: sel.index });
			this.selectedPoint = null;
		}
	};

	/**
	 * The popup's Enter or OK: the label of what was just inserted, as ONE step with the insertion. It works from what the popup was opened
	 * for, not from the page's state now. (A place, or the other edge, is for the Properties dialog: `popupMore`.)
	 */
	commitPopup = (text: string, t: PopupTarget, left?: string) => {
		if (t.pair) return this.commitPair(text, t, left);
		const before = this.edits;
		if (t.kind === 'interval') {
			this.commitLabel(t.id, text);
			this.labelLeftSide(t, left);
		} else this.commitLandmarkLabel(t.item, t.index, text);
		this.edits = joinSteps(before, this.edits, t.fresh);
	};

	/** The label typed in the popup's left card (design 22), for the interval that ends at the new boundary; undefined leaves it as it is. */
	private labelLeftSide = (t: PopupTarget, text: string | undefined) => {
		if (text === undefined || !t.leftId || this.saving) return;
		const meta = this.labelMeta[t.leftId];
		if (meta) this.edits = setLabel(this.edits, meta.ref, meta.original, text);
	};

	/** The card of the boundary popup that has the focus (null: no popup, or one card). */
	popupSide = $state<'left' | 'right' | null>(null);

	setPopupSide = (side: 'left' | 'right' | null) => {
		this.popupSide = side;
	};

	/**
	 * What the popup's two sides cover, for the lane and the signal (design 22 step 4): the side being named, lit, and the other,
	 * hatched. Read from the lane as it is now, so a boundary moved from the popup takes them with it. Null with no two-card popup.
	 */
	popupSides = $derived.by((): { item: number; lit: [number, number]; dim: [number, number] } | null => {
		const t = this.labelPopup?.target;
		const side = this.popupSide;
		if (!t || !side) return null;
		const lit = this.popupStretch(t, side);
		const dim = this.popupStretch(t, side === 'left' ? 'right' : 'left');
		return lit && dim ? { item: t.item, lit, dim } : null;
	});

	/** What the boundary popup is playing (design 22 step 2, W147), and what it has to say about the sound (null: nothing). */
	popupPlaying = $state<PopupSide | null>(null);
	popupSound = $state<{ text: string; failed: boolean } | null>(null);

	// Web Audio, not the waveform lane's element: a side has to end at the boundary, and the element stops on its timeupdate (W147)
	private clips = createClipPlayer();
	/** A reset of the sound (Reset sound): the popup's player lets go of its context. Returns the way to stop listening. */
	followSoundReset = () =>
		onSoundReset(() => {
			this.stopPopupPlay();
			this.clips.dispose();
		});

	/**
	 * Where each Play of the popup plays, read from the lane as it is now (a boundary moved from the popup plays from where it is): the
	 * left side from its start to the boundary, the right from the boundary to its end, and across from the start of the left to the end
	 * of the right (Q2). Null when that side is not there (no left card).
	 */
	popupStretch = (t: PopupTarget, which: PopupSide): [number, number] | null => {
		const tier = this.labelTiers.find((x) => x.item === t.item);
		if (!tier) return null;
		const all = [...tier.intervals, ...tier.empties];
		const right = all.find((x) => x.id === t.id);
		const left = t.leftId ? all.find((x) => x.id === t.leftId) : undefined;
		if (!right) return null;
		if (which === 'right') return [right.start_sample, right.end_sample];
		if (!left) return null;
		return which === 'left' ? [left.start_sample, left.end_sample] : [left.start_sample, right.end_sample];
	};

	/**
	 * The boundary the popup names both sides of, while it may be moved from the popup (design 22 step 3): where it is, and whether it can
	 * go earlier or later. Its room is a drag's (W58, W79: its neighbours, and a landmark it would strand), in this lane alone: what was
	 * just cut is this lane's, and no boundary of another lane goes with it. Null when there is nothing to move (one card, a landmark).
	 */
	popupBoundary = $derived.by(() => {
		const t = this.labelPopup?.target;
		if (!t || !this.popupMovable(t)) return null;
		const room = this.popupRoom(t);
		return room ? { sample: room.sample, earlier: room.sample > room.lo, later: room.sample < room.hi } : null;
	});

	/**
	 * Where the popup's boundary is and how far it may go. One just cut goes alone (it is this lane's, W78); one that was there goes with
	 * the boundaries of other lanes at the same instant, as a drag of it does (W59), and so within the room they all have.
	 */
	private popupRoom = (t: PopupTarget) => {
		const bd = this.labelTiers.find((x) => x.item === t.item)?.boundaries.find((x) => x.bound === t.bound);
		if (!bd) return null;
		const room = t.pair ? this.roomOfBoundary(t.item)(bd) : bd;
		return { sample: bd.sample, lo: room.lo, hi: room.hi };
	};

	/** Only the boundary of a cut that is still being named moves from the popup: its move is then part of the insert's own step. */
	private popupMovable = (t: PopupTarget) => {
		if (t.pair) {
			const p = this.pairPopup;
			return p !== null && !p.readOnly && this.isOpenPair(t) && !this.saving;
		}
		if (t.kind !== 'interval' || !t.fresh || !t.leftId || t.bound === null || this.saving || this.editingId !== t.id) return false;
		const meta = this.labelMeta[t.id];
		return meta !== undefined && this.isJustAdded('interval', meta.ref);
	};

	/**
	 * ‹ and ›, or Alt+, and Alt+. in the popup: the new boundary `ms` earlier or later (1 ms, or 10 with Shift), stopping where a drag
	 * would, as part of the insertion's one step (Escape drops it all, Undo takes it all back). The lane, the spans and the next play
	 * follow it; what is playing stops, as it is of the old place. At the limit nothing moves and nothing is said (W79).
	 */
	movePopupBoundary = (t: PopupTarget, ms: number) => {
		const rate = this.timeline.sampleRate;
		if (!this.popupMovable(t) || !rate || t.bound === null) return;
		const room = this.popupRoom(t);
		if (!room) return;
		const to = nudgeSample(room.sample, ms, rate, room);
		if (to === room.sample) return;
		const moves = this.boundaryMoves(t.item, t.bound, to, !t.pair);
		if (moves.length === 0) return;
		this.stopPopupPlay();
		// one just cut: into the cut's own step; one that was there: steps that the popup makes one when it closes (endPair)
		this.edits = t.pair ? moveBoundaries(this.edits, moves) : joinSteps(this.edits, moveBoundaries(this.edits, moves), true);
		this.followBoundary(t.item, t.bound, to, false);
	};

	/** A Play of the popup: plays that stretch, or stops it when it is the one playing. Anything else playing stops. */
	playPopup = (t: PopupTarget, which: PopupSide) => {
		if (this.popupPlaying === which) {
			this.stopPopupPlay();
			return;
		}
		const span = this.popupStretch(t, which);
		if (!span) return;
		const d = this.decoded;
		if (!d) {
			// not there yet, or never will be: a decode that failed is not tried again until the recording changes (Copilot on #207)
			this.popupSound = this.decodeError
				? { text: `The recording could not be read for playing (${this.decodeError}).`, failed: true }
				: { text: 'The recording is still loading. Try again in a moment.', failed: false };
			return;
		}
		this.waveform?.stop();
		this.popupSound = null;
		this.popupPlaying = which;
		this.clips.play(d.samples, d.sampleRate, span[0], span[1], {
			onEnd: (error) => {
				if (this.popupPlaying === which) this.popupPlaying = null;
				if (error) this.popupSay(error);
			},
			// a start that did not move is given up: the button is Play again, ready for after a Reset sound
			onWarn: (message) => {
				if (this.popupPlaying === which) this.stopPopupPlay();
				this.popupSay(message);
			}
		});
	};

	/** What went wrong with the popup's sound, said in the popup, with the shell's hint when it may be the sound server (W140). */
	private popupSay = (message: string) => {
		if (!mayBeTheSoundServer(message)) this.popupSound = { text: message, failed: true };
		else void sayWithHint(message, (t) => (this.popupSound = { text: t, failed: true }), () => this.popupSound?.text);
	};

	/** What Reset sound said, in the popup (a good answer is a note, not a failure). */
	popupSoundReset = (text: string, ok: boolean) => {
		this.popupSound = { text, failed: !ok };
	};

	stopPopupPlay = () => {
		this.clips.stop();
		this.popupPlaying = null;
	};

	/** The popup is gone: its sound stops, and what it said about it goes with it. */
	popupClosed = () => {
		this.stopPopupPlay();
		this.popupSound = null;
		this.popupSide = null;
	};

	/** "More…" in the popup: the label typed is kept, and the Properties dialog opens on the item, for its edges, its place and its snaps. */
	popupMore = (text: string, t: PopupTarget) => {
		const before = this.edits;
		if (t.kind === 'interval') this.commitLabel(t.id, text);
		else this.commitLandmarkLabel(t.item, t.index, text);
		this.edits = joinSteps(before, this.edits, t.fresh);
		this.editingId = null;
		this.editingPoint = false;
		this.justAdded = null;
		this.editLaneRaw = t.item;
		if (t.kind === 'interval') {
			this.selectedRef = { item: t.item, id: t.id };
			this.selectedPoint = null;
		} else this.selectedPoint = { item: t.item, index: t.index };
		this.openProperties();
	};

	/** Put the cursor in view, so that what is inserted at it can be seen and named. */
	keepCursorInView = () => {
		if (this.cursorSample === null) return;
		const before: NavState = { timeline: this.timeline, cursorSample: this.cursorSample, selectionStart: this.selectionStart, selectionEnd: this.selectionEnd };
		this.applyNav(moveCursorSamples(before, 0, this.laneWidth), this.cursorSample);
	};

	undoLabel = (redo: boolean) => {
		if (this.saving || !this.editingOr(redo ? 'redo' : 'undo')) return;
		this.runTo = null; // undo hands back an earlier set of edits, whose labels were numbered otherwise
		this.edits = redo ? redoEdit(this.edits) : undoEdit(this.edits);
	};

	/** The annotation files with unsaved edits, saved one after another; the first that cannot be asked about waits. */
	saveEdits = async (nestingAccepted: string | null = null) => {
		// a boundary open in its popup is kept first (its labels as they are, its moves as one step), so the save is of what it did
		if (!this.saving && this.pairPopup && !this.pairPopup.readOnly) this.endPair(true);
		if (this.saving || !this.selected || !this.dirty) return;
		const source = sourcesEdited(this.edits)[0];
		// The schema asks before a file with a place where nested lanes disagree is saved: the file being saved, which
		// is not always the one on show, and each file in its turn (the reader's "save anyway" is for one file).
		if (this.nestingEnforced && source !== nestingAccepted) {
			const n = this.nestingIssuesFor(source).length;
			if (n > 0) {
				this.askNesting = { source, count: n };
				return;
			}
		}
		return this.saveTo(source);
	};

	/** Saves the annotation `source` (its edited tiers, whole) as its next revision. */
	saveTo = async (source: string, andTheRest = true) => {
		const item = this.selected;
		if (!item || this.saving) return;
		const set = this.tierSets.find((x) => x.source === source);
		if (!set || set.read_only) {
			this.saveNote = { text: `Not saved: ${set?.read_only || `${source} is not one of this recording's annotations`}.`, failed: true };
			return;
		}
		this.saving = true;
		this.saveNote = null;
		let saved = false;
		try {
			const res = await saveTiers(item, source, set.revision, tiersToSave(this.edits, source, set.tiers, set.point_tiers, set.sample_rate));
			if (item !== this.selected) return;
			const { sets } = await tiersFor(item);
			if (item !== this.selected) return;
			this.edits = dropSource(this.edits, source);
			this.tierSets = mergeSets(this.tierSets, sets, sourcesEdited(this.edits));
			const at = sets.findIndex((x) => x.source === res.saved);
			this.tierSetIndex = at >= 0 ? at : defaultSetIndex(sets);
			this.saveNote = { text: `Saved ${res.saved} (revision ${res.revision}).`, failed: false };
			saved = true;
			this.app.saved(this);
		} catch (e) {
			if (e instanceof ConflictError) this.askConflict = { source, current: e.current };
			this.saveNote = { text: `Not saved: ${e instanceof Error ? e.message : String(e)}`, failed: true };
		} finally {
			this.saving = false;
		}
		// Edits in another file wait their turn: after `saving` is cleared, which the next save needs.
		// (An autosave leaves it: the next file is the effect's to take, so a failure stops it.)
		if (saved && this.dirty && andTheRest) await this.saveEdits();
	};

	/**
	 * Reads the annotations of a recording. A slower answer for a recording the reader has already left is ignored, whether
	 * it succeeded or failed. A failure is said, with a way to try again: it is not "no annotations", which would offer to
	 * make one for a recording that has them.
	 */
	loadTiers = async (wanted: string, select: string | null = null) => {
		this.tiersError = null;
		try {
			const { sets, skipped } = await tiersFor(wanted);
			if (wanted !== this.selected) return;
			this.tierSets = sets;
			const at = select ? sets.findIndex((x) => x.source === select) : -1;
			this.tierSetIndex = at >= 0 ? at : defaultSetIndex(sets);
			this.tiersLoaded = true;
			this.restoredLevel = null;
			const why = sets.find((x) => x.rules_error)?.rules_error;
			const notes: string[] = [];
			if (why) notes.push(`Schema not loaded, so boundaries move alone: ${why}`);
			if (skipped.length > 0) {
				// never just missing: which TextGrid, and why it could not be made an annotation
				const list = skipped.slice(0, 3).map((x) => `${x.source} (${x.reason})`).join('; ');
				notes.push(`Not shown: ${list}${skipped.length > 3 ? ` and ${skipped.length - 3} more` : ''}.`);
			}
			if (notes.length > 0) this.saveNote = { text: notes.join(' '), failed: true };
		} catch (e) {
			if (wanted !== this.selected) return;
			this.tierSets = [];
			this.tiersLoaded = false;
			this.tiersError = e instanceof Error ? e.message : String(e);
		}
	};

	/** What the Properties dialog of a lane shows of its nesting, and where a change is written. */
	nestingFor = (lane: string | null) => {
		const sch = this.currentSchema;
		if (!sch || lane === null) return null;
		return {
			relations: relationsOf(sch, lane),
			schemaName: sch.name,
			where:
				sch.source === 'user'
					? `Changes go to ${sch.path}; its comments stay.`
					: 'Your first change makes your own copy of this schema. The shipped schema stays as is.',
			intervalLanes: this.allLanes.filter((l) => l.kind === 'interval' && l.name !== lane).map((l) => l.name),
			otherLanes: this.allLanes.filter((l) => l.name !== lane).map((l) => l.name)
		};
	};

	/** What the dialog needs to offer the same change to the schema: the lanes it has, and every lane its file names. */
	schemaLaneFor = (sch: AnnotationSchema | undefined) => {
		if (!sch || sch.source === undefined) return null;
		return { schemaName: sch.name, lanes: sch.lanes.map((l) => l.name), mentioned: sch.mentioned ?? sch.lanes.map((l) => l.name) };
	};

	/** Opens the annotation's schema file in the person's editor; a shipped schema is copied first. */
	openSchemaInEditor = async () => {
		const sch = this.currentSchema;
		if (!sch) return;
		this.laneError = null;
		try {
			const got = await openSchemaFile(sch.id);
			await this.loadSchemas();
			this.saveNote = {
				text: got.copied
					? `Made your copy of ${sch.name} (${got.path}) and opened it. Saved changes appear here within seconds.`
					: `Opened ${got.path}. Saved changes appear here within seconds.`,
				failed: false
			};
		} catch (e) {
			// a shipped schema was copied before the editor was tried: the list is read again, so it shows the copy
			await this.loadSchemas().catch(() => {});
			this.laneError = e instanceof Error ? e.message : String(e);
		}
	};

	/** Rules are read again for the annotations on screen (the schema or a rule file changed), without touching what is in them. */
	refreshRules = async () => {
		const item = this.selected;
		if (!item) return;
		const { sets } = await tiersFor(item);
		if (item !== this.selected) return;
		this.tierSets = this.tierSets.map((s) => {
			const f = sets.find((x) => x.source === s.source);
			return f ? { ...s, rules: f.rules, rules_error: f.rules_error } : s;
		});
	};

	/** Writes changes to a lane's relations into the annotation's schema file, one after another, on the hash each leaves. */
	runSchemaEdits = async (lane: string, edits: SchemaEdit[], saying?: { done: string; copied: string; unwritten: string }): Promise<boolean> => {
		const sch = this.currentSchema;
		if (!sch || edits.length === 0) return true;
		this.laneError = null;
		this.laneBusy = true; // the dialog and the schema poll wait for it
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
			await this.loadSchemas();
			await this.refreshRules();
			this.saveNote = {
				text: copied
					? `Made your copy of ${sch.name} (${where}) and wrote ${saying?.copied ?? `the nesting of ${lane}`} to it. The shipped schema stays as is.`
					: `Wrote ${saying?.done ?? `the nesting of ${lane}`} to ${where}.`,
				failed: false
			};
			return true;
		} catch (e) {
			await this.loadSchemas().catch(() => {});
			this.laneError = e instanceof Error ? e.message : String(e);
			// what was written before the failure is in the file, and is said
			const before = written.length > 0 ? `Wrote ${written.join(' and ')} to ${where}, but not the rest: ` : (saying?.unwritten ?? 'Not changed: ');
			this.saveNote = { text: `${before}${this.laneError}`, failed: true };
			return false;
		} finally {
			this.laneBusy = false;
		}
	};

	/** What the lane dialog asked for, once it is asked and confirmed where that is needed. */
	submitLane = async (r: LaneSubmit) => {
		const d = this.laneDialog;
		if (!d) return;
		let done: boolean;
		if (d.mode === 'add') {
			done = await this.runLaneOp({ op: 'add', name: r.name, kind: r.kind, ...(r.before ? { before: r.before } : {}), ...(r.role ? { role: r.role } : {}), ...(r.modifies ? { modifies: r.modifies } : {}) });
			// asked first: only with the box ticked does the schema get the lane too, before the schema's own lane that this one goes before
			if (done && r.inSchema) {
				const at = this.currentSchema?.lanes.some((l) => l.name === r.before) ? r.before : '';
				// the lane is in the annotation whatever the schema says, so the dialog closes either way (a retry would add it twice);
				// the status line says whether the schema took it
				await this.runSchemaEdits(r.name, [{ op: 'add_lane', lane: r.name, kind: r.kind, ...(at ? { before: at } : {}) }], { done: `the lane ${r.name}`, copied: `the lane ${r.name}`, unwritten: `Added ${r.name} to the annotation; the schema is unchanged: ` });
			}
		} else {
			const own = d.name ?? '';
			const renamed = r.name !== own;
			done = renamed ? await this.runLaneOp({ op: 'rename', name: own, new_name: r.name }) : true;
			// the lane has its new name now, whatever happens next: a retry is of the relations, not of the rename
			if (done && renamed) this.laneDialog = { mode: 'properties', name: r.name };
			// asked first: the schema's file follows the rename only with the box ticked, and then carries the lane's relations along
			let followed = false;
			if (done && renamed && r.inSchema) {
				done = await this.runSchemaEdits(r.name, [{ op: 'rename_lane', lane: own, new_name: r.name }], { done: `${r.name} in place of ${own}`, copied: `${r.name} in place of ${own}`, unwritten: `Renamed ${own} to ${r.name} in the annotation; the schema is unchanged: ` });
				followed = done;
				// the annotation has its new name, so the dialog does not stay on a rename it cannot repeat: the status line says what is where
				if (!done) this.laneDialog = null;
			}
			if (done && r.relations) {
				// a lane with a new name has no entries under it in the schema unless the rename was followed into it: everything it
				// is given is written for the new name
				const before = renamed && !followed ? noRelations() : relationsOf(this.currentSchema, r.name);
				done = await this.runSchemaEdits(r.name, relationEdits(r.name, before, r.relations));
			}
		}
		if (done) this.laneDialog = null;
	};

	openLaneMenu = (name: string, x: number, y: number) => {
		this.laneMenu = { name, x, y };
	};

	chooseLaneCommand = (command: 'add' | 'properties' | 'up' | 'down' | 'delete') => {
		const m = this.laneMenu;
		this.laneMenu = null;
		if (!m) return;
		this.laneError = null;
		const lane = this.allLanes.find((l) => l.name === m.name);
		const set = this.tierSets[this.tierSetIndex];
		if (!lane || !set) return;
		if (command === 'add') this.laneDialog = { mode: 'add', name: null };
		else if (command === 'properties') this.laneDialog = { mode: 'properties', name: m.name };
		else if (command === 'up' || command === 'down') {
			const to = moveTarget(this.allLanes.map((l) => l.name), m.name, command === 'up' ? -1 : 1);
			if (to !== null) void this.runLaneOp({ op: 'move', name: m.name, to });
		} else {
			const tier = lane.kind === 'interval' ? set.tiers.find((t) => t.name === m.name) : undefined;
			const point = lane.kind === 'point' ? set.point_tiers.find((t) => t.name === m.name) : undefined;
			this.askLaneDelete = {
				name: m.name,
				kind: lane.kind,
				items: tier ? tier.intervals.length : (point?.points.length ?? 0),
				labelled: tier ? tier.intervals.filter((iv) => iv.text.trim() !== '').length : 0
			};
		}
	};

	/** Changes the lanes of the annotation on screen (saved at once as its next revision), and shows it as it now is. */
	runLaneOp = async (change: LaneOp): Promise<boolean> => {
		const item = this.selected;
		const set = this.tierSets[this.tierSetIndex];
		if (!item || !set || this.laneBusy || this.saving || this.laneBlocked) return false;
		// busy for the page as a whole until the new lanes are read back: an edit made against the old numbering would be
		// kept by mergeSets against the old lanes, and its save would name the wrong ones
		this.laneBusy = true;
		this.saving = true;
		this.laneError = null;
		try {
			await changeLanes(item, set.source, set.revision, change);
			if (item !== this.selected) return true;
			const { sets } = await tiersFor(item);
			if (item !== this.selected) return true;
			this.tierSets = mergeSets(this.tierSets, sets, sourcesEdited(this.edits));
			const at = sets.findIndex((x) => x.source === set.source);
			if (at >= 0) this.tierSetIndex = at;
			this.selectedRef = null;
			this.selectedPoint = null;
			this.intervalEnd = null;
			this.editingId = null;
			this.editingPoint = false;
			this.justAdded = null;
			// the lane just made, renamed or moved is the one being edited, by its place now; after a delete, none is chosen
			const name = change.op === 'rename' ? change.new_name : change.op === 'delete' ? null : change.name;
			const now = this.tierSets[this.tierSetIndex];
			this.editLaneRaw = name && now ? ([...now.tiers, ...(now.point_tiers ?? [])].find((t) => t.name === name)?.item ?? null) : null;
			this.saveNote = {
				text:
					change.op === 'add' ? `Added the lane ${change.name}.` : change.op === 'move' ? `Moved the lane ${change.name}.` : change.op === 'rename' ? `Renamed ${change.name} to ${change.new_name}.` : `Deleted the lane ${change.name}. The earlier version stays in history.`,
				failed: false
			};
			return true;
		} catch (e) {
			if (e instanceof ConflictError) this.askConflict = { source: set.source, current: e.current };
			this.laneError = e instanceof Error ? e.message : String(e);
			this.saveNote = { text: `Not changed: ${this.laneError}`, failed: true };
			return false;
		} finally {
			this.laneBusy = false;
			this.saving = false;
		}
	};

	/** Makes the annotation of the recording from the schema the reader chose, and opens it for editing. */
	makeAnnotation = async (req: NewAnnotationRequest) => {
		const item = this.selected;
		if (!item || this.creating) return;
		// The form can be open when a save starts (Ctrl+S, autosave); making an annotation switches the view to the new one, and the save
		// puts it back on its own when it is over. So it waits: the reader says Create again.
		if (this.saving) {
			this.createError = 'Saving your edits. Create it again in a moment.';
			return;
		}
		this.creating = true;
		this.createError = null;
		try {
			const made = await createAnnotation(item, req);
			if (item !== this.selected) return;
			this.newOpen = false; // it exists now, whatever happens next: the form is not for it again
			try {
				const { sets } = await tiersFor(item);
				if (item !== this.selected) return;
				this.tierSets = mergeSets(this.tierSets, sets, sourcesEdited(this.edits));
				const at = sets.findIndex((x) => x.source === made.source);
				this.tierSetIndex = at >= 0 ? at : defaultSetIndex(sets);
				this.tiersLoaded = true;
				this.saveNote = { text: `Made ${made.source}. Each interval lane has one empty interval: click Edit to cut and label it.`, failed: false };
			} catch (e) {
				// made, but not read back: say so, and offer to read again (the form would only meet "that name exists")
				this.tiersLoaded = false;
				this.tiersError = `Made ${made.source}, but its lanes are unreadable: ${e instanceof Error ? e.message : String(e)}`;
			}
		} catch (e) {
			this.createError = e instanceof Error ? e.message : String(e);
		} finally {
			this.creating = false;
		}
	};

	/** The reader chose to reload an annotation that changed under them: its edits are dropped, its new content read. */
	reloadAnnotation = async (source: string) => {
		const item = this.selected;
		if (!item || this.saving) return;
		try {
			const { sets } = await tiersFor(item);
			if (item !== this.selected) return;
			this.edits = dropSource(this.edits, source);
			this.tierSets = mergeSets(this.tierSets, sets, sourcesEdited(this.edits));
			const at = sets.findIndex((x) => x.source === source);
			this.tierSetIndex = at >= 0 ? at : defaultSetIndex(sets);
			this.saveNote = { text: `Reloaded ${source}; your edits to it are dropped.`, failed: false };
		} catch (e) {
			this.saveNote = { text: `Not reloaded: ${e instanceof Error ? e.message : String(e)}`, failed: true };
		}
	};

	/** Choosing another recording with edits unsaved asks first. */
	chooseRecording = (next: string) => {
		if (next === this.selected) return;
		if (this.dirty) {
			this.askDiscard = next;
			return;
		}
		this.selected = next;
	};

	/**
	 * Keyboard navigation, the Motif xkl bindings. The decisions all live in
	 * keys.ts; this only supplies the current state, applies what comes back,
	 * and performs the few actions a pure function cannot - a dialog, and the
	 * audio element.
	 */
	onKeydown = (event: KeyboardEvent) => {
		// A question is open (a native modal dialog): the page's own shortcuts wait for the answer. Otherwise Ctrl+Z, Ctrl+S,
		// Ctrl+J, Insert or Delete would change the annotations behind a question that is about how they were.
		if (document.querySelector('dialog[open]')) return;
		// A lane's menu is open: the keys are the menu's (Escape, the arrows, Enter), not the annotation's behind it.
		if (this.laneMenu || this.tracksMenuOpen || this.toolbarPopupOpen) return;
		// Never steal a keystroke aimed at a control. Without this, choosing a
		// file with the keyboard would zoom the waveform instead.
		if ((event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey && event.key.toLowerCase() === 'f' && (this.labelTiers.length || this.pointTiers.length)) {
			event.preventDefault();
			this.openSearch();
			return;
		}
		const el = event.target as HTMLElement | null;
		// the label popup's own keys are its own (a press on its Play buttons leaves the focus on one): Ctrl+S or Ctrl+Z there would save or
		// undo under the step it is making
		if (el?.closest?.('.label-popup')) return;
		if (el && (el.tagName === 'INPUT' || el.tagName === 'SELECT' || el.tagName === 'TEXTAREA' || el.isContentEditable)) {
			return;
		}
		if (event.ctrlKey || event.metaKey) {
			const k = event.key.toLowerCase();
			if (k === 's' && !event.altKey) {
				event.preventDefault();
				void this.saveEdits();
			} else if (k === 'z' && !event.altKey) {
				event.preventDefault();
				this.undoLabel(event.shiftKey);
			} else if (k === 'y' && !event.altKey && !event.shiftKey) {
				event.preventDefault();
				this.undoLabel(true);
			} else if (k === 'j' && !event.altKey && !event.shiftKey && this.editMode) {
				event.preventDefault();
				this.mergeSelected();
			} else if (k === 'c' && !event.altKey && !event.shiftKey && (this.selectedRef || this.selectedPoint) && !window.getSelection()?.toString()) {
				// text selected on the page is the browser's to copy; otherwise a selected label or landmark is ours
				event.preventDefault();
				this.copySelected();
			} else if (k === 'x' && !event.altKey && !event.shiftKey && this.canChangeNow() && (this.selectedRef || this.selectedPoint) && !window.getSelection()?.toString()) {
				event.preventDefault();
				this.cutSelected();
			} else if ((k === 'arrowleft' || k === 'arrowright') && !event.altKey && this.selectedRun && !el?.closest('[role=slider], [role=menuitem], [role=radio], [role=tab], [role=option]')) {
				event.preventDefault();
				this.nudgeRun((event.shiftKey ? 10 : 1) * (k === 'arrowleft' ? -1 : 1));
			} else if (k === 'v' && !event.altKey && !event.shiftKey && this.editMode) {
				event.preventDefault();
				this.pasteHere();
			}
			return;
		}
		// the tools (design 18): Alt+S, I, D. By `code`: with Alt held, `key` is a different character on some keyboards.
		if (event.altKey && !event.shiftKey && this.editMode && this.selected) {
			const id = ({ KeyS: 'select', KeyI: 'insert', KeyD: 'delete' } as Record<string, ToolId>)[event.code];
			if (id) {
				event.preventDefault();
				this.selectTool(id);
				return;
			}
		}
		if (event.altKey) return;
		if (event.key === 'Escape' && this.selectedRun) {
			event.preventDefault();
			this.clearRun();
			return;
		}
		// Shift and an arrow, with Select in the lane being edited: the run one label longer or shorter (design 18, T5)
		if (event.shiftKey && !event.ctrlKey && !event.metaKey && (event.key === 'ArrowLeft' || event.key === 'ArrowRight') && this.selectEdits && this.selected && !el?.closest('[role=slider], [role=menuitem], [role=radio], [role=tab], [role=option]')) {
			if (this.stepRun(event.key === 'ArrowLeft' ? -1 : 1)) {
				event.preventDefault();
				return;
			}
		}
		if (event.key === 'Escape' && this.editMode && this.currentTool !== DEFAULT_TOOL) {
			// back to Select, as the design says every tool but Select does
			event.preventDefault();
			this.setTool(DEFAULT_TOOL);
			return;
		}
		if (event.key === 'F8' && this.selected && this.nestingPairs > 0) {
			event.preventDefault();
			if (!this.nestingOpen) this.nestingOpen = true;
			this.stepNesting(event.shiftKey ? -1 : 1);
			return;
		}
		if (event.key === 'z' && !event.shiftKey && this.selected) {
			event.preventDefault();
			this.zoomToSelected();
			return;
		}
		if (event.key === 'a' && !event.shiftKey && this.selected) {
			event.preventDefault();
			this.annotateRegion();
			return;
		}
		// Enter is the click of the keyboard (design 18 E4): in the Insert tool it inserts at the cursor, in Select it opens the properties of what is selected. Not on a control, whose Enter is its own.
		if (event.key === 'Enter' && !event.shiftKey && this.selected && (this.insertClicks || (this.selectEdits && (this.selectedRef || this.selectedPoint))) && !event.repeat && !el?.closest('button, a, summary, [role=slider], [role=menuitem], [role=radio], [role=tab], [role=option]')) {
			event.preventDefault();
			if (this.selectEdits) this.openProperties();
			else this.insertHere();
			return;
		}
		if (event.key === 'Insert' && this.selected && this.editMode) {
			event.preventDefault();
			this.insertHere();
			return;
		}
		if (event.key === 'Delete' && this.selected && this.editMode) {
			event.preventDefault();
			this.deleteSelected();
			return;
		}
		if (event.key === 'F2' && this.selected) {
			event.preventDefault();
			this.editSelected();
			return;
		}

		if (event.key === 'Escape' && this.helpOpen) {
			this.helpOpen = false;
			event.preventDefault();
			return;
		}
		if (!this.selected) return;

		const before: NavState = {
			timeline: this.timeline,
			cursorSample: this.cursorSample ?? 0,
			selectionStart: this.selectionStart,
			selectionEnd: this.selectionEnd
		};
		const result = handleKey(before, event.key, this.laneWidth);
		if (!result) return; // not ours; leave the browser its shortcuts
		event.preventDefault();
		this.applyNav(result.state, before.cursorSample);
		if ('wWeE^'.includes(event.key)) this.regionTag = this.selectedKey(); // setting the region again at the same place is still setting it

		// A key for a track that is hidden says so rather than doing nothing (design 15, §4.3).
		const hidden = keyNote(result.request?.kind, this.shown);
		if (hidden) {
			this.sayKey(hidden);
			return;
		}
		this.sayKey(null);
		switch (result.request?.kind) {
			case 'goto-time':
				this.promptForTime();
				break;
			case 'play-region':
				this.playSelected();
				break;
			case 'play-all':
				this.waveform?.playAll();
				break;
			case 'play-pause':
				this.waveform?.playPause();
				break;
			case 'stop-audio':
				this.waveform?.stop();
				break;
			case 'help':
				this.helpOpen = !this.helpOpen;
				break;
			// The original moves minmag and maxmag TOGETHER by 2 dB
			// (xkl.c:2647): lighten raises the window so less of the signal
			// clears it, darken lowers it so more does. Sliding, not widening.
			case 'lighten':
				this.gramShiftDb = Math.min(40, this.gramShiftDb + 2);
				break;
			case 'darken':
				this.gramShiftDb = Math.max(-40, this.gramShiftDb - 2);
				break;
			case 'contrast-more':
				this.gramRangeDb = Math.max(10, this.gramRangeDb - 5);
				break;
			case 'contrast-less':
				this.gramRangeDb = Math.min(90, this.gramRangeDb + 5);
				break;
			case 'next-lane':
				this.nextLane();
				break;
			case 'no-lane':
				this.noLane();
				break;
			case 'cycle-levels':
				this.gramLevels =
					this.LEVEL_CYCLE[(this.LEVEL_CYCLE.indexOf(this.gramLevels) + 1) % this.LEVEL_CYCLE.length];
				break;
			// Multiplicative, so each press is the same proportional change
			// whichever end of the range it starts from - a fixed step would
			// be coarse near 0.3 and imperceptible near 3.
			case 'gamma-down':
				this.gramGamma = Math.max(0.3, Math.round((this.gramGamma / 1.25) * 100) / 100);
				break;
			case 'gamma-up':
				this.gramGamma = Math.min(3, Math.round(this.gramGamma * 1.25 * 100) / 100);
				break;
			case 'spectrum-dft':
				this.mode = 'none';
				this.refreshSlice();
				break;
			case 'spectrum-smoothed':
				this.mode = 'smoothed';
				this.refreshSlice();
				break;
			case 'spectrum-lpc':
				this.mode = 'lpc';
				this.refreshSlice();
				break;
			case 'tier-back':
				this.stepTier(this.steppingTier, -1);
				break;
			case 'tier-forward':
				this.stepTier(this.steppingTier, 1);
				break;
			case 'spectrum-both':
				this.mode = 'both';
				this.refreshSlice();
				break;
			// Only worth a round trip if an LPC curve is actually on screen.
			case 'lpc-fewer':
				this.lpcCoefficients = Math.max(this.LPC_MIN, this.lpcCoefficients - 1);
				if (this.envelopeShown.lpc) this.refreshSlice();
				break;
			case 'lpc-more':
				this.lpcCoefficients = Math.min(this.LPC_MAX, this.lpcCoefficients + 1);
				if (this.envelopeShown.lpc) this.refreshSlice();
				break;
			case 'reset-gram':
				({
					rangeDb: this.gramRangeDb,
					shiftDb: this.gramShiftDb,
					levels: this.gramLevels,
					gamma: this.gramGamma
				} = this.GRAM_DEFAULTS);
				break;
			case 'cycle-window':
				this.gramWindowMs = nextWindowMs(this.gramWindowMs);
				break;
		}
	};

	applyNav = (next: NavState, previousCursor: number) => {
		this.timeline = next.timeline;
		if (next.selectionStart !== this.selectionStart || next.selectionEnd !== this.selectionEnd) this.regionTag = this.selectedKey();
		this.selectionStart = next.selectionStart;
		this.selectionEnd = next.selectionEnd;
		if (next.cursorSample !== previousCursor || this.cursorSample === null) {
			// Moving the cursor re-analyses the slice at that instant, which is
			// what makes b/f/arrow navigation useful rather than merely visual.
			this.seek(next.cursorSample);
		}
	};

	/**
	 * The wheel, moving the cursor the way every other control does - but
	 * bounded to 5..200 ms, so a notch is neither most of a second when zoomed
	 * out nor a tenth of a millisecond when zoomed in. Panning (shift) stays
	 * unbounded: crossing a long file a fifth of a second at a time would be
	 * useless, and the cursor is not moving anyway.
	 */
	nudgeCursor = (deltaSamples: number) => {
		const step = wheelStepSamples(deltaSamples, this.timeline);
		const before: NavState = {
			timeline: this.timeline,
			cursorSample: this.cursorSample ?? 0,
			selectionStart: this.selectionStart,
			selectionEnd: this.selectionEnd
		};
		this.applyNav(moveCursorSamples(before, step, this.laneWidth), before.cursorSample);
	};

	/**
	 * The wheel, over ANY lane.
	 *
	 * Bound to the stack rather than to the waveform, because the lanes are
	 * one picture of one signal: a pointer resting over the spectrogram or the
	 * energy row is looking at the same instant, and having only one of them
	 * respond is an accident of which lane was built first. Bound in ONE
	 * place, so a notch cannot be counted twice by a lane and its container.
	 */
	onWheel = (event: WheelEvent) => {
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
		const px = wheelPixels(event, this.laneWidth || 1);
		if (px === 0) return;
		event.preventDefault();
		const samples = Math.round(px * this.timeline.samplesPerPixel);
		if (event.shiftKey) {
			// Panning is unbounded; only the cursor step is.
			this.timeline = scrollBySamples(this.timeline, samples, this.laneWidth);
		} else {
			this.nudgeCursor(samples);
		}
	};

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
	/** Where the pointer last went down, to tell a click from the end of a drag. */
	private pressX: number | null = null;
	notePress = (e: PointerEvent) => {
		this.pressX = e.clientX;
	};

	onLaneClick = (event: MouseEvent) => {
		// the press belongs to this click only: a click made some other way (the keyboard, a script) has none
		const pressX = this.pressX;
		this.pressX = null;
		const el = event.target as HTMLElement | null;
		if (!el) return;
		// A control is its own affordance: an interval button seeks to the
		// boundary it names, and neither it nor the theme toggle should also
		// be read as a point on the time axis.
		if (el.closest('button, a, input, select, textarea')) return;

		const track = el.closest('[data-timeline]');
		if (!track) return;
		// the click that follows a span dragged on the waveform is the end of that gesture, not a place to put the cursor
		if (this.spanClickGuard) {
			this.spanClickGuard = false;
			return;
		}
		const rect = track.getBoundingClientRect();
		const sample = xToSample(this.timeline, event.clientX - rect.left);
		this.seek(sample);
		// the Insert tool: the edited landmark lane's own space (on an interval lane the interval's button takes the click, and a
		// landmark takes its own), and the signal (waveform, spectrogram, energy, pitch), where a boundary is judged: there it
		// works on the lane being edited, whatever kind it is. Every other lane only moves the cursor.
		if (this.insertClicks && event.detail <= 1) {
			// not the click that ends a drag across the spectrogram, the energy or the pitch (the waveform's own drag is a span, guarded above)
			if (track.hasAttribute('data-signal')) {
				if (!(pressX !== null && Math.abs(event.clientX - pressX) > 4)) this.insertAtClick(sample);
			}
			else {
				const lane = el.closest('[data-tier]')?.getAttribute('data-tier');
				// a landmark lane only: an interval lane's space is its intervals', and their buttons take the click
				if (lane && lane === this.laneName(this.editLane) && this.pointTiers.some((t) => t.item === this.editLane)) this.insertHere();
			}
		}
	};

	// --- a span dragged on the waveform (design 17) -------------------------------------------------------------------------------------
	/** The span being dragged, in samples (where it began, where the pointer is), or null. */
	spanDrag = $state<{ from: number; to: number } | null>(null);
	/** What a gesture on the waveform asks the Annotate dialog for: a span, or a landmark (a double-click, or a span of one sample). */
	annotate = $state<{ kind: 'span' | 'point'; begin: number; end: number } | null>(null);
	/** Set when a drag ended as a span, until the click that follows it has passed. */
	spanClickGuard = false;
	private spanPress: { x0: number; raw0: number; left: number; width: number; lastX: number; before: { start: number | null; end: number | null } } | null = null;
	private spanEdgeTimer: ReturnType<typeof setInterval> | null = null;

	/** A span can be dragged where there is an annotation with a lane in it: not on a recording with none (New annotation… is the way to start). */
	get spanEnabled(): boolean {
		return !!this.selected && this.timeline.totalSamples > 0 && this.tierSets.length > 0 && this.labelTiers.length + this.pointTiers.length > 0;
	}

	/** The length of the span being dragged, as the waveform draws it. */
	spanReadout = $derived.by(() => {
		const d = this.spanDrag;
		const rate = this.timeline.sampleRate;
		if (!d || !rate || d.from === d.to) return null;
		return `${((Math.abs(d.to - d.from) / rate) * 1000).toFixed(1)} ms`;
	});

	private sampleAt = (x: number) => Math.round(Math.min(Math.max(xToSample(this.timeline, x), 0), Math.max(this.timeline.totalSamples - 1, 0)));

	/** The press: the cursor goes there, which is the start of a span if the pointer is dragged. Not on a control, nor with another button. */
	pressSpan = (e: PointerEvent, track: HTMLElement) => {
		if (e.button !== 0 || !this.spanEnabled || this.spanPress) return;
		if ((e.target as HTMLElement | null)?.closest('button, a, input, select, textarea')) return;
		this.spanClickGuard = false;
		const rect = track.getBoundingClientRect();
		const from = this.sampleAt(e.clientX - rect.left);
		this.spanPress = { x0: e.clientX, raw0: Math.round(xToSample(this.timeline, e.clientX - rect.left)), left: rect.left, width: rect.width, lastX: e.clientX, before: { start: this.selectionStart, end: this.selectionEnd } };
		this.spanDrag = { from, to: from };
		this.seek(from, true);
		try {
			track.setPointerCapture?.(e.pointerId); // so the drag goes on outside the waveform; not every pointer can (a script's has none)
		} catch {
			/* the drag still works inside the lane */
		}
		window.addEventListener('keydown', this.spanKey, true);
	};

	private spanKey = (e: KeyboardEvent) => {
		if (e.key !== 'Escape' || !this.spanPress) return;
		e.preventDefault();
		e.stopPropagation();
		this.abortSpan();
	};

	/** The pointer moves: the span grows, drawn as the region; at the edge of the lane the view scrolls on. */
	dragSpan = (e: PointerEvent, _track: HTMLElement) => {
		const press = this.spanPress;
		if (!press || !this.spanDrag) return;
		press.lastX = e.clientX;
		this.followSpan();
		const x = e.clientX - press.left;
		const dir = x < 0 ? -1 : x > press.width ? 1 : 0;
		if (dir === 0) this.stopEdge();
		else this.spanEdgeTimer ??= setInterval(() => this.edgeScroll(), 40);
	};

	private followSpan = () => {
		const press = this.spanPress;
		const d = this.spanDrag;
		if (!press || !d) return;
		const to = this.sampleAt(press.lastX - press.left);
		this.spanDrag = { from: d.from, to };
		// within the click distance it is still a click: the region it had is left as it was
		if (Math.abs(press.lastX - press.x0) < SPAN_CLICK_PX) return;
		const sp = spanOf(d.from, to, this.timeline.totalSamples);
		this.selectionStart = sp.begin;
		this.selectionEnd = sp.end;
	};

	private edgeScroll = () => {
		const press = this.spanPress;
		if (!press) return this.stopEdge();
		const x = press.lastX - press.left;
		const dir = x < 0 ? -1 : x > press.width ? 1 : 0;
		if (dir === 0) return this.stopEdge();
		const visible = press.width * this.timeline.samplesPerPixel;
		this.timeline = scrollBySamples(this.timeline, dir * Math.max(1, visible * 0.03), this.laneWidth);
		this.followSpan();
	};

	private stopEdge = () => {
		if (this.spanEdgeTimer !== null) clearInterval(this.spanEdgeTimer);
		this.spanEdgeTimer = null;
	};

	private endSpan = (restore: boolean) => {
		const press = this.spanPress;
		this.stopEdge();
		window.removeEventListener('keydown', this.spanKey, true);
		this.spanPress = null;
		this.spanDrag = null;
		if (restore && press) {
			this.selectionStart = press.before.start;
			this.selectionEnd = press.before.end;
		}
	};

	/** Escape, or the pointer taken away: nothing is annotated and the region is as it was (the cursor is where the press put it). */
	abortSpan = () => {
		if (this.spanPress) this.endSpan(true);
	};

	/**
	 * The release. Within the click distance it is a click and the page's click handler moves the cursor. Further, it is the span: the
	 * region is set, the cursor goes to its start with the lighter end mark at its end, and in Edit mode the Annotate dialog is asked for
	 * (in View mode the region is only set, so that it can be played). Both ends on one sample is a landmark.
	 */
	releaseSpan = (e: PointerEvent, track: HTMLElement) => {
		const press = this.spanPress;
		const d = this.spanDrag;
		if (!press || !d) return;
		press.lastX = e.clientX;
		try {
			track.releasePointerCapture?.(e.pointerId);
		} catch {
			/* none was held */
		}
		const to = this.sampleAt(e.clientX - press.left);
		const sp = spanOf(d.from, to, this.timeline.totalSamples);
		const gesture = gestureOf(press.x0, e.clientX, sp, press.raw0 === Math.round(xToSample(this.timeline, e.clientX - press.left)));
		// a one-sample drag is a landmark: with no landmark lane to put one in (and none the schema could add) it is a click, not a dialog that cannot be filled in
		if (gesture === 'click' || (gesture === 'point' && !this.landmarkPlaceable)) {
			this.endSpan(true);
			return;
		}
		this.endSpan(false);
		this.regionTag = null; // the drag clears the selection below
		this.spanClickGuard = true;
		setTimeout(() => (this.spanClickGuard = false), 300);
		this.selectedRef = null;
		this.selectedPoint = null;
		this.selectionStart = sp.begin;
		this.selectionEnd = sp.end;
		this.seek(sp.begin);
		this.intervalEnd = gesture === 'span' ? { start: sp.begin, end: sp.end } : null;
		this.annotateError = null;
		if (this.canAnnotateNow()) this.annotate = { kind: gesture, begin: sp.begin, end: sp.end };
		else if (gesture === 'span') this.saveNote = { text: 'Region set. Click Edit to annotate it, or press p to play it.', failed: false };
	};

	// --- the Annotate dialog (design 17) -----------------------------------------------------------------------------------------------
	annotateBusy = $state(false);
	/** What the page refused with, shown in the dialog. */
	annotateError = $state<string | null>(null);

	/** A landmark can go somewhere: a landmark lane of the annotation, or one its schema can add. */
	get landmarkPlaceable(): boolean {
		return laneChoices('point', this.allLanes, laneSuggestions(this.currentSchema, this.allLanes.map((l) => l.name)), this.editLane).length > 0;
	}

	/** The lanes the dialog offers for what was asked: the annotation's own, then the schema's that it lacks. */
	annotateChoices = $derived.by(() => {
		const a = this.annotate;
		if (!a) return [];
		const names = this.allLanes.map((l) => l.name);
		return laneChoices(a.kind, this.allLanes, laneSuggestions(this.currentSchema, names), this.editLane);
	});

	clearAnnotateError = () => {
		if (this.annotateError !== null) this.annotateError = null;
	};

	/** What an edit of the annotation may begin from: Edit mode, and none of the commands that ask a question or hold a field is open. */
	private canAnnotateNow = () => this.editMode && this.editingId === null && !this.editingPoint && this.askReplace === null && this.askWide === null && this.askDelete === null && this.askMerge === null && this.askMergeRun === null && this.askConflict === null;

	/**
	 * The a key: the Annotate dialog on the region that w and e made (design 17 §5). With one end missing it says which, and does nothing
	 * else. The end at the recording's last sample is the recording's end, as for a drag. Cancel leaves the region, so a opens it again.
	 */
	annotateRegion = () => {
		if (!this.editMode) return this.sayKey('Click Edit to annotate the region.');
		if (!this.spanEnabled) return this.sayKey('No lane to annotate. Click New annotation.');
		if (this.annotate !== null || this.annotateBusy || this.helpOpen || !this.canAnnotateNow()) return; // the dialog is open already, or a list of keys is
		const b = this.selectionStart;
		const e = this.selectionEnd;
		if (b === null && e === null) return this.sayKey('Set a region first: w marks the start, e the end.');
		if (b === null) return this.sayKey('No region start. Press w where it begins.');
		if (e === null) return this.sayKey('No region end. Press e where it ends.');
		const sp = spanOf(Math.min(b, e), Math.max(b, e), this.timeline.totalSamples);
		const kind = sp.begin === sp.end ? 'point' : 'span';
		this.sayKey(null);
		this.annotateError = null;
		this.selectedRef = null;
		this.selectedPoint = null;
		this.intervalEnd = kind === 'span' ? { start: sp.begin, end: sp.end } : null;
		this.annotate = { kind, begin: sp.begin, end: sp.end };
	};

	/** Closes the dialog and nothing else: the region, the cursor and the end mark stay, so the span can be adjusted and annotated again. */
	closeAnnotate = () => {
		if (this.annotateBusy) return;
		this.annotate = null;
		this.annotateError = null;
	};

	private msOf = (sample: number) => Math.round((sample / this.timeline.sampleRate) * 1000);
	private ms2sample = (ms: number) => Math.round((ms * this.timeline.sampleRate) / 1000);

	/** The times typed in the dialog: the marks on the page follow them. */
	moveAnnotateMarks = (beginMs: number, endMs: number) => {
		const a = this.annotate;
		if (!a || !this.timeline.sampleRate) return;
		const last = Math.max(this.timeline.totalSamples - 1, 0);
		const begin = Math.min(Math.max(this.ms2sample(beginMs), 0), last);
		const end = a.kind === 'point' ? begin : Math.min(Math.max(this.ms2sample(endMs), begin), this.timeline.totalSamples);
		this.annotate = { kind: a.kind, begin, end };
		this.annotateError = null;
		this.regionTag = this.selectedKey();
		this.selectionStart = begin;
		this.selectionEnd = end;
		this.intervalEnd = a.kind === 'span' && end > begin ? { start: begin, end } : null;
		this.seek(begin);
	};

	/**
	 * The system would not play (the lane says why, in words, and logs the cause): the page says it, with the shell's hint about the
	 * cause when it has one (WSLg's sound server, lib/audio/hint.ts).
	 */
	playError = (message: string) => {
		if (!mayBeTheSoundServer(message)) this.error = message; // the autoplay rule, a missing decoder, a recording that did not load
		else void sayWithHint(message, (t) => (this.error = t), () => this.error);
	};

	/** Plays what the dialog shows. */
	playAnnotate = (beginMs: number, endMs: number) => {
		const lo = this.ms2sample(beginMs);
		const hi = this.ms2sample(endMs);
		if (hi > lo) this.waveform?.playRegion(lo, hi);
	};

	/**
	 * OK in the dialog: the span becomes an interval of the lane (its two cuts and its label as ONE step to undo), or the time a landmark.
	 * A lane of the schema that the annotation lacks is added first, which the server saves at once (a lane change always is). A refusal
	 * (a span that crosses a boundary, a stretch already labelled, a landmark where the rules do not allow one) stays in the dialog with
	 * its reason. Nothing is saved until Save or autosave.
	 */
	submitAnnotate = async (r: { lane: { name: string; kind: 'interval' | 'point'; schema: boolean; item: number | null; role?: string; modifies?: string }; label: string; beginMs: number; endMs: number }) => {
		const a = this.annotate;
		if (!a || this.annotateBusy) return;
		if (this.saving) {
			this.annotateError = 'Saving your edits. Try again in a moment.';
			return;
		}
		this.annotateBusy = true;
		this.annotateError = null;
		try {
			const rate = this.timeline.sampleRate;
			const item = this.selected;
			const total = this.timeline.totalSamples;
			const begin = Math.min(this.ms2sample(r.beginMs), total);
			const end = a.kind === 'point' ? begin : Math.min(this.ms2sample(r.endMs), total);
			if (r.lane.schema) {
				// a lane of the schema is saved at once, so what can be refused is refused before it is added
				const bad = annotateLabelProblem(r.label.trim()) ?? (a.kind === 'span' && !(end > begin) ? 'The end must come after the start.' : null);
				const set0 = this.tierSets[this.tierSetIndex];
				const rule = r.lane.kind === 'point' && set0 ? insertProblem({ rules: this.linkRules, lanes: this.containLanes, lane: r.lane.name, sample: begin, sampleRate: rate, endSample: lastSampleInside(set0.xmax_s, rate) }) : null;
				if (bad || rule) return void (this.annotateError = bad ?? `Not added: ${rule}`);
				this.laneError = null;
				const added = await this.runLaneOp({ op: 'add', name: r.lane.name, kind: r.lane.kind, ...(r.lane.role ? { role: r.lane.role } : {}), ...(r.lane.modifies ? { modifies: r.lane.modifies } : {}) });
				if (!added) {
					this.annotateError = this.laneError ?? `The lane ${r.lane.name} could not be added.`;
					return;
				}
				// the lane change cleared the marks; the dialog is still for this span
				this.intervalEnd = a.kind === 'span' && end > begin ? { start: begin, end } : null;
				if (this.selected !== item || this.annotate !== a || !this.editMode) return;
			}
			const set = this.tierSets[this.tierSetIndex];
			const lane = this.allLanes.find((l) => l.name === r.lane.name && l.kind === r.lane.kind);
			if (!set || !lane) {
				this.annotateError = `The lane ${r.lane.name} is not in this annotation.`;
				return;
			}
			if (lane.kind === 'interval') {
				const file = set.tiers.find((t) => t.item === lane.item);
				if (!file) return void (this.annotateError = `The lane ${lane.name} is not in this annotation.`);
				const plan = planAnnotate(this.edits, set.source, file, begin / rate, end / rate, r.label, minPieceSeconds(rate));
				if (!plan.ok) return void (this.annotateError = plan.problem);
				this.edits = plan.edits;
				const piece = liveIntervals(plan.edits, set.source, file).find((x) => x.index === plan.ref.index);
				this.lookAt(lane.name, lane.item);
				this.selectedPoint = null;
				this.editingPoint = false;
				this.selectedRef = { item: lane.item, id: `${set.source}:${lane.item}:${plan.ref.index}` };
				this.intervalEnd = piece ? { start: begin, end: Math.round(piece.t1 * rate) } : null;
				this.editLaneRaw = lane.item;
				this.justAdded = null;
				this.seek(begin);
				this.saveNote = { text: `Annotated “${r.label.trim()}” in ${lane.name}, ${(begin / rate).toFixed(3)}–${(end / rate).toFixed(3)} s.`, failed: false };
			} else {
				const why = insertProblem({ rules: this.linkRules, lanes: this.containLanes, lane: lane.name, sample: begin, sampleRate: rate, endSample: lastSampleInside(set.xmax_s, rate) });
				if (why) return void (this.annotateError = `Not added: ${why}`);
				const plan = planLandmark(this.edits, set.source, lane.item, begin / rate, r.label, this.timeline.totalSamples / rate);
				if (!plan.ok) return void (this.annotateError = plan.problem);
				this.edits = plan.edits;
				this.lookAt(lane.name, lane.item);
				this.selectedRef = null;
				this.intervalEnd = null;
				this.selectedPoint = { item: lane.item, index: plan.ref.index };
				this.editingPoint = false;
				this.editLaneRaw = lane.item;
				this.justAdded = null;
				this.seek(begin);
				this.saveNote = { text: `Added “${r.label.trim()}” to ${lane.name} at ${(begin / rate).toFixed(3)} s.`, failed: false };
			}
			this.annotate = null;
		} finally {
			this.annotateBusy = false;
		}
	};

	/** A double-click on the waveform, in Edit mode: a landmark at that sample. */
	doubleClickWave = (e: MouseEvent, track: HTMLElement) => {
		if (!this.spanEnabled || !this.canAnnotateNow()) return;
		// the Insert tool's click has already cut or added in the lane being edited; a landmark dialog is not for an interval lane
		if (this.insertClicks) return;
		// no landmark lane, and none to add (an interval-only annotation, such as one with words and phones): there is nothing to ask
		if (!this.landmarkPlaceable) return;
		if ((e.target as HTMLElement | null)?.closest('button, a, input, select, textarea')) return;
		const sample = this.sampleAt(e.clientX - track.getBoundingClientRect().left);
		this.spanClickGuard = false;
		this.selectedRef = null;
		this.selectedPoint = null;
		this.intervalEnd = null;
		this.seek(sample);
		this.annotateError = null;
		this.annotate = { kind: 'point', begin: sample, end: sample };
	};

	/** Re-ask for the slice at the current cursor, after changing what is shown. */
	refreshSlice = () => {
		if (this.cursorSample !== null) this.seek(this.cursorSample);
	};

	promptForTime = () => {
		this.gotoOpen = true;
	};

	goToTime = (ms: number) => {
		this.gotoOpen = false;
		const before: NavState = { timeline: this.timeline, cursorSample: this.cursorSample ?? 0, selectionStart: this.selectionStart, selectionEnd: this.selectionEnd };
		this.applyNav(gotoMs(before, ms, this.laneWidth), before.cursorSample);
	};

	/**
	 * The chosen annotation set, as lanes.
	 *
	 * Seconds become samples HERE, where the manifest rate is known - the
	 * reader returns the TextGrid's own unit and does not guess at a rate.
	 * Empty intervals are kept as gaps rather than drawn: Praat writes silence
	 * as an unlabelled interval, and drawing those would fill the lane with
	 * empty boxes that look like annotations.
	 */
	labelTiersFor = (set: (ViewController['tierSets'])[number] | undefined) => {
		if (!set || !this.timeline.sampleRate) return [];
		const rate = this.timeline.sampleRate;
		// Every lane's intervals that are left (some may be deleted), where each is now, with the label as edited.
		// a local lookup, built and dropped within this call and never read reactively
		// eslint-disable-next-line svelte/prefer-svelte-reactivity
		const lives = new Map(set.tiers.map((t) => [t.item, liveIntervals(this.edits, set.source, t)]));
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
			const shown = (iv: { text: string }) => (iv.text.trim() === '' ? emptyName(emptyWord(this.linkRules, tier.name)) : iv.text.trim());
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
					edited: isEdited(this.edits, lref) || !was || iv.t0 !== was.t0_s || iv.t1 !== was.t1_s,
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
				empties: live.flatMap((iv, j) => (iv.text.trim() === '' ? [{ ...interval(iv, j), empty: emptyWord(this.linkRules, tier.name) }] : [])),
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
						rules: this.linkRules,
						landmarks: this.landmarkLanes,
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
						moved: isMoved(this.edits, ref(k)),
						label: `${shown(prev)} and ${shown(next)}`
					};
				})
			};
		});
	};

	/**
	 * The intervals a lane draws: its labelled ones, and, in Edit mode in the lane being edited, those with no label too, so
	 * they can be named, deleted, or have their boundaries taken hold of. Nothing else (stepping, search, the rules) sees them.
	 */
	shownIntervals = (tier: (ViewController['labelTiers'])[number] | undefined): (ViewController['labelTiers'])[number]['intervals'][number][] => {
		if (!tier) return [];
		// editLane is null outside Edit mode
		return this.editLane === tier.item ? [...tier.intervals, ...tier.empties] : tier.intervals;
	};

	openSearch = () => {
		this.showTrack('annotations'); // Find goes to what it finds, and a hidden lane cannot show it
		this.searchOpen = true;
		queueMicrotask(() => this.searchBar?.focus());
	};

	closeSearch = () => {
		this.searchOpen = false;
		this.searchNote = null;
	};

	/** Select a match as a click on it would, and show it: the cursor goes to its start, so the slice is read there. */
	goToMatch = (m: Match) => {
		this.lookAt(m.lane, m.item);
		if (m.kind === 'interval' && m.end !== null) {
			this.intervalEnd = { start: m.start, end: m.end };
			this.selectedRef = { item: m.item, id: m.id };
			this.selectedPoint = null;
		} else {
			this.selectedPoint = { item: m.item, index: m.index };
			this.selectedRef = null;
			this.intervalEnd = null;
		}
		this.editingPoint = false;
		if (this.editMode) this.chooseEditLane(m.item);
		let tl = this.timeline;
		if (this.searchZoom) tl = m.end !== null ? zoomToInterval(tl, m.start, m.end, this.laneWidth) : zoomAroundPoint(tl, m.start, this.laneWidth);
		const before: NavState = { timeline: this.timeline, cursorSample: this.cursorSample ?? 0, selectionStart: this.selectionStart, selectionEnd: this.selectionEnd };
		// Not zoomed to it, the view only moves as far as it takes to show the match.
		this.applyNav(moveCursorSamples({ ...before, timeline: tl, cursorSample: m.start }, 0, this.laneWidth), before.cursorSample);
	};

	/** An item the containment check lists (the toolbar's popup): the page goes to it as it goes to a find result. */
	goToOutside = (v: Violation | undefined) => {
		if (!v) return;
		const rate = this.timeline.sampleRate;
		const start = Math.round(v.item.start * rate);
		const interval = this.labelTiers.find((t) => t.name === v.lane);
		const iv = interval?.intervals.find((x) => x.start_sample === start && x.label === v.item.label);
		if (interval && iv) {
			this.goToMatch({ lane: v.lane, item: interval.item, kind: 'interval', id: iv.id, index: 0, start: iv.start_sample, end: iv.end_sample, label: iv.label });
			return;
		}
		const points = this.pointTiers.find((t) => t.name === v.lane);
		const p = points?.points.find((x) => Math.round(x.t_s * rate) === start && x.text === v.item.label);
		if (points && p) {
			this.goToMatch({ lane: v.lane, item: points.item, kind: 'point', id: '', index: p.index, start, end: null, label: p.text });
			return;
		}
		// it was changed since the list was drawn: say so rather than do nothing
		this.saveNote = { text: `"${v.item.label}" in ${v.lane} has moved. Open the list again.`, failed: false };
	};

	/** The file's reference to a matched label, and what the file has there. */
	labelTarget = (m: Match): { ref: Ref; original: string } | null => {
		if (m.kind === 'interval') return this.labelMeta[m.id] ?? null;
		const set = this.tierSets[this.tierSetIndex];
		const original = m.index < 0 ? m.label : set?.point_tiers.find((t) => t.item === m.item)?.points[m.index - 1]?.text;
		return set && original !== undefined ? { ref: { source: set.source, item: m.item, index: m.index }, original } : null;
	};

	canReplaceNow = (): boolean => {
		return this.editMode && !this.saving && this.editingId === null && !this.editingPoint && this.pairPopup === null && this.askReplace === null && this.askWide === null;
	};

	/** Replace in the current match and go on to the next. With no match selected it only goes to the next one. */
	replaceOne = () => {
		if (!this.canReplaceNow()) return;
		const here = this.matches.find((m) => matchKey(m) === this.currentKey);
		if (here) {
			const text = replaceIn(here.label, this.query, this.replacement);
			const target = this.labelTarget(here);
			if (here.item !== this.editLane) {
				this.saveNote = { text: 'Click the lane name to edit it first.', failed: false };
				return;
			}
			if (text !== null && text !== here.label && target) {
				const problem = labelProblem(text);
				if (problem) {
					this.saveNote = { text: `Not replaced: ${problem}`, failed: true };
					return;
				}
				this.edits = setLabels(this.edits, [{ ...target, text }]);
				this.saveNote = null;
			}
		}
		this.stepSearch(1);
	};

	replaceAll = () => {
		if (!this.canReplaceNow()) return;
		if (this.replaceScope !== 'lane') return this.replaceWide(this.replaceScope);
		const plan = planReplace(this.matches, this.query, this.replacement, this.editLane);
		if (plan.changes.length === 0) {
			const why = plan.invalid > 0 ? `${plan.invalid} would be left invalid: ${plan.invalidWhy}` : plan.otherLanes > 0 ? `the ${plan.otherLanes} ${plan.otherLanes === 1 ? 'match is' : 'matches are'} in other lanes: click a lane's name to edit it` : 'nothing matches';
			this.saveNote = { text: `Nothing to replace in ${this.laneName(this.editLane) ?? 'this lane'}: ${why}.`, failed: false };
			return;
		}
		this.saveNote = null;
		this.askReplace = plan;
	};

	replaceWide = (scope: Exclude<ReplaceScope, 'lane'>) => {
		const plan = planWide(this.tierSets, this.tierSetIndex, this.edits, this.query, this.replacement, scope);
		if (plan.changes.length === 0) {
			const why =
				plan.invalid > 0
					? `${plan.invalid} would be left invalid: ${plan.invalidWhy}`
					: plan.readOnly.length > 0
						? `the matches are in ${plan.readOnly.map((r) => `${r.name} (${r.why})`).join(', ')}, which cannot be changed`
						: 'nothing matches';
			this.saveNote = { text: `Nothing to replace ${scope === 'annotation' ? 'in this annotation' : 'in this recording'}: ${why}.`, failed: false };
			return;
		}
		this.saveNote = null;
		this.askWide = plan;
	};

	doReplaceWide = () => {
		const plan = this.askWide;
		this.askWide = null;
		if (!plan || this.saving) return;
		this.edits = setLabels(this.edits, plan.changes.map((c) => ({ ref: c.ref, original: c.original, text: c.text })));
	};

	/** What the question says: how many labels, in which annotations and lanes, and what is left alone. */
	widePrompt = (plan: WidePlan): string => {
		const sum = wideSummary(plan);
		const lines = [`"${this.query.text}" becomes "${this.replacement}" in ${plan.changes.length === 1 ? '1 label' : `${plan.changes.length} labels`}: ${sum.map((v) => `${v.name} (${v.lanes.map((l) => `${l.lane} ${l.n}`).join(', ')})`).join('; ')}.`];
		for (const r of plan.readOnly) lines.push(`${r.matches} ${r.matches === 1 ? 'match' : 'matches'} in ${r.name} ${r.matches === 1 ? 'is' : 'are'} not changed: ${r.why}.`);
		if (plan.invalid > 0) lines.push(`${plan.invalid} would be left invalid (${plan.invalidWhy}) and ${plan.invalid === 1 ? 'is' : 'are'} not changed.`);
		if (sum.length > 1) lines.push('Each annotation is saved by itself when you save.');
		return lines.join(' ');
	};

	doReplaceAll = () => {
		const plan = this.askReplace;
		this.askReplace = null;
		if (!plan || this.saving) return;
		const items = plan.changes.flatMap((c) => {
			const t = this.labelTarget(c.match);
			return t ? [{ ...t, text: c.text }] : [];
		});
		this.edits = setLabels(this.edits, items);
	};

	replacePrompt = (plan: ReplacePlan) => {
		const n = plan.changes.length;
		const lane = this.laneName(this.editLane) ?? 'this lane';
		const lines = [`In ${lane}, "${this.query.text}" becomes "${this.replacement}" in ${n} ${n === 1 ? 'label' : 'labels'}.`];
		if (plan.otherLanes > 0) lines.push(`${plan.otherLanes} more ${plan.otherLanes === 1 ? 'match is' : 'matches are'} in other lanes and ${plan.otherLanes === 1 ? 'is' : 'are'} not changed: only the lane being edited can be.`);
		if (plan.invalid > 0) lines.push(`${plan.invalid} would be left invalid (${plan.invalidWhy}) and ${plan.invalid === 1 ? 'is' : 'are'} not changed.`);
		return lines.join(' ');
	};

	deleteContext = (): DeleteContext | null => {
		const set = this.tierSets[this.tierSetIndex];
		if (!set) return null;
		return {
			source: set.source,
			edits: this.edits,
			tiers: set.tiers,
			emptyWord: (lane) => emptyWord(this.linkRules, lane),
			landmarks: this.pointTiers.map((t) => ({ item: t.item, name: t.name, points: t.points })),
			linked: (item, bound) => this.linksFor(item, bound).map((l) => ({ item: l.item, bound: l.bound }))
		};
	};

	// Insert: in the lane being edited, at the cursor. A landmark lane gets a landmark; an interval lane has the interval
	// under the cursor cut in two there. The first part keeps its label, the second is new and unlabeled, and its name is
	// typed straight away (Escape cuts nothing). A place that cannot be cut is refused with the reason. A cut makes a
	// boundary in this lane only: another lane's boundary at the same instant is not made.
	insertHere = () => {
		if (this.pointTiers.some((t) => t.item === this.editLane)) this.insertLandmark();
		else this.splitIntervalHere();
	};

	splitIntervalHere = () => {
		if (!this.editMode || this.saving || this.editingId !== null || this.editingPoint || this.askReplace !== null || this.askWide !== null || this.askDelete !== null || this.askMerge !== null || this.askMergeRun !== null) return;
		const set = this.tierSets[this.tierSetIndex];
		const lane = this.labelTiers.find((t) => t.item === this.editLane);
		const file = set?.tiers.find((t) => t.item === this.editLane);
		if (!set || !lane || !file) {
			this.saveNote = { text: 'Click a lane name, then place the cursor where the boundary goes.', failed: false };
			return;
		}
		if (this.cursorSample === null) {
			this.saveNote = { text: 'Click the waveform to place the boundary.', failed: false };
			return;
		}
		this.keepCursorInView();
		const rate = this.timeline.sampleRate;
		const t = this.cursorSample / rate;
		const minGap = minPieceSeconds(rate); // a part is at least a sample long
		const cut = splitInterval(this.edits, set.source, file, t, minGap);
		if (!cut) {
			this.saveNote = { text: `Not cut: ${splitProblem(this.edits, set.source, file, t, minGap) ?? 'there is nothing to cut here.'}`, failed: true };
			return;
		}
		this.saveNote = null;
		this.edits = cut.edits;
		const piece = liveIntervals(cut.edits, set.source, file).find((x) => x.index === cut.ref.index);
		const id = `${set.source}:${file.item}:${cut.ref.index}`;
		this.lookAt(lane.name, lane.item);
		this.selectedPoint = null;
		this.editingPoint = false;
		this.selectedRef = { item: file.item, id };
		this.intervalEnd = piece ? { start: this.cursorSample, end: Math.round(piece.t1 * rate) } : null;
		this.justAdded = { kind: 'interval', item: file.item, index: cut.ref.index };
		this.popupSerial++;
		this.editInterval(id, true);
	};

	/**
	 * Insert, a drag in the lane being edited (design 18 E4): the span from `from` to `to` becomes an interval of its own, cut at both ends
	 * (as one step to undo), and its label is typed at once (Escape makes nothing). Refused, with the reason, if the span is not inside one
	 * stretch of the lane that has no label.
	 */
	insertSpan = (from: number, to: number) => {
		if (!this.insertClicks || !this.canChangeNow()) return;
		const set = this.tierSets[this.tierSetIndex];
		const lane = this.labelTiers.find((t) => t.item === this.editLane);
		const file = set?.tiers.find((t) => t.item === this.editLane);
		const rate = this.timeline.sampleRate;
		if (!set || !lane || !file || !rate) return;
		// a drag that ends beyond the lane's start or end stops at it
		const begin = Math.max(0, Math.min(from, to));
		const end = Math.max(from, to);
		const cut = cutSpan(this.edits, set.source, file, begin / rate, end / rate, minPieceSeconds(rate));
		if (!cut.ok) {
			this.saveNote = { text: cut.problem.startsWith('Not made') ? cut.problem.replace('Not made', 'Not cut') : `Not cut: ${cut.problem}`, failed: true };
			return;
		}
		this.saveNote = null;
		const before = this.edits;
		this.edits = cut.edits;
		const id = `${set.source}:${file.item}:${cut.ref.index}`;
		const piece = liveIntervals(cut.edits, set.source, file).find((x) => x.index === cut.ref.index);
		this.lookAt(lane.name, lane.item);
		this.selectedPoint = null;
		this.editingPoint = false;
		this.selectedRef = { item: file.item, id };
		this.intervalEnd = piece ? { start: Math.round(piece.t0 * rate), end: Math.round(piece.t1 * rate) } : null;
		this.seek(begin);
		this.justAdded = { kind: 'interval', item: file.item, index: cut.ref.index, before };
		this.popupSerial++;
		this.editInterval(id, true);
	};

	canChangeNow = (): boolean => {
		return this.editMode && !this.saving && this.editingId === null && !this.editingPoint && this.pairPopup === null && this.askReplace === null && this.askWide === null && this.askDelete === null && this.askMerge === null && this.askMergeRun === null && this.askConflict === null;
	};

	mergeSelected = () => {
		if (this.selectedRun) {
			this.startMergeRun();
			return;
		}
		if (!this.canChangeNow()) return;
		const set = this.tierSets[this.tierSetIndex];
		const file = set?.tiers.find((t) => t.item === this.editLane);
		if (!set || !file) {
			this.saveNote = { text: 'Click a lane name, then the interval to merge.', failed: false };
			return;
		}
		if (!this.selectedRef || this.selectedRef.item !== file.item) {
			this.saveNote = { text: 'Click an interval in the lane being edited. It merges with the next.', failed: false };
			return;
		}
		this.startMerge(file.item, Number(this.selectedRef.id.split(':').pop()));
	};

	/**
	 * Merge the interval `index` (the first of the pair) with the one after it. With two labels that differ the reader chooses which is
	 * kept; `confirm` asks even when there is nothing to choose (the Delete tool asks about everything it does).
	 */
	startMerge = (item: number, index: number, confirm = false) => {
		const set = this.tierSets[this.tierSetIndex];
		const file = set?.tiers.find((t) => t.item === item);
		if (!set || !file) return;
		const pair = pairAfter(this.edits, set.source, file, index);
		if (!pair) {
			this.saveNote = { text: 'Not merged: no interval follows.', failed: true };
			return;
		}
		this.saveNote = null;
		if (confirm || needsChoice(pair)) {
			this.askMerge = { item, index, first: pair.first.text.trim(), second: pair.second.text.trim(), join: intervalLabelProblem(mergedLabel(pair, 'join')) === null, confirm: confirm && !needsChoice(pair) };
			return;
		}
		this.doMerge(index, item, 'first');
	};

	/**
	 * z (design 18, T7: where the double click's zoom went): the view is the selected label, or the run, or the region, with half its
	 * length either side; for a landmark, half a second either side. With none of them it says what to select.
	 */
	zoomToSelected = () => {
		const run = this.selectedRun;
		const hit = this.selectedInterval();
		const point = this.selectedPoint ? this.pointTiers.find((t) => t.item === this.selectedPoint!.item)?.points.find((x) => x.index === this.selectedPoint!.index) : undefined;
		const rate = this.timeline.sampleRate;
		const w = this.laneWidth;
		if (run) this.timeline = zoomToInterval(this.timeline, run.intervals[0].start_sample, run.intervals[run.intervals.length - 1].end_sample, w);
		else if (point && rate) this.timeline = zoomAroundPoint(this.timeline, Math.round(point.t_s * rate), w); // a landmark that was picked wins over the interval the cursor is in
		else if (hit) this.timeline = zoomToInterval(this.timeline, hit.iv.start_sample, hit.iv.end_sample, w);
		else if (this.selectionStart !== null && this.selectionEnd !== null) this.timeline = zoomToInterval(this.timeline, Math.min(this.selectionStart, this.selectionEnd), Math.max(this.selectionStart, this.selectionEnd), w);
		else this.sayKey('Nothing to zoom to. Select an item, or set a region with w and e.');
	};

	/** The labels of the run, merged into one (design 18, T6): asks first, and which label is kept when they differ. */
	askMergeRun = $state<{ item: number; index: number; count: number; labels: string[]; join: boolean } | null>(null);

	private runInFile = () => {
		const run = this.selectedRun;
		const set = this.tierSets[this.tierSetIndex];
		const file = run && set?.tiers.find((t) => t.item === run.item);
		if (!run || !set || !file) return null;
		// the file's own numbers of the labels, which must be in a row in the lane as it is now
		const index = Number(run.intervals[0].id.split(':').pop());
		const live = runAt(this.edits, set.source, file, index, run.intervals.length);
		const same = live && live.every((iv, k) => iv.index === Number(run.intervals[k].id.split(':').pop()));
		return same ? { set, file, index, count: run.intervals.length, live: live! } : null;
	};

	startMergeRun = () => {
		if (!this.canChangeNow()) return;
		const r = this.runInFile();
		if (!r) {
			this.saveNote = { text: 'Not merged: the run changed. Select it again.', failed: true };
			return;
		}
		this.saveNote = null;
		const labels = runLabels(r.live);
		this.askMergeRun = { item: r.file.item, index: r.index, count: r.count, labels, join: labels.length > 1 && intervalLabelProblem(mergedRunLabel(r.live, 'join')) === null };
	};

	doMergeRun = (how: RunHow, asked: { item: number; index: number; count: number; labels: string[] }) => {
		if (this.saving) {
			this.saveNote = { text: 'Not merged: a save was under way. Merge again.', failed: true };
			return;
		}
		const r = this.runInFile();
		// What was answered is about the labels that were shown: if the run has changed since, say so.
		if (!r || r.index !== asked.index || r.count !== asked.count || runLabels(r.live).join('\u0000') !== asked.labels.join('\u0000')) {
			this.saveNote = { text: 'Not merged: the labels changed meanwhile.', failed: true };
			return;
		}
		const merged = mergeRun(this.edits, r.set.source, r.file, r.index, r.count, how);
		if (!merged) return;
		this.edits = merged;
		this.runTo = null;
		const iv = liveIntervals(merged, r.set.source, r.file).find((x) => x.index === r.index);
		const rate = this.timeline.sampleRate;
		this.selectedPoint = null;
		this.editingPoint = false;
		this.selectionStart = null;
		this.selectionEnd = null;
		this.intervalEnd = iv ? { start: Math.round(iv.t0 * rate), end: Math.round(iv.t1 * rate) } : null;
		// what is selected is the merged interval, whichever end of the run the selection was at (the other labels are gone)
		const tier = this.labelTiers.find((t) => t.item === r.file.item);
		const now = tier && this.intervalEnd ? [...tier.intervals, ...tier.empties].find((x) => x.start_sample === this.intervalEnd!.start) : undefined;
		this.selectedRef = now ? { item: r.file.item, id: now.id } : null;
	};

	/**
	 * Ctrl+left and Ctrl+right with a run selected (T6): every boundary of the run, and the two at its ends, `ms` earlier or later, in this
	 * lane only, as ONE step to undo. If any boundary cannot go (a neighbour, a landmark it would strand, the parent lane's edge), none
	 * does and the reason is said. A run that reaches the start of the lane or the end of the recording cannot be moved: those do not move.
	 */
	nudgeRun = (ms: number) => {
		const run = this.selectedRun;
		const rate = this.timeline.sampleRate;
		if (!run || !rate || !this.canChangeNow()) return;
		const delta = Math.round((ms * rate) / 1000);
		if (delta === 0) return;
		const bounds = [...run.intervals.map((x) => x.startBound), run.intervals[run.intervals.length - 1].endBound];
		if (bounds.some((b) => b === null)) {
			this.saveNote = { text: 'Not moved: the run touches the lane start or the recording end.', failed: true };
			return;
		}
		const before = this.edits;
		const refuse = (text: string) => {
			this.edits = before;
			this.saveNote = { text: `Not moved: ${text} Nothing was moved.`, failed: true };
		};
		// the boundary farthest on the way goes first, so that none of them is ever on another
		for (const b of (delta > 0 ? [...bounds].reverse() : bounds) as number[]) {
			const bd = this.labelTiers.find((t) => t.item === run.item)?.boundaries.find((x) => x.bound === b);
			if (!bd) return refuse('a boundary of the run is no longer there.');
			const to = bd.sample + delta;
			if (to < bd.lo || to > bd.hi) return refuse(`the boundary at ${this.msOf(bd.sample)} ms may go from ${this.msOf(bd.lo)} to ${this.msOf(bd.hi)} ms, and would be put at ${this.msOf(to)} ms.`);
			const moves = this.boundaryMoves(run.item, b, to, true);
			if (moves.length === 0) return refuse('a boundary of the run cannot be moved now.');
			this.edits = moveBoundaries(this.edits, moves);
		}
		this.edits = joinSteps(before, this.edits);
		// the run is the same labels, in other places
		const anchor = this.selectedRef;
		if (anchor && this.runTo) this.runTo = { ...this.runTo, edits: this.edits };
		const moved = this.selectedRun;
		if (moved) {
			const at = moved.intervals.find((x) => x.id === anchor?.id);
			// the cursor goes with the label that is selected, or its end mark would go (it is drawn only while the cursor is at its start)
			if (at) {
				this.seek(at.start_sample);
				this.intervalEnd = { start: at.start_sample, end: at.end_sample };
			}
			this.regionOfRun();
		}
	};

	// The Delete tool (design 18): what a click on something in the lane being edited asks. An interval asks the delete question, with the
	// merges as its other answers; a boundary asks about the two intervals it divides; a landmark asks the delete question.
	deleteClicks = $derived(this.editMode && this.currentTool === 'delete');

	/** The intervals before and after the one the delete question is about, for its other answers (an interval lane only). */
	mergeSides = $derived.by(() => {
		const t = this.askDelete?.plan.targets;
		const set = this.tierSets[this.tierSetIndex];
		if (!t || t.length !== 1 || t[0].kind !== 'interval' || !set) return { before: false, after: false };
		const file = set.tiers.find((x) => x.item === t[0].item);
		if (!file) return { before: false, after: false };
		return { before: pairBefore(this.edits, set.source, file, t[0].index) !== null, after: pairAfter(this.edits, set.source, file, t[0].index) !== null };
	});

	/** The delete question's other answers: merge the interval with the one before it, or the one after. */
	mergeFromDelete = (side: 'before' | 'after') => {
		const t = this.askDelete?.plan.targets;
		const set = this.tierSets[this.tierSetIndex];
		this.askDelete = null;
		if (!t || t.length !== 1 || !set || this.saving) return;
		const file = set.tiers.find((x) => x.item === t[0].item);
		if (!file) return;
		const first = side === 'after' ? t[0].index : pairBefore(this.edits, set.source, file, t[0].index)?.first.index;
		if (first === undefined) return;
		this.startMerge(t[0].item, first, true);
	};

	/** A click on a boundary of the lane being edited, in the Delete tool: asks about merging the two intervals it divides. */
	askBoundary = (item: number, sample: number) => {
		if (!this.deleteClicks || item !== this.editLane || !this.canDeleteNow()) return;
		const set = this.tierSets[this.tierSetIndex];
		const file = set?.tiers.find((t) => t.item === item);
		if (!set || !file) return;
		const pair = pairAt(this.edits, set.source, file, sample, this.timeline.sampleRate);
		if (!pair) {
			this.saveNote = { text: 'No boundary there to remove.', failed: false };
			return;
		}
		this.startMerge(item, pair.first.index, true);
	};

	// The Select tool (design 18, with what Adjust was): every boundary and landmark of the lane being edited has a handle; a double-click or a right click on a label, a boundary or a
	// landmark, or Enter on the selected one, opens its properties, which are its label and its time or times (tiers/properties.ts).
	selectEdits = $derived(this.editMode && this.currentTool === 'select');
	properties = $state<{ subject: PropertiesSubject; item: number; id: string | null; index: number; view?: { start: number | null; end: number | null } } | null>(null);
	propertiesError = $state<string | null>(null);

	/** What a label or a landmark is now, as the dialog shows it, from the live state; null when it is no longer there. */
	private propertiesSubject = (item: number, id: string | null, index: number): PropertiesSubject | null => {
		const rate = this.timeline.sampleRate;
		if (!rate) return null;
		if (id === null) {
			const tier = this.pointTiers.find((t) => t.item === item);
			const at = tier ? tier.points.findIndex((x) => x.index === index) : -1;
			const h = tier && at >= 0 ? this.landmarkAt(tier, at) : null;
			return tier && h ? { kind: 'point', lane: tier.name, label: h.text, begin: h.sample, end: null, beginRoom: { lo: h.lo, hi: h.hi }, endRoom: null, sampleRate: rate } : null;
		}
		const lane = this.labelTiers.find((t) => t.item === item);
		const iv = lane && [...lane.intervals, ...lane.empties].find((x) => x.id === id);
		if (!lane || !iv) return null;
		const room = (b: number | null) => {
			const bd = b === null ? undefined : lane.boundaries.find((x) => x.bound === b);
			return bd ? { lo: bd.lo, hi: bd.hi } : null;
		};
		// the edge of the lane (the start of the lane, the end of the recording) cannot move, but the inside of the interval can be cut:
		// then the edge has all of the inside to go to, and what it leaves over is a new interval with no label
		const inside = iv.end_sample - iv.start_sample > 1 ? { lo: iv.start_sample + 1, hi: iv.end_sample - 1 } : null;
		const beginCuts = iv.startBound === null && inside !== null;
		const endCuts = iv.endBound === null && inside !== null;
		const held = this.linkRules ? parentOf(this.linkRules, this.containLanes, lane.name, iv.start_sample / rate, iv.end_sample / rate, iv.label) : null;
		const parent = held ? { lane: held.lane, intervals: held.near.map((x) => ({ label: x.label, begin: Math.round(x.start * rate), end: Math.round(x.end * rate) })) } : null;
		return { kind: 'interval', lane: lane.name, label: iv.label, begin: iv.start_sample, end: iv.end_sample, parent, beginRoom: beginCuts ? inside : room(iv.startBound), endRoom: endCuts ? inside : room(iv.endBound), beginCuts, endCuts, sampleRate: rate };
	};

	openProperties = () => {
		if (this.refuseRun('open its properties')) return;
		if (!this.canChangeNow()) return;
		let pick: { item: number; id: string | null; index: number } | null = null;
		if (this.selectedPoint) {
			if (this.selectedPoint.item === this.editLane) pick = { item: this.selectedPoint.item, id: null, index: this.selectedPoint.index };
			else {
				this.saveNote = { text: 'Click the lane name to edit it first.', failed: false };
				return;
			}
		} else {
			const hit = this.selectedInterval();
			if (hit && hit.lane.item === this.editLane) pick = { item: hit.lane.item, id: hit.iv.id, index: 0 };
		}
		const subject = pick ? this.propertiesSubject(pick.item, pick.id, pick.index) : null;
		if (!pick || !subject) {
			this.saveNote = { text: 'Click an item in the lane being edited.', failed: false };
			return;
		}
		this.properties = { subject, ...pick };
		this.propertiesError = null;
	};

	/**
	 * A label in View (W156): its Properties to read and play, nothing to change. `view` has the boundaries of its two ends
	 * that divide it from a neighbour, to be opened from there; the cursor stays where it is.
	 */
	viewProperties = (tier: (ViewController['labelTiers'])[number], iv: { id: string; start_sample: number; end_sample: number }) => {
		const subject = this.propertiesSubject(tier.item, iv.id, 0);
		if (!subject) return;
		this.lookAt(tier.name, tier.item);
		this.intervalEnd = { start: iv.start_sample, end: iv.end_sample };
		this.selectedRef = { item: tier.item, id: iv.id };
		this.selectedPoint = null;
		const all = [...tier.intervals, ...tier.empties];
		const divides = (sample: number) => {
			const bd = tier.boundaries.find((b) => b.sample === sample);
			return bd && all.some((x) => x.endBound === bd.bound) && all.some((x) => x.startBound === bd.bound) ? sample : null;
		};
		this.propertiesError = null;
		this.properties = { subject, item: tier.item, id: iv.id, index: 0, view: { start: divides(iv.start_sample), end: divides(iv.end_sample) } };
	};

	/** From the label's dialog in View to the two cards of one of its boundaries. */
	viewBoundary = async (sample: number) => {
		const item = this.properties?.item;
		this.closeProperties();
		await tick(); // the dialog gives the focus back first: the popup closes when the focus leaves it
		const tier = this.labelTiers.find((t) => t.item === item);
		if (tier) this.openBoundary(tier, sample);
	};

	closeProperties = () => {
		this.properties = null;
		this.propertiesError = null;
	};

	/** OK in the properties dialog: the label and the edges that changed, as ONE step to undo; refused, with the reason, if they cannot be. */
	commitProperties = (v: PropertiesValues) => {
		const p = this.properties;
		const set = this.tierSets[this.tierSetIndex];
		const rate = this.timeline.sampleRate;
		if (!p || p.view || !set || !rate) return;
		if (this.saving) {
			this.propertiesError = 'Saving your edits. Try again in a moment.';
			return;
		}
		// the room and the label are asked again of the page as it is now: what the dialog was opened on may have changed under it
		const now = this.propertiesSubject(p.item, p.id, p.index);
		if (!now) {
			this.propertiesError = `That ${p.id === null ? 'landmark' : 'label'} is no longer there.`;
			return;
		}
		const why = propertiesProblem(now, v);
		if (why) {
			this.propertiesError = why;
			return;
		}
		const ch = propertiesChange(now, v);
		if (ch.label === null && ch.begin === null && ch.end === null) {
			this.closeProperties();
			return;
		}
		// everything that is to be done is worked out first, so that it is all done or none of it is
		type Plan = (e: Edits) => Edits;
		const plan: Plan[] = [];
		let cutPiece: Ref | null = null; // the piece a cut at the start of the lane makes: it is the label now, and what is selected
		if (p.id === null) {
			const ref = { source: set.source, item: p.item, index: p.index };
			const file = p.index < 0 ? undefined : set.point_tiers.find((t) => t.item === p.item)?.points[p.index - 1];
			if (p.index > 0 && !file) {
				this.propertiesError = 'That landmark is no longer there.';
				return;
			}
			const text = file?.text ?? '';
			const at = file?.t_s ?? 0;
			if (ch.label !== null) plan.push((e) => (p.index < 0 ? nameInserted(e, ref, ch.label!) : setLabel(e, ref, text, ch.label!)));
			if (ch.begin !== null) plan.push((e) => movePoint(e, ref, at, p.index > 0 && ch.begin === Math.round(at * rate) ? at : ch.begin! / rate));
		} else {
			const lane = this.labelTiers.find((t) => t.item === p.item);
			const iv = lane && [...lane.intervals, ...lane.empties].find((x) => x.id === p.id);
			const meta = this.labelMeta[p.id];
			if (!lane || !iv || (ch.label !== null && !meta)) {
				this.propertiesError = 'That label is no longer there.';
				return;
			}
			const file = set.tiers.find((t) => t.item === p.item);
			const cutBegin = ch.begin !== null && !!now.beginCuts;
			const cutEnd = ch.end !== null && !!now.endCuts;
			if ((cutBegin || cutEnd) && !file) {
				this.propertiesError = 'That label is no longer there.';
				return;
			}
			// the label goes on the interval that has the label's own edges: the one cut off at the start of the lane is not it
			if (ch.label !== null && meta && !cutBegin) plan.push((e) => (meta.ref.index < 0 ? nameInserted(e, meta.ref, ch.label!) : setLabel(e, meta.ref, meta.original, ch.label!)));
			// an edge is moved in this lane only: the dialog says so
			for (const [bound, sample, cuts] of [[iv.startBound, ch.begin, cutBegin], [iv.endBound, ch.end, cutEnd]] as const) {
				if (sample === null || cuts) continue;
				const moves = bound === null ? [] : this.boundaryMoves(p.item, bound, sample, true);
				if (moves.length === 0) {
					this.propertiesError = 'That edge cannot be moved now.';
					return;
				}
				plan.push((e) => moveBoundaries(e, moves));
			}
			// an edge at the edge of the lane cuts instead: the end first (the interval keeps its label and its place), then the begin
			// (what is before it stays with no label, and the label goes to the piece the cut makes)
			const piece = minPieceSeconds(rate);
			if (cutEnd && file) {
				plan.push((e) => {
					const cut = splitInterval(e, set.source, file, ch.end! / rate, piece);
					if (!cut) throw new CutError(splitProblem(e, set.source, file, ch.end! / rate, piece) ?? 'There is nothing to cut there.');
					return cut.edits;
				});
			}
			if (cutBegin && file) {
				plan.push((e) => {
					const cut = splitInterval(e, set.source, file, ch.begin! / rate, piece);
					if (!cut) throw new CutError(splitProblem(e, set.source, file, ch.begin! / rate, piece) ?? 'There is nothing to cut there.');
					const edits = meta ? setLabel(cut.edits, meta.ref, meta.original, '') : cut.edits;
					cutPiece = cut.ref;
					return nameInserted(edits, cut.ref, (ch.label ?? iv.label).trim());
				});
			}
		}
		try {
			this.edits = inOneStep(this.edits, (e) => plan.reduce((x, step) => step(x), e));
		} catch (why) {
			// a cut that cannot be made: nothing was done (anything else that was thrown is a bug, and is not hidden)
			if (!(why instanceof CutError)) throw why;
			this.propertiesError = `Not cut: ${why.message}`;
			return;
		}
		// a cut at the start of the lane leaves the old interval as the part before it: the label, and the selection, are on the new piece
		const wasSelected = p.id !== null && this.selectedRef?.id === p.id;
		if (cutPiece && wasSelected) this.selectedRef = { item: p.item, id: `${set.source}:${p.item}:${(cutPiece as Ref).index}` };
		// the selected interval's end mark follows the edges it now has
		if (wasSelected) this.intervalEnd = { start: ch.begin ?? now.begin, end: ch.end ?? (now.end as number) };
		this.closeProperties();
	};

	/** A click on an interval or a landmark of the lane being edited, in the Delete tool (the lane has selected it): asks. */
	deleteAfterClick = () => {
		if (this.deleteClicks) this.deleteSelected();
	};

	doMerge = (index: number, item: number, how: MergeHow, asked?: { first: string; second: string }) => {
		const set = this.tierSets[this.tierSetIndex];
		const file = set?.tiers.find((t) => t.item === item);
		if (!set || !file || this.saving) return;
		// What the reader answered is about the two labels they were shown: if the pair has changed since, say so.
		const now = pairAfter(this.edits, set.source, file, index);
		if (asked && (!now || now.first.text.trim() !== asked.first || now.second.text.trim() !== asked.second)) {
			this.saveNote = { text: 'Not merged: the intervals changed meanwhile.', failed: true };
			return;
		}
		const merged = mergeIntervals(this.edits, set.source, file, index, how);
		if (!merged) return;
		this.edits = merged;
		// the interval stays selected, now as long as both were
		const iv = liveIntervals(merged, set.source, file).find((x) => x.index === index);
		const rate = this.timeline.sampleRate;
		this.selectedPoint = null;
		this.editingPoint = false;
		this.intervalEnd = iv ? { start: Math.round(iv.t0 * rate), end: Math.round(iv.t1 * rate) } : null;
	};

	/** The selected interval or landmark, as something to copy (View mode too, in any lane). */
	copySelected = () => {
		if (this.refuseRun('copy it')) return;
		const set = this.tierSets[this.tierSetIndex];
		if (!set) return;
		const rate = this.timeline.sampleRate;
		let made: Clip | { problem: string } | null = null;
		if (this.selectedRef) {
			const tier = this.labelTiers.find((t) => t.item === this.selectedRef!.item);
			const iv = tier && [...tier.intervals, ...tier.empties].find((x) => x.id === this.selectedRef!.id);
			if (iv) made = copyInterval({ t0: iv.start_sample / rate, t1: iv.end_sample / rate, text: iv.label });
		} else if (this.selectedPoint) {
			const p = this.pointTiers.find((t) => t.item === this.selectedPoint!.item)?.points.find((x) => x.index === this.selectedPoint!.index);
			if (p) made = copyPoint(p.text);
		}
		if (!made) {
			this.saveNote = { text: 'Select an item to copy it.', failed: false };
			return;
		}
		if ('problem' in made) {
			this.saveNote = { text: `Not copied: ${made.problem}`, failed: true };
			return;
		}
		this.clip = made;
		this.saveNote = { text: made.kind === 'interval' ? `Copied "${made.label}" (${(made.duration * 1000).toFixed(0)} ms).` : `Copied the landmark "${made.label}".`, failed: false };
	};

	/** Ctrl+X: the selected label or landmark, in the lane being edited, is copied and taken out of it (one Undo). */
	cutSelected = () => {
		if (this.refuseRun('cut it')) return;
		if (!this.canChangeNow()) return;
		const set = this.tierSets[this.tierSetIndex];
		if (!set) return;
		const pick = this.selectedRef ? { item: this.selectedRef.item } : this.selectedPoint ? { item: this.selectedPoint.item } : null;
		if (!pick) {
			this.saveNote = { text: 'Select an item to cut it.', failed: false };
			return;
		}
		if (pick.item !== this.editLane) {
			this.saveNote = { text: 'Click the lane name to edit it first.', failed: false };
			return;
		}
		if (this.selectedRef) {
			const file = set.tiers.find((t) => t.item === this.selectedRef!.item);
			if (!file) return;
			const done = cutInterval(this.edits, set.source, file, Number(this.selectedRef.id.split(':').pop()));
			if ('problem' in done) {
				this.saveNote = { text: `Not cut: ${done.problem}`, failed: true };
				return;
			}
			this.clip = done.clip;
			this.edits = done.edits;
			this.justAdded = null;
			this.saveNote = { text: `Cut "${done.clip.label}" (${(done.clip.duration * 1000).toFixed(0)} ms). The interval stays, unlabeled.`, failed: false };
			return;
		}
		const lane = this.pointTiers.find((t) => t.item === this.selectedPoint!.item);
		const p = lane?.points.find((x) => x.index === this.selectedPoint!.index);
		if (!lane || !p) return;
		const done = cutPoint(this.edits, { source: set.source, item: lane.item, index: p.index }, p.text);
		if ('problem' in done) {
			this.saveNote = { text: `Not cut: ${done.problem}`, failed: true };
			return;
		}
		this.clip = done.clip;
		this.edits = done.edits;
		this.justAdded = null;
		this.selectedPoint = null;
		this.editingPoint = false;
		this.saveNote = { text: `Cut the landmark "${done.clip.label}".`, failed: false };
	};

	pasteHere = () => {
		if (this.refuseRun('paste over it')) return;
		if (!this.canChangeNow()) return;
		const set = this.tierSets[this.tierSetIndex];
		if (!set) return;
		if (!this.clip) {
			this.saveNote = { text: 'Nothing copied yet. Select an item and press Ctrl+C.', failed: false };
			return;
		}
		const rate = this.timeline.sampleRate;
		if (this.clip.kind === 'point') {
			const lane = this.pointTiers.find((t) => t.item === this.editLane);
			if (!lane) {
				this.saveNote = { text: 'Landmarks paste into a landmark lane. Click one, then place the cursor.', failed: false };
				return;
			}
			if (this.cursorSample === null) {
				this.saveNote = { text: 'Click the waveform to place the landmark.', failed: false };
				return;
			}
			const why =
				labelProblem(this.clip.label) ??
				insertProblem({ rules: this.linkRules, lanes: this.containLanes, lane: lane.name, sample: this.cursorSample, sampleRate: rate, endSample: lastSampleInside(set.xmax_s, rate) });
			if (why) {
				this.saveNote = { text: `Not pasted: ${why}`, failed: true };
				return;
			}
			const ref = { source: set.source, item: lane.item, index: nextInsertIndex(this.edits, set.source, lane.item) };
			this.edits = insertPoint(this.edits, ref, this.cursorSample / rate, this.clip.label);
			this.justAdded = null;
			this.selectedRef = null;
			this.intervalEnd = null;
			this.selectedPoint = { item: lane.item, index: ref.index };
			this.saveNote = { text: `Pasted the landmark "${this.clip.label}".`, failed: false };
			return;
		}
		const lane = this.labelTiers.find((t) => t.item === this.editLane);
		const file = set.tiers.find((t) => t.item === this.editLane);
		if (!lane || !file) {
			this.saveNote = { text: 'Intervals paste into an interval lane. Click one, then the interval.', failed: false };
			return;
		}
		// the selected interval if it is in this lane, else the one under the cursor
		const all = [...lane.intervals, ...lane.empties];
		if (this.selectedRef && this.selectedRef.item !== lane.item) {
			this.saveNote = { text: 'The selection is in another lane. Click an interval in the lane being edited.', failed: false };
			return;
		}
		const here =
			(this.selectedRef ? all.find((x) => x.id === this.selectedRef!.id) : undefined) ??
			(this.cursorSample === null ? undefined : all.find((x) => x.start_sample <= this.cursorSample! && this.cursorSample! < x.end_sample));
		if (!here) {
			this.saveNote = { text: 'Click the interval to paste into, or place the cursor in it.', failed: false };
			return;
		}
		const index = Number(here.id.split(':').pop());
		const done = pasteInterval(this.edits, set.source, file, index, this.clip, rate);
		if ('problem' in done) {
			this.saveNote = { text: `Not pasted: ${done.problem}`, failed: true };
			return;
		}
		if (done.edits === this.edits) {
			this.saveNote = { text: `Nothing pasted: that interval already has "${this.clip.label}".`, failed: false };
			return;
		}
		this.edits = done.edits;
		this.justAdded = null;
		const iv = liveIntervals(done.edits, set.source, file).find((x) => x.index === index);
		this.lookAt(lane.name, lane.item);
		this.selectedPoint = null;
		this.editingPoint = false;
		this.selectedRef = { item: lane.item, id: here.id };
		this.intervalEnd = iv ? { start: Math.round(iv.t0 * rate), end: Math.round(iv.t1 * rate) } : null;
		const what = done.how === 'label' ? 'the label' : done.how === 'label and length' ? `the label and its length (${(this.clip.duration * 1000).toFixed(0)} ms), the rest left unlabeled` : 'the label (the interval is no longer than the copy)';
		this.saveNote = { text: `Pasted "${this.clip.label}": ${what}.`, failed: false };
	};

	// Insert a landmark. In Edit mode, in the landmark lane being edited, at the cursor; its name is typed straight
	// away (Escape drops the landmark again), and a place the rules forbid is refused with the reason.
	insertLandmark = () => {
		if (!this.editMode || this.saving || this.editingId !== null || this.editingPoint || this.askReplace !== null || this.askWide !== null || this.askDelete !== null || this.askMerge !== null || this.askMergeRun !== null) return;
		const set = this.tierSets[this.tierSetIndex];
		const lane = this.pointTiers.find((t) => t.item === this.editLane);
		if (!set || !lane) {
			this.saveNote = { text: 'Click a landmark lane name, then place the cursor.', failed: false };
			return;
		}
		if (this.cursorSample === null) {
			this.saveNote = { text: 'Click the waveform to place the landmark.', failed: false };
			return;
		}
		const rate = this.timeline.sampleRate;
		const why = insertProblem({ rules: this.linkRules, lanes: this.containLanes, lane: lane.name, sample: this.cursorSample, sampleRate: rate, endSample: lastSampleInside(set.xmax_s, rate) });
		if (why) {
			this.saveNote = { text: `Not added: ${why}`, failed: true };
			return;
		}
		this.saveNote = null;
		this.keepCursorInView();
		const ref = { source: set.source, item: lane.item, index: nextInsertIndex(this.edits, set.source, lane.item) };
		this.edits = insertPoint(this.edits, ref, this.cursorSample / rate, '?');
		this.selectedRef = null;
		this.intervalEnd = null;
		this.selectedPoint = { item: lane.item, index: ref.index };
		this.justAdded = { kind: 'point', item: lane.item, index: ref.index };
		this.popupSerial++;
		this.editingPoint = true;
	};

	canDeleteNow = (): boolean => {
		return this.editMode && !this.saving && this.editingId === null && !this.editingPoint && this.pairPopup === null && this.askReplace === null && this.askWide === null && this.askDelete === null && this.askMerge === null && this.askMergeRun === null && this.askConflict === null;
	};

	/** Ask whether to delete these (in the lane being edited); `otherLanes` matches elsewhere are left, and said so. */
	requestDelete = (picks: DeletePick[], otherLanes = 0, step: { after: string | null } | null = null) => {
		if (!this.canDeleteNow()) return;
		const ctx = this.deleteContext();
		if (!ctx) return;
		const plan = planDelete(ctx, picks);
		if (plan.targets.length === 0) {
			this.saveNote = { text: plan.refused > 0 ? 'Nothing deleted: a lane keeps its last interval, and a deleted item cannot be deleted again.' : 'Nothing to delete.', failed: false };
			return;
		}
		this.saveNote = null;
		this.askDelete = { plan, otherLanes, step };
	};

	doDelete = (withLinked: boolean) => {
		const ask = this.askDelete;
		this.askDelete = null;
		const ctx = this.deleteContext();
		if (!ask || !ctx || this.saving) return;
		this.edits = applyDelete(ctx, ask.plan, withLinked);
		// what was selected may be gone: nothing is selected, and the cursor stays where it was
		this.selectedRef = null;
		this.selectedPoint = null;
		this.intervalEnd = null;
		this.editingPoint = false;
		if (ask.step) this.stepFrom(ask.step.after);
	};

	/** The selected interval or landmark (Delete key). */
	deleteSelected = () => {
		if (this.refuseRun('delete it')) return;
		if (!this.canDeleteNow()) return;
		const pick: DeletePick | null = this.selectedRef
			? { item: this.selectedRef.item, kind: 'interval', index: Number(this.selectedRef.id.split(':').pop()) }
			: this.selectedPoint
				? { item: this.selectedPoint.item, kind: 'point', index: this.selectedPoint.index }
				: null;
		if (!pick) {
			this.saveNote = { text: 'Select an item, then press Delete.', failed: false };
			return;
		}
		if (pick.item !== this.editLane) {
			this.saveNote = { text: 'Click the lane name to edit it first.', failed: false };
			return;
		}
		this.requestDelete([pick]);
	};

	/** The find bar's Delete: the current match, then on to the next. */
	deleteMatch = () => {
		if (!this.canDeleteNow()) return;
		const here = this.matches.find((m) => matchKey(m) === this.currentKey);
		if (!here) {
			this.saveNote = { text: 'Step to a match first.', failed: false };
			return;
		}
		if (here.item !== this.editLane) {
			this.saveNote = { text: 'Click the lane name to edit it first.', failed: false };
			return;
		}
		// on to the match after it, which is the one after the match before it once this one is gone (the cursor
		// cannot say: the next match may begin at the same instant, in another lane)
		const at = this.matches.findIndex((m) => matchKey(m) === this.currentKey);
		this.requestDelete([this.pickOf(here)], 0, { after: at > 0 ? matchKey(this.matches[at - 1]) : null });
	};

	/** The find bar's Delete all: every match in the lane being edited. */
	deleteMatches = () => {
		if (!this.canDeleteNow()) return;
		const mine = this.matches.filter((m) => m.item === this.editLane);
		if (mine.length === 0) {
			this.saveNote = { text: this.matches.length > 0 ? `Nothing to delete in ${this.laneName(this.editLane) ?? 'this lane'}. The ${this.matches.length} ${this.matches.length === 1 ? 'match is' : 'matches are'} in other lanes. Click a lane name to edit it.` : 'Nothing matches.', failed: false };
			return;
		}
		this.requestDelete(mine.map(this.pickOf), this.matches.length - mine.length);
	};

	/** Go to the match after the one with this key (null: the first match), as a step forward from it would. */
	stepFrom = (after: string | null) => {
		const r = after === null ? (this.matches.length > 0 ? { match: this.matches[0], wrapped: false } : null) : stepMatch(this.matches, { key: after, sample: this.cursorSample ?? 0 }, 1);
		if (!r) return;
		this.searchNote = r.wrapped ? 'started again from the beginning' : null;
		this.goToMatch(r.match);
	};

	issuesOf = (lanes: CheckLane[]): Disagreement[] => {
		const rules = this.linkRules;
		const rate = this.timeline.sampleRate;
		if (!rules || !rate || lanes.length < 2) return [];
		const tol = Math.round((rules.same_instant_ms / 1000) * rate);
		return disagreements(pairsOf({ bases: rules.bases, nests: rules.nests, siblings: rules.siblings, infer: rules.infer }, lanes, tol), lanes, tol);
	};

	/** The disagreements of one annotation file, as its edits leave it: the file a save is for, which may not be on show. */
	nestingIssuesFor = (source: string): Disagreement[] => {
		const set = this.tierSets.find((x) => x.source === source);
		if (!set) return [];
		return set === this.tierSets[this.tierSetIndex] ? this.nestingIssues : this.issuesOf(this.checkLanesOf(this.labelTiersFor(set)));
	};

	openNesting = () => {
		this.nestingOpen = true;
		if (this.nestingAt === null && this.nestingIssues.length > 0) this.stepNesting(1);
	};

	closeNesting = () => {
		this.nestingOpen = false;
	};

	/** Go to a disagreement as to a search result: the interval after its boundary is selected, the cursor is on the boundary. */
	goToIssue = (d: Disagreement) => {
		const tier = this.labelTiers.find((t) => t.name === d.parent);
		const iv = tier ? [...tier.intervals, ...tier.empties].find((x) => x.startBound === d.bound) : undefined;
		this.nestingAt = issueKey(d);
		if (tier) this.lookAt(tier.name, tier.item);
		else this.setActiveTier(d.parent);
		this.selectedPoint = null;
		this.editingPoint = false;
		if (tier && iv) {
			this.selectedRef = { item: tier.item, id: iv.id };
			this.intervalEnd = { start: d.sample, end: iv.end_sample };
			if (this.editMode) this.chooseEditLane(tier.item);
		}
		let tl = this.timeline;
		if (this.nestingZoom) tl = zoomAroundPoint(tl, d.sample, this.laneWidth, 0.1);
		const before: NavState = { timeline: this.timeline, cursorSample: this.cursorSample ?? 0, selectionStart: this.selectionStart, selectionEnd: this.selectionEnd };
		this.applyNav(moveCursorSamples({ ...before, timeline: tl, cursorSample: d.sample }, 0, this.laneWidth), before.cursorSample);
	};

	stepNesting = (direction: 1 | -1) => {
		if (this.editingId !== null || this.editingPoint) {
			this.saveNote = { text: 'Finish the label being edited first.', failed: false };
			return;
		}
		const r = stepMatch(this.nestingMatches, { key: this.nestingAt === null ? null : matchKey({ kind: 'interval', item: this.nestingMatches.find((m) => m.id === this.nestingAt)?.item ?? 0, id: this.nestingAt }), sample: this.cursorSample ?? 0 }, direction);
		if (!r) return;
		const d = this.nestingIssues.find((x) => issueKey(x) === r.match.id);
		if (d) this.goToIssue(d);
	};

	nestingSummary = (): string => {
		const n = this.nestingIssues.length;
		if (n === 0) return 'Nested lanes agree.';
		const i = this.nestingCurrent ? this.nestingIssues.indexOf(this.nestingCurrent) + 1 : 0;
		return i > 0 ? `${i} of ${n} disagreements` : `${n} ${n === 1 ? 'disagreement' : 'disagreements'}`;
	};

	stepSearch = (direction: 1 | -1) => {
		if (this.editingId !== null || this.editingPoint) {
			this.saveNote = { text: 'Finish the label being edited first.', failed: false };
			return;
		}
		const r = stepMatch(this.matches, { key: this.currentKey, sample: this.cursorSample ?? 0 }, direction);
		if (!r) return;
		this.searchNote = r.wrapped ? (direction === 1 ? 'started again from the beginning' : 'started again from the end') : null;
		this.goToMatch(r.match);
	};

	stepTier = (name: string | null, direction: number, item?: number) => {
		if (!name) return;
		this.setActiveTier(name, item);
		const target = stepStops(this.tierStopsByName[name] ?? [], this.cursorSample ?? -1, direction);
		if (target !== null) this.seek(target);
	};

	/** Whether a tier can move from where the cursor is, for the button state. */
	canStep = (name: string, direction: number): boolean => {
		return stepStops(this.tierStopsByName[name] ?? [], this.cursorSample ?? -1, direction) !== null;
	};

	/**
	 * Adopt a measured width, and keep the view valid against it.
	 *
	 * Re-clamping matters on a resize: a window made narrower leaves
	 * viewStartSample past the new maximum, and without this the view would
	 * sit beyond the end of the signal until the next scroll nudged it back.
	 */
	setLaneWidth = (px: number) => {
		if (px <= 0 || px === this.laneWidth) return;

		// A view that was showing the whole signal should still be showing the
		// whole signal afterwards. Re-clamping alone would not do that: it
		// only lowers the zoom cap, so a wider lane would leave the old,
		// tighter samples-per-pixel in place and quietly stop showing the end.
		// This also covers the first measurement, when the analysis may have
		// landed while the lane was still the placeholder width.
		const spanned = this.timeline.samplesPerPixel * this.laneWidth;
		const wasWhole =
			this.timeline.viewStartSample === 0 && spanned >= this.timeline.totalSamples;

		this.laneWidth = px;
		this.timeline = wasWhole
			? createTimeline(this.timeline.sampleRate, this.timeline.totalSamples, px)
			: clampScroll(clampZoom(this.timeline, px), px);
	};

	seek = (sample: number, live = false) => {
		this.cursorSample = sample;
		if (!this.selected) return;
		// No track reads the slice: nothing is asked for (and a track shown later asks, see below).
		if (!needsSlice(this.shown, this.pinned.size > 0)) return;

		// The window must lie entirely inside the signal. Within half a window
		// of either end there is simply no spectrum - the Motif xkl declined
		// the same way - so say so quietly instead of spending a round trip to
		// be told, and instead of dressing an ordinary edge as a red error.
		// This is how the arrow keys surfaced it: they stepped a whole window
		// and landed exactly on the ends (now a quarter, but repeated steps still reach them).
		if (!sliceWindowFits(sample, this.SLICE_WINDOW_MS, this.timeline.sampleRate, this.timeline.totalSamples)) {
			if (this.sliceTimer !== null) clearTimeout(this.sliceTimer);
			this.sliceToken++;
			this.slice = null;
			this.sliceNote = `No spectrum within ${(this.SLICE_WINDOW_MS / 2).toFixed(1)} ms of an end: a ${this.SLICE_WINDOW_MS} ms window would run off the signal.`;
			return;
		}

		if (this.sliceTimer !== null) clearTimeout(this.sliceTimer);
		const wait = live ? Math.max(0, this.LIVE_SLICE_MS - (performance.now() - this.lastSliceAt)) : 120;
		this.sliceTimer = setTimeout(() => this.requestSlice(sample), wait);
	};

	requestSlice = async (sample: number) => {
		if (!this.selected) return;
		// Responses can arrive out of order; only the newest may be shown, or
		// a slow early request would overwrite a fast later one and the
		// readout would disagree with the cursor.
		const token = ++this.sliceToken;
		this.lastSliceAt = performance.now();
		const ms = sampleToMs(this.timeline, sample);
		const want = (representation: string, extra: Record<string, unknown> = {}) =>
			spectralSlice(this.selected!, ms, {
				window_ms: this.SLICE_WINDOW_MS,
				representation,
				...extra
			});
		try {
			// Every curve for one cursor position, in parallel. The service
			// returns one representation per call, and at 17 KB and 20 ms,
			// debounced, three requests are cheaper than widening its contract
			// - and it decodes the PCM once, cached by digest, so only the
			// analysis is repeated.
			const showSmoothed = this.envelopeShown.smoothed;
			const showLpc = this.envelopeShown.lpc;
			const [smoothed, lpc, dft] = await Promise.all([
				showSmoothed ? want('smoothed') : Promise.resolve(null),
				showLpc ? want('lpc', { lpc_coefficients: this.lpcCoefficients }) : Promise.resolve(null),
				want('dft')
			]);
			if (token === this.sliceToken) {
				// One curve is the authority on peaks, f0 and rms; the DFT
				// call returns no peaks at all. With both envelopes up it is
				// the LPC one, because the pole model's maxima ARE its formant
				// estimates - that is what you turned it on to read - and the
				// formant lane says which representation it listed.
				this.slice = lpc ?? smoothed ?? dft;
				this.smoothedSlice = smoothed;
				this.lpcSlice = lpc;
				this.dftSlice = dft;
				this.sliceNote = null;
				this.error = null;
			}
		} catch (e) {
			if (token !== this.sliceToken) return;
			this.slice = null;
			// The service remains the authority on what it will analyse. If
			// its rule and ours ever drift, a 400 degrades to the quiet note
			// rather than to a red error.
			if (e instanceof ApiError && e.status === 400) {
				this.sliceNote = e.message.replace(/^400:\s*/, '');
				this.error = null;
			} else {
				this.sliceNote = null;
				this.error = String(e);
			}
		}
	};

	/**
	 * Every lane reserves the same name column, so sampleToX(t, n) lands on the
	 * same screen pixel in all of them. Wide enough for the time lane's
	 * "TIME: 5400000 ms" at its longest, since that column is a readout and
	 * not only a label. Held here rather than in the lanes
	 * because it is a property of the page, not of any one lane, and getting it
	 * wrong misaligns the time axis from the waveform it is labelling.
	 */
	GUTTER_PX = 148;


	selected = $state<string | null>(null);

	/** The recording a view put back from the workspace was on, when it is not in the folder any more. */
	missing = $state<string | null>(null);

	/** What a view put back from the workspace is to take on as its recording loads: its place and zoom, and its cursor. */
	restore: CardState | null = null;
	/** The annotation level it was looking at, until its annotations have been read (what the workspace keeps meanwhile). */
	restoredLevel: string | null = null;

	/** Puts this view back as the workspace had it: on its recording, and taking its level, place, zoom and cursor as that loads. */
	putBack = (c: CardState) => {
		this.restore = c;
		this.restoredLevel = c.level;
		this.selected = c.recording;
	};

	error = $state<string | null>(null);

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
	laneWidth = $state(900);

	/**
	 * The view controller owns the TimelineState. Lanes receive it and report interactions back through callbacks; none of them mutates it.
	 *
	 * That one-way flow is what stops wavesurfer's internal zoom and ours from chasing each other, and it is why every lane on the page is
	 * looking at the same numbers rather than each deriving its own.
	 *
	 * This is not a component, so W17 does not bind it; the components that draw it import nothing from SvelteKit.
	 */
	timeline = $state<TimelineState>(createTimeline(16000, 16000, 1000));

	/** The manifest's rate, kept apart from the timeline so the decode effect
	 *  does not re-run when the view moves. */
	pcmRate = $state(0);

	cursorSample = $state<number | null>(null);

	// w and e in the original: the ends of the selected region.
	selectionStart = $state<number | null>(null);

	selectionEnd = $state<number | null>(null);

	get helpOpen() {
		return this.app.helpOpen;
	}
	set helpOpen(v: boolean) {
		this.app.helpOpen = v;
	}

	/**
	 * The tracks shown (design 15, §4): the waveform always, and any of the rest. A hidden track is not drawn and does
	 * not ask for anything (the energy and F0 contours below, the slice in seek, the spectrogram by not being there).
	 * It starts as the settings file says and is the person's after that; for now it is the page's, and later the view's.
	 */
	shown = $state<Shown>(allTracks());

	tracksMenuOpen = $state(false);

	/** A popup of the toolbar is open: its keys (Escape, the arrows) are the popup's, not the page's. */
	toolbarPopupOpen = $state(false);

	/** The settings default is applied once, so a later read of the file (when focus returns) does not undo a choice. */
	tracksDefaulted = false;

	/** What a key that needed a hidden track said, until the next key or a few seconds. */
	keyMessage = $state<string | null>(null);

	keyMessageTimer: ReturnType<typeof setTimeout> | null = null;

	showTrack = (track: Track) => {
		if (!this.shown.has(track)) this.shown = toggleTrack(this.shown, track);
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
	gramRangeDb = $state(50);

	gramShiftDb = $state(0);

	gramLevels = $state(0);

	gramGamma = $state(1);

	LEVEL_CYCLE = [0, 9, 5, 3];

	GRAM_DEFAULTS = { rangeDb: 50, shiftDb: 0, levels: 0, gamma: 1 };

	/** 'u' cycles wideband and narrowband; see WINDOWS_MS. */
	gramWindowMs = $state(DEFAULT_WINDOW_MS);

	waveform = $state<ReturnType<typeof WaveformLane> | null>(null);

	/**
	 * The energy contour, drawn as a line by TraceLane.
	 *
	 * It used to be decimated into text boxes - every twenty-fifth frame,
	 * labelled in dB - which showed no contour at all and put a number on the
	 * screen that was right for one instant in every twenty-five. The layer
	 * was always fetched whole; only the drawing threw it away.
	 */
	energyLayer = $state<Layer | null>(null);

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
	f0Layer = $state<Layer | null>(null);

	/**
	 * Annotation tiers, read from the Praat sidecars for display.
	 *
	 * A PLACEHOLDER: no identifiers are minted anywhere on this path, because
	 * deciding them is O1 and W8 records that they cannot be retrofitted. The
	 * keys below are array positions, good enough for a keyed each and
	 * deliberately not an identity.
	 */
	tierSets = $state<TierSet[]>([]);

	tierSetIndex = $state(0);

	/** The annotations of the recording have been read (so "none" means none, not "not yet"). */
	tiersLoaded = $state(false);

	/** Why the annotations could not be read, while that is so. */
	tiersError = $state<string | null>(null);

	/** The schemas a new annotation can be made from. */
	schemasList = $state<AnnotationSchema[]>([]);

	schemasError = $state<string | null>(null);

	/** Schema files in the person's folder that cannot be used, as the server last said. */
	schemasProblems = $state<string[]>([]);

	/** Raised each time the list is set by anything but the watcher, so a reading that was already under way is not taken over it. */
	schemasGen = 0;

	/** This server makes annotations (the hosted corpus is read-only and does not). */
	canCreate = $state(true);

	/** The "new annotation" form is open on a recording that has annotations already. */
	newOpen = $state(false);

	creating = $state(false);

	createError = $state<string | null>(null);

	// The lane commands (design 13 §7): the menu of a lane, the dialog to add one or see its properties, the question before deleting.
	laneMenu = $state<{ name: string; x: number; y: number } | null>(null);

	laneDialog = $state<{ mode: 'add' | 'properties'; name: string | null } | null>(null);

	laneError = $state<string | null>(null);

	laneBusy = $state(false);

	/** A rename the person has asked for and has not yet confirmed. */
	askRename = $state<{ r: LaneSubmit; from: string } | null>(null);

	askLaneDelete = $state<{ name: string; kind: 'interval' | 'point'; items: number; labelled: number } | null>(null);

	/** Why the annotation on screen cannot be edited (a folder that cannot be written to, the hosted corpus), or ''. */
	setReadOnly = $derived(this.tierSets[this.tierSetIndex]?.read_only ?? '');

	/**
	 * Label edits not yet saved (tiers/edits.ts), with their undo and redo. They are kept per annotation file, so
	 * switching the level on screen does not lose them, and they are gone when the recording changes (asked first).
	 */
	edits = $state(noEdits());

	/** The interval whose label is being typed over, by the lane's id. */
	editingId = $state<string | null>(null);

	saving = $state(false);

	/** What the last save did, or why not. */
	saveNote = $state<{ text: string; failed: boolean } | null>(null);

	/** The annotation that was changed since the page read it (409), while the reader is asked what to do. */
	askConflict = $state<{ source: string; current: number } | null>(null);

	/** The recording the reader asked for while edits were unsaved, until they decide. */
	askDiscard = $state<string | null>(null);

	dirty = $derived(editCount(this.edits) > 0);

	/**
	 * Edit mode. In View mode (the default) nothing can be changed by a stray click or key. In Edit mode ONE lane
	 * is the one being edited, drawn so (TierLane.svelte): its labels and boundaries are the ones that can be
	 * changed; clicking another lane's name, or a label in it, makes that the one. `editLaneRaw` is the tier's
	 * number in its file; `editLane` is it only while it is a lane of the level on screen (another level may
	 * have other lanes), else the first.
	 */
	editMode = $state(false);

	private laneRaw = $state<number | null>(null);
	get editLaneRaw(): number | null {
		return this.laneRaw;
	}
	/** Every way of choosing another lane comes through here, so the tool goes back to Select whichever it was (design 18 E3). */
	set editLaneRaw(item: number | null) {
		// against the lane being edited, which is the first one while none was chosen: choosing that one again is not another lane
		if (item !== (this.editLane ?? this.laneRaw)) this.setTool(resetTool('laneChanged'));
		this.laneRaw = item;
	}

	/** The landmark selected in a point lane (the file's tier and point numbers), and whether its label is being typed over. */
	selectedPoint = $state<{ item: number; index: number } | null>(null);

	editingPoint = $state(false);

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
	decoded = $state<DecodedAudio | null>(null);

	decodeError = $state<string | null>(null);

	slice = $state<Awaited<ReturnType<typeof spectralSlice>> | null>(null);

	/**
	 * The labels pinned in the f0 / formants lane (design 21): `F0`, `F1`…. A pin is a label and follows the cursor, so a move
	 * clears nothing; `pins` is what is drawn, the pinned labels that have a peak in the frame now. In memory, per view.
	 */
	pinned = new SvelteSet<string>();
	pins = $derived(pinsOf(this.pinned, this.slice));
	togglePin = (label: string) => {
		if (!this.pinned.delete(label)) this.pinned.add(label);
	};
	clearPins = () => {
		this.pinned.clear();
	};

	/**
	 * The raw DFT, fetched alongside the envelope so the two can be drawn
	 * together as the Motif "Smoothed spectrum + DFT" view does. A second
	 * request rather than a second field, because the service returns one
	 * representation per call - and at 17 KB and 20 ms, debounced, that is
	 * cheaper than widening its contract.
	 */
	dftSlice = $state<Awaited<ReturnType<typeof spectralSlice>> | null>(null);

	/**
	 * Which envelope(s) are drawn over the DFT.
	 *
	 * 'none' is the original's 'd' - the DFT alone. 'smoothed' and 'lpc' are
	 * its 's' and 'l'. 'both' is NOT in the original, whose spectrum window
	 * holds one representation at a time; it is the view where the smoothed
	 * spectrum and the pole model can be compared, which is where the model's
	 * decisions actually show.
	 */
	mode = $state<EnvelopeMode>('smoothed');

	envelopeShown = $derived(envelopeFlags(this.mode));

	/**
	 * The LPC order: params[NC], "# of coefficients in analysis for LPC".
	 *
	 * Bounds and default are the original's own parameter table (xkl.c:224),
	 * not a guess - 2 to 20, default 14. It is the predictor order, so it sets
	 * how many resonances the envelope can have, roughly one per pair. Lowering
	 * it is how an analyst asks the model to commit to fewer formants.
	 */
	LPC_MIN = 2;

	LPC_MAX = 20;

	lpcCoefficients = $state(14);

	/**
	 * The two envelopes, held separately so both can be drawn at once.
	 *
	 * `slice` still points at whichever of them owns the peaks, because the
	 * formant lane and the peak markers must describe one reading rather than
	 * a mixture of two.
	 */
	smoothedSlice = $state<Awaited<ReturnType<typeof spectralSlice>> | null>(null);

	lpcSlice = $state<Awaited<ReturnType<typeof spectralSlice>> | null>(null);

	/** Why there is no slice, when that is an ordinary fact rather than a fault. */
	sliceNote = $state<string | null>(null);

	/** The slice window, in one place: the readout and the fit test must agree. */
	SLICE_WINDOW_MS = 25.6;

	// A list that could not be read is asked for once more when the form is wanted, not only at the start
	schemasRetried = false;

	/** The items whose whole energy and F0 contours have been asked for, so that showing a track asks once. */
	energyAsked: string | null = null;

	f0Asked: string | null = null;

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
	justAdded = $state<{ kind: 'interval' | 'point'; item: number; index: number; before?: Edits } | null>(null);

	/** One more for each insertion, so that a new one is a new popup even when it gets the number a dropped one had (the popup is keyed by it). */
	popupSerial = $state(0);

	isJustAdded = (kind: 'interval' | 'point', ref: { item: number; index: number }) =>
		this.justAdded !== null && this.justAdded.kind === kind && this.justAdded.item === ref.item && this.justAdded.index === ref.index;

	/** The rules of the level on screen, for what moves with a boundary (null: none loaded, one lane at a time). */
	linkRules = $derived(this.tierSets[this.tierSetIndex]?.rules ?? null);

	linksFor = (item: number, bound: number) => linksOf(this.laneBounds, this.linkRules, item, bound, this.timeline.sampleRate);

	/** A boundary being dragged, and the boundaries of other lanes that go with it, shown where they will be. */
	dragging = $state<{ item: number; bound: number; sample: number; links: Link[] } | null>(null);

	// The purple cursor goes with what is being moved, so the spectral slice and the formants are those at the
	// boundary (or landmark) as it moves; the white mark shows the interval's other edge. Letting go keeps them
	// there; a drag that is dropped puts the cursor and the mark back.
	beforeHold: { cursor: number | null; mark: EndMark | null } | null = null;

	roomOfBoundary = (item: number) => (bd: Boundary) => roomOf(bd, this.linksFor(item, bd.bound));

	/**
	 * The label being typed, in a popup above its lane (components/LabelPopup.svelte): of what Insert has just made (a landmark at
	 * the cursor, the interval that starts at a new boundary). What was already there is edited in the Properties dialog (F2, Enter
	 * on a label). It points at the item's own start, so the cursor does not have to be moved to it, and the lane
	 * stays in view. Null when no label is being typed.
	 */
	labelPopup = $derived.by(() => {
		const rate = this.timeline.sampleRate;
		if (!rate) return null;
		const pair = this.pairPopup;
		if (pair) {
			// a boundary that was there (W150): gone (undone, deleted, the recording changed) or the mode changed under it, it closes
			const tier = this.labelTiers.find((t) => t.item === pair.item);
			const all = tier ? [...tier.intervals, ...tier.empties] : [];
			const left = all.find((x) => x.id === pair.leftId);
			const right = all.find((x) => x.id === pair.rightId);
			if (!tier || !left || !right || left.endBound !== pair.bound || right.startBound !== pair.bound || pair.readOnly === this.editMode) return null;
			return {
				kind: 'interval' as const, fresh: false, readOnly: pair.readOnly, lane: tier.name, sample: right.start_sample, end: right.end_sample, text: right.label,
				title: `Boundary in ${tier.name}`,
				what: 'the interval that starts here',
				item: tier.item, bound: pair.bound as number | null, index: 0,
				left: { id: left.id, text: left.label, start: left.start_sample },
				target: { kind: 'interval' as const, item: tier.item, id: right.id, index: 0, bound: pair.bound as number | null, fresh: false, leftId: left.id, pair: true, serial: pair.serial }
			};
		}
		if (this.editingId !== null) {
			const meta = this.labelMeta[this.editingId];
			if (!meta) return null;
			const tier = this.labelTiers.find((t) => t.item === meta.ref.item);
			const iv = tier && [...tier.intervals, ...tier.empties].find((x) => x.id === this.editingId);
			if (!tier || !iv) return null;
			const fresh = this.isJustAdded('interval', meta.ref);
			// a click with Insert cut one interval in two: the popup names both sides of the new boundary (design 22). A drag made an
			// interval cut at both ends (justAdded.before), and names only it.
			const left =
				fresh && !this.justAdded?.before && iv.startBound !== null
					? ([...tier.intervals, ...tier.empties].find((x) => x.endBound === iv.startBound) ?? null)
					: null;
			return {
				kind: 'interval' as const, fresh, readOnly: false, lane: tier.name, sample: iv.start_sample, end: iv.end_sample, text: iv.label,
				title: `New boundary in ${tier.name}`,
				what: 'the interval that starts here',
				item: tier.item, bound: iv.startBound, index: 0,
				left: left ? { id: left.id, text: left.label, start: left.start_sample } : null,
				target: { kind: 'interval' as const, item: tier.item, id: this.editingId, index: 0, bound: iv.startBound, fresh, leftId: left?.id ?? null }
			};
		}
		if (!this.editingPoint || !this.selectedPoint) return null;
		const tier = this.pointTiers.find((t) => t.item === this.selectedPoint!.item);
		const p = tier?.points.find((x) => x.index === this.selectedPoint!.index);
		if (!tier || !p) return null;
		const fresh = this.isJustAdded('point', this.selectedPoint);
		return {
			kind: 'point' as const, fresh, readOnly: false, lane: tier.name, sample: Math.round(p.t_s * rate), end: Math.round(p.t_s * rate), text: p.text,
			title: `New landmark in ${tier.name}`,
			what: 'the landmark',
			item: tier.item, bound: null as number | null, index: p.index,
			left: null,
			target: { kind: 'point' as const, item: tier.item, id: '', index: p.index, bound: null as number | null, fresh }
		};
	});

	// Where the popup goes, measured from the page: the cursor's x in the lane being edited (the timeline's, W6, on the lane's
	// own track) and the lane's top and bottom. It follows the lane when the view is zoomed or scrolled or the window resized. The
	// lane is brought into view first, since the popup is of no use if the lane it names is not on the screen.
	popupAnchor = $state<{ x: number; laneTop: number; laneBottom: number } | null>(null);

	popupTick = $state(0);

	popupScrolledTo: string | null = null;

	popupRevealedFor: string | null = null;

	/** The schema the annotation on screen was made under, when it is one the server has. */
	currentSchema = $derived(this.schemasList.find((x) => x.id === this.tierSets[this.tierSetIndex]?.schema_id));

	/**
	 * The schema files are read again every few seconds while the page is shown, since a person may change one in an editor. A
	 * reading that differs from the last is said, and the rules of the annotations on screen are read again. Nothing is read
	 * while something is being saved or a dialog is changing the schema itself: its own writes report themselves.
	 */
	SCHEMA_WATCH_MS = 2000;

	autosaveFailedFor: unknown = null;

	/**
	 * The end of the interval last selected on a tier, drawn in the waveform and the spectrogram beside
	 * the cursor at its start. It lives only while the cursor stays where the selection put it: any
	 * other move of the cursor drops it (tiers/endmark.ts).
	 */
	intervalEnd = $state<EndMark | null>(null);

	/**
	 * Which interval that mark is of. A boundary moved, or a move undone, changes where the interval is; the
	 * mark and the cursor at its start follow it, or the selection would name an interval that is no longer
	 * there (and F2 would not find it).
	 */
	selectedRef = $state<{ item: number; id: string } | null>(null);
	/**
	 * A run of labels (design 18, T5): the selected one (the anchor) and the one the run was taken to, with every label between them in
	 * the lane. It is valid only while the anchor is still selected and nothing has been edited since: an edit renumbers the labels,
	 * so the ids it holds would name others.
	 */
	private runTo = $state<{ item: number; anchor: string; to: string; edits: Edits; region: [number, number] | null } | null>(null);
	selectedRun = $derived.by(() => {
		const r = this.runTo;
		const a = this.selectedRef;
		if (!r || !a || a.item !== r.item || a.id !== r.anchor || this.edits !== r.edits) return null;
		const tier = this.labelTiers.find((t) => t.item === r.item);
		if (!tier) return null;
		const all = [...tier.intervals, ...tier.empties].sort((x, y) => x.start_sample - y.start_sample);
		const i = all.findIndex((x) => x.id === r.anchor);
		const j = all.findIndex((x) => x.id === r.to);
		if (i < 0 || j < 0 || i === j) return null;
		return { item: r.item, lane: tier.name, intervals: all.slice(Math.min(i, j), Math.max(i, j) + 1), anchorFirst: i < j };
	});
	/** The ids of the run in a lane, for the lane to mark. */
	runIdsOf = (item: number): string[] | null => (this.selectedRun?.item === item ? this.selectedRun.intervals.map((x) => x.id) : null);
	/** The run is given up; what was the anchor stays selected. */
	clearRun = () => {
		const r = this.runTo;
		this.runTo = null;
		// the region it made goes with it, if it is still the one the run made (also when the run was already void, by an edit)
		if (r?.region && this.selectionStart === r.region[0] && this.selectionEnd === r.region[1]) {
			this.selectionStart = null;
			this.selectionEnd = null;
		}
	};
	/** The run is void (an edit, or the selection moved off its anchor) but its record is still here: it and its region go. */
	dropStaleRun = () => {
		const stale = this.runTo !== null && !this.selectedRun; // both read, so an effect calling this watches both
		if (stale) untrack(() => this.clearRun());
	};
	/** The region is the run, so that p plays it. */
	private regionOfRun = () => {
		const run = this.selectedRun;
		if (!run || !this.runTo) return;
		this.regionTag = null; // p plays the run itself (playSelected), so a region left behind cannot stand for a run that is gone
		this.selectionStart = run.intervals[0].start_sample;
		this.selectionEnd = run.intervals[run.intervals.length - 1].end_sample;
		this.runTo.region = [this.selectionStart, this.selectionEnd];
	};
	private takeRunTo = (item: number, to: string) => {
		const a = this.selectedRef;
		if (!a || a.item !== item) return;
		if (to === a.id) {
			this.clearRun(); // back to the anchor: no run, and the region it made goes (before the record that says which it was)
			return;
		}
		this.runTo = { item, anchor: a.id, to, edits: this.edits, region: null };
		this.regionOfRun();
	};

	/** Shift+click, in the lane being edited with Select: the run from the selected label to this one. With none selected here, it selects this one. */
	extendRun = (tier: (ViewController['labelTiers'])[number], iv: { id: string; start_sample: number; end_sample: number }) => {
		if (this.saving) return;
		if (!this.selectedRef || this.selectedRef.item !== tier.item) {
			this.selectLabel(tier, iv);
			return;
		}
		this.lookAt(tier.name, tier.item);
		this.selectedPoint = null;
		this.takeRunTo(tier.item, iv.id);
		this.seek(iv.start_sample);
	};

	/** A drag across the lane being edited with Select: the labels it crosses, as a run (one label is a plain selection). */
	rangeSelect = (tier: (ViewController['labelTiers'])[number], a: number, b: number) => {
		if (this.saving) return;
		const lo = Math.min(a, b);
		const hi = Math.max(a, b);
		const crossed = [...tier.intervals, ...tier.empties].filter((x) => x.start_sample < hi && x.end_sample > lo).sort((x, y) => x.start_sample - y.start_sample);
		if (crossed.length === 0) return;
		this.selectLabel(tier, crossed[0]);
		if (crossed.length > 1) this.takeRunTo(tier.item, crossed[crossed.length - 1].id);
	};

	/** Shift+left, Shift+right: the run one label longer or shorter at its far end. False when there is nothing to extend. */
	stepRun = (dir: -1 | 1): boolean => {
		const a = this.selectedRef;
		if (!a || a.item !== this.editLane || this.saving) return false;
		const tier = this.labelTiers.find((t) => t.item === a.item);
		if (!tier) return false;
		const all = [...tier.intervals, ...tier.empties].sort((x, y) => x.start_sample - y.start_sample);
		const from = this.runTo && this.selectedRun ? this.runTo.to : a.id;
		const i = all.findIndex((x) => x.id === from);
		const next = all[i + dir];
		if (i < 0) return false;
		if (!next) return true; // at the end of the lane: nothing more, and the key is still ours
		this.lookAt(tier.name, tier.item);
		this.selectedPoint = null;
		this.takeRunTo(a.item, next.id);
		this.seek(next.start_sample);
		return true;
	};

	/** A run is selected and the action is for one label: it says so and does nothing. True when it was refused. */
	private refuseRun = (verb: string): boolean => {
		const n = this.selectedRun?.intervals.length ?? 0;
		if (n < 2) return false;
		this.saveNote = { text: `${n} labels selected. Click one label to ${verb}.`, failed: false };
		return true;
	};

	/** What a click on a label does (the lane's onSelect): this one is the selection, and a run is given up. */
	selectLabel = (tier: (ViewController['labelTiers'])[number], iv: { id: string; start_sample: number; end_sample: number }) => {
		this.clearRun();
		this.lookAt(tier.name, tier.item);
		this.intervalEnd = { start: iv.start_sample, end: iv.end_sample };
		this.selectedRef = { item: tier.item, id: iv.id };
		this.selectedPoint = null;
		this.editingPoint = false;
		// in View the lane clicked in is the lane looked at, as in Edit it is the lane edited: its band shows over the signal (W138)
		if (this.editMode) this.chooseEditLane(tier.item);
		else this.chooseViewLane(tier.item);
		this.seek(iv.start_sample);
	};


	/** The "Go to time" dialog of the page's own (GoToTime.svelte); the engine's prompt cannot be titled. */
	gotoOpen = $state(false);

	labelTiers = $derived(this.labelTiersFor(this.tierSets[this.tierSetIndex]));

	/** Every lane as the containment rules see it (contain.ts), with the edits made. */
	containLanes = $derived.by((): CLane[] => {
		const rate = this.timeline.sampleRate;
		if (!rate) return [];
		return [
			...this.labelTiers.map((t) => ({
				name: t.name,
				items: t.intervals.map((iv) => ({ start: iv.start_sample / rate, end: iv.end_sample / rate, label: iv.label }))
			})),
			...this.pointTiers.map((t) => ({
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
	outside = $derived.by(() => {
		const rules = this.linkRules;
		if (!rules?.contain?.length || !this.timeline.sampleRate) return [];
		return checkContain(rules, this.containLanes);
	});

	/** Rules this page cannot run (contain.ts): said, never skipped in silence. */
	unreadable = $derived(this.linkRules ? unreadableRules(this.linkRules) : []);

	editLane = $derived.by(() => {
		if (!this.editMode) return null;
		const known = this.labelTiers.some((t) => t.item === this.laneRaw) || this.pointTiers.some((t) => t.item === this.laneRaw);
		return known ? this.laneRaw : (this.labelTiers[0]?.item ?? this.pointTiers[0]?.item ?? null);
	});

	laneName = (item: number | null) => this.labelTiers.find((t) => t.item === item)?.name ?? this.pointTiers.find((t) => t.item === item)?.name;

	/** Where every lane's boundaries are now, for finding which ones go together (tiers/links.ts). */
	laneBounds = $derived<LaneBounds[]>(this.labelTiers.map((t) => ({ name: t.name, item: t.item, bounds: t.boundaries })));

	/**
	 * What the lane's interval ids stand for: the file's reference to it, and its label in the file. Held apart
	 * from the lane's own interval, which is what is drawn.
	 */
	labelMeta = $derived.by(() => {
		const out: Record<string, { ref: Ref; original: string }> = {};
		const set = this.tierSets[this.tierSetIndex];
		if (!set) return out;
		for (const tier of set.tiers) {
			tier.intervals.forEach((iv, k) => {
				out[`${set.source}:${tier.item}:${k + 1}`] = {
					ref: { source: set.source, item: tier.item, index: k + 1 },
					original: iv.text
				};
			});
			// intervals cut from these and not yet saved: they have no label in the file, and a number below zero
			for (const c of insertedPoints(this.edits, set.source, tier.item)) {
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
	pointTiers = $derived.by(() => {
		const set = this.tierSets[this.tierSetIndex];
		if (!set || !this.timeline.sampleRate) return [];
		// A landmark lane with nothing in it is not drawn while viewing (a level nobody used on this recording is noise), but
		// while editing it is: there is nowhere else to add its first landmark, and a new annotation starts with every
		// landmark lane empty. One that has a landmark added and not yet saved is drawn in either mode.
		return (set.point_tiers ?? [])
			.filter((t) => t.points.length > 0 || this.editMode || insertedPoints(this.edits, set.source, t.item).length > 0)
			.map((t) => ({
				...t,
				// With the edits: where a landmark is now and what it is called, and which are not yet saved.
				// The landmarks that are left, each with its number in the file (a deleted one is not here, so the
				// position in this list is not that number).
				points: inTimeOrder([
					...t.points.flatMap((p, k) => {
						const ref = { source: set.source, item: t.item, index: k + 1 };
						if (isDeleted(this.edits, ref)) return [];
						return [
							{
								index: k + 1,
								t_s: pointOf(this.edits, ref, p.t_s),
								text: labelOf(this.edits, ref, p.text),
								edited: isEdited(this.edits, ref) || isPointMoved(this.edits, ref)
							}
						];
					}),
					// landmarks added and not yet saved: they have a number of their own, below zero
					...insertedPoints(this.edits, set.source, t.item).map((a) => ({ index: a.index, t_s: a.t, text: a.text, edited: true }))
				])
			}));
	});

	/** The landmark lanes as the containment rules see them: every item a point, where it is now. */
	landmarkLanes = $derived.by((): CLane[] => {
		const rate = this.timeline.sampleRate;
		if (!rate) return [];
		return this.pointTiers.map((t) => ({
			name: t.name,
			items: t.points.map((p) => {
				const at = Math.round(p.t_s * rate) / rate;
				return { start: at, end: at, label: p.text, point: true };
			})
		}));
	});

	// Find in the labels. The query, matches and current place are the page's; SearchBar only shows them.
	searchOpen = $state(false);

	searchBar = $state<{ focus: () => void } | null>(null);

	query = $state(noQuery());

	searchZoom = $state(false);

	searchNote = $state<string | null>(null);

	/** The text lanes of the level on screen, with the labels as they now read (unsaved edits included). */
	searchLanes = $derived.by((): SearchLane[] => [
		...this.labelTiers.map((t) => ({
			name: t.name,
			item: t.item,
			kind: 'interval' as const,
			entries: t.intervals.map((iv) => ({ id: iv.id, label: iv.label, start: iv.start_sample, end: iv.end_sample, index: 0 }))
		})),
		...this.pointTiers.map((t) => ({
			name: t.name,
			item: t.item,
			kind: 'point' as const,
			entries: t.points.map((p) => ({
				id: String(p.index),
				label: p.text,
				start: Math.round(p.t_s * this.timeline.sampleRate),
				end: null,
				index: p.index
			}))
		}))
	]);

	matches = $derived(findMatches(this.searchLanes, this.query));

	searchProblem = $derived.by(() => {
		const c = compile(this.query);
		return c && !c.ok ? c.error : null;
	});

	/** The match the selection is on, if the selected label is one. */
	currentKey = $derived(
		this.selectedRef
			? matchKey({ kind: 'interval', item: this.selectedRef.item, id: this.selectedRef.id })
			: this.selectedPoint
				? matchKey({ kind: 'point', item: this.selectedPoint.item, id: String(this.selectedPoint.index) })
				: null
	);

	// Replace. Only in Edit mode, and only in the lane being edited (the one-lane rule of Edit mode).
	replacement = $state('');

	askReplace = $state<ReplacePlan | null>(null);

	/** Where Replace all works, and (for more than the lane being edited) what it would do, asked about first. */
	replaceScope = $state<ReplaceScope>('lane');

	askWide = $state<WidePlan | null>(null);

	// Delete. Always asked first; only in Edit mode and only in the lane being edited. An interval goes and the one
	// before it takes its place (the first: the next); other lanes' boundaries at the same instant are the reader's
	// to decide on; landmarks inside what goes are named (tiers/remove.ts).
	askDelete = $state<{ plan: DeletePlan; otherLanes: number; step: { after: string | null } | null } | null>(null);

	// Merge: the selected interval, in the lane being edited, with the one after it. The boundary between them goes and
	// they are one step to undo. With one label, or two that read the same, that is the label; with two that differ the
	// reader chooses (tiers/merge.ts). Only this lane changes.
	askMerge = $state<{ item: number; index: number; first: string; second: string; join: boolean; confirm?: boolean } | null>(null);

	// Copy and paste (tiers/clipboard.ts). The page's own clipboard: a label, and for an interval how long it was. Copy
	// works in View mode too; paste is Edit mode, in the lane being edited, and only of the same kind (an interval into an
	// interval lane, a landmark into a landmark lane). A landmark goes in at the cursor, as Insert adds one. An interval
	// goes into the selected one (else the one under the cursor): a labelled one takes the label only; one with no label
	// takes the label and the copied length, the rest left unlabeled. One step to undo; this lane only.
	get clip(): Clip | null {
		return this.app.clip;
	}
	set clip(v: Clip | null) {
		this.app.clip = v;
	}

	/** What kind of lane is being edited: the toolbar offers what that kind can do. */
	editKind = $derived(this.editLane === null ? null : this.pointTiers.some((t) => t.item === this.editLane) ? ('point' as const) : this.labelTiers.some((t) => t.item === this.editLane) ? ('interval' as const) : null);

	/** The selected label or landmark, for the tools that act on it. */
	selection = $derived.by((): Selection | null => {
		if (this.selectedRef) {
			const tier = this.labelTiers.find((t) => t.item === this.selectedRef!.item);
			const iv = tier && [...tier.intervals, ...tier.empties].find((x) => x.id === this.selectedRef!.id);
			if (tier && iv) return { item: tier.item, lane: tier.name, kind: 'interval', label: iv.label, empty: 'empty' in iv ? (iv.empty as string) : undefined, run: this.selectedRun?.intervals.length };
		}
		if (this.selectedPoint) {
			const tier = this.pointTiers.find((t) => t.item === this.selectedPoint!.item);
			const p = tier?.points.find((x) => x.index === this.selectedPoint!.index);
			if (tier && p) return { item: tier.item, lane: tier.name, kind: 'point', label: p.text };
		}
		return null;
	});

	/** The lanes of the annotation on screen, interval and landmark together, in the order of the file. */
	allLanes = $derived.by(() => {
		const set = this.tierSets[this.tierSetIndex];
		if (!set) return [] as { item: number; name: string; kind: 'interval' | 'point'; modifies?: string }[];
		return [
			...set.tiers.map((t) => ({ item: t.item, name: t.name, kind: 'interval' as const, modifies: t.modifies })),
			...(set.point_tiers ?? []).map((t) => ({ item: t.item, name: t.name, kind: 'point' as const, modifies: t.modifies }))
		].sort((a, b) => a.item - b.item);
	});

	/** Why no lane of this annotation can be changed now, or null: lane changes are saved at once, and name lanes by their place. */
	laneBlocked = $derived(
		this.setReadOnly
			? `Cannot change: ${this.setReadOnly}`
			: this.tierSets[this.tierSetIndex] && sourcesEdited(this.edits).includes(this.tierSets[this.tierSetIndex].source)
				? 'Save or undo your edits first. Lane changes save at once.'
				: null
	);

	laneCommands = $derived.by(() => {
		if (!this.laneMenu) return null;
		const modifiedBy: Record<string, string[]> = {};
		for (const l of this.allLanes) if (l.modifies) (modifiedBy[l.modifies] ??= []).push(l.name);
		return laneTools({ names: this.allLanes.map((l) => l.name), lane: this.laneMenu.name, modifiedBy, blocked: this.laneBlocked });
	});

	// The tools say what they will do, and when they cannot, why: dimmed, not hidden (lib/tiers/toolbar.ts).
	toolState = $derived<ToolbarState>({ editMode: this.editMode, editKind: this.editKind, editLane: this.editLane, editLaneName: this.editLane === null ? null : (this.laneName(this.editLane) ?? null), selection: this.selection });
	merge = $derived(mergeTool(this.toolState));

	// The editing tool of this card (design 18): one at a time, Select to start with. It goes back to Select when Edit mode is left or
	// another lane is chosen (`setEditMode`, `chooseEditLane`), and `currentTool` settles on Select if the lane it needed has gone.
	activeTool = $state<ToolId>(DEFAULT_TOOL);
	/** Any change of tool gives a run up: a run is for Select. */
	private setTool = (id: ToolId) => {
		this.runTo = null; // not read first: the effect that leaves Edit mode calls this, and must not come to depend on the tool
		this.activeTool = id;
	};
	currentTool = $derived(settleTool(this.toolState, this.activeTool));
	/** The four buttons of the palette: on, or dimmed with the reason (a tool whose gestures are not built yet says so). */
	palette = $derived(Object.fromEntries(TOOL_IDS.map((id) => [id, paletteButton(this.toolState, id)])) as Record<ToolId, { enabled: boolean; title: string }>);
	/** Choose a tool. One that cannot be chosen says why, in the status line, and the tool stays as it was. */
	selectTool = (id: ToolId) => {
		if (!this.editMode || !BUILT_TOOLS.includes(id) || !this.palette[id].enabled) {
			// the reason is in the tooltip too; it does not replace a failure the person has yet to read
			if (this.editMode && !this.saveNote?.failed) this.saveNote = { text: this.palette[id].title, failed: false };
			return;
		}
		this.setTool(id);
	};

	/** The Insert tool is on: a click in the lane being edited makes the cut or the landmark there (design 18 E4). */
	insertClicks = $derived(this.editMode && this.currentTool === 'insert');
	/** The cursor goes to the pointer, and the Insert key's work is done there. */
	insertAtClick = (sample: number) => {
		// while a name is being typed or a question is open, or a save is under way, the click is not an insert, and the cursor stays
		if (!this.insertClicks || this.saving || this.editingId !== null || this.editingPoint || this.askReplace !== null || this.askWide !== null || this.askDelete !== null || this.askMerge !== null || this.askMergeRun !== null) return;
		this.seek(sample);
		this.insertHere();
	};

	pickOf = (m: Match): DeletePick => ({ item: m.item, kind: m.kind, index: m.kind === 'interval' ? Number(m.id.split(':').pop()) : m.index });

	// Where nested lanes disagree (tiers/nesting.ts): a word boundary with no phone boundary of its lane near it. Said, not
	// forbidden; gone through with a step to the next and the previous as search results are. The schema's `nesting_check`
	// decides whether a save then asks first.
	nestingOpen = $state(false);

	nestingZoom = $state(false);

	/** The file a save is waiting on, and how many disagreements it has. */
	askNesting = $state<{ source: string; count: number } | null>(null);

	/** The finding the reader is at, by lane and boundary: stepping goes on from it while it is still a finding. */
	nestingAt = $state<string | null>(null);

	checkLanesOf = (tiers: ViewController['labelTiers']): CheckLane[] =>
		tiers.map((t) => ({
			name: t.name,
			edges: t.edges,
			count: t.count,
			labelled: t.intervals.map((iv) => ({ start: iv.start_sample, end: iv.end_sample })),
			boundaries: t.boundaries.map((b) => ({ bound: b.bound, sample: b.sample, label: b.label }))
		}));

	checkLanes = $derived(this.checkLanesOf(this.labelTiers));

	nestingIssues = $derived(this.issuesOf(this.checkLanes));

	nestingPairs = $derived.by(() => {
		const rules = this.linkRules;
		const rate = this.timeline.sampleRate;
		if (!rules || !rate || this.checkLanes.length < 2) return 0;
		return pairsOf({ bases: rules.bases, nests: rules.nests, siblings: rules.siblings, infer: rules.infer }, this.checkLanes, Math.round((rules.same_instant_ms / 1000) * rate)).length;
	});

	nestingEnforced = $derived(this.linkRules?.nesting_check === 'enforced');

	issueAsMatch = (d: Disagreement): Match => ({
		lane: d.parent,
		item: this.labelTiers.find((t) => t.name === d.parent)?.item ?? 0,
		kind: 'interval',
		id: issueKey(d),
		index: 0,
		start: d.sample,
		end: null,
		label: d.label
	});

	nestingMatches = $derived(this.nestingIssues.map(this.issueAsMatch));

	nestingCurrent = $derived(this.nestingIssues.find((d) => issueKey(d) === this.nestingAt) ?? null);

	/**
	 * The tier the keyboard steps, named rather than indexed.
	 *
	 * Ten lanes can be on screen, so "which one does < move" cannot be
	 * guessed; the active one is marked. A name survives switching annotation
	 * level, where a position would silently point at a different tier.
	 */
	activeTier = $state<string | null>(null);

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
	tierStopsByName = $derived.by(() => {
		const out: Record<string, number[]> = {};
		for (const t of this.labelTiers) {
			out[t.name] = tierStops(t.intervals.map((iv) => iv.start_sample));
		}
		for (const t of this.pointTiers) {
			out[t.name] = tierStops(t.points.map((p) => p.t_s * this.timeline.sampleRate));
		}
		return out;
	});

	/**
	 * Falls back to the first tier, so the keys work before anything is picked. In View with a lane chosen it IS the chosen lane
	 * (W139), derived rather than kept in step, so nothing (a switch of annotation, a step in another set) can set them apart.
	 */
	steppingTier = $derived.by((): string | null => {
		if (!this.editMode && this.chosenLane !== null) {
			// a lane with no name (some TextGrids have them) cannot be stepped by name: the keys fall back as they always did
			const chosen = this.viewLanes.find((l) => l.item === this.chosenLane)?.name;
			if (chosen) return chosen;
		}
		return (
			(this.activeTier ? resolveTierName(Object.keys(this.tierStopsByName), this.activeTier) : null) ??
			this.labelTiers[0]?.name ??
			this.pointTiers[0]?.name ??
			null
		);
	});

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
	cursorAnnotation = $derived.by(() => {
		if (!this.steppingTier || this.cursorSample === null) return null;
		const span = this.labelTiers.find((t) => t.name === this.steppingTier);
		if (span) {
			const iv = spanAt(span.intervals, this.cursorSample);
			return iv ? { tier: span.name, text: iv.label } : null;
		}
		const marks = this.pointTiers.find((t) => t.name === this.steppingTier);
		if (marks) {
			const p = pointAt(marks.points, this.timeline, this.cursorSample);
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
	sliceCaptions = $derived(
		this.cursorSample === null
			? []
			: sliceCaption(this.labelTiers, this.cursorSample, this.activeTier ? this.cursorAnnotation : null)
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
	scrolledTo = $state<string | null>(null);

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
	sliceTimer: ReturnType<typeof setTimeout> | null = null;

	sliceToken = 0;

	/** While a boundary or landmark is being held, the readouts follow at most this often (and always end on the last place). */
	LIVE_SLICE_MS = 100;

	lastSliceAt = 0;

	constructor(app: AppContext) {
		this.app = app;
		// the popup's player closes its sound context when the view goes (its effects are cleaned up with it)
		$effect(() => () => this.clips.dispose());
		// the first recording, when none was given
		$effect(() => {
			if (!this.selected && !this.missing && this.app.items.length > 0 && this.sourceName === '') this.selected = this.app.items[0].id;
		});
		// the view looks in the source of the recording it opens, however that was chosen (the list, a workspace, an answer to a question)
		$effect(() => {
			const sel = this.selected;
			if (!sel) return;
			const name = sourceOfRef(sel);
			this.sourceName = name;
			// a recording of a source not listed yet (given to a new view, say): its folder is listed for the dialog
			if (name !== '' && untrack(() => !(name in this.app.otherItems))) void this.app.loadSource(name);
		});
		// a recording chosen after one that had gone is the view's again
		$effect(() => {
			if (this.selected) this.missing = null;
		});
		// what the settings file says a new view shows, once
		$effect(() => {
			const d = this.app.defaultTracks;
			if (d && !this.tracksDefaulted) {
				this.tracksDefaulted = true;
				this.shown = this.editMode || this.dirty ? withAnnotations(d) : d; // not under a lane being edited
			}
		});
		$effect(() => {
			if (this.app.itemsError) this.error = this.app.itemsError;
		});

		// A landmark added and not yet saved is selected by its number below zero. When the addition is gone (undone, or
		// saved, which gives it a number of the file's), the selection is of nothing, and an F2 or Delete must not act on it.
		$effect(() => {
			const sel = this.selectedPoint;
			if (!sel || sel.index >= 0) return;
			const set = this.tierSets[this.tierSetIndex];
			if (!set || !insertedPoints(this.edits, set.source, sel.item).some((a) => a.index === sel.index)) {
				this.selectedPoint = null;
				this.editingPoint = false;
			}
		});

		// Which landmark is selected means something only in the level it was picked in: another level's file may
		// have a point with the same tier and index.
		$effect(() => {
			void this.tierSetIndex;
			this.selectedPoint = null;
			this.editingPoint = false;
		});

		$effect(() => {
			// Depends on the ITEM and the manifest rate, not on the timeline -
			// that is the whole point.
			const id = this.selected;
			const rate = this.pcmRate;
			if (!id || !rate) return;
			const ac = new AbortController();
			this.decoded = null;
			this.decodeError = null;
			decodeAtRate(audioUrl(id), rate, ac.signal)
				.then((got) => (this.decoded = got))
				.catch((e) => {
					if (!ac.signal.aborted) this.decodeError = String(e);
				});
			return () => ac.abort();
		});

		$effect(() => {
			void this.loadSchemas();
		});

		$effect(() => {
			if (this.selected && this.tiersLoaded && (this.tierSets.length === 0 || this.newOpen) && this.schemasList.length === 0 && !this.schemasRetried) {
				this.schemasRetried = true;
				void this.loadSchemas();
			}
		});

		// When a file is chosen, ask the service what it actually is. The client
		// never assumes a rate or a length: the manifest says, and section 4.3
		// exists so a client does not derive frame positions itself.
		$effect(() => {
			if (!this.selected) return;
			this.error = null;
			this.slice = null;
			this.dftSlice = null;
			this.smoothedSlice = null;
			this.lpcSlice = null;
			this.sliceNote = null;
			this.energyLayer = null;
			this.f0Layer = null;
			this.tierSets = [];
			this.tierSetIndex = 0;
			this.tiersLoaded = false;
			this.tiersError = null;
			this.newOpen = false;
			this.createError = null;
			this.edits = noEdits();
			this.editingId = null;
			this.editMode = false;
			this.setTool(resetTool('leaveEdit'));
			this.dragging = null;
			this.selectedRef = null;
			this.selectedPoint = null;
			this.editingPoint = false;
			this.saveNote = null;
			this.cursorSample = null;
			this.selectionStart = null;
			this.selectionEnd = null;
			// the rate of the recording that was on show is not this one's: lanes that ask the service wait for the manifest
			this.pcmRate = 0;
			// what a view was put back on belongs to that recording: another one, chosen before it was taken up, does not get its place
			if (this.restore && this.restore.recording !== this.selected) {
				this.restore = null;
				this.restoredLevel = null;
			}
			void this.loadTiers(this.selected, this.restoredLevel);

			this.energyAsked = null;
			this.f0Asked = null;
			// The manifest says what the file is, and the timeline comes from it; the energy request is the one that has
			// always carried it. With the energy track shown it is that request, whole, as before. With it hidden it is
			// the same request over the first 10 ms, which answers with the same manifest and one frame (checked against
			// the service), and the whole contour is asked for if the track is shown later.
			const item = this.selected;
			const wantEnergy = untrack(() => this.shown.has('energy'));
			if (wantEnergy) this.loadEnergy(item, true);
			else
				analyze(item, [{ type: 'energy' }], { t0_ms: 0, t1_ms: 10 })
					.then((res) => item === this.selected && this.applyManifest(res._manifest))
					.catch((e) => (this.error = String(e)));
		});

		// Showing the energy or the F0 track asks for its contour; hiding one asks for nothing and keeps what it had.
		$effect(() => {
			if (this.selected && this.shown.has('energy') && this.energyAsked !== this.selected) this.loadEnergy(this.selected, false);
		});

		$effect(() => {
			const item = this.selected;
			if (!item || !this.shown.has('f0') || this.f0Asked === item) return;
			this.f0Asked = item;
			// Optional, and failing quietly on purpose: an older DSP service does
			// not have this analyzer, and the right outcome there is a page
			// missing one lane rather than a red error over a page that otherwise
			// works. W22 - what a service can do is discovered, not assumed.
			analyze(item, [{ type: 'f0' }])
				.then((res) => {
					if (item !== this.selected) return;
					this.f0Layer = res.layers.find((l) => l.type === 'f0') ?? null;
				})
				.catch(() => (this.f0Layer = null));
		});

		// Moving to an annotation that cannot be edited (another level, a folder that cannot be written to) ends Edit mode.
		$effect(() => {
			if (this.setReadOnly && this.editMode) this.setEditMode(false);
		});

		// a popup on a boundary that was there whose boundary has gone (or the mode changed under it): what it moved is kept, as one step
		$effect(() => {
			if (this.pairPopup && !this.labelPopup) untrack(() => this.endPair(true));
		});

		$effect(() => {
			const p = this.labelPopup;
			void [this.timeline.viewStartSample, this.timeline.samplesPerPixel, this.laneWidth, this.popupTick];
			if (!p) {
				this.popupAnchor = null;
				this.popupScrolledTo = null;
				this.popupRevealedFor = null;
				return;
			}
			const lane = this.root?.querySelector<HTMLElement>(`[data-tier="${CSS.escape(p.lane)}"]`);
			const track = lane?.querySelector<HTMLElement>('.track');
			const key = `${p.lane}:${p.sample}`;
			if (lane && this.popupScrolledTo !== key) {
				this.popupScrolledTo = key;
				lane.scrollIntoView({ block: 'nearest', inline: 'nearest' });
			}
			// Some of the item is in view (an interval whose start is off the left edge still is): the popup points at the edge of what is
			// seen, and the view is left alone. None of it in view (a landmark off the screen, an interval beyond an edge): the view is moved to
			// it, once (not the cursor, which stays where it is). If it is still not there, or is scrolled away again while the name is being
			// typed, the popup stays and points at the edge of the lane the place is beyond: the naming is not given up.
			const viewEnd = this.timeline.viewStartSample + this.laneWidth * this.timeline.samplesPerPixel;
			const inView = p.end >= this.timeline.viewStartSample && p.sample <= viewEnd;
			if (lane && track && !inView && this.popupRevealedFor !== key && this.timeline.sampleRate) {
				this.popupRevealedFor = key;
				const into = p.sample - (this.timeline.viewStartSample + (this.laneWidth * this.timeline.samplesPerPixel) / 4);
				this.timeline = scrollBySamples(this.timeline, into, this.laneWidth);
				return;
			}
			if (lane && track) {
				const t = track.getBoundingClientRect();
				const x = t.left + Math.min(Math.max(sampleToX(this.timeline, p.sample), 0), t.width);
				const l = lane.getBoundingClientRect();
				this.popupAnchor = { x, laneTop: l.top, laneBottom: l.bottom };
				return;
			}
			// no such lane on the page: nothing to point at, so it is left as it is made (as a name asked for out of view always was)
			this.popupAnchor = null;
			untrack(() => (p.target.pair ? this.endPair(true) : p.kind === 'interval' ? this.intervalNameUnshown() : this.landmarkLabelUnshown()));
		});

		$effect(() => {
			if (!this.canCreate) return;
			let stop = false;
			const tick = async () => {
				if (stop || document.visibilityState !== 'visible' || this.laneBusy || this.saving) return;
				const gen = this.schemasGen;
				let got;
				try {
					got = await annotationSchemas();
				} catch {
					return; // the next one tries again; a failure to read is not a change
				}
				if (stop || this.laneBusy || this.saving || gen !== this.schemasGen) return;
				const note = schemaChangeNote(this.currentSchema, got.schemas, this.schemasProblems, got.problems);
				const changed = JSON.stringify(got.schemas.map((x) => [x.id, x.hash, x.source])) !== JSON.stringify(this.schemasList.map((x) => [x.id, x.hash, x.source]));
				this.schemasList = got.schemas;
				this.schemasProblems = got.problems;
				if (changed) await this.refreshRules().catch(() => {});
				if (note) this.saveNote = note;
			};
			const timer = setInterval(() => void tick(), this.SCHEMA_WATCH_MS);
			return () => {
				stop = true;
				clearInterval(timer);
			};
		});

		$effect(() => {
			const cfg = this.autosave;
			const e = this.edits;
			const item = this.selected;
			const busy =
				this.saving ||
				this.editingId !== null ||
				this.editingPoint ||
				(this.pairPopup !== null && !this.pairPopup.readOnly) ||
				this.dragging !== null ||
				this.askConflict !== null ||
				this.askDiscard !== null ||
				this.askClose ||
				this.askHide !== null ||
				this.askMerge !== null ||
				this.askMergeRun !== null ||
				this.askNesting !== null ||
				this.askReplace !== null ||
				this.askWide !== null ||
				this.askDelete !== null ||
				this.askRename !== null ||
				this.askLaneDelete !== null;
			if (!cfg.enabled || !item || !this.dirty || busy || e === this.autosaveFailedFor) return;
			const target = autosaveTarget(
				sourcesEdited(e),
				this.tierSets.filter((x) => x.read_only).map((x) => x.source)
			);
			if (!target) return;
			// The schema asks first, and an autosave asks nothing: a file with a disagreement is left for the reader to save.
			if (this.nestingEnforced && this.nestingIssuesFor(target).length > 0) return;
			const timer = setTimeout(async () => {
				await this.saveTo(target, false);
				if (this.saveNote?.failed) this.autosaveFailedFor = this.edits;
			}, cfg.seconds * 1000);
			return () => clearTimeout(timer);
		});

		// the dialog is of an annotation being edited: leaving Edit mode, or the recording, closes it
		$effect(() => {
			if (!this.editMode || !this.selected) {
				untrack(() => {
					this.annotate = null;
					this.annotateError = null;
				});
			}
		});

		$effect(() => {
			const kept = endMarkAfterMove(this.intervalEnd, this.cursorSample);
			if (kept !== this.intervalEnd) this.intervalEnd = kept;
		});

		$effect(() => {
			const ref = this.selectedRef;
			if (!ref) return;
			const iv = this.shownIntervals(this.labelTiers.find((t) => t.item === ref.item)).find((x) => x.id === ref.id);
			const mark = untrack(() => this.intervalEnd);
			const cursor = untrack(() => this.cursorSample);
			const next = followInterval(mark, cursor, iv ? { start: iv.start_sample, end: iv.end_sample } : null);
			if (next.mark !== mark) this.intervalEnd = next.mark;
			if (next.cursor !== cursor && next.cursor !== null) this.seek(next.cursor);
		});

		// A lane the level on screen does not have is not one to search in.
		$effect(() => {
			if (this.query.lane !== null && !this.searchLanes.some((l) => l.name === this.query.lane)) this.query.lane = null;
		});

		$effect(() => {
			void this.query.text;
			void this.query.caseSensitive;
			void this.query.wholeLabel;
			void this.query.regex;
			void this.query.lane;
			this.searchNote = null;
		});

		// a recording with one annotation has no "all annotations"
		$effect(() => {
			if (this.replaceScope === 'recording' && this.tierSets.length < 2) this.replaceScope = 'annotation';
		});

		$effect(() => {
			const name = this.steppingTier;
			const root = this.root; // not before the card has bound its element
			if (!name || !root || name === this.scrolledTo) return;
			this.scrolledTo = name;
			const el = root.querySelector(`[data-tier="${CSS.escape(name)}"]`);
			el?.scrollIntoView({ block: 'nearest' });
		});

		// Hiding the last track that reads the slice drops what was asked for and was not yet answered, and what had been
		// answered, which would be stale when it is shown again; showing one asks for the instant the cursor is on.
		$effect(() => {
			const need = needsSlice(this.shown, this.pinned.size > 0);
			untrack(() => {
				if (need) {
					if (this.cursorSample !== null) this.seek(this.cursorSample);
					return;
				}
				if (this.sliceTimer !== null) clearTimeout(this.sliceTimer);
				this.sliceToken++;
				this.slice = null;
				this.dftSlice = null;
				this.smoothedSlice = null;
				this.lpcSlice = null;
				this.sliceNote = null;
			});
		});
	}
}

import { DEFAULT_MAX_RECORD_MINUTES, maxRecordMinutesFrom } from '../tiers/recording';
import { HOVER_DEFAULTS, hoverFrom, type HoverSetting } from '../tiers/hoverplace';
import { durationUnitFrom, type DurationUnit } from '../tiers/duration';
import { BOUNDARY_LINES_DEFAULTS, boundaryLinesFrom, type BoundaryLinesSetting } from '../tiers/focuslines';
import { F0_LANE_DEFAULTS, f0LaneFrom, type F0Lane } from '../trace/f0lane';
import { latestOnly } from '$lib/api/latest';
import { addSource, listCorpus, listSources, userSettings, type CorpusItem } from '$lib/api/client';
import type { SourceInfo } from '$lib/tiers/source';
import { NO_AUTOSAVE } from '$lib/tiers/autosave';
import { apply, readStoredMode, storeMode, type ThemeMode } from '$lib/theme/theme';
import { onFontsLoaded } from '$lib/theme/fonts';
import { applyFontSize } from '$lib/theme/fontsize';
import { fromNames, type Shown } from '$lib/tracks/tracks';
import type { Clip } from '$lib/tiers/clipboard';
import { editingElsewhere, viewsToReload } from './cards';

/** The part of the page that is the application's and not one view's: what several views share (design 15, WS1). */
export interface CardLike {
	/** The recording shown, and the annotation (its file) that is being looked at. */
	selected: string | null;
	annotation: string | null;
	editMode: boolean;
	dirty: boolean;
	/** How many edits are not saved. */
	unsaved: number;
	/** Read the annotations again (another view saved them). */
	reload: () => void;
}

/**
 * What every view shares: the theme and the fonts, the preferences from the settings file, the list of recordings, the shell's request to
 * close the window, and the views themselves (so that one can ask what the others are doing). One of these, made by the host; each view
 * is given it.
 *
 * It has effects, so it is made in a component's script (the host's), as a view is.
 */
export class AppContext {
	// ssr = false, so this runs in the browser and can read storage directly: the mode is known before the first render rather than
	// corrected after it. The inline script in app.html has already stamped the same value on <html>, which stops a flash of the wrong theme.
	themeMode = $state<ThemeMode>(readStoredMode());

	// What makes a canvas lane redraw that is not data: the theme, and a font face arriving (text drawn before it did is still in the
	// fallback until something redraws it).
	fontsLoaded = $state(0);

	/**
	 * The page is being got ready for the printer (and until it has been printed): drawn in the light theme whatever was chosen, so that
	 * the figures are black on white, and the canvases redraw for it. The chosen theme is not changed or stored; it comes back after.
	 */
	printing = $state(false);
	/** The theme on the page now: the chosen one, or the light one for the printer. */
	shownMode = $derived<ThemeMode>(this.printing ? 'light' : this.themeMode);
	drawKey = $derived(`${this.shownMode}:${this.fontsLoaded}`);

	/** The recordings of the corpus, and why the list could not be read. */
	items = $state<CorpusItem[]>([]);
	/** The list has been read (or could not be): what a workspace is put back against. */
	itemsLoaded = $state(false);
	itemsError = $state<string | null>(null);

	/** The sources of recordings (design 20, §3.1a), the first with the name "". Each card opens its recordings from one. */
	sources = $state<SourceInfo[]>([{ name: '', path: '', missing: false }]);
	/** Whether a folder can be added as a source here (the desktop). */
	canAddSource = $state(false);
	/** The recordings of the sources other than the first, once listed (the first's are `items`). */
	otherItems = $state<Record<string, CorpusItem[]>>({});
	/** What went wrong listing a source, by name. */
	sourceErrors = $state<Record<string, string>>({});

	/** The recordings of a source, as far as they have been listed. */
	itemsOf = (name: string): CorpusItem[] => (name === '' ? this.items : (this.otherItems[name] ?? []));

	/** Lists a source's recordings again (a card chose it, or a folder was added). A refusal is kept, not thrown. */
	loadSource = async (name: string): Promise<CorpusItem[]> => {
		// the answer to the latest asking is the one kept: a slower, older one must not land over it
		const mine = (this.loadSeq[name] = (this.loadSeq[name] ?? 0) + 1);
		const latest = () => this.loadSeq[name] === mine;
		try {
			const got = await listCorpus(name);
			if (!latest()) return got;
			if (name === '') this.items = got;
			else this.otherItems = { ...this.otherItems, [name]: got };
			const { [name]: _gone, ...rest } = this.sourceErrors;
			this.sourceErrors = rest;
			return got;
		} catch (e) {
			if (latest()) this.sourceErrors = { ...this.sourceErrors, [name]: e instanceof Error ? e.message : String(e) };
			return [];
		}
	};
	private loadSeq: Record<string, number> = {};

	/** Reads the list of sources. Without an answer the page has the first one, as it always had. */
	loadSources = async () => {
		try {
			const got = await listSources();
			if (got.sources.length > 0) this.sources = got.sources;
			this.canAddSource = got.can_add;
		} catch {
			/* the first source only */
		}
	};

	/** Reads the sources and the lists already read again. */
	refreshSources = async () => {
		await this.loadSources();
		// what a source that is no longer listed had is dropped, and it is not asked for again
		const names = this.sources.map((x) => x.name);
		const keep = <T,>(o: Record<string, T>) => Object.fromEntries(Object.entries(o).filter(([n]) => names.includes(n)));
		this.otherItems = keep(this.otherItems);
		this.sourceErrors = keep(this.sourceErrors);
		await Promise.all(['', ...Object.keys(this.otherItems)].map((n) => this.loadSource(n)));
	};

	/** Makes a folder a source and lists it; resolves to its name. */
	addFolder = async (path: string): Promise<string> => {
		const added = await addSource(path);
		await this.loadSources();
		await this.loadSource(added.name);
		return added.name;
	};

	/** The preferences (the settings file), read at the start and whenever focus returns to the window. */
	autosave = $state(NO_AUTOSAVE);
	settingsError = $state<string | null>(null);
	/** The tracks a new view starts with, from the settings file; null until it has been read. */
	defaultTracks = $state<Shown | null>(null);

	/** The F0 lane's height and axis (design 19, §2), from the settings file; read on every reading, so an edit shows. */
	f0Lane = $state<F0Lane>(F0_LANE_DEFAULTS);
	/** The lines from the chosen lane's boundaries over the signal (design 19, §1), from the settings file. */
	boundaryLines = $state<BoundaryLinesSetting>(BOUNDARY_LINES_DEFAULTS);
	/** How an interval's length is written in the hover label (design 19, §3.1). */
	durationUnit = $state<DurationUnit>('auto');
	/** The tip over the signal and the shade of its span (design 19, §3.2). */
	hover = $state<HoverSetting>(HOVER_DEFAULTS);

	/** How long a take may be before it stops by itself, in minutes (design 20, §3.3a), from the settings file. */
	maxRecordMinutes = $state(DEFAULT_MAX_RECORD_MINUTES);

	/** The views, in the order they are shown. */
	cards = $state<CardLike[]>([]);

	/** The keys list is open (one for the page; the `?` key opens it from the active card). */
	helpOpen = $state(false);

	/** What Copy or Cut took: the application's, so that a label copied in one view is pasted in another. */
	clip = $state<Clip | null>(null);

	/** The close question is open: nothing is saved on its own meanwhile. */
	askClose = $state(false);

	private beginSettingsAsk = latestOnly();

	/**
	 * Another view that holds this view's annotation: it is being edited there, or has edits not saved. An annotation is edited in one view
	 * at a time (design 15, §5.5): the others show it, and cannot go into Edit mode until that one has saved or left it.
	 */
	editingElsewhere = (card: CardLike, annotation: string | null = card.annotation): CardLike | null => editingElsewhere(this.cards, card, annotation);

	/** A view saved its annotation: the other views of that recording read it again, so that they show what is saved. */
	saved = (card: CardLike) => viewsToReload(this.cards, card).forEach((c) => c.reload());

	setTheme = (mode: ThemeMode) => {
		this.themeMode = mode;
		storeMode(mode);
		// Applied HERE as well as in the effect below, and synchronously. A canvas reads its colours with getComputedStyle at draw time, and
		// effects across components are not ordered - so the spectrogram could redraw before <html data-theme> had changed and paint itself in
		// the theme being left. Stamping the attribute in the handler means it is already true by the time any effect runs.
		apply(mode);
	};

	loadSettings = () => {
		const current = this.beginSettingsAsk();
		void userSettings().then((r) => {
			// Focus can come twice in a moment: only the answer to the latest ask is the file as it is now.
			if (!r || !current()) return;
			this.autosave = r.settings.autosave;
			applyFontSize(r.settings.ui?.font_size ?? 0);
			this.f0Lane = f0LaneFrom(r.settings.ui?.annotation?.f0);
			this.boundaryLines = boundaryLinesFrom(r.settings.ui?.annotation?.boundary_lines);
			this.hover = hoverFrom(r.settings.ui?.annotation?.hover);
			this.maxRecordMinutes = maxRecordMinutesFrom(r.settings.ui?.source);
			this.durationUnit = durationUnitFrom(r.settings.ui?.annotation?.hover?.duration_unit);
			// the first reading is what a new view starts with; later readings do not undo a choice
			if (this.defaultTracks === null) this.defaultTracks = fromNames(r.settings.ui?.tracks);
			this.settingsError = r.error ?? null;
		});
	};

	/** The desktop window refuses to close until the page says to (desktop/closeguard.go); a route of the shell's, in a browser a 404. */
	tellShell = async (route: string) => {
		// the window is closing: what the views were is kept first, so that the next start finds them
		if (route === '/__shell/close') await this.flushWorkspace().catch(() => {});
		void fetch(route, { method: 'POST' }).catch(() => {});
	};

	/** Keeps the workspace now, without waiting for the state to settle (set by the host, which knows the views). */
	flushWorkspace: () => Promise<void> = async () => {};

	/** The shell asked the page to close (set by the host, which knows all the views). */
	onShellClose: () => void = () => {};

	constructor() {
		$effect(() => onFontsLoaded(() => this.fontsLoaded++));

		// No live system-following any more: with the mode always an explicit ground rather than "whatever the system says", a preference that
		// changed underneath a chosen theme would be overriding a decision the viewer made. The system still picks the first view, in
		// readStoredMode().
		$effect(() => {
			apply(this.shownMode);
		});

		$effect(() => {
			listCorpus()
				.then((got) => {
					this.items = got;
				})
				.catch((e) => (this.itemsError = String(e)))
				.finally(() => (this.itemsLoaded = true));
		});

		$effect(() => {
			void this.loadSources();
		});

		$effect(() => {
			this.loadSettings();
			window.addEventListener('focus', this.loadSettings);
			return () => window.removeEventListener('focus', this.loadSettings);
		});

		// The folders are read again when focus returns to the window: a recording copied in, a folder added, a drive plugged in
		$effect(() => {
			const again = () => void this.refreshSources();
			window.addEventListener('focus', again);
			return () => window.removeEventListener('focus', again);
		});

		// The shell tells the page by answering a request the page keeps waiting on. In a browser there is no such route (a 404, or the site's
		// own page, which is not the word "close"), and the page stops asking.
		$effect(() => {
			let alive = true;
			(async () => {
				while (alive) {
					try {
						const r = await fetch('/__shell/wait');
						if (!alive) return;
						if (r.status === 204) continue;
						if (!r.ok || (await r.text()) !== 'close') return;
						this.onShellClose();
					} catch {
						await new Promise((done) => setTimeout(done, 1000));
					}
				}
			})();
			return () => {
				alive = false;
			};
		});
	}
}

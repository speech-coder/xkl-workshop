/**
 * Keyboard navigation, taken from the Motif xkl.
 *
 * The bindings and their semantics are not invented here. They are read off
 * the original's own menu table (xkl.c, `entries[]`, the Time menu) and its
 * implementations in xklspec.c and xspec_util.c, because a phonetician who
 * used xkl has the gestures in their fingers and an approximation would be
 * worse than useless to them.
 *
 * The one structural thing worth stating, because it is not what a modern
 * audio editor does and would never be guessed:
 *
 *   THE KEYS MOVE THE CURSOR, NOT THE VIEW.
 *
 * b/f/B/F and the left/right arrows all move the time cursor. The window
 * follows only when the cursor would otherwise leave it, and when it does
 * follow it re-centres on the cursor rather than scrolling by a step - that
 * is draw_cursor() in xspec_util.c:2313. Zoom in likewise re-centres on the
 * cursor (zoomin, xklspec.c:2605) while zoom out expands about the current
 * view start (zoomout, xklspec.c:2642). The asymmetry is deliberate in the
 * original and is preserved here.
 *
 * Everything is a pure function of state, which is what lets the whole
 * navigation layer be tested without a browser.
 */
import type { TimelineState } from './timeline';
import { clampScroll, clampZoom } from './timeline';

export interface NavState {
	timeline: TimelineState;
	/** The time cursor. Always an integer sample (W7). */
	cursorSample: number;
	/** 'w' in the original: start of the selected region. */
	selectionStart: number | null;
	/** 'e' in the original: end of the selected region. */
	selectionEnd: number | null;
}

/** An action a key asks for that this module cannot perform itself. */
export type NavRequest =
	| { kind: 'goto-time' }
	| { kind: 'play-region' }
	| { kind: 'play-all' }
	| { kind: 'play-pause' }
	| { kind: 'stop-audio' }
	| { kind: 'help' }
	| { kind: 'lighten' }
	| { kind: 'darken' }
	| { kind: 'cycle-window' }
	| { kind: 'contrast-less' }
	| { kind: 'contrast-more' }
	| { kind: 'cycle-levels' }
	| { kind: 'next-lane' }
	| { kind: 'no-lane' }
	| { kind: 'gamma-down' }
	| { kind: 'gamma-up' }
	| { kind: 'reset-gram' }
	| { kind: 'spectrum-dft' }
	| { kind: 'spectrum-smoothed' }
	| { kind: 'spectrum-lpc' }
	| { kind: 'spectrum-both' }
	| { kind: 'lpc-fewer' }
	| { kind: 'lpc-more' }
	| { kind: 'tier-back' }
	| { kind: 'tier-forward' };

export interface NavResult {
	state: NavState;
	request?: NavRequest;
}

/** Samples currently spanned by the lane. `sampsused` in the original. */
function visibleSamples(t: TimelineState, widthPx: number): number {
	return t.samplesPerPixel * widthPx;
}

/** Rebuild a timeline from a span and a start, the units the original used. */
function withSpan(
	t: TimelineState,
	startSample: number,
	span: number,
	widthPx: number
): TimelineState {
	const next: TimelineState = {
		...t,
		samplesPerPixel: span / widthPx,
		viewStartSample: Math.round(startSample)
	};
	return clampScroll(clampZoom(next, widthPx), widthPx);
}

/**
 * draw_cursor()'s rule: bring the cursor back into view by re-centring on it.
 * Called after every cursor move, and does nothing while the cursor is already
 * visible - which is why small steps do not make the display twitch.
 */
export function revealCursor(s: NavState, widthPx: number): NavState {
	const t = s.timeline;
	const span = visibleSamples(t, widthPx);
	const inView =
		s.cursorSample >= t.viewStartSample && s.cursorSample <= t.viewStartSample + span;
	if (inView) return s;

	// The original's own special case: near the start, pin to zero rather than
	// centring on a negative sample.
	const start = span / 2 > s.cursorSample ? 0 : s.cursorSample - span / 2;
	return { ...s, timeline: clampScroll({ ...t, viewStartSample: Math.round(start) }, widthPx) };
}

/**
 * How far one wheel notch carries the cursor: bounds, in milliseconds.
 *
 * Between them the step is PROPORTIONAL to the zoom, which is what makes the
 * cursor track the wheel in screen space - the same number of pixels per notch
 * at any zoom. That is the part that feels right, so the bounds only trim the
 * two ends where it stops being useful:
 *
 *   Zoomed out, screen-space tracking covers ever more TIME - most of a second
 *   per notch over a whole file, and speech cannot be read at that rate. 200 ms
 *   is about a syllable, so a notch steps roughly one syllable.
 *
 *   Zoomed in, it covers ever less - a tenth of a millisecond at the deepest
 *   zoom, so crossing anything takes hundreds of notches. 5 ms is fine enough
 *   for close work and coarse enough to get somewhere.
 *
 * A logarithmic curve between the same two bounds was considered and not used.
 * It differs from this only in the middle of the range - precisely where
 * proportional tracking is what makes the wheel feel attached to the cursor -
 * and it would give that up to no end.
 *
 * One consequence worth knowing: below about 0.1 samples per pixel the 5 ms
 * floor moves the cursor further than one screen, so the view scrolls. At that
 * zoom the whole lane spans under 2 ms, so any 5 ms step must leave it; that is
 * what asking for 5 ms there means, not a defect in the mapping.
 */
export const WHEEL_MIN_MS = 5;
export const WHEEL_MAX_MS = 200;

/**
 * Bound a wheel movement to [WHEEL_MIN_MS, WHEEL_MAX_MS], keeping direction.
 *
 * Deliberately NOT applied inside moveCursorSamples: the arrow keys step by a
 * window fraction and bounding
 * those would break a binding taken from the Motif application. This is the
 * wheel's policy alone.
 */
export function wheelStepSamples(rawSamples: number, t: TimelineState): number {
	// A still wheel moves nothing; the floor must not invent a step.
	if (rawSamples === 0) return 0;
	const lo = Math.round((WHEEL_MIN_MS * t.sampleRate) / 1000);
	const hi = Math.round((WHEEL_MAX_MS * t.sampleRate) / 1000);
	const magnitude = Math.min(Math.max(Math.abs(rawSamples), lo), hi);
	return Math.sign(rawSamples) * magnitude;
}

/**
 * Move the cursor by a number of samples, then bring it back into view if it
 * left. Exported because the wheel needs it too: every control in this app
 * moves the CURSOR and lets the window follow, and a wheel that panned the
 * view instead would be the only one that did not.
 */
export function moveCursorSamples(
	s: NavState,
	deltaSamples: number,
	widthPx: number
): NavState {
	return moveCursor(s, deltaSamples, widthPx);
}

function moveCursor(s: NavState, deltaSamples: number, widthPx: number): NavState {
	const total = s.timeline.totalSamples;
	// validindex(): the cursor is clamped to the signal, never wrapped.
	const next = Math.min(Math.max(0, Math.round(s.cursorSample + deltaSamples)), Math.max(0, total - 1));
	return revealCursor({ ...s, cursorSample: next }, widthPx);
}

/** b/f/B/F: move the cursor by a fixed number of milliseconds. */
export function moveCursorMs(s: NavState, deltaMs: number, widthPx: number): NavState {
	return moveCursor(s, (deltaMs * s.timeline.sampleRate) / 1000, widthPx);
}

/** How much of the window an arrow key moves it: a quarter, so what was in the middle of the window is still in view. */
export const WINDOW_STEP = 0.25;

/**
 * Left/right arrow: move the window back or forward by a quarter of its width. The window keeps its size (4 s stays 4 s, and moves
 * by 1 s) and the cursor stays where it is; the view stops at the start and at the end of the recording. (The original stepped the
 * cursor a whole window, so the view jumped by a whole window.)
 */
export function stepByWindow(s: NavState, direction: -1 | 1, widthPx: number): NavState {
	const t = s.timeline;
	const span = visibleSamples(t, widthPx);
	return { ...s, timeline: clampScroll({ ...t, viewStartSample: Math.round(t.viewStartSample + direction * span * WINDOW_STEP) }, widthPx) };
}

/** Up arrow: halve the window and re-centre it on the cursor. */
export function zoomIn(s: NavState, widthPx: number): NavState {
	const t = s.timeline;
	const oneMs = t.sampleRate / 1000;
	let span = visibleSamples(t, widthPx) / 2;
	// zoomin()'s floor, reproduced including its lookahead: it stops when the
	// NEXT halving would fall under a millisecond, so the smallest window is
	// one millisecond rather than an arbitrary fraction of one.
	if (span / 2 < oneMs) span = oneMs;
	const start = s.cursorSample - span / 2;
	return { ...s, timeline: withSpan(t, start, span, widthPx) };
}

/** Down arrow: double the window, expanding about the current view. */
export function zoomOut(s: NavState, widthPx: number): NavState {
	const t = s.timeline;
	const span = visibleSamples(t, widthPx);
	return { ...s, timeline: withSpan(t, t.viewStartSample - span / 2, span * 2, widthPx) };
}

/** J: fit the selected region to the window. */
export function showSelection(s: NavState, widthPx: number): NavState {
	if (s.selectionStart === null || s.selectionEnd === null) return s;
	const lo = Math.min(s.selectionStart, s.selectionEnd);
	const hi = Math.max(s.selectionStart, s.selectionEnd);
	if (hi <= lo) return s;
	return { ...s, timeline: withSpan(s.timeline, lo, hi - lo, widthPx) };
}

/**
 * Dispatch one key. Returns null when the key means nothing here, so the
 * caller can leave the browser's own handling alone rather than swallowing
 * every keystroke on the page.
 */
export function handleKey(s: NavState, key: string, widthPx: number): NavResult | null {
	const total = s.timeline.totalSamples;
	const last = Math.max(0, total - 1);

	switch (key) {
		// Time menu, in the order the original lists it.
		case 'b':
			return { state: moveCursorMs(s, -10, widthPx) };
		case 'f':
			return { state: moveCursorMs(s, 10, widthPx) };
		case 'B':
			return { state: moveCursorMs(s, -50, widthPx) };
		case 'F':
			return { state: moveCursorMs(s, 50, widthPx) };
		case 'ArrowLeft':
			return { state: stepByWindow(s, -1, widthPx) };
		case 'ArrowRight':
			return { state: stepByWindow(s, 1, widthPx) };
		case 'ArrowUp':
			return { state: zoomIn(s, widthPx) };
		case 'ArrowDown':
			return { state: zoomOut(s, widthPx) };

		case 'w':
			return { state: { ...s, selectionStart: s.cursorSample } };
		case 'e':
			return { state: { ...s, selectionEnd: s.cursorSample } };
		case 'W':
			return { state: { ...s, selectionStart: 0 } };
		case 'E':
			return { state: { ...s, selectionEnd: last } };
		case '^':
			return { state: { ...s, selectionStart: 0, selectionEnd: last } };
		case '1':
			return s.selectionStart === null
				? { state: s }
				: { state: moveCursor({ ...s, cursorSample: s.selectionStart }, 0, widthPx) };
		case '2':
			return s.selectionEnd === null
				? { state: s }
				: { state: moveCursor({ ...s, cursorSample: s.selectionEnd }, 0, widthPx) };
		case 'J':
			return { state: showSelection(s, widthPx) };

		// Actions the caller owns: a dialog, or the audio element.
		case 't':
			return { state: s, request: { kind: 'goto-time' } };
		case 'p':
			return { state: s, request: { kind: 'play-region' } };
		case 'P':
			return { state: s, request: { kind: 'play-all' } };
		case '0':
			return { state: s, request: { kind: 'stop-audio' } };
		// Not in the original, which had no space binding at all. Added
		// because every audio tool built since has it and a reader will try
		// it before reading any help.
		case ' ':
			return { state: s, request: { kind: 'play-pause' } };
		case '?':
			return { state: s, request: { kind: 'help' } };

		// Spectrum menu: ',' Lighten spectrogram, '.' Darken spectrogram.
		case ',':
			return { state: s, request: { kind: 'lighten' } };
		case '.':
			return { state: s, request: { kind: 'darken' } };
		// "u Set msec in spectrogram": wideband against narrowband.
		case 'u':
			return { state: s, request: { kind: 'cycle-window' } };
		// Not in the original, which had no key for these - its '8' opened a
		// dialog. Same parameters, reachable without one.
		case '[':
			return { state: s, request: { kind: 'contrast-less' } };
		case ']':
			return { state: s, request: { kind: 'contrast-more' } };
		case 'g':
			return { state: s, request: { kind: 'cycle-levels' } };
		// The annotation lane to look at (design 19): y steps to the next one, Y to none. The lane's boundaries are then drawn over the signal.
		case 'y':
			return { state: s, request: { kind: 'next-lane' } };
		case 'Y':
			return { state: s, request: { kind: 'no-lane' } };
		// The shifted forms of [ and ], following the app's own idiom where a
		// capital is the same control at another setting: b/B, f/F, w/W.
		case '{':
			return { state: s, request: { kind: 'gamma-down' } };
		case '}':
			return { state: s, request: { kind: 'gamma-up' } };
		case 'G':
			return { state: s, request: { kind: 'reset-gram' } };

		// Spectrum menu: "d DFT magnitude", "s Smoothed spectrum",
		// "l Linear-prediction + DFT". The original's own accelerators.
		case 'd':
			return { state: s, request: { kind: 'spectrum-dft' } };
		case 's':
			return { state: s, request: { kind: 'spectrum-smoothed' } };
		case 'l':
			return { state: s, request: { kind: 'spectrum-lpc' } };
		// Not in the original, whose spectrum window holds one representation
		// at a time. The capital follows the app's own idiom - b/B, f/F, w/W -
		// where a shifted key is the same control at another setting.
		case 'L':
			return { state: s, request: { kind: 'spectrum-both' } };

		// The LPC order, params[NC]. 'n' is the original's own symbol for it
		// in the parameter table (xkl.c:224); there it opens a dialog, which
		// this has no equivalent of, so n/N step it the way [ and ] step the
		// spectrogram's range.
		// Step the active annotation tier. Not in the original, which has
		// simple labels rather than tiers; the shifted forms of , and . read
		// as "back" and "forward" and leave the unshifted pair to contrast.
		case '<':
			return { state: s, request: { kind: 'tier-back' } };
		case '>':
			return { state: s, request: { kind: 'tier-forward' } };

		case 'n':
			return { state: s, request: { kind: 'lpc-fewer' } };
		case 'N':
			return { state: s, request: { kind: 'lpc-more' } };

		default:
			return null;
	}
}

/** t: jump the cursor to an absolute time, the dialog's job done. */
export function gotoMs(s: NavState, ms: number, widthPx: number): NavState {
	const sample = Math.round((ms * s.timeline.sampleRate) / 1000);
	return moveCursor({ ...s, cursorSample: sample }, 0, widthPx);
}

/**
 * What the help overlay lists.
 *
 * `keys` holds real KeyboardEvent.key values and `display` what a reader
 * should see. Carrying both is what lets a test assert that every binding the
 * help advertises is one the dispatcher actually handles - the two drifting
 * apart is the ordinary way a help screen starts lying.
 */
export interface Binding {
	group: string;
	keys: string[];
	display: string;
	action: string;
}

export const BINDINGS: Binding[] = [
	{ group: 'Move', keys: ['b', 'f'], display: 'b / f', action: 'Cursor back / forward 10 ms' },
	{ group: 'Move', keys: ['B', 'F'], display: 'B / F', action: 'Cursor back / forward 50 ms' },
	{
		group: 'Move',
		keys: ['ArrowLeft', 'ArrowRight'],
		display: '\u2190 / \u2192',
		action: 'Move the window back / forward by a quarter of its width'
	},
	{ group: 'Move', keys: ['t'], display: 't', action: 'Move cursor to a time in seconds' },
	{ group: 'Zoom', keys: ['ArrowUp'], display: '\u2191', action: 'Zoom in, centred on the cursor' },
	{ group: 'Zoom', keys: ['ArrowDown'], display: '\u2193', action: 'Zoom out' },
	{ group: 'Zoom', keys: ['J'], display: 'J', action: 'Fit the selected region w\u2192e' },
	{ group: 'Select', keys: ['w', 'e'], display: 'w / e', action: 'Set start / end of region to cursor' },
	{
		group: 'Select',
		keys: ['W', 'E'],
		display: 'W / E',
		action: 'Set start to file start / end to file end'
	},
	{ group: 'Select', keys: ['^'], display: '^', action: 'Select the whole file' },
	{ group: 'Select', keys: ['1', '2'], display: '1 / 2', action: 'Move cursor to start / end of region' },
	{ group: 'Audio', keys: ['p'], display: 'p', action: 'Play the selected label, or the region w\u2192e' },
	{ group: 'Audio', keys: ['P'], display: 'P', action: 'Play the whole file' },
	{ group: 'Audio', keys: ['0'], display: '0', action: 'Stop playback' },
	{ group: 'Audio', keys: [' '], display: 'Space', action: 'Play / pause' },
	{
		group: 'Spectrum slice',
		keys: ['d', 's', 'l'],
		display: 'd / s / l',
		action: 'DFT only / + smoothed / + LPC'
	},
	{
		group: 'Spectrum slice',
		keys: ['L'],
		display: 'L',
		action: 'Both envelopes at once'
	},
	{
		group: 'Spectrum slice',
		keys: ['n', 'N'],
		display: 'n / N',
		action: 'LPC order down / up (2\u201320)'
	},
	{
		group: 'Annotation',
		keys: ['y', 'Y'],
		display: 'y / Y',
		action: 'Look at the next lane (its boundaries are drawn over the signal) / at no lane'
	},
	{
		group: 'Annotation',
		keys: ['<', '>'],
		display: '< / >',
		action: 'Cursor to the previous / next annotation'
	},
	{
		group: 'Annotation',
		keys: [],
		display: 'F2 / Enter',
		action: 'Change the selected item (label, edges) in the Properties dialog'
	},
	{
		group: 'Annotation',
		keys: [],
		display: 'View | Edit switch',
		action: 'Turn Edit mode on or off; edit one lane at a time'
	},
	{
		group: 'Annotation',
		keys: [],
		display: 'Tab to a boundary',
		action: 'Reach the boundaries of the selected label (then \u2190 / \u2192)'
	},
	{
		group: 'Annotation',
		keys: [],
		display: '\u2190 / \u2192 on a boundary',
		action: 'Nudge a boundary 1 ms (Shift 10 ms); Ctrl: this lane only'
	},
	{
		group: 'Annotation',
		keys: [],
		display: 'Shift + \u2190 / \u2192, Shift+click, drag',
		action: 'Select: take a run of labels in the lane being edited (Escape gives it up); p plays it'
	},
	{
		group: 'Annotation',
		keys: [],
		display: 'Ctrl+\u2190 / Ctrl+\u2192 on a run',
		action: 'Move every boundary of the selected run 1 ms (Shift 10 ms), in this lane; all or none; Ctrl+J merges the run'
	},
	{ group: 'Annotation', keys: [], display: 'Ctrl+Z / Ctrl+Shift+Z', action: 'Undo / redo an edit or a move' },
	{
		group: 'Annotation',
		keys: [],
		display: 'F8 / Shift+F8',
		action: 'Go to the next / previous nesting disagreement'
	},
	{
		group: 'Zoom',
		keys: [],
		display: 'z',
		action: 'Zoom to the selected label, run or landmark, or else the region w\u2192e, with half its length either side'
	},
	{
		group: 'Annotation',
		keys: [],
		display: 'a',
		action: 'Annotate the region w\u2192e: opens the dialog (Edit mode)'
	},
	{
		group: 'Annotation',
		keys: [],
		display: 'Insert',
		action: 'Add a landmark, or split the interval, at the cursor'
	},
	{
		group: 'Annotation',
		keys: [],
		display: 'Ctrl+C / Ctrl+V',
		action: 'Copy / paste the selected label or landmark'
	},
	{
		group: 'Annotation',
		keys: [],
		display: 'Ctrl+X',
		action: 'Cut the selected label or landmark'
	},
	{
		group: 'Annotation',
		keys: [],
		display: 'Ctrl+J',
		action: 'Merge the selected interval with the next one'
	},
	{
		group: 'Annotation',
		keys: [],
		display: 'Delete',
		action: 'Delete the selected label or landmark (asks first)'
	},
	{
		group: 'Annotation',
		keys: [],
		display: 'Ctrl+F',
		action: 'Find in the labels (Enter: next, Esc: close)'
	},
	{
		group: 'Annotation',
		keys: [],
		display: 'Alt+S / Alt+I / Alt+D',
		action: 'Choose the Select / Insert / Delete tool (Edit mode); Esc goes back to Select'
	},
	{
		group: 'Annotation',
		keys: [],
		display: 'Ctrl+S',
		action: 'Save the edits'
	},
	{
		group: 'Spectrogram',
		keys: [',', '.'],
		display: ', / .',
		action: 'Lighten / darken'
	},
	{
		group: 'Spectrogram',
		keys: ['u'],
		display: 'u',
		action: 'Window: wideband 6.4 ms / narrowband 25.6 ms'
	},
	{
		group: 'Spectrogram',
		keys: ['[', ']'],
		display: '[ / ]',
		action: 'Less / more contrast (dB range shown)'
	},
	{
		group: 'Spectrogram',
		keys: ['g'],
		display: 'g',
		action: 'Grey levels: smooth / 9 / 5 / 3'
	},
	{
		group: 'Spectrogram',
		keys: ['{', '}'],
		display: '{ / }',
		action: 'Gamma: lift / suppress quiet detail'
	},
	{
		group: 'Spectrogram',
		keys: ['G'],
		display: 'G',
		action: 'Reset contrast, gamma and levels'
	},
	{ group: 'Mouse', keys: [], display: 'Wheel', action: 'Cursor back / forward (the active view)' },
	{
		group: 'Mouse',
		keys: [],
		display: 'Shift + wheel',
		action: 'Pan the view'
	},
	{ group: 'Mouse', keys: [], display: 'Click', action: 'Move the cursor there (first click on another view: make it active)' },
	{ group: 'Mouse', keys: [], display: 'Hover a label', action: 'Show it whole' },
	{
		group: 'Mouse',
		keys: [],
		display: 'Double-click a label',
		action: 'Zoom to it'
	},
	{
		group: 'Mouse',
		keys: [],
		display: 'Right-click a label or a landmark',
		action: 'Change its label and edges in the Properties dialog (Shift: the browser\'s menu)'
	},
	{
		group: 'Mouse',
		keys: [],
		display: 'Drag a boundary',
		action: 'Move a boundary; Ctrl: this lane only; Esc: cancel'
	},
	{ group: 'Page', keys: [], display: 'Ctrl+P', action: 'Print the page (every view)' },
	{ group: 'Help', keys: ['?'], display: '?', action: 'Show this list' }
];

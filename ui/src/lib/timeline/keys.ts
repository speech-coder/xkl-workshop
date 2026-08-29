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
	| { kind: 'help' };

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

/**
 * Left/right arrow: step the cursor by the width of the window, or by exactly
 * 1 ms once the window is down to a millisecond (stepleft/stepright).
 */
export function stepByWindow(s: NavState, direction: -1 | 1, widthPx: number): NavState {
	const oneMs = s.timeline.sampleRate / 1000;
	const span = visibleSamples(s.timeline, widthPx);
	const step = span <= oneMs ? oneMs : span;
	return moveCursor(s, direction * step, widthPx);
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
		action: 'Cursor back / forward one window'
	},
	{ group: 'Move', keys: ['t'], display: 't', action: 'Move cursor to a time in ms' },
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
	{ group: 'Audio', keys: ['p'], display: 'p', action: 'Play the selected region w\u2192e' },
	{ group: 'Audio', keys: ['P'], display: 'P', action: 'Play the whole file' },
	{ group: 'Audio', keys: ['0'], display: '0', action: 'Stop playback' },
	{ group: 'Audio', keys: [' '], display: 'Space', action: 'Play / pause (not in the original)' },
	{ group: 'Help', keys: ['?'], display: '?', action: 'Show this list' }
];

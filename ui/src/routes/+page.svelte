<script lang="ts">
	import WaveformLane from '$lib/components/WaveformLane.svelte';
	import TierLane, { type Interval } from '$lib/components/TierLane.svelte';
	import TimeLane from '$lib/components/TimeLane.svelte';
	import FormantLane from '$lib/components/FormantLane.svelte';
	import KeyHelp from '$lib/components/KeyHelp.svelte';
	import SpectrogramLane from '$lib/components/SpectrogramLane.svelte';
	import { DEFAULT_WINDOW_MS, nextWindowMs } from '$lib/spectrogram/gram';
	import { wheelPixels } from '$lib/waveform/render';
	import ThemeToggle from '$lib/theme/ThemeToggle.svelte';
	import {
		gotoMs,
		handleKey,
		moveCursorSamples,
		wheelStepSamples,
		type NavState
	} from '$lib/timeline/keys';
	import { apply, readStoredMode, storeMode, type ThemeMode } from '$lib/theme/theme';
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
		frameIndexAt,
		sliceWindowFits,
		spectralSlice,
		type CorpusItem,
		type Layer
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

	/** One span per letter, coloured in order by the --title-* tokens. */
	const WORDMARK = ['x', 'k', 'l', 'a', 'b'];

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
	const LEVEL_CYCLE = [0, 9, 5, 3];
	/** 'u' cycles wideband and narrowband; see WINDOWS_MS. */
	let gramWindowMs = $state(DEFAULT_WINDOW_MS);
	let waveform = $state<ReturnType<typeof WaveformLane> | null>(null);

	let tiers = $state<{ name: string; intervals: Interval[] }[]>([]);
	/**
	 * The full energy layer, kept alongside the decimated intervals the lane
	 * draws. The readout answers for the frame the cursor is on; the boxes
	 * show every twenty-fifth frame, so reading a box would be wrong by up to
	 * a quarter of a second.
	 */
	let energyLayer = $state<Layer | null>(null);
	let slice = $state<Awaited<ReturnType<typeof spectralSlice>> | null>(null);
	/** Why there is no slice, when that is an ordinary fact rather than a fault. */
	let sliceNote = $state<string | null>(null);

	/** The slice window, in one place: the readout and the fit test must agree. */
	const SLICE_WINDOW_MS = 25.6;

	// ssr = false, so this runs in the browser and can read storage directly:
	// the mode is known before the first render rather than corrected after it.
	// The inline script in app.html has already stamped the same value on
	// <html>, which is what stops a flash of the wrong theme.
	let themeMode = $state<ThemeMode>(readStoredMode());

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
		sliceNote = null;
		energyLayer = null;
		cursorSample = null;
		selectionStart = null;
		selectionEnd = null;
		analyze(selected, [{ type: 'energy' }])
			.then((res) => {
				const m = res._manifest;
				energyLayer = res.layers[0] ?? null;
				timeline = createTimeline(m.pcm_sample_rate, m.pcm_duration_samples, laneWidth);
				// One synthetic tier until the tiers package exists, so the
				// alignment claim has something to align against.
				tiers = [
					{
						name: 'energy',
						intervals: energyToIntervals(res.layers[0])
					}
				];
			})
			.catch((e) => (error = String(e)));
	});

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
		if (event.ctrlKey || event.metaKey || event.altKey) return;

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

	function promptForTime() {
		const answer = window.prompt('Move cursor to time (ms)');
		if (answer === null) return;
		const ms = Number(answer.trim());
		if (!Number.isFinite(ms)) {
			error = `Not a time: ${answer}`;
			return;
		}
		const before: NavState = { timeline, cursorSample: cursorSample ?? 0, selectionStart, selectionEnd };
		applyNav(gotoMs(before, ms, laneWidth), before.cursorSample);
	}

	/** Energy at the instant under the cursor, not at the start of its box. */
	let energyReadout = $derived.by(() => {
		if (!energyLayer || cursorSample === null) return null;
		const i = frameIndexAt(energyLayer, cursorSample);
		return i === null ? null : `${energyLayer.values[i]} dB`;
	});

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

	function energyToIntervals(layer: { t0: number[]; values: number[]; hop_samples: number }) {
		const out: Interval[] = [];
		for (let i = 0; i < layer.t0.length; i += 25) {
			out.push({
				id: `e${layer.t0[i]}`,
				start_sample: layer.t0[i],
				end_sample: layer.t0[i] + layer.hop_samples * 25,
				label: `${layer.values[i]} dB`
			});
		}
		return out;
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

	function seek(sample: number) {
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
		sliceTimer = setTimeout(() => requestSlice(sample), 120);
	}

	async function requestSlice(sample: number) {
		if (!selected) return;
		// Responses can arrive out of order; only the newest may be shown, or
		// a slow early request would overwrite a fast later one and the
		// readout would disagree with the cursor.
		const token = ++sliceToken;
		try {
			const got = await spectralSlice(selected, sampleToMs(timeline, sample), {
				window_ms: SLICE_WINDOW_MS,
				representation: 'smoothed'
			});
			if (token === sliceToken) {
				slice = got;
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

<svelte:window onkeydown={onKeydown} />

<main>
	<header>
		<!-- aria-label carries the word; the spans are one letter each and a
		     screen reader given them bare can spell it out. -->
		<h1 aria-label="xklab">
			{#each WORDMARK as letter, i (i)}<span aria-hidden="true">{letter}</span>{/each}
		</h1>
		<select bind:value={selected}>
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
		<div class="lanes" onwheel={onWheel} onclick={onLaneClick} role="presentation">
				<WaveformLane
				bind:this={waveform}
				audioUrl={audioUrl(selected)}
				{timeline}
				gutter="{GUTTER_PX}px"
				themeKey={themeMode}
				onTrackWidth={setLaneWidth}
				windowSamples={Math.round((SLICE_WINDOW_MS * timeline.sampleRate) / 1000)}
				{cursorSample}
				{selectionStart}
				{selectionEnd}
			/>

			<SpectrogramLane
				item={selected}
				{timeline}
				width={laneWidth}
				{cursorSample}
				gutter="{GUTTER_PX}px"
				themeKey={themeMode}
				rangeDb={gramRangeDb}
				windowMs={gramWindowMs}
			/>

			<TimeLane {timeline} width={laneWidth} {cursorSample} gutter="{GUTTER_PX}px" />

			{#each tiers as tier (tier.name)}
				<TierLane
					name={tier.name}
					intervals={tier.intervals}
					{timeline}
					{cursorSample}
					gutter="{GUTTER_PX}px"
					readout={tier.name === 'energy' ? energyReadout : null}
					onSelect={(iv) => seek(iv.start_sample)}
				/>
			{/each}

			{#if slice}
				<FormantLane
					f0Hz={slice.f0_hz}
					peaks={slice.peaks}
					rmsDb={slice.rms_db}
					representation={slice._manifest.representation}
					gutter="{GUTTER_PX}px"
				/>
			{:else if sliceNote}
				<p class="hint">{sliceNote}</p>
			{:else}
				<p class="hint">Click the waveform, or press <kbd>?</kbd> for the keyboard commands.</p>
			{/if}
		</div>
	{/if}
</main>

<KeyHelp open={helpOpen} onClose={() => (helpOpen = false)} />

<style>
	main {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
		padding: 1.25rem;
		max-width: 1100px;
		margin: 0 auto;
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
	h1 span:nth-child(1) {
		color: var(--title-1);
	}
	h1 span:nth-child(2) {
		color: var(--title-2);
	}
	h1 span:nth-child(3) {
		color: var(--title-3);
	}
	h1 span:nth-child(4) {
		color: var(--title-4);
	}
	h1 span:nth-child(5) {
		color: var(--title-5);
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
	.lanes {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
	}
	.hint {
		color: var(--muted);
		font-size: 0.85rem;
	}
	.hint kbd {
		padding: 0.05rem 0.3rem;
		border: 1px solid var(--border);
		border-radius: 3px;
		background: var(--surface-sunken);
		font: inherit;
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

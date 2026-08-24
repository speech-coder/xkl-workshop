<script lang="ts">
	import WaveformLane from '$lib/components/WaveformLane.svelte';
	import TierLane, { type Interval } from '$lib/components/TierLane.svelte';
	import TimeLane from '$lib/components/TimeLane.svelte';
	import FormantLane from '$lib/components/FormantLane.svelte';
	import ThemeToggle from '$lib/theme/ThemeToggle.svelte';
	import {
		apply,
		readStoredMode,
		resolve,
		storeMode,
		type ThemeMode
	} from '$lib/theme/theme';
	import {
		createTimeline,
		zoomAt,
		scrollBySamples,
		sampleToMs,
		sampleToSeconds,
		type TimelineState
	} from '$lib/timeline/timeline';
	import { analyze, audioUrl, listCorpus, spectralSlice, type CorpusItem } from '$lib/api/client';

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
	 * same screen pixel in all of them. Held here rather than in the lanes
	 * because it is a property of the page, not of any one lane, and getting it
	 * wrong misaligns the time axis from the waveform it is labelling.
	 */
	const GUTTER_PX = 112;

	let items = $state<CorpusItem[]>([]);
	let selected = $state<string | null>(null);
	let error = $state<string | null>(null);

	// Measured, not assumed: the timeline's samplesPerPixel is only meaningful
	// against the real width of a track.
	let pageWidth = $state(0);
	let laneWidth = $derived(Math.max(120, pageWidth - GUTTER_PX - 2));

	let timeline = $state<TimelineState>(createTimeline(16000, 16000, 1000));
	let cursorSample = $state<number | null>(null);

	let tiers = $state<{ name: string; intervals: Interval[] }[]>([]);
	let slice = $state<Awaited<ReturnType<typeof spectralSlice>> | null>(null);

	// ssr = false, so this runs in the browser and can read storage directly:
	// the mode is known before the first render rather than corrected after it.
	// The inline script in app.html has already stamped the same value on
	// <html>, which is what stops a flash of the wrong theme.
	const initialMode = readStoredMode();
	let themeMode = $state<ThemeMode>(initialMode);
	let resolvedTheme = $state<'light' | 'dark'>(resolve(initialMode));

	// Deliberately two effects. The first depends on themeMode; the second
	// must not, or it would tear down and re-register its listener on every
	// theme change. Reading themeMode inside the callback rather than in the
	// effect body is what keeps it out of the dependency set.
	$effect(() => {
		apply(themeMode);
		resolvedTheme = resolve(themeMode);
	});

	$effect(() => {
		// Follow the system while the mode is 'system': a viewer whose desktop
		// switches at sunset should not have to reload.
		const mq = window.matchMedia('(prefers-color-scheme: dark)');
		const onChange = () => {
			if (themeMode === 'system') resolvedTheme = resolve('system');
		};
		mq.addEventListener('change', onChange);
		return () => mq.removeEventListener('change', onChange);
	});

	function setTheme(mode: ThemeMode) {
		themeMode = mode;
		storeMode(mode);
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
		cursorSample = null;
		analyze(selected, [{ type: 'energy' }])
			.then((res) => {
				const m = res._manifest;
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

	async function seek(sample: number) {
		cursorSample = sample;
		if (!selected) return;
		try {
			slice = await spectralSlice(selected, sampleToMs(timeline, sample), {
				window_ms: 25.6,
				representation: 'smoothed'
			});
		} catch (e) {
			// Too close to an end for the window is an ordinary outcome at the
			// edges, not a failure worth clearing the view for.
			slice = null;
			error = String(e);
		}
	}
</script>

<main bind:clientWidth={pageWidth}>
	<header>
		<h1>xkl workshop</h1>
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
		<ThemeToggle mode={themeMode} onChange={setTheme} />
	</header>

	{#if error}<p class="error">{error}</p>{/if}

	{#if selected}
		<WaveformLane
			audioUrl={audioUrl(selected)}
			{timeline}
			gutter="{GUTTER_PX}px"
			themeKey={resolvedTheme}
			onSeek={seek}
			onZoom={(f, x) => (timeline = zoomAt(timeline, x, f, laneWidth))}
			onScroll={(d) => (timeline = scrollBySamples(timeline, d, laneWidth))}
		/>

		<TimeLane {timeline} width={laneWidth} {cursorSample} gutter="{GUTTER_PX}px" />

		{#each tiers as tier (tier.name)}
			<TierLane
				name={tier.name}
				intervals={tier.intervals}
				{timeline}
				{cursorSample}
				gutter="{GUTTER_PX}px"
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
		{:else}
			<p class="hint">Click the waveform to analyse a slice at that instant.</p>
		{/if}
	{/if}
</main>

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
		font-size: 1.1rem;
		font-weight: 500;
		margin: 0;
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
	.hint {
		color: var(--muted);
		font-size: 0.85rem;
	}
</style>

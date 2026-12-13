<script lang="ts">
	import { pinIsAlt } from '../view/pins';
	/**
	 * The f0 / formant readout for the instant under the cursor.
	 *
	 * A NOTE ON THE LABELS. What the service returns are peak-picked maxima of
	 * the smoothed spectrum, in ascending frequency — the same freq/amp/hidden
	 * triples the Motif UI listed, unlabelled. Numbering them F1…Fn is an
	 * interpretation the legacy application never made, and it is not free:
	 *
	 *   - the lowest peak is usually F1, but in a low, strongly voiced frame it
	 *     can be an f0 harmonic instead, which shifts every label above it;
	 *   - the list length varies frame to frame (golden-motif-xkl.json records
	 *     a 2219 Hz peak vanishing over a 2 ms cursor move), so Fn does not
	 *     denote the same resonance in two adjacent frames.
	 *
	 * So the numbering is a reading aid, not a formant track. `hidden` peaks —
	 * inferred from the derivative rather than located as real maxima, the "*"
	 * of the Motif list — are marked, because those are the ones where the
	 * numbering is least trustworthy.
	 *
	 * No $app, $env or store imports (W17).
	 */
	export interface Peak {
		freq_hz: number;
		amp: number;
		hidden: boolean;
	}

	let {
		f0Hz = null,
		peaks = [],
		rmsDb = null,
		representation = null,
		maxFormants = 0,
		gutter = '7rem',
		note = null,
		pinned = new Set<string>(),
		atMs = null,
		onPin = () => {},
		onClear = () => {}
	}: {
		/** null means there is no analysis at this instant - distinct from 0,
		 *  which is a reading (unvoiced). */
		f0Hz?: number | null;
		peaks?: Peak[];
		rmsDb?: number | null;
		representation?: string | null;
		/** 0 shows every peak. Truncating made the text disagree with the
		 *  spectrum plot beside it, which marks them all: at many instants
		 *  there are five or six, and a reader matching arrows to labels
		 *  would find two arrows with no chip. */
		maxFormants?: number;
		gutter?: string;
		/** Why there is nothing to show, when that is an ordinary fact. */
		note?: string | null;
		/** The labels pinned (`F0`, `F1`…): design 21. A pin is a label, and follows the cursor. */
		pinned?: ReadonlySet<string>;
		/** The instant of the slice, for what a chip says when hovered. */
		atMs?: number | null;
		onPin?: (label: string) => void;
		onClear?: () => void;
	} = $props();

	// f0 = 0 is a real reading — unvoiced, or detection declined to guess —
	// not a missing value, so it is shown as such rather than as "0 Hz".
	// null is the missing one: no slice was analysed at all.
	let analysed = $derived(f0Hz !== null);
	let voiced = $derived((f0Hz ?? 0) > 0);
	let shown = $derived(maxFormants > 0 ? peaks.slice(0, maxFormants) : peaks);
	let extra = $derived(maxFormants > 0 ? Math.max(0, peaks.length - maxFormants) : 0);

	// What a chip says as its name and on hover: value, unit, level and the instant. The time is the one thing the chip does not show.
	const at = $derived(atMs === null ? '' : `, at ${atMs.toFixed(1)} ms`);
	const f0Name = $derived(voiced ? `F0 ${f0Hz} Hz${at}` : `F0 ${analysed ? 'unvoiced' : 'has no analysis'}${at}`);
	const peakName = (i: number) => `F${i + 1} ${peaks[i].freq_hz} Hz, ${peaks[i].amp} dB${peaks[i].hidden ? ', inferred' : ''}${at}`;
	// A pinned label with no chip in this frame (a fifth peak that is not there) is still a pin, and is shown so that it can be unpinned.
	let absent = $derived(
		[...pinned]
			.filter((l) => l !== 'F0' && !shown.some((_, i) => `F${i + 1}` === l))
			.sort((a, b) => Number(a.slice(1)) - Number(b.slice(1)))
	);
</script>

<div class="formants" data-track="formants">
	<div class="name" style="flex-basis: {gutter}">
		f0 / formants
		{#if representation}<em>{representation}</em>{/if}
	</div>

	<div class="track">
		<div class="row">
			<button type="button" class="cell f0" class:unvoiced={!voiced} class:pinned={pinned.has('F0')} class:absent={pinned.has('F0') && !voiced} aria-pressed={pinned.has('F0')} aria-label={f0Name} title={f0Name} onclick={() => onPin('F0')}>
				<span class="dot" aria-hidden="true"></span>
				<span class="tag">F0</span>
				{#if !analysed}
					<span class="freq none">—</span>
				{:else if voiced}
					<span class="freq">{f0Hz}</span><span class="unit">Hz</span>
				{:else}
					<span class="freq none">unvoiced</span>
				{/if}
			</button>

			{#each shown as peak, i (i)}
				<button type="button" class="cell" class:inferred={peak.hidden} class:pinned={pinned.has(`F${i + 1}`)} class:alt={pinIsAlt(`F${i + 1}`)} aria-pressed={pinned.has(`F${i + 1}`)} aria-label={peakName(i)} title={peakName(i)} onclick={() => onPin(`F${i + 1}`)}>
					<span class="dot" aria-hidden="true"></span>
					<span class="tag">F{i + 1}</span>
					<span class="freq">{peak.freq_hz}</span><span class="unit">Hz</span>
					<span class="amp">{peak.amp} dB</span>
					{#if peak.hidden}<span class="star">*</span>{/if}
				</button>
			{:else}
				<div class="cell empty">
					{analysed ? 'no peaks in this frame' : (note ?? 'no analysis at this instant')}
				</div>
			{/each}

			{#each absent as label (label)}
				<button type="button" class="cell pinned absent" aria-pressed="true" aria-label="{label} is not in this frame" title="{label} is not in this frame" onclick={() => onPin(label)}>
					<span class="dot" aria-hidden="true"></span>
					<span class="tag">{label}</span>
					<span class="freq none">not in this frame</span>
				</button>
			{/each}

			{#if rmsDb !== null}
				<div class="cell rms">
					<span class="tag">RMS</span>
					<span class="freq">{rmsDb}</span><span class="unit">dB</span>
				</div>
			{/if}
			{#if pinned.size > 0}
				<button type="button" class="clear" onclick={onClear}>Clear pins</button>
			{/if}
		</div>

		<p class="caveat">
			Peak-picked maxima in ascending order, not a formant track — the
			numbering can shift between adjacent frames.
			{#if extra > 0}<strong>{extra} further peak{extra === 1 ? '' : 's'} above F{maxFormants}.</strong>{/if}
		</p>
	</div>
</div>

<style>
	.formants {
		display: flex;
		align-items: stretch;
		border: 1px solid var(--border);
		border-radius: 6px;
		overflow: hidden;
		background: var(--surface);

		/* A CONSTANT height, so the spectrum plot below it never moves.
		
		   The chip list wraps, so this lane grew and shrank with the number of
		   peaks - and at many instants that changes between adjacent frames
		   (golden-motif-xkl.json records a peak appearing over a 2 ms cursor
		   move). Every such change shifted the plot under it while the reader
		   was looking at it.
		
		   Room for three rows of chips plus the caveat:
		     3 chips   3 x (1.15rem line + 0.4rem padding + 2px border)
		     2 gaps    2 x 0.4rem
		     padding   2 x 0.5rem            (.track)
		     caveat    0.45rem + 2 x 0.98rem (two lines at 0.7rem/1.4)
		   border-box, so the 1px border above is inside the figure. */
		box-sizing: border-box;
		height: calc(8.9rem + 8px);
	}
	.name {
		flex-grow: 0;
		flex-shrink: 0;
		display: flex;
		flex-direction: column;
		justify-content: center;
		gap: 0.15rem;
		padding: 0.5rem 0.75rem;
		border-right: 1px solid var(--border);
		background: var(--surface-sunken);
		color: var(--muted);
		font-size: 0.7rem;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}
	.name em {
		font-style: normal;
		letter-spacing: 0;
		text-transform: none;
		color: var(--subtle);
	}
	.track {
		flex: 1;
		min-width: 0;
		padding: 0.5rem 0.75rem;
		/* Scrolls rather than clips: a fourth row of chips is rare, and losing
		   a formant silently is worse than a scrollbar. */
		overflow-y: auto;
	}
	.row {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
	}
	.cell {
		display: flex;
		align-items: baseline;
		gap: 0.3rem;
		padding: 0.2rem 0.5rem;
		/* Explicit, because the lane's fixed height is computed from it. */
		line-height: 1.15rem;
		border: 1px solid var(--border);
		border-radius: 4px;
		background: var(--surface-sunken);
		font-size: 0.8rem;
		font-variant-numeric: tabular-nums;
	}
	.tag {
		color: var(--muted);
		font-size: 0.68rem;
		font-weight: 600;
		letter-spacing: 0.04em;
	}
	.freq {
		color: var(--text);
		font-weight: 500;
	}
	.unit,
	.amp {
		color: var(--subtle);
		font-size: 0.72rem;
	}
	/* A chip is a button (design 21): the one that pins it. The F0 chip used to wear the accent, which now reads as pinned. */
	button.cell {
		font: inherit;
		font-size: 0.8rem;
		color: inherit;
		cursor: pointer;
	}
	button.cell:not(.pinned):hover {
		border-color: var(--muted);
	}
	button.cell:focus-visible,
	.clear:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
	}
	/* The pin: a dot that fills, and the pin colour on the border and the label, so colour is not the only sign. */
	.dot {
		align-self: center;
		flex: none;
		inline-size: 0.45rem;
		block-size: 0.45rem;
		border-radius: 50%;
		border: 1px solid var(--subtle);
	}
	.cell.pinned {
		border-color: var(--pin);
	}
	.cell.pinned .dot {
		background: var(--pin);
		border-color: var(--pin);
	}
	.cell.pinned .tag {
		color: var(--pin);
	}
	.cell.pinned.alt {
		border-color: var(--pin-alt);
	}
	.cell.pinned.alt .dot {
		background: var(--pin-alt);
		border-color: var(--pin-alt);
	}
	.cell.pinned.alt .tag {
		color: var(--pin-alt);
	}
	.cell.f0.unvoiced .freq {
		color: var(--subtle);
	}
	.cell.absent {
		border-style: dashed;
		opacity: 0.75;
	}
	.clear {
		align-self: center;
		margin-inline-start: auto;
		padding: 0.2rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: 4px;
		background: none;
		color: var(--muted);
		font: inherit;
		font-size: 0.72rem;
		cursor: pointer;
	}
	.clear:hover {
		border-color: var(--muted);
	}
	@media (pointer: coarse) {
		button.cell,
		.clear {
			min-block-size: 44px;
		}
	}
	.freq.none {
		font-weight: 400;
		font-style: italic;
	}
	/* A peak the analysis inferred rather than located: the "*" of the Motif
	   FREQ/AMP list. */
	.cell.inferred {
		border-style: dashed;
	}
	.star {
		color: var(--accent-text);
	}
	.cell.empty {
		color: var(--subtle);
		font-style: italic;
	}
	.caveat {
		margin: 0.45rem 0 0;
		color: var(--subtle);
		font-size: 0.7rem;
		line-height: 1.4;
	}
	.caveat strong {
		font-weight: 500;
		color: var(--muted);
	}
</style>

<script lang="ts">
	import { formatMs, ticks as computeTicks, type Tick, type TimeUnit } from '../timeline/ticks';
	import { sampleToMs, sampleToX, type TimelineState } from '../timeline/timeline';

	/**
	 * The time axis.
	 *
	 * The interesting part is not here — it is in ticks.ts, which picks an
	 * interval from the 1-2-5 sequence large enough that consecutive labels
	 * cannot collide at the current zoom. This component only draws what that
	 * returns. Labels never overlap because the interval was chosen so they
	 * cannot, not because anything here hides them afterwards.
	 *
	 * Ticks are anchored on the absolute sample grid rather than the left edge
	 * of the viewport (C9 applied to the axis), so scrolling slides the labels
	 * instead of renumbering them.
	 *
	 * No $app, $env or store imports (W17).
	 */
	let {
		timeline,
		width,
		cursorSample = null,
		endSample = null,
		height = 40,
		gutter = '7rem',
		unit = 'ms',
		pxPerChar = 6.2
	}: {
		timeline: TimelineState;
		width: number;
		cursorSample?: number | null;
		/** The end of the interval just selected, drawn as a thin line (tiers/endmark.ts); null draws none. */
		endSample?: number | null;
		height?: number;
		gutter?: string;
		/** Milliseconds by default: the unit the slice route and the golden
		 *  readings are quoted in. 'auto' suits a long recording better. */
		unit?: TimeUnit;
		/** Advance width of one digit at the label's font size, which is what
		 *  ticks() uses to decide how much room a label needs. Labels are
		 *  tabular-nums, so one number covers them all. */
		pxPerChar?: number;
	} = $props();

	let list = $derived<Tick[]>(computeTicks(timeline, width, { unit, pxPerChar }));
	let cursorX = $derived(cursorSample === null ? null : sampleToX(timeline, cursorSample));
	let endX = $derived(endSample === null ? null : sampleToX(timeline, endSample));

	// The instant the cursor is on, in the gutter beside the lane name. It
	// belongs here rather than in the header: this is the lane that answers
	// "when", and while stepping with b/f or the arrows it is the number being
	// read. Formatted through the same function as the tick labels, so the
	// readout and the axis never disagree about a unit.
	let cursorLabel = $derived(
		cursorSample === null ? null : formatMs(sampleToMs(timeline, cursorSample), unit, 0)
	);
</script>

<div class="timelane" style="height: {height}px">
	<div class="name" style="flex-basis: {gutter}">
		<span class="label">time:</span>
		<span class="value">{cursorLabel ?? '—'}</span>
	</div>
	<div class="track" data-timeline>
		{#each list as tick (tick.sample)}
			<div class="tick" class:major={tick.major} style="left: {tick.x}px">
				<span class="rule"></span>
				<span class="tick-label">{tick.label}</span>
			</div>
		{/each}
		{#if cursorX !== null && cursorX >= 0 && cursorX <= width}
			<div class="cursor" style="left: {cursorX}px"></div>
		{/if}
		{#if endX !== null && endX >= 0 && endX <= width}
			<div class="end-cursor" style="left: {endX}px"></div>
		{/if}
	</div>
</div>

<style>
	.timelane {
		display: flex;
		align-items: stretch;
		border: 1px solid var(--border);
		border-radius: 6px;
		overflow: hidden;
		background: var(--surface);
	}
	.name {
		/* Containment, not layout: this lane has absolutely positioned
		   children, and an unpositioned ancestor lets one escape all the way
		   to the page. A mispositioned label inside its lane is a bug; one in
		   the corner of the window is a puzzle. */
		position: relative;
		flex-grow: 0;
		flex-shrink: 0;
		display: flex;
		align-items: baseline;
		gap: 0.35rem;
		padding: 0 0.75rem;
		border-right: 1px solid var(--border);
		background: var(--surface-sunken);
		overflow: hidden;
	}
	.name .label {
		color: var(--muted);
		font-size: 0.7rem;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}
	.name .value {
		color: var(--text);
		font-size: 0.74rem;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
		/* The gutter is sized for the longest realistic reading. Should one
		   ever outgrow it anyway, shrink the number rather than clip it: a
		   half-visible time is worse than a small one. */
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.track {
		position: relative;
		flex: 1;
		overflow: hidden;
	}
	.tick {
		position: absolute;
		top: 0;
		bottom: 0;
	}
	.rule {
		position: absolute;
		top: 0;
		left: 0;
		width: 1px;
		height: 6px;
		background: var(--tick);
	}
	.tick.major .rule {
		height: 10px;
		background: var(--tick-major);
	}
	/* Named distinctly from the gutter's .label on purpose. When both were
	   called .label, this rule's `position: absolute` applied to the gutter
	   label too - which .name .label did not override, because it only set
	   colour and size - and "TIME:" was laid out against the page rather than
	   its lane, landing in the top-left corner of the window. */
	.tick-label {
		position: absolute;
		top: 8px;
		left: 3px;
		color: var(--muted);
		font-size: 0.68rem;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
		pointer-events: none;
	}
	.tick.major .tick-label {
		color: var(--text);
	}
	.cursor {
		position: absolute;
		top: 0;
		bottom: 0;
		width: 1px;
		background: var(--wave-cursor);
	}
	/* The end of the interval just selected: its own colour, so it is not read as a second cursor. */
	.end-cursor {
		position: absolute;
		top: 0;
		bottom: 0;
		width: 1px;
		background: var(--interval-end);
		pointer-events: none;
	}
</style>

<script lang="ts">
	/**
	 * Step to the previous / next annotation in one tier.
	 *
	 * Shared by both tier lanes rather than written twice: they step by the
	 * same rule (tiers/step.ts) and must feel identical under the same press.
	 *
	 * No $app, $env or store imports (W17).
	 */
	let {
		onStep = (_direction: number) => {},
		canBack = true,
		canForward = true,
		label = 'annotation'
	}: {
		onStep?: (direction: number) => void;
		/** Disabled at the ends, so the tier's extent is visible rather than
		 *  discovered by pressing a key that does nothing. */
		canBack?: boolean;
		canForward?: boolean;
		label?: string;
	} = $props();

	/**
	 * Give the keyboard back after a MOUSE press.
	 *
	 * The page ignores shortcuts while focus is in a control, which is right -
	 * otherwise typing in a dialog would drive the cursor. But a clicked
	 * button would then silently disable every key until focus moved, and the
	 * reader has no way to know why. detail > 0 is a real pointer click, so
	 * someone tabbing here and pressing Space keeps their place.
	 */
	function release(event: MouseEvent & { currentTarget: HTMLElement }) {
		if (event.detail > 0) event.currentTarget.blur();
	}
</script>

<span class="steps">
	<button
		type="button"
		disabled={!canBack}
		title="Previous {label}"
		aria-label="Previous {label}"
		onclick={(e) => {
			release(e);
			onStep(-1);
		}}>◀</button
	>
	<button
		type="button"
		disabled={!canForward}
		title="Next {label}"
		aria-label="Next {label}"
		onclick={(e) => {
			release(e);
			onStep(1);
		}}>▶</button
	>
</span>

<style>
	.steps {
		display: inline-flex;
		gap: 1px;
		flex: none;
	}
	button {
		display: flex;
		align-items: center;
		justify-content: center;
		/* 24 px: the least a target may be (WCAG 2.5.8); a finger gets more below */
		width: 1.5rem;
		height: 1.5rem;
		padding: 0;
		border: 1px solid var(--border);
		border-radius: 3px;
		background: var(--surface);
		color: var(--muted);
		font-size: 0.6rem;
		line-height: 1;
		cursor: pointer;
	}
	button:hover:not(:disabled) {
		background: var(--surface-hover);
		color: var(--text);
	}
	button:disabled {
		opacity: 0.35;
		cursor: default;
	}
	@media (pointer: coarse) {
		button {
			width: 2.5rem;
			height: 2.5rem;
		}
	}
</style>

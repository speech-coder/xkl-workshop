<script lang="ts">
	/**
	 * Reset sound, beside a message that carries the desktop shell's WSLg hint (lib/audio/hint.ts): asks the shell to restart WSLg's
	 * sound server, and hands on what the shell said. Shown only where the shell gave the hint, so only under WSLg.
	 */
	import { resetSound } from '../audio/hint';

	type Fetch = (input: string, init?: RequestInit) => Promise<Response>;
	let { onReset, doFetch }: { onReset: (text: string, ok: boolean) => void; doFetch?: Fetch } = $props();

	let busy = $state(false);
	async function reset() {
		busy = true;
		const { ok, text } = await resetSound(doFetch);
		busy = false;
		onReset(text, ok);
	}
</script>

<button
	type="button"
	class="xk-button xk-small sound-reset"
	disabled={busy}
	aria-busy={busy}
	title="Restart WSLg's sound server, for a sound that is stuck (usually within 15 s; it cuts what other Linux programs are playing)"
	onclick={() => void reset()}>{busy ? 'Resetting the sound…' : 'Reset sound'}</button
>

<style>
	.sound-reset {
		margin-left: 0.5em;
		vertical-align: baseline;
	}
</style>

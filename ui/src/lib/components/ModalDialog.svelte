<script lang="ts">
	import { untrack, type Snippet } from 'svelte';

	/**
	 * The frame of every dialog of the page: a native `<dialog>` opened with `showModal`, in the middle of the window, with the page
	 * behind it out of reach. What goes in it is the caller's; how it looks and what closes it are here, once, so that every dialog
	 * of the page is alike (W112).
	 *
	 * - **Look:** one border, radius, shadow and backdrop; one font; a width from `size`; never taller than the window less a margin,
	 *   and what does not fit scrolls.
	 * - **Closing:** Escape and a click outside it both ask the owner (`onClose`), so `open` and the element cannot disagree. A press
	 *   that began inside it and was let go over the backdrop (a drag across a text box) is not a click outside. While `busy`
	 *   neither does anything: the page waits for what it asked.
	 * - **Focus:** `onOpen` runs just after it opens, to put the focus where the dialog wants it. When the dialog goes (taken out of
	 *   the page while open, as a form mounted only while it is wanted is) it is closed first: closing is what gives the keyboard
	 *   back to the control that opened it.
	 *
	 * `open` is true by default, for a dialog that is mounted only while it is wanted. W17: nothing from SvelteKit.
	 */
	let {
		open = true,
		labelledBy,
		onClose = () => {},
		busy = false,
		size = 'md',
		padded = true,
		onOpen = (_dialog: HTMLDialogElement) => {},
		onKey = null,
		children
	}: {
		open?: boolean;
		/** The id of the element that is the dialog's title. */
		labelledBy: string;
		/** Escape or a click outside it: the owner closes it, or does not. */
		onClose?: () => void;
		/** What it asked is under way: Escape and a click outside do nothing. */
		busy?: boolean;
		/** sm: a question or one field; md: a short form; lg: a form with a list; xl: a reference that fills the window. */
		size?: 'sm' | 'md' | 'lg' | 'xl';
		/** Space between the edge and the content. A dialog that lays out its own header, body and footer says false. */
		padded?: boolean;
		/** Called just after it opens, with the element: where the focus goes. */
		onOpen?: (dialog: HTMLDialogElement) => void;
		/** A key pressed in it, for a key of the dialog's own that closes it. */
		onKey?: ((event: KeyboardEvent) => void) | null;
		children: Snippet;
	} = $props();

	let dialog = $state<HTMLDialogElement | null>(null);

	$effect(() => {
		const d = dialog;
		if (!d) return;
		if (open && !d.open) {
			d.showModal();
			untrack(() => onOpen(d));
		} else if (!open && d.open) {
			d.close();
		}
	});
	// Closed before it goes, not just taken out of the page.
	$effect(() => {
		const d = dialog;
		return () => {
			if (d?.open) d.close();
		};
	});

	function leave() {
		if (!busy) onClose();
	}
	// where the last press began and ended: the backdrop is the dialog's own box, and the content covers the rest of it but its 1px border. A click
	// that is reported on the dialog because the press and the release were on different things (a drag across a text box and out,
	// or a drag in from the backdrop) is not a click outside.
	let pressedOutside = false;
	let releasedOutside = false;
	// a click that comes with no press before it (a screen reader's, a script's) is not one outside: nothing is left from the last gesture
	function forget() {
		pressedOutside = false;
		releasedOutside = false;
	}
	// Escape pressed twice while the owner refuses (busy) closes a dialog natively, with no cancel event to refuse: the page still
	// says it is open, so it is opened again. (Not when it is going: a dialog closed by `open` going false, or taken out of the page.)
	function closedNatively() {
		const d = dialog;
		if (open && d && d.isConnected && !d.open) d.showModal();
	}
</script>

<dialog
	bind:this={dialog}
	class="modal {size}"
	aria-labelledby={labelledBy}
	oncancel={(e) => (e.preventDefault(), leave())}
	onpointerdown={(e) => (pressedOutside = e.target === dialog)}
	onpointerup={(e) => (releasedOutside = e.target === dialog)}
	onpointercancel={forget}
	onclick={(e) => {
		const outside = e.target === dialog && pressedOutside && releasedOutside;
		forget();
		if (outside) leave();
	}}
	onclose={closedNatively}
	onkeydown={(e) => onKey?.(e)}
>
	<div class="content" class:padded>
		{@render children()}
	</div>
</dialog>

<style>
	dialog {
		box-sizing: border-box;
		padding: 0;
		max-width: none;
		max-height: calc(100vh - 2rem);
		max-height: calc(100dvh - 2rem);
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--surface);
		color: var(--text);
		font-family: var(--font-ui);
		text-align: left;
		box-shadow: 0 8px 32px rgb(0 0 0 / 0.35);
		overflow: hidden;
	}
	dialog[open] {
		display: flex;
		flex-direction: column;
	}
	dialog::backdrop {
		background: rgb(0 0 0 / 0.45);
	}
	.sm {
		width: min(26rem, calc(100vw - 2rem));
	}
	.md {
		width: min(34rem, calc(100vw - 2rem));
	}
	.lg {
		width: min(44rem, calc(100vw - 2rem));
	}
	.xl {
		width: min(1100px, calc(100vw - 2rem));
	}
	/* The content is a box of its own inside the dialog, so that a click in the padding is a click inside, not on the backdrop. */
	.content {
		box-sizing: border-box;
		flex: 1 1 auto;
		min-height: 0;
		overflow: auto;
	}
	/* A dialog that lays out its own header, body and footer (the keys list) is a column; the others are plain blocks, so that what
	   they hold is as tall as it is (a flex container inside a flex column was left 19 px taller than its contents in WebKit). */
	.content:not(.padded) {
		display: flex;
		flex-direction: column;
	}
	.content.padded {
		padding: 1rem 1.25rem;
	}
</style>

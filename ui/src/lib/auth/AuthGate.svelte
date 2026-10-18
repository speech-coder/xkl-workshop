<script lang="ts">
	import { onMount, type Snippet } from 'svelte';
	import { LoginFlow, createAuthClient } from 'tiny-auth-ui';
	import { BRAND_NAME } from '$lib/brand';
	import { clearSliceCache } from '$lib/api/client';
	import { probe, session, signedIn, signedOut } from './session.svelte';

	/**
	 * Shows the app when there is nothing to sign in to (the desktop) or the person is signed
	 * in, and the login card when they are not. The app is not built while the card is shown, so
	 * it asks for no data as nobody, and is built afresh, loading as the person who arrived,
	 * each time the card gives way to it.
	 */
	let { children, client = createAuthClient() }: { children: Snippet; client?: ReturnType<typeof createAuthClient> } = $props();

	onMount(() => {
		void probe();
	});

	// Whatever the cause of a change of session (sign-in, sign-out, expiry), what was fetched as the previous
	// person is not kept for the next: the slice cache is keyed by item name, which two people can share.
	$effect(() => {
		void session.mode;
		clearSliceCache();
	});

	let signOutFailed = $state(false);

	/** Only a service that says so ends the session: otherwise the cookie is still good. */
	async function signOut() {
		signOutFailed = false;
		const r = await client.logout();
		// 'invalid' (a 401) is a session that is already gone
		if (r.kind === 'ok' || r.kind === 'invalid') signedOut();
		else signOutFailed = true;
	}
</script>

{#if session.mode === 'unknown'}
	<p class="gate" role="status">Loading…</p>
{:else if session.mode === 'signed_out'}
	<main class="gate">
		<LoginFlow
			{client}
			brand={BRAND_NAME}
			onsignedin={() => signedIn()}
		/>
	</main>
{:else}
	{@render children()}
	{#if session.mode === 'signed_in'}
		<button type="button" class="signout" onclick={signOut}>Sign out</button>
		{#if signOutFailed}
			<p class="signout-error" role="alert">Could not sign out. Try again.</p>
		{/if}
	{/if}
{/if}

<style>
	.gate {
		min-height: 100dvh;
		display: grid;
		place-items: center;
		background: var(--bg);
		color: var(--text);
	}
	.signout-error {
		position: fixed;
		top: 1.9rem;
		right: 0.75rem;
		z-index: 10;
		margin: 0;
		font-size: 0.8rem;
		color: var(--danger);
	}
	.signout {
		position: fixed;
		top: 0.5rem;
		right: 0.75rem;
		z-index: 10;
		font: inherit;
		font-size: 0.8rem;
		color: var(--muted);
		background: none;
		border: 0;
		text-decoration: underline;
		cursor: pointer;
	}
</style>

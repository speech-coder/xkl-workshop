<script lang="ts">
	// The palette, loaded once for the whole app. Nothing below this point
	// hardcodes a colour.
	import '$lib/theme/fonts.css';
	import '$lib/theme/theme.css';
	import '$lib/theme/controls.css';
	import AuthGate from '$lib/auth/AuthGate.svelte';

	// The favicon is declared in app.html, not here. A <svelte:head> link only
	// exists after hydration, which is far too late for the icon the browser
	// asks for with its first request.

	let { children } = $props();
</script>

<AuthGate>
	{@render children()}
</AuthGate>

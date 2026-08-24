<script lang="ts">
	import favicon from '$lib/assets/favicon.svg';
	// The palette, loaded once for the whole app. Nothing below this point
	// hardcodes a colour.
	import '$lib/theme/theme.css';

	let { children } = $props();
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

{@render children()}

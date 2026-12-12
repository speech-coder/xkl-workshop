<script module lang="ts">
	let report: (folder: string) => void = () => {};
	export function setSeen(f: (folder: string) => void) {
		report = f;
	}
</script>

<script lang="ts">
	let { folder = '' }: { folder?: string } = $props();
	$effect(() => report(folder));
</script>

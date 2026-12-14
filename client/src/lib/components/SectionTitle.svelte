<!-- The small uppercase heading over a section of the home screen. -->
<script lang="ts">
	import type { Snippet } from 'svelte';
	let { id, children }: { id?: string; children: Snippet } = $props();
</script>

<h2 {id} class="eyebrow m-0 px-0.5">{@render children()}</h2>

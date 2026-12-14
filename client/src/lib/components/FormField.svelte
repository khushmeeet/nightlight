<!-- A labelled field with an optional hint and its error. -->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		id,
		label,
		hint,
		error,
		children
	}: { id: string; label: string; hint?: string; error?: string; children: Snippet } = $props();
</script>

<div class="flex flex-col gap-1.5">
	<label for={id} class="text-[12.5px] font-semibold text-ink-soft">{label}</label>
	{@render children()}
	{#if error}
		<span id="{id}-error" role="alert" class="text-xs text-danger">{error}</span>
	{:else if hint}
		<span id="{id}-hint" class="text-xs text-muted">{hint}</span>
	{/if}
</div>

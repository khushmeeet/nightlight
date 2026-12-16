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

	let box: HTMLDivElement;

	// The control is the caller's own element, so its description and invalid
	// state are set here: screen readers then read the hint, or the error in
	// its place, with the field.
	$effect(() => {
		const control = box.querySelector<HTMLElement>(`#${CSS.escape(id)}`);
		if (!control) return;
		const described = error ? `${id}-error` : hint ? `${id}-hint` : null;
		if (described) control.setAttribute('aria-describedby', described);
		else control.removeAttribute('aria-describedby');
		if (error) control.setAttribute('aria-invalid', 'true');
		else control.removeAttribute('aria-invalid');
	});

	// A new error takes the reader to the field it is about.
	$effect(() => {
		if (error) box.querySelector<HTMLElement>(`#${CSS.escape(id)}`)?.focus();
	});
</script>

<div bind:this={box} class="flex flex-col gap-1.5">
	<label for={id} class="text-[12.5px] font-semibold text-ink-soft">{label}</label>
	{@render children()}
	{#if error}
		<span id="{id}-error" role="alert" class="text-xs text-danger">{error}</span>
	{:else if hint}
		<span id="{id}-hint" class="text-xs text-muted">{hint}</span>
	{/if}
</div>

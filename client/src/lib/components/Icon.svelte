<!-- The small stroke icons of the designs. -->
<script lang="ts">
	import type { ClassValue } from 'svelte/elements';

	type Name =
		| 'plus'
		| 'close'
		| 'arrow'
		| 'ticket'
		| 'check'
		| 'back'
		| 'more'
		| 'chevron'
		| 'link'
		| 'sound'
		| 'muted';
	let {
		name,
		size = 14,
		stroke = 2.4,
		class: extra = ''
	}: { name: Name; size?: number; stroke?: number; class?: ClassValue } = $props();
</script>

<svg
	width={size}
	height={size}
	viewBox="0 0 24 24"
	fill="none"
	stroke="currentColor"
	stroke-width={stroke}
	stroke-linecap="round"
	stroke-linejoin="round"
	aria-hidden="true"
	class={extra}
>
	{#if name === 'plus'}
		<path d="M12 5v14M5 12h14" />
	{:else if name === 'close'}
		<path d="M6 6l12 12M18 6L6 18" />
	{:else if name === 'arrow'}
		<path d="M5 12h14M13 6l6 6-6 6" />
	{:else if name === 'back'}
		<path d="M19 12H5M11 6l-6 6 6 6" />
	{:else if name === 'ticket'}
		<path d="M4 7h16v3a2 2 0 0 0 0 4v3H4v-3a2 2 0 0 0 0-4z" />
		<path d="M14 7v10" stroke-dasharray="2 2" />
	{:else if name === 'check'}
		<path d="M5 12.5l4.5 4.5L19 7.5" />
	{:else if name === 'chevron'}
		<path d="M15 6l-6 6 6 6" />
	{:else if name === 'link'}
		<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
		<path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
	{:else if name === 'sound'}
		<path d="M4 9.5h3.5L12 5.5v13l-4.5-4H4z" />
		<path d="M15.5 9a4 4 0 0 1 0 6M18.5 6.5a7.5 7.5 0 0 1 0 11" />
	{:else if name === 'muted'}
		<path d="M4 9.5h3.5L12 5.5v13l-4.5-4H4z" />
		<path d="M16 9.5l5 5M21 9.5l-5 5" />
	{:else if name === 'more'}
		<path d="M5 12h.01M12 12h.01M19 12h.01" stroke-width={stroke + 1.2} />
	{/if}
</svg>

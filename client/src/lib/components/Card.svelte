<!--
	A standalone card with the dialog's head, body and foot, for screens
	that are one small task: signing in, joining a table.
-->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		title,
		subtitle,
		width = 400,
		children,
		footer,
		head
	}: {
		title: string;
		subtitle?: string;
		width?: number;
		children: Snippet;
		footer?: Snippet;
		/** Extra content beside the title, such as the game's art. */
		head?: Snippet;
	} = $props();
</script>

<div
	class="flex w-full flex-col rounded-[14px] border border-line bg-white shadow-panel"
	style:max-width="{width}px"
>
	<div class="flex items-start justify-between gap-3 border-b border-line-soft px-[18px] pt-4 pb-3">
		<div class="flex flex-col gap-0.5">
			<h1 class="m-0 text-[17px] font-bold tracking-[-0.01em]">{title}</h1>
			{#if subtitle}<span class="text-[12.5px] text-muted">{subtitle}</span>{/if}
		</div>
		{@render head?.()}
	</div>
	<div class="flex flex-col gap-3.5 px-[18px] pt-4 pb-[18px]">
		{@render children()}
	</div>
	{#if footer}
		<div
			class="flex flex-wrap items-center justify-end gap-2 rounded-b-[14px] border-t border-line-soft bg-cream px-[18px] pt-3 pb-3.5"
		>
			{@render footer()}
		</div>
	{/if}
</div>

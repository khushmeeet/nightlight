<!--
	A modal dialog: title and subtitle, a close button, a body and a footer.
	Escape and the backdrop close it; focus stays inside while it is open
	and returns to where it was afterwards.
-->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import { onMount } from 'svelte';
	import Button from './Button.svelte';
	import Icon from './Icon.svelte';

	let {
		title,
		subtitle,
		onclose,
		children,
		footer,
		width = 460
	}: {
		title: string;
		subtitle?: string;
		onclose: () => void;
		children: Snippet;
		footer?: Snippet;
		width?: number;
	} = $props();

	const id = $props.id();
	let box: HTMLDivElement;

	onMount(() => {
		const before = document.activeElement as HTMLElement | null;
		const first = box.querySelector<HTMLElement>('[autofocus], [data-autofocus]') ?? box;
		first.focus();
		const overflow = document.body.style.overflow;
		document.body.style.overflow = 'hidden';
		return () => {
			document.body.style.overflow = overflow;
			before?.focus?.();
		};
	});

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			e.stopPropagation();
			onclose();
		} else if (e.key === 'Tab') {
			const items = [
				...box.querySelectorAll<HTMLElement>(
					'a[href], button:not([disabled]), input:not([disabled]), select, textarea, [tabindex="0"]'
				)
			];
			if (!items.length) return;
			const first = items[0];
			const last = items[items.length - 1];
			if (e.shiftKey && document.activeElement === first) {
				e.preventDefault();
				last.focus();
			} else if (!e.shiftKey && document.activeElement === last) {
				e.preventDefault();
				first.focus();
			}
		}
	}
</script>

<div
	aria-hidden="true"
	class="fixed inset-0 z-40 animate-dlg-fade bg-[rgba(97,45,0,0.28)] backdrop-blur-[2px]"
	onclick={onclose}
></div>
<div
	bind:this={box}
	role="dialog"
	aria-modal="true"
	aria-labelledby="{id}-title"
	tabindex="-1"
	{onkeydown}
	class="fixed top-1/2 left-1/2 z-41 flex max-h-[calc(100vh-48px)] [transform:translate(-50%,-50%)] animate-dlg-in flex-col overflow-auto rounded-[14px] border border-line bg-white shadow-dialog outline-none"
	style:width="min({width}px, calc(100vw - 32px))"
>
	<div class="flex items-start justify-between gap-3 border-b border-line-soft px-[18px] pt-4 pb-3">
		<div class="flex flex-col gap-0.5">
			<h2 id="{id}-title" class="m-0 text-[17px] font-bold tracking-[-0.01em]">{title}</h2>
			{#if subtitle}<span class="text-[12.5px] text-muted">{subtitle}</span>{/if}
		</div>
		<Button size="icon" aria-label="Close" onclick={onclose}>
			<Icon name="close" size={12} stroke={2.6} />
		</Button>
	</div>
	{@render children()}
	{#if footer}
		<div
			class="flex justify-end gap-2 rounded-b-[14px] border-t border-line-soft bg-cream px-[18px] pt-3 pb-3.5"
		>
			{@render footer()}
		</div>
	{/if}
</div>

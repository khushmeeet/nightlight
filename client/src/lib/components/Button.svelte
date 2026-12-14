<!-- A card-stock button, or a link that looks like one when href is set. -->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLAnchorAttributes, HTMLButtonAttributes } from 'svelte/elements';
	import { btn, type BtnSize, type BtnVariant } from '#lib/ui.ts';

	type Props = {
		variant?: BtnVariant;
		size?: BtnSize;
		href?: string;
		class?: string;
		children?: Snippet;
	} & Omit<HTMLButtonAttributes & HTMLAnchorAttributes, 'class' | 'children'>;

	let {
		variant = 'default',
		size = 'md',
		href,
		type = 'button',
		class: extra = '',
		children,
		...rest
	}: Props = $props();

	const classes = $derived(`${btn(variant, size)} ${extra}`);
</script>

{#if href}
	<a {href} class={classes} {...rest}>{@render children?.()}</a>
{:else}
	<button {type} class={classes} {...rest}>{@render children?.()}</button>
{/if}

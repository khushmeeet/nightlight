<!--
	One Mahjong tile, face up: ivory on a gold back. Small tiles sit in the
	discard ponds and called sets; a sideways tile marks a riichi discard
	or the tile called from another player.
-->
<script lang="ts">
	import { tileName } from './tiles.ts';

	let {
		code,
		size = 'md',
		sideways = false,
		dim = false,
		label
	}: {
		code: string;
		size?: 'md' | 'sm' | 'dora';
		sideways?: boolean;
		dim?: boolean;
		/** What a screen reader hears; the tile's name by default. Empty hides the tile. */
		label?: string;
	} = $props();

	const name = $derived(label ?? tileName(code));
</script>

<span
	class={[
		'relative box-border inline-block flex-none align-bottom bg-linear-to-b from-[#fffdf6] to-[#f3eedf]',
		size === 'md' &&
			'h-[46px] w-[34px] rounded-[5px] shadow-[inset_0_-1px_0_#ddd5c0,0_3px_0_#e9e1cb,0_6px_0_#d29a3c,0_7px_0_#a8731f,0_8px_9px_-3px_rgba(0,0,0,0.5)]',
		size === 'dora' &&
			'h-10 w-[30px] rounded-[5px] shadow-[inset_0_-1px_0_#ddd5c0,0_3px_0_#e9e1cb,0_6px_0_#d29a3c,0_7px_0_#a8731f,0_8px_9px_-3px_rgba(0,0,0,0.5)]',
		size === 'sm' &&
			'h-[30px] w-[22px] rounded-[3px] shadow-[inset_0_-1px_0_#ddd5c0,0_2px_0_#e9e1cb,0_4px_0_#d29a3c,0_5px_4px_-2px_rgba(0,0,0,0.45)]',
		sideways && size === 'sm' && 'mx-1 rotate-90',
		dim && 'opacity-55'
	]}
	role={name ? 'img' : undefined}
	aria-label={name || undefined}
	aria-hidden={name ? undefined : 'true'}
	title={name || undefined}
>
	<svg
		viewBox="0 0 30 40"
		aria-hidden="true"
		class={[
			'absolute',
			size === 'sm'
				? 'inset-x-px inset-y-0.5 h-[calc(100%-4px)] w-[calc(100%-2px)]'
				: 'inset-x-0.5 inset-y-[3px] h-[calc(100%-6px)] w-[calc(100%-4px)]'
		]}><use href="#mj-{code}" /></svg
	>
</span>

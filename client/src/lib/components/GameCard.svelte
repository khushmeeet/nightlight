<!-- A game in the home grid: its art, name, player count and actions. -->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import { artFor } from './gameArt.ts';
	import GameArt from './GameArt.svelte';

	let {
		game,
		name,
		players,
		actions
	}: { game: string; name: string; players: string; actions: Snippet } = $props();

	const id = $props.id();
</script>

<article
	aria-labelledby="{id}-name"
	class="group relative flex flex-col gap-2.5 rounded-xl border border-line bg-white p-2 shadow-panel transition-[transform,box-shadow] duration-250 ease-settle hover:-translate-y-0.5 hover:shadow-lift motion-reduce:hover:translate-y-0"
>
	<div
		class="relative flex h-[104px] items-center justify-center overflow-hidden rounded-md"
		style:background={artFor(game).background}
	>
		<GameArt
			{game}
			class="transition-transform duration-350 ease-settle group-hover:scale-105 motion-reduce:group-hover:scale-100"
		/>
	</div>
	<div class="flex flex-1 flex-col justify-between gap-2.5 px-[3px] pb-[3px]">
		<div class="flex items-baseline justify-between gap-2">
			<h3 id="{id}-name" class="m-0 text-[15px] font-bold">{name}</h3>
			<span class="text-xs text-muted">{players}</span>
		</div>
		<div class="flex gap-1.5">{@render actions()}</div>
	</div>
</article>

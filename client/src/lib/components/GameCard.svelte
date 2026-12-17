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
	class="relative flex flex-col gap-2.5 rounded-xl border border-line bg-white p-2 shadow-panel"
>
	<div
		class="relative flex h-[104px] items-center justify-center overflow-hidden rounded-[3px] outline-1 -outline-offset-1 outline-[rgba(97,45,0,0.08)]"
		style:background={artFor(game).background}
	>
		<GameArt {game} />
	</div>
	<div class="flex flex-1 flex-col justify-between gap-2.5 px-[3px] pb-[3px]">
		<div class="flex items-baseline justify-between gap-2">
			<h3 id="{id}-name" class="m-0 text-[15px] font-bold">{name}</h3>
			<span class="text-xs text-muted">{players}</span>
		</div>
		<div class="flex gap-1.5">{@render actions()}</div>
	</div>
</article>

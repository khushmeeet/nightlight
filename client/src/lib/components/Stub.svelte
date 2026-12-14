<!--
	A ticket stub for a table in Your games or an invite: the game's art on
	a torn-off end, then a title, a status line and one or two actions.
-->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import GameArt from './GameArt.svelte';
	import { artFor } from './gameArt.ts';

	let {
		game,
		title,
		status,
		actions
	}: { game: string; title: string; status: Snippet; actions: Snippet } = $props();
</script>

<div
	class="relative flex items-stretch overflow-hidden rounded-xl border border-line bg-white shadow-panel transition-[transform,box-shadow] duration-250 ease-settle hover:-translate-y-0.5 hover:shadow-lift motion-reduce:hover:translate-y-0"
>
	<span
		aria-hidden="true"
		class="flex w-16 flex-none items-center justify-center overflow-hidden"
		style:background={artFor(game).background}
	>
		<GameArt {game} variant="stub" />
	</span>
	<span aria-hidden="true" class="my-[9px] w-0 flex-none border-l-2 border-dashed border-line-stub"></span>
	<div class="flex min-w-0 flex-1 items-center gap-2.5 py-2.5 pr-2.5 pl-3.5">
		<span class="flex min-w-0 flex-1 flex-col gap-0.5">
			<span class="font-bold">{title}</span>
			{@render status()}
		</span>
		{@render actions()}
	</div>
</div>

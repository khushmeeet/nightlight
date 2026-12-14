<!--
	The board for a table's game. A game without its own board yet gets a
	plain list of its legal moves, so it can still be played.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import Checkers from './Checkers.svelte';
	import Chess from './Chess.svelte';
	import Eights from './Eights.svelte';
	import FourInARow from './FourInARow.svelte';
	import Hearts from './Hearts.svelte';
	import Yacht from './Yacht.svelte';
	import type { BoardProps } from './types.ts';

	let props: BoardProps<unknown> & { game: string } = $props();

	const boards = {
		chess: Chess,
		checkers: Checkers,
		'four-in-a-row': FourInARow,
		hearts: Hearts,
		eights: Eights,
		yacht: Yacht
	} as const;
	// eslint-disable-next-line @typescript-eslint/no-explicit-any
	const Game = $derived(boards[props.game as keyof typeof boards] as any);
</script>

{#if Game}
	<Game
		table={props.table}
		seats={props.seats}
		me={props.me}
		canMove={props.canMove}
		onmove={props.onmove}
	/>
{:else if props.canMove}
	<div class="flex flex-wrap justify-center gap-1.5">
		{#each props.table.legal as m (m)}
			<Button size="sm" onclick={() => props.onmove(m)}>{m}</Button>
		{/each}
	</div>
{:else}
	<p class="m-0 text-center text-[13px] text-muted">Waiting for the others to move.</p>
{/if}

<!--
	The board for a table's game. A game without its own board yet gets a
	plain list of its legal moves, so it can still be played.
-->
<script lang="ts">
	import type { Component } from 'svelte';
	import Button from '../components/Button.svelte';
	import Backgammon from './Backgammon.svelte';
	import Checkers from './Checkers.svelte';
	import Chess from './Chess.svelte';
	import Dominoes from './Dominoes.svelte';
	import Eights from './Eights.svelte';
	import GinRummy from './GinRummy.svelte';
	import Go from './Go.svelte';
	import FourInARow from './FourInARow.svelte';
	import Hearts from './Hearts.svelte';
	import Landlord from './Landlord.svelte';
	import Ludo from './Ludo.svelte';
	import Mahjong from './Mahjong.svelte';
	import Poker from './Poker.svelte';
	import Solitaire from './Solitaire.svelte';
	import Spades from './Spades.svelte';
	import Yacht from './Yacht.svelte';
	import GameLayout from './table/GameLayout.svelte';
	import type { BoardProps } from './types.ts';
	import { hush } from '../sound.svelte.ts';

	let props: BoardProps<unknown> & { game: string } = $props();

	// Each board knows its own game's view; here they are all just boards.
	const boards = {
		chess: Chess,
		checkers: Checkers,
		go: Go,
		'four-in-a-row': FourInARow,
		hearts: Hearts,
		eights: Eights,
		yacht: Yacht,
		solitaire: Solitaire,
		backgammon: Backgammon,
		ludo: Ludo,
		landlord: Landlord,
		spades: Spades,
		'gin-rummy': GinRummy,
		poker: Poker,
		dominoes: Dominoes,
		mahjong: Mahjong
	} as Record<string, Component<BoardProps<unknown>> | undefined>;
	const Game = $derived(boards[props.game]);

	// The position the board opens on (a last move, dice already thrown)
	// is shown moving, but not heard.
	hush();
</script>

{#if Game}
	<Game
		table={props.table}
		seats={props.seats}
		me={props.me}
		canMove={props.canMove}
		onmove={props.onmove}
		frame={props.frame}
	/>
{:else}
	{#snippet moves()}
		<div class="px-4 py-6">
			{#if props.canMove}
				<div class="flex flex-wrap justify-center gap-1.5">
					{#each props.table.legal as m (m)}
						<Button size="sm" class="focus-visible:outline-white!" onclick={() => props.onmove(m)}>{m}</Button>
					{/each}
				</div>
			{:else}
				<p class="m-0 text-center text-[13px] text-leather-text">Waiting for the others to move.</p>
			{/if}
		</div>
	{/snippet}
	<GameLayout frame={props.frame} label="Table" table={moves} />
{/if}

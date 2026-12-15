<!--
	Gin Rummy: draw from the stock or the discards, then discard; knock
	when your unmatched cards come to ten or less, or go gin with none.
	A placeholder board until the Round 3 design for it arrives: the
	other player across the felt, the stock and discards in the middle,
	your hand below, and your melds in the side panel.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import { sideNote, sideSection } from '../ui.ts';
	import PlayingCard from './PlayingCard.svelte';
	import DeckDefs from './cards/DeckDefs.svelte';
	import Hand from './cards/Hand.svelte';
	import MiniCard from './cards/MiniCard.svelte';
	import Backs from './table/Backs.svelte';
	import GameLayout from './table/GameLayout.svelte';
	import Seat from './table/Seat.svelte';
	import { seatColour, who, type BoardProps } from './types.ts';

	interface Arrangement {
		melds: string[][] | null;
		deadwood: string[] | null;
	}
	interface View {
		hand: string[];
		best: Arrangement;
		counts: number[];
		top?: string | null;
		discards: number;
		stock: number;
		turn: number;
		dealer: number;
		phase: string;
		/** The card just taken from the discards, which can't go straight back. */
		taken?: string | null;
		scores: number[];
		won: number[];
		target: number;
		last?: {
			kind: 'knock' | 'gin' | 'undercut' | 'dead';
			knocker: number;
			winner: number;
			points: number;
		} | null;
	}

	let { table, seats, me, canMove, onmove, frame }: BoardProps<View> = $props();

	const view = $derived(table.view);
	const them = $derived(1 - me);
	const name = (s: number) => who(seats, s, me);
	const fullName = (s: number) => seats.find((x) => x.seat === s)?.name || name(s);
	const moves = $derived(canMove ? table.legal : []);
	const can = (m: string) => moves.includes(m);

	let knocking = $state(false);
	$effect(() => {
		void table.v;
		knocking = false;
	});

	const values: Record<string, number> = { A: 1, T: 10, J: 10, Q: 10, K: 10 };
	const value = (c: string) => values[c[0]] ?? Number(c[0]);
	const deadwood = $derived((view.best.deadwood ?? []).reduce((n, c) => n + value(c), 0));
	const knocks = $derived(moves.filter((m) => m.startsWith('knock:')).map((m) => m.slice(6)));

	const playable = (c: string) => (knocking ? knocks.includes(c) : can(`discard:${c}`));
	function play(c: string) {
		if (knocking && knocks.includes(c)) onmove(`knock:${c}`);
		else if (!knocking && can(`discard:${c}`)) onmove(`discard:${c}`);
	}

	const hint = $derived.by(() => {
		if (table.phase !== 'playing' || !canMove) return undefined;
		if (view.phase === 'upcard') return 'Take the upcard, or pass it.';
		if (view.phase === 'draw')
			return can('draw:discard') ? 'Draw from the stock or take the top discard.' : 'Draw from the stock.';
		if (knocking) return 'Pick the card to discard as you knock.';
		return knocks.length
			? 'Discard a card, or knock: your deadwood is low enough.'
			: 'Discard a card. Your playable cards are raised.';
	});
	const rules = $derived<[string, string][]>([
		['Knock', 'At 10 deadwood or less'],
		['Gin bonus', '25 points'],
		['Undercut', '25 points'],
		['Game ends at', `${view.target} points`]
	]);
	const lastText = $derived.by(() => {
		const l = view.last;
		if (!l) return null;
		if (l.kind === 'dead') return 'The last hand was dead: the stock ran out.';
		const w = l.winner === me ? 'You' : name(l.winner);
		const how = { knock: 'won on a knock', gin: 'went gin', undercut: 'undercut the knock' }[l.kind];
		return `${w} ${how} for ${l.points} points.`;
	});
</script>

<DeckDefs />

{#snippet seat(s: number)}
	<Seat
		name={name(s)}
		avatarName={fullName(s)}
		colour={seatColour(seats, s)}
		count={view.scores[s]}
		countLabel="points"
		turn={table.phase === 'playing' && table.toMove.includes(s)}
	/>
{/snippet}

{#snippet felt()}
	<div class="flex min-h-[560px] flex-col items-center justify-between gap-4 px-4 pt-[18px] pb-3.5">
		<div class="flex flex-col items-center gap-2">
			{@render seat(them)}
			<Backs count={view.counts[them]} label="{name(them)} has {view.counts[them]} cards" />
		</div>
		<div class="flex items-center gap-[26px]">
			<div class="flex flex-col items-center gap-1.5">
				<button
					type="button"
					class={[
						'block rounded-md border-0 bg-transparent p-0',
						can('draw:stock') ? 'cursor-pointer' : 'cursor-default',
						'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white'
					]}
					aria-label={can('draw:stock') ? 'Draw from the stock' : `Stock, ${view.stock} cards`}
					aria-disabled={!can('draw:stock')}
					onclick={() => can('draw:stock') && onmove('draw:stock')}
				>
					<PlayingCard back label="" />
				</button>
				<span class="text-[11.5px] text-[#cfe3d6]">{view.stock} in the stock</span>
			</div>
			<div class="flex flex-col items-center gap-1.5">
				{#if view.top}
					<button
						type="button"
						class={[
							'block rounded-md border-0 bg-transparent p-0',
							can('draw:discard') ? 'cursor-pointer ring-3 ring-[#f3d27a]/60' : 'cursor-default',
							'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white'
						]}
						aria-label={can('draw:discard') ? 'Take the top discard' : 'Discard pile'}
						aria-disabled={!can('draw:discard')}
						onclick={() => can('draw:discard') && onmove('draw:discard')}
					>
						<PlayingCard card={view.top} />
					</button>
				{:else}
					<span class="box-border block h-[88px] w-[63px] rounded-[6px] border-[1.5px] border-dashed border-[rgba(236,222,178,0.55)] bg-black/8"></span>
				{/if}
				<span class="text-[11.5px] text-[#cfe3d6]">{view.discards} discarded</span>
			</div>
		</div>
		{#if canMove && (view.phase === 'upcard' || knocks.length)}
			<div class="flex gap-2">
				{#if view.phase === 'upcard'}
					<Button variant="primary" onclick={() => onmove('draw:discard')}>Take the upcard</Button>
					<Button onclick={() => onmove('pass')}>Pass</Button>
				{:else}
					<Button variant={knocking ? 'primary' : 'default'} onclick={() => (knocking = !knocking)}>
						{knocking ? 'Cancel knock' : 'Knock'}
					</Button>
				{/if}
			</div>
		{/if}
		<div class="flex flex-col items-center gap-2.5">
			<Hand
				cards={view.hand}
				active={canMove && view.phase === 'discard'}
				{playable}
				picked={view.taken ? [view.taken] : []}
				onplay={play}
			/>
			{@render seat(me)}
		</div>
	</div>
{/snippet}

{#snippet side()}
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Your melds</h2>
			<span class={sideNote}>Deadwood {deadwood}</span>
		</div>
		{#each view.best.melds ?? [] as meld, i (i)}
			<div class="flex flex-wrap gap-1">
				{#each meld as c (c)}<MiniCard card={c} />{/each}
			</div>
		{:else}
			<p class="m-0 text-xs text-faint">No melds yet.</p>
		{/each}
		{#if view.best.deadwood?.length}
			<span class="text-xs text-muted">Unmatched</span>
			<div class="flex flex-wrap gap-1">
				{#each view.best.deadwood as c (c)}<MiniCard card={c} dim />{/each}
			</div>
		{/if}
	</div>
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Scores</h2>
			<span class={sideNote}>To {view.target}</span>
		</div>
		{#each [me, them] as s (s)}
			<div class={['flex justify-between text-[13px]', s === me && 'font-bold']}>
				<span>{name(s)}</span>
				<span class="tabular-nums">{view.scores[s]} <span class="text-xs font-normal text-faint">· {view.won[s]} {view.won[s] === 1 ? 'hand' : 'hands'}</span></span>
			</div>
		{/each}
		{#if lastText}<p class="m-0 text-xs text-muted">{lastText}</p>{/if}
	</div>
{/snippet}

<GameLayout {frame} label="Gin Rummy table" {hint} {rules} table={felt} {side} />

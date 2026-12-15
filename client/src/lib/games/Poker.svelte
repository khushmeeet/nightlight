<!--
	Poker (Texas Hold'em): two cards of your own and five shared; bet,
	call, raise or fold round by round, and the best five-card hand takes
	the pot. A placeholder board until the Round 3 design for it arrives:
	the others along the top of the felt with their stacks and bets, the
	board and pot in the middle, your cards and your choices below.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import { sideNote, sideSection } from '../ui.ts';
	import PlayingCard from './PlayingCard.svelte';
	import DeckDefs from './cards/DeckDefs.svelte';
	import MiniCard from './cards/MiniCard.svelte';
	import GameLayout from './table/GameLayout.svelte';
	import Seat from './table/Seat.svelte';
	import { seatColour, who, type BoardProps } from './types.ts';

	interface View {
		hole: string[];
		board: string[];
		round: string;
		stacks: number[];
		/** What each player has put in this betting round. */
		bets: number[];
		pot: number;
		folded: boolean[];
		allIn: boolean[];
		/** Out of chips, and out of the game. */
		out: boolean[];
		dealer: number;
		small: number;
		big: number;
		/** The big blind. */
		blind: number;
		/** The bet to match this round. */
		current: number;
		turn: number;
		handNo: number;
		every: number;
		last?: {
			board: string[] | null;
			shown: (string[] | null)[] | null;
			hands: (string | null)[] | null;
			pots: { amount: number; winners: number[] }[] | null;
		} | null;
		/** Your best hand so far, such as "Two pair". */
		strength?: string;
	}

	let { table, seats, me, canMove, onmove, frame }: BoardProps<View> = $props();

	const view = $derived(table.view);
	const n = $derived(view.stacks.length);
	const others = $derived(Array.from({ length: n - 1 }, (_, i) => (me + 1 + i) % n));
	const name = (s: number) => who(seats, s, me);
	const fullName = (s: number) => seats.find((x) => x.seat === s)?.name || name(s);
	const moves = $derived(canMove ? table.legal : []);
	const can = (m: string) => moves.includes(m);
	const raises = $derived(moves.filter((m) => m.startsWith('raise:')).map((m) => Number(m.slice(6))));
	const toCall = $derived(Math.max(0, view.current - view.bets[me]));
	const allInAt = $derived(view.bets[me] + view.stacks[me]);

	const tag = (s: number) => {
		if (view.out[s]) return 'Out';
		if (view.folded[s]) return 'Folded';
		if (view.allIn[s]) return 'All in';
		const roles = [s === view.dealer && 'Dealer', s === view.small && 'Small blind', s === view.big && 'Big blind'];
		return roles.filter(Boolean).join(' · ');
	};

	const roundName: Record<string, string> = {
		preflop: 'Before the flop',
		flop: 'The flop',
		turn: 'The turn',
		river: 'The river'
	};
	const hint = $derived.by(() => {
		if (table.phase !== 'playing' || !canMove) return undefined;
		if (toCall > 0) return `${toCall} to call. Call, raise or fold.`;
		return 'Check, or bet to raise the stakes.';
	});
	const rules = $derived<[string, string][]>([
		['Game', 'Texas Hold’em, no limit'],
		['Blinds', `${view.blind / 2} / ${view.blind}`],
		['Blinds double', `Every ${view.every} hands`],
		['Ends', 'One player holds every chip']
	]);
	const lastPots = $derived(view.last?.pots ?? []);
</script>

<DeckDefs />

{#snippet player(s: number)}
	<div class={['flex flex-col items-center gap-1.5', (view.folded[s] || view.out[s]) && 'opacity-55']}>
		<Seat
			name={name(s)}
			avatarName={fullName(s)}
			colour={seatColour(seats, s)}
			count={view.stacks[s]}
			countLabel="chips"
			turn={table.phase === 'playing' && table.toMove.includes(s)}
			left={!!seats.find((x) => x.seat === s)?.out}
		/>
		<span class="text-[11.5px] whitespace-nowrap text-[#cfe3d6]">{tag(s) || ' '}</span>
		{#if view.bets[s]}
			<span class="rounded-full bg-black/30 px-2 py-0.5 text-xs font-semibold tabular-nums text-[#f3e9d4]">Bet {view.bets[s]}</span>
		{/if}
	</div>
{/snippet}

{#snippet felt()}
	<div class="flex min-h-[560px] flex-col items-center justify-between gap-4 px-4 pt-[18px] pb-3.5">
		<div class="flex flex-wrap items-start justify-center gap-x-6 gap-y-3">
			{#each others as s (s)}{@render player(s)}{/each}
		</div>
		<div class="flex flex-col items-center gap-2.5">
			<div class="flex gap-2" role="group" aria-label="Board">
				{#each { length: 5 }, i (i)}
					{#if view.board[i]}
						<PlayingCard card={view.board[i]} />
					{:else}
						<span class="box-border block h-[88px] w-[63px] rounded-[6px] border-[1.5px] border-dashed border-[rgba(236,222,178,0.45)] bg-black/8"></span>
					{/if}
				{/each}
			</div>
			<span class="rounded-full bg-black/25 px-3 py-1 text-[12.5px] font-semibold text-[#f3e9d4]" role="status">
				Pot {view.pot}{view.round ? ` · ${roundName[view.round]}` : ''}
			</span>
		</div>
		<div class="flex flex-col items-center gap-2.5">
			{#if canMove}
				<div class="flex flex-wrap justify-center gap-2" role="group" aria-label="Your action">
					{#if can('check')}<Button onclick={() => onmove('check')}>Check</Button>{/if}
					{#if can('call')}<Button variant="primary" onclick={() => onmove('call')}>Call {Math.min(toCall, view.stacks[me])}</Button>{/if}
					{#each raises as to (to)}
						<Button onclick={() => onmove(`raise:${to}`)}>
							{to === allInAt ? `All in (${to})` : `${view.current ? 'Raise' : 'Bet'} to ${to}`}
						</Button>
					{/each}
					{#if can('fold')}<Button variant="dangerText" onclick={() => onmove('fold')}>Fold</Button>{/if}
				</div>
			{/if}
			<div class="flex gap-2" role="group" aria-label="Your cards">
				{#each view.hole as c (c)}<PlayingCard card={c} />{/each}
			</div>
			{#if view.strength}
				<span class="text-xs font-semibold text-[#f3e9d4]">{view.strength}</span>
			{/if}
			{@render player(me)}
		</div>
	</div>
{/snippet}

{#snippet side()}
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Chips</h2>
			<span class={sideNote}>Hand {view.handNo}</span>
		</div>
		{#each [me, ...others] as s (s)}
			<div class={['flex justify-between text-[13px]', s === me && 'font-bold', view.out[s] && 'text-faint line-through']}>
				<span>{name(s)}</span>
				<span class="tabular-nums">{view.stacks[s]}</span>
			</div>
		{/each}
	</div>
	{#if view.last && lastPots.length}
		{@const last = view.last}
		<div class={sideSection}>
			<h2 class="eyebrow m-0">Last hand</h2>
			{#each lastPots as pot, i (i)}
				<p class="m-0 text-xs text-ink-soft">
					{pot.winners.map((w) => name(w)).join(' and ')} took {pot.amount}{pot.winners.length === 1 && last.hands?.[pot.winners[0]] ? ` with ${last.hands[pot.winners[0]]?.toLowerCase()}` : ''}
				</p>
			{/each}
			{#each last.shown ?? [] as cards, s (s)}
				{#if cards?.length && s !== me}
					<div class="flex items-center gap-1.5">
						<span class="w-14 truncate text-xs text-muted">{name(s)}</span>
						{#each cards as c (c)}<MiniCard card={c} />{/each}
					</div>
				{/if}
			{/each}
		</div>
	{/if}
{/snippet}

<GameLayout {frame} label="Poker table" {hint} {rules} table={felt} {side} />

<!--
	Spades: bid the tricks you expect to take, then play them out with
	your partner across the table; spades are trumps. A placeholder board
	until the Round 3 design for it arrives: the Hearts table, with a bid
	picker and the two teams' scores.
-->
<script lang="ts">
	import { sideNote, sideSection } from '../ui.ts';
	import PlayingCard from './PlayingCard.svelte';
	import DeckDefs from './cards/DeckDefs.svelte';
	import Hand from './cards/Hand.svelte';
	import MiniCard from './cards/MiniCard.svelte';
	import { cardName, suits } from './cards/deck.ts';
	import Backs from './table/Backs.svelte';
	import GameLayout from './table/GameLayout.svelte';
	import Seat from './table/Seat.svelte';
	import { seatColour, who, type BoardProps } from './types.ts';

	interface Play {
		seat: number;
		card: string;
	}
	interface View {
		hand: string[];
		counts: number[];
		phase: string;
		dealer: number;
		/** Each seat's bid, or -1 before they bid; 0 is nil. */
		bids: number[];
		tricks: number[];
		trick: Play[] | null;
		lastTrick?: Play[] | null;
		turn: number;
		broken: boolean;
		/** By team: you and your partner across are a team. */
		scores: number[];
		bags: number[];
		history: unknown[] | null;
		target: number;
	}

	let { table, seats, me, canMove, onmove, frame }: BoardProps<View> = $props();

	const view = $derived(table.view);
	const trick = $derived(view.trick ?? []);
	const left = $derived((me + 1) % 4);
	const across = $derived((me + 2) % 4);
	const right = $derived((me + 3) % 4);
	const slotOf = $derived<Record<number, 'n' | 'w' | 'e' | 's'>>({
		[me]: 's',
		[left]: 'w',
		[across]: 'n',
		[right]: 'e'
	});
	const order = $derived([me, left, across, right]);
	const team = (s: number) => s % 2;

	const name = (s: number) => who(seats, s, me);
	const fullName = (s: number) => seats.find((x) => x.seat === s)?.name || name(s);
	const away = (s: number) => {
		const x = seats.find((y) => y.seat === s);
		return !!x && x.kind !== 'bot' && !x.connected && s !== me;
	};
	const bidText = (b: number) => (b < 0 ? '–' : b === 0 ? 'Nil' : String(b));

	const playable = (card: string) => table.legal.includes(card);
	function play(card: string) {
		if (canMove && table.legal.includes(card)) onmove(card);
	}

	const bidding = $derived(canMove && view.phase === 'bid');
	const myTurn = $derived(table.phase === 'playing' && table.toMove.includes(me));
	const showingLast = $derived(trick.length === 0 && view.phase === 'play' && !!view.lastTrick?.length);
	const shownTrick = $derived(showingLast ? (view.lastTrick ?? []) : trick);
	const ranks = '23456789TJQKA';
	/** Who took a trick: the highest spade, else the highest card of the suit led. */
	function takerOf(t: Play[]): number {
		let best = t[0];
		for (const p of t.slice(1)) {
			const trumps = p.card[1] === 'S' && best.card[1] !== 'S';
			const higher = p.card[1] === best.card[1] && ranks.indexOf(p.card[0]) > ranks.indexOf(best.card[0]);
			if (trumps || higher) best = p;
		}
		return best.seat;
	}

	const led = $derived(trick[0]?.card[1]);
	const middleText = $derived.by(() => {
		if (view.phase === 'bid') return myTurn ? 'Your bid' : `${name(view.turn)} to bid`;
		if (showingLast) {
			const t = takerOf(shownTrick);
			return `${t === me ? 'You' : name(t)} took the trick`;
		}
		if (trick.length) return `${trick[0].seat === me ? 'You' : name(trick[0].seat)} led ${suits[led ?? '']?.name ?? ''}`;
		if (myTurn) return 'Your lead';
		return view.broken ? 'Spades are broken' : '';
	});

	const hint = $derived.by(() => {
		if (table.phase !== 'playing' || !canMove) return undefined;
		if (bidding) {
			const partner = view.bids[across];
			return partner >= 0
				? `Your partner bid ${bidText(partner)}. How many tricks will you take?`
				: 'How many tricks will you take? Nil bets you take none.';
		}
		if (trick.length && led) {
			const follows = table.legal.some((c) => c[1] === led);
			return follows
				? `Follow ${suits[led].name}. Your playable cards are raised.`
				: `You have no ${suits[led].name}: play any card, or trump with a spade.`;
		}
		if (!view.broken && !table.legal.some((c) => c[1] === 'S') && view.hand.some((c) => c[1] === 'S'))
			return 'Your lead. Spades aren’t broken yet, so lead another suit.';
		return 'Your lead. Your playable cards are raised.';
	});

	const rules = $derived<[string, string][]>([
		['Teams', 'You and the player across'],
		['Trumps', 'Spades'],
		['Bags', '10 cost 100 points'],
		['Game ends at', `${view.target} points`]
	]);
	const teamName = (t: number) =>
		t === team(me) ? `You & ${name(across)}` : `${name(left)} & ${name(right)}`;
</script>

<DeckDefs />

{#snippet seat(s: number)}
	<Seat
		name={name(s)}
		avatarName={fullName(s)}
		colour={seatColour(seats, s)}
		count={view.tricks[s]}
		countLabel="tricks"
		turn={table.phase === 'playing' && table.toMove.includes(s)}
		away={away(s)}
	/>
{/snippet}

{#snippet felt()}
	<div
		class="grid min-h-[560px] grid-cols-[84px_minmax(0,1fr)_84px] grid-rows-[auto_1fr_auto] gap-2 px-2 pt-[18px] pb-3.5 sm:grid-cols-[118px_minmax(0,1fr)_118px] sm:px-4"
	>
		<div class="col-start-2 flex flex-col items-center gap-2">
			{@render seat(across)}
			<span class="text-[11.5px] text-[#cfe3d6]">Bid {bidText(view.bids[across])}</span>
			<Backs count={view.counts[across]} label="{name(across)} has {view.counts[across]} cards" />
		</div>
		{#each [left, right] as s, i (s)}
			<div class={['row-start-2 flex flex-col items-center justify-center gap-2.5', i === 0 ? 'col-start-1' : 'col-start-3']}>
				{@render seat(s)}
				<span class="text-[11.5px] text-[#cfe3d6]">Bid {bidText(view.bids[s])}</span>
				<Backs count={view.counts[s]} label="{name(s)} has {view.counts[s]} cards" sideways />
			</div>
		{/each}
		<div class="col-start-2 row-start-2 flex flex-col items-center justify-center gap-2.5">
			<div class="relative h-[206px] w-[236px] max-sm:-my-7 max-sm:scale-[0.72]" role="group" aria-label="Trick">
				{#each order as s (s)}
					{@const play = shownTrick.find((p) => p.seat === s)}
					{@const where = slotOf[s]}
					<div
						class={[
							'absolute',
							where === 'n' && 'top-0 left-[87px] -rotate-3',
							where === 'w' && 'top-[58px] left-0 -rotate-8',
							where === 'e' && 'top-[58px] right-0 rotate-7',
							where === 's' && 'bottom-0 left-[87px] rotate-2'
						]}
					>
						{#if play}
							<PlayingCard
								card={play.card}
								label="{name(s)}: {cardName(play.card)}"
								dim={showingLast && s !== takerOf(shownTrick)}
							/>
						{/if}
					</div>
				{/each}
			</div>
			{#if middleText}
				<span class="rounded-full bg-black/25 px-3 py-1 text-[12.5px] font-semibold text-[#f3e9d4]" role="status">{middleText}</span>
			{/if}
			{#if bidding}
				<div
					role="group"
					aria-label="Your bid"
					class="grid animate-drop grid-cols-7 gap-1.5 rounded-xl bg-black/25 p-2.5"
				>
					{#each { length: 14 }, b (b)}
						<button
							type="button"
							class="h-8 min-w-9 cursor-pointer rounded-lg border border-line-strong bg-linear-to-b from-white to-card px-1.5 text-[13px] font-semibold text-ink shadow-btn hover:brightness-103 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
							aria-label={b === 0 ? 'Bid nil' : `Bid ${b}`}
							onclick={() => onmove(`bid:${b}`)}>{bidText(b)}</button
						>
					{/each}
				</div>
			{/if}
		</div>
		<div class="col-span-3 row-start-3 flex flex-col items-center gap-2.5">
			<Hand
				cards={view.hand}
				active={canMove && view.phase === 'play'}
				{playable}
				onplay={play}
			/>
			{@render seat(me)}
		</div>
	</div>
{/snippet}

{#snippet side()}
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Teams</h2>
			<span class={sideNote}>To {view.target}</span>
		</div>
		<table class="w-full border-collapse text-[13px]">
			<thead>
				<tr class="text-[11px] text-muted">
					<th scope="col" class="pb-1 text-left font-semibold">Team</th>
					<th scope="col" class="pb-1 text-right font-semibold">Bid</th>
					<th scope="col" class="pb-1 text-right font-semibold">Won</th>
					<th scope="col" class="pb-1 text-right font-semibold">Score</th>
				</tr>
			</thead>
			<tbody>
				{#each [team(me), 1 - team(me)] as t (t)}
					{@const pair = [t, t + 2]}
					<tr class={['border-t border-line-soft', t === team(me) && 'font-bold']}>
						<td class="py-[5px]">{teamName(t)}</td>
						<td class="py-[5px] text-right tabular-nums">{pair.map((s) => bidText(view.bids[s])).join(' + ')}</td>
						<td class="py-[5px] text-right tabular-nums">{view.tricks[pair[0]] + view.tricks[pair[1]]}</td>
						<td class="py-[5px] text-right tabular-nums">
							{view.scores[t]}<span class="text-xs font-normal text-faint"> · {view.bags[t]} bags</span>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	{#if view.lastTrick?.length}
		{@const last = view.lastTrick}
		<div class={sideSection}>
			<div class="flex items-baseline justify-between">
				<h2 class="eyebrow m-0">Last trick</h2>
				<span class="text-xs text-muted">{takerOf(last) === me ? 'You' : name(takerOf(last))} took it</span>
			</div>
			<div class="flex gap-1.5">
				{#each last as p (p.card)}<MiniCard card={p.card} />{/each}
			</div>
		</div>
	{/if}
{/snippet}

<GameLayout {frame} label="Spades table" {hint} {rules} table={felt} {side} />

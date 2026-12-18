<!--
	Eights: play a card that matches the top of the pile by suit or rank,
	or an eight to name a new suit; draw when you can't play. You sit at
	the bottom of the green table, the others round it in the order play
	goes.
-->
<script lang="ts">
	import { untrack } from 'svelte';
	import Button from '../components/Button.svelte';
	import { sideNote, sideSection } from '../ui.ts';
	import PlayingCard from './PlayingCard.svelte';
	import DeckDefs from './cards/DeckDefs.svelte';
	import Hand from './cards/Hand.svelte';
	import MiniCard from './cards/MiniCard.svelte';
	import { rankWord, suitOrder, suits } from './cards/deck.ts';
	import Backs from './table/Backs.svelte';
	import { arrive, landing } from './motion.svelte.ts';
	import { onPosition, sound } from './sound.svelte.ts';
	import GameLayout from './table/GameLayout.svelte';
	import Seat from './table/Seat.svelte';
	import { seatColour, who, type BoardProps } from './types.ts';

	interface View {
		hand: string[];
		counts: number[];
		top: string;
		suit: string;
		stock: number;
		turn: number;
		direction: number;
		hands?: string[][];
	}

	let { table, seats, me, canMove, onmove, frame }: BoardProps<View> = $props();

	const view = $derived(table.view);
	let naming = $state<string | null>(null);

	$effect(() => {
		void table.v;
		naming = null;
	});

	const n = $derived(view.counts.length);
	const moves = $derived(canMove ? table.legal : []);
	const playable = (card: string) => moves.some((m) => m === card || m.startsWith(card + ':'));
	/** The others in the order play goes from you. */
	const others = $derived(Array.from({ length: n - 1 }, (_, i) => (me + 1 + i) % n));
	// Round the table: the next player on your left, the last on your right,
	// the rest across.
	const leftSeat = $derived(others.length >= 2 ? others[0] : null);
	const rightSeat = $derived(others.length >= 2 ? others[others.length - 1] : null);
	const topSeats = $derived(others.length >= 2 ? others.slice(1, -1) : others);

	const current = $derived(suits[view.suit]);

	// The server only says which card is on top, so the few beneath it are
	// remembered here as they are covered.
	let pile = $state<string[]>([]);
	$effect(() => {
		const top = view.top;
		if (!top) return;
		untrack(() => {
			if (pile[pile.length - 1] !== top) pile = [...pile.filter((c) => c !== top), top].slice(-3);
		});
	});
	// A card is laid on the pile as it lands. Cards another player draws
	// appear in their fan at once, so they slide off the stock then; those
	// a two makes them draw, as the two lands. Your own draws are heard in
	// your hand.
	onPosition(
		() => table,
		(now, before) => {
			const move = now.lastMove?.move ?? '';
			if (move && move !== 'draw' && move !== 'pass') sound.play('card-place', { delay: landing(0) });
			const drawn = now.view.counts.reduce((n, k, s) => n + (s === me ? 0 : Math.max(0, k - (before.view.counts[s] ?? k))), 0);
			for (let i = 0; i < drawn; i++) sound.play('card-slide', { delay: (move === 'draw' ? 0 : landing(0)) + i * 60 });
		}
	);
	/** Each card lands at its own slight angle. */
	const tilt = (card: string) => [-9, 6, 3, -4, 8, -6][(card.charCodeAt(0) + card.charCodeAt(1)) % 6];

	function play(card: string) {
		if (card[0] === '8' && moves.some((m) => m.startsWith(card + ':'))) naming = card;
		else if (moves.includes(card)) onmove(card);
	}

	const name = (s: number) => who(seats, s, me);
	const fullName = (s: number) => seats.find((x) => x.seat === s)?.name || name(s);
	const away = (s: number) => {
		const x = seats.find((y) => y.seat === s);
		return !!x && x.kind !== 'bot' && !x.connected && s !== me;
	};
	const cards = (k: number) => `${k} ${k === 1 ? 'card' : 'cards'}`;

	const canDraw = $derived(moves.includes('draw'));
	const canPass = $derived(moves.includes('pass'));
	const topRank = $derived(view.top?.[0] ?? '');

	const hint = $derived.by(() => {
		if (table.phase !== 'playing' || !canMove) return undefined;
		if (naming) return 'Name the suit the next player must follow.';
		const any = view.hand.some(playable);
		if (!any && canDraw) return 'You can’t play, so draw a card.';
		if (!any && canPass) return 'You can’t play and the stock is empty, so pass.';
		const suit = current ? current.name.replace(/s$/, '') : 'card of the same suit';
		const eight = topRank === '8' ? '' : ', or an eight';
		return `Play a ${suit}, ${rankWord(topRank)}${eight}. Your playable cards are raised.`;
	});

	const rules: [string, string][] = [
		['Match', 'Suit or rank'],
		['Eights', 'Wild · you pick the suit'],
		['Twos', 'Next player draws two'],
		['Queens', 'Skip the next player'],
		['Aces', 'Reverse the direction'],
		['Can’t play', 'Draw one card'],
		['Game', 'One hand decides it']
	];
</script>

<DeckDefs />

{#snippet seat(s: number)}
	<Seat
		name={name(s)}
		avatarName={fullName(s)}
		colour={seatColour(seats, s)}
		count={view.counts[s]}
		countLabel={view.counts[s] === 1 ? 'card' : 'cards'}
		turn={table.phase === 'playing' && table.toMove.includes(s)}
		away={away(s)}
		left={!!seats.find((x) => x.seat === s)?.out}
	/>
{/snippet}

{#snippet suitIcon(s: string, cls = 'size-[13px]')}
	<svg viewBox="0 0 20 20" class={cls} fill={suits[s].red ? '#e46a6a' : '#f3e9d4'} aria-hidden="true">
		<use href="#{suits[s].symbol}" />
	</svg>
{/snippet}

{#snippet felt()}
	<div
		class="grid min-h-[560px] grid-cols-[84px_minmax(0,1fr)_84px] grid-rows-[auto_1fr_auto] gap-2 px-2 pt-[18px] pb-3.5 sm:grid-cols-[118px_minmax(0,1fr)_118px] sm:px-4"
	>
		<div class="col-start-2 flex flex-wrap items-start justify-center gap-x-6 gap-y-3">
			{#each topSeats as s (s)}
				<div class="flex flex-col items-center gap-2" data-origin="seat-{s}">
					{@render seat(s)}
					<Backs count={view.counts[s]} label="{name(s)} has {cards(view.counts[s])}" max={10} />
				</div>
			{/each}
		</div>
		{#each [leftSeat, rightSeat] as s, i (i)}
			{#if s !== null}
				<div
					class={[
						'row-start-2 flex flex-col items-center justify-center gap-2.5',
						i === 0 ? 'col-start-1' : 'col-start-3'
					]}
					data-origin="seat-{s}"
				>
					{@render seat(s)}
					<Backs
						count={view.counts[s]}
						label="{name(s)} has {cards(view.counts[s])}"
						sideways
						max={10}
					/>
					<span class="text-[11.5px] text-leather-text">{cards(view.counts[s])} left</span>
				</div>
			{/if}
		{/each}
		<div class="col-start-2 row-start-2 flex flex-col items-center justify-center gap-3">
			<div class="flex items-center gap-[26px] max-sm:-my-3 max-sm:scale-[0.78]">
				<div class="flex flex-col items-center gap-1.5">
					<button
						type="button"
						class={[
							'block rounded-md border-0 bg-transparent p-0',
							canDraw ? 'cursor-pointer' : 'cursor-default',
							'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white'
						]}
						aria-label={canDraw ? 'Draw a card' : `Stock, ${cards(view.stock)}`}
						aria-disabled={!canDraw}
						data-origin="stock"
						onclick={() => canDraw && onmove('draw')}
					>
						<span class="relative block h-[88px] w-[63px]">
							{#each { length: Math.min(3, view.stock) }, i (i)}
								<span class="absolute" style:left="{i * 2}px" style:top="{-i * 2}px">
									<PlayingCard back label="" />
								</span>
							{/each}
							{#if view.stock === 0}
								<span
									class="box-border block h-[88px] w-[63px] rounded-[6px] border-[1.5px] border-dashed border-[rgba(236,222,178,0.55)] bg-black/8"
								></span>
							{/if}
						</span>
					</button>
					<span class="text-[11.5px] whitespace-nowrap text-leather-text">{view.stock} in the stock</span>
				</div>
				<div class="relative h-[100px] w-[90px]" role="group" aria-label="Discard pile">
					{#each pile as card, i (card)}
						{@const topCard = i === pile.length - 1}
						<div
							class="absolute top-1.5 left-3.5"
							style:transform="rotate({tilt(card)}deg)"
						>
							<!-- Played from your hand, or from the player who played it. -->
							<div in:arrive={{ key: card, from: `seat-${table.lastMove?.seat ?? -1}` }}>
								<PlayingCard {card} label={topCard ? undefined : ''} />
							</div>
						</div>
					{/each}
				</div>
			</div>
			{#if current}
				<span
					class="inline-flex items-center gap-1.5 rounded-full bg-black/25 px-2.5 py-1 text-[11.5px] font-semibold whitespace-nowrap text-[#f3e9d4] sm:text-[12.5px]"
					role="status"
				>
					Play on {current.name}
					{@render suitIcon(view.suit)}
					{#if topRank !== '8'}or {rankWord(topRank)}{/if}
				</span>
			{/if}
			{#if naming}
				<div
					role="group"
					aria-label="Name a suit"
					class="flex animate-drop flex-col items-center gap-2 rounded-xl bg-black/25 p-2.5"
				>
					<span class="text-xs font-semibold text-leather-text-hi">Name a suit</span>
					<div class="flex gap-1.5">
						{#each suitOrder as s (s)}
							{@const m = `${naming}:${s}`}
							{#if moves.includes(m)}
								<button
									type="button"
									class="flex size-11 cursor-pointer items-center justify-center rounded-lg border border-line-strong bg-linear-to-b from-white to-card shadow-btn hover:brightness-103 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
									aria-label={suits[s].name}
									onclick={() => {
										// Send the move before closing the picker: m reads naming.
										onmove(m);
										naming = null;
									}}
								>
									<svg viewBox="0 0 20 20" class="size-5" fill={suits[s].red ? '#d0202b' : '#141414'} aria-hidden="true">
										<use href="#{suits[s].symbol}" />
									</svg>
								</button>
							{/if}
						{/each}
					</div>
					<button
						type="button"
						class="cursor-pointer border-0 bg-transparent p-0.5 text-xs font-semibold text-leather-text underline-offset-2 hover:text-white hover:underline"
						onclick={() => (naming = null)}>Cancel</button
					>
				</div>
			{/if}
		</div>
		<div class="col-span-3 row-start-3 flex flex-col items-center gap-2.5" data-origin="seat-{me}">
			<Hand
				from="stock"
				cards={view.hand}
				active={canMove}
				{playable}
				picked={naming ? [naming] : []}
				onplay={play}
			/>
			{@render seat(me)}
		</div>
	</div>
{/snippet}

{#snippet side()}
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Players</h2>
			<span class={sideNote}>{view.direction === 1 ? 'Clockwise' : 'Counterclockwise'}</span>
		</div>
		<table class="w-full border-collapse text-[13px]">
			<thead>
				<tr class="text-[11px] text-muted">
					<th scope="col" class="pb-1 text-left font-semibold">Player</th>
					<th scope="col" class="pb-1 text-right font-semibold">Cards</th>
				</tr>
			</thead>
			<tbody>
				{#each [me, ...others] as s (s)}
					<tr class={['border-t border-line-soft', s === me && 'font-bold']}>
						<td class="py-[5px]">
							<span class="inline-flex items-center gap-[7px]">
								<span class="size-2 rounded-full" style:background={seatColour(seats, s)}></span>
								{name(s)}
							</span>
						</td>
						<td class="py-[5px] text-right tabular-nums">{view.counts[s]}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	{#if canDraw || canPass}
		<div class={sideSection}>
			{#if canDraw}
				<Button onclick={() => onmove('draw')}>Draw a card</Button>
			{/if}
			{#if canPass}
				<Button onclick={() => onmove('pass')}>Pass</Button>
			{/if}
		</div>
	{/if}
	{#if view.hands}
		<div class={sideSection}>
			<h2 class="eyebrow m-0">Cards left</h2>
			{#each view.hands as hand, s (s)}
				{#if hand.length && s !== me}
					<div class="flex flex-col gap-1">
						<span class="text-xs text-muted">{name(s)}</span>
						<div class="flex flex-wrap gap-1">
							{#each hand as card (card)}<MiniCard {card} />{/each}
						</div>
					</div>
				{/if}
			{/each}
		</div>
	{/if}
{/snippet}

<GameLayout {frame} label="Eights table" {hint} {rules} table={felt} {side} />

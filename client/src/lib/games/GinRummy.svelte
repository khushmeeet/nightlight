<!--
	Gin Rummy for two: draw from the stock or the discards, then discard;
	knock when your unmatched cards come to ten or less, or go gin with
	none. The other player sits across the felt, the stock and discards
	lie in the middle, and your hand is split into its runs, sets and
	deadwood, each labelled. Your deadwood and Knock are in the side panel.
-->
<script lang="ts">
	import { untrack } from 'svelte';
	import { flip } from 'svelte/animate';
	import Button from '../components/Button.svelte';
	import { sideNote, sideSection } from '../ui.ts';
	import PlayingCard from './PlayingCard.svelte';
	import DeckDefs from './cards/DeckDefs.svelte';
	import { cardName } from './cards/deck.ts';
	import Backs from './table/Backs.svelte';
	import { arrive, Arrivals, landing, reducedMotion, rememberBefore, settleFn } from './motion.svelte.ts';
	import { onPosition, sound } from './sound.svelte.ts';
	import GameLayout from './table/GameLayout.svelte';
	import Seat from './table/Seat.svelte';
	import { seatColour, who, type BoardProps } from './types.ts';

	interface Arrangement {
		melds: string[][] | null;
		deadwood: string[] | null;
	}
	interface View {
		hand: string[];
		/** Your hand's best split into melds and deadwood. */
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
	const away = (s: number) => {
		const x = seats.find((y) => y.seat === s);
		return !!x && x.kind !== 'bot' && !x.connected && s !== me;
	};
	const moves = $derived(canMove ? table.legal : []);
	const can = (m: string) => moves.includes(m);

	let knocking = $state(false);
	$effect(() => {
		void table.v;
		knocking = false;
	});

	const knockLimit = 10;
	const values: Record<string, number> = { A: 1, T: 10, J: 10, Q: 10, K: 10 };
	const value = (c: string) => values[c[0]] ?? Number(c[0]);
	const deadwood = $derived((view.best.deadwood ?? []).reduce((n, c) => n + value(c), 0));
	const knocks = $derived(moves.filter((m) => m.startsWith('knock:')).map((m) => m.slice(6)));
	const discarding = $derived(canMove && view.phase === 'discard');

	interface Group {
		kind: 'run' | 'set' | 'dead';
		cards: string[];
	}
	/** Your hand as the server splits it: each meld, then the deadwood. */
	// Cards come into your hand from the pile they were drawn from (or are
	// dealt one after another); the rest close up round them.
	const arrivals = new Arrivals();
	$effect.pre(() => {
		arrivals.note(view.hand);
		untrack(() => arrivals.heard());
	});
	// Another player's draw slides off the pile, and a discard is laid as
	// it lands. A knock raps the table; the next hand is dealt at once.
	onPosition(
		() => table,
		(now) => {
			const move = now.lastMove;
			if (!move) return;
			if (move.move.startsWith('draw:')) {
				if (move.seat !== me) sound.play('card-slide');
			} else if (move.move.startsWith('knock:')) sound.play('wood-hit');
			else if (move.move.startsWith('discard:')) sound.play('card-place', { delay: landing(0) });
		}
	);
	let handGroup = $state<HTMLElement>();
	let discardPile = $state<HTMLElement>();
	rememberBefore(() => handGroup, () => view.hand);
	rememberBefore(() => discardPile, () => view.top);
	const closeUp = (node: Element, rects: { from: DOMRect; to: DOMRect }) =>
		flip(node, rects, { duration: reducedMotion() ? 0 : 180, easing: settleFn });

	const groups = $derived.by<Group[]>(() => {
		const melds = view.best.melds ?? [];
		const out: Group[] = melds.map((m) => ({
			kind: m.every((c) => c[0] === m[0][0]) ? 'set' : 'run',
			cards: m
		}));
		const placed = new Set(melds.flat());
		const dead = view.hand.filter((c) => !placed.has(c));
		if (dead.length) out.push({ kind: 'dead', cards: dead });
		return out;
	});
	const label = (g: Group) =>
		g.kind === 'run' ? 'Run' : g.kind === 'set' ? 'Set' : `Deadwood · ${deadwood}`;

	const playable = (c: string) => (knocking ? knocks.includes(c) : can(`discard:${c}`));
	function play(c: string) {
		if (knocking && knocks.includes(c)) onmove(`knock:${c}`);
		else if (!knocking && can(`discard:${c}`)) onmove(`discard:${c}`);
	}

	const canStock = $derived(can('draw:stock'));
	const canTake = $derived(can('draw:discard') && !!view.top);
	const myTurn = $derived(table.phase === 'playing' && table.toMove.includes(me));

	const middleText = $derived.by(() => {
		if (table.phase !== 'playing') return '';
		if (!myTurn) {
			if (view.phase === 'upcard') return `${name(them)} is deciding on the upcard`;
			return view.phase === 'draw' ? `${name(them)} to draw` : `${name(them)} to discard`;
		}
		if (view.phase === 'upcard') return 'Take the upcard, or pass it';
		if (view.phase === 'draw')
			return canTake ? `Take the ${cardName(view.top!)}, or draw` : 'Your turn to draw';
		return knocking ? 'Pick a card to discard as you knock' : 'Your turn to discard';
	});

	const hint = $derived.by(() => {
		if (table.phase !== 'playing' || !canMove) return undefined;
		if (view.phase === 'upcard')
			return 'Take the upcard to start your hand, or pass it and the other player may take it.';
		if (view.phase === 'draw')
			return canTake
				? 'Draw from the stock or take the top discard. Then discard one card.'
				: 'Draw from the stock. Then discard one card.';
		if (knocking) return 'Pick the card to discard as you knock. Your melds are laid down.';
		if (knocks.length) return 'Discard a card, or knock: your deadwood is low enough.';
		return 'Discard a card: your deadwood counts against you if the other player knocks.';
	});

	const rules = $derived<[string, string][]>([
		['Gin bonus', '25 points'],
		['Undercut', '25 points'],
		['Dealer', name(view.dealer)],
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
		away={away(s)}
	/>
{/snippet}

{#snippet felt()}
	<div
		class="grid min-h-[560px] grid-cols-[8px_minmax(0,1fr)_8px] grid-rows-[auto_1fr_auto] gap-2 px-2 pt-[18px] pb-3.5 sm:grid-cols-[24px_minmax(0,1fr)_24px] sm:px-4"
	>
		<div class="col-start-2 flex flex-col items-center gap-2" data-origin="seat-{them}">
			{@render seat(them)}
			<Backs count={view.counts[them]} label="{name(them)} has {view.counts[them]} cards" max={11} />
		</div>
		<div class="col-start-2 row-start-2 flex flex-col items-center justify-center gap-3">
			<div class="flex items-center gap-[26px]">
				<div class="flex flex-col items-center gap-1.5">
					<button
						type="button"
						class={[
							'block rounded-md border-0 bg-transparent p-0',
							canStock ? 'cursor-pointer' : 'cursor-default',
							'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white'
						]}
						aria-label={canStock ? 'Draw from the stock' : `Stock, ${view.stock} cards`}
						aria-disabled={!canStock}
						data-origin="stock"
						onclick={() => canStock && onmove('draw:stock')}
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
					<span class="text-[11.5px] whitespace-nowrap text-leather-text">Stock · {view.stock}</span>
				</div>
				<div class="flex flex-col items-center gap-1.5" bind:this={discardPile}>
					{#key view.top}
					{#if view.top}
						<button
							data-fly={view.top}
							in:arrive={{ key: view.top, from: `seat-${table.lastMove?.seat ?? -1}` }}
							type="button"
							class={[
								'block rounded-lg border-0 bg-transparent p-0',
								canTake
									? 'cursor-pointer shadow-[0_0_0_3px_rgba(255,235,160,0.85),0_0_18px_4px_rgba(255,220,120,0.45)]'
									: 'cursor-default',
								'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white'
							]}
							aria-label={canTake ? `Take the ${cardName(view.top)}` : `Discard pile: ${cardName(view.top)}`}
							aria-disabled={!canTake}
							onclick={() => canTake && onmove('draw:discard')}
						>
							<PlayingCard card={view.top} label="" />
						</button>
					{:else}
						<span
							class="box-border block h-[88px] w-[63px] rounded-[6px] border-[1.5px] border-dashed border-[rgba(236,222,178,0.55)] bg-black/8"
						></span>
	{/if}
	{/key}
	<span class="text-[11.5px] whitespace-nowrap text-leather-text">Discards · {view.discards}</span>
				</div>
			</div>
			{#if middleText}
				<span
					class="rounded-full bg-black/25 px-3 py-1 text-center text-[12.5px] font-semibold text-[#f3e9d4]"
					role="status">{middleText}</span
				>
			{/if}
			{#if canMove && view.phase === 'upcard'}
				<div class="flex gap-2">
					<Button variant="primary" class="focus-visible:outline-white!" onclick={() => onmove('draw:discard')}>Take the upcard</Button>
					<Button class="focus-visible:outline-white!" onclick={() => onmove('pass')}>Pass</Button>
				</div>
			{/if}
		</div>
		<div class="col-span-3 row-start-3 flex flex-col items-center gap-2.5" data-origin="seat-{me}">
			<div
				class="flex flex-wrap items-start justify-center gap-x-[22px] gap-y-1 max-sm:gap-x-2.5"
				role="group"
				aria-label="Your hand"
				bind:this={handGroup}
			>
				{#each groups as g, gi (gi)}
					<div class="flex flex-col items-center gap-1.5" role="group" aria-label={label(g)}>
						<div class="flex pt-3.5">
							{#each g.cards as card, i (card)}
								{@const ok = discarding && playable(card)}
								{@const up = view.taken === card}
								<button
									type="button"
									class={[
										'relative block rounded-lg border-0 bg-transparent p-0 transition-transform duration-[180ms] ease-settle',
										i > 0 && '-ml-9 sm:-ml-5',
										ok ? 'cursor-pointer hover:-translate-y-2' : 'cursor-default',
										'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white'
									]}
									aria-disabled={!ok}
									data-fly={card}
									in:arrive={arrivals.params(card, 'stock')}
									animate:closeUp
									onclick={() => ok && play(card)}
>
									<PlayingCard
										{card}
										dim={discarding && !ok}
										class={up ? 'rounded-[6px] outline-3 outline-offset-0 outline-[#f3d27a]' : ''}
									/>
									{#if up}<span class="visually-hidden">, just taken</span>{/if}
								</button>
							{/each}
						</div>
						<span
							class={[
								'rounded-full bg-black/22 px-[9px] py-0.5 text-[11.5px] font-bold tracking-[0.06em] uppercase',
								g.kind === 'dead' ? 'text-[#ffd9a0]' : 'text-leather-text'
							]}
							aria-hidden="true">{label(g)}</span
						>
					</div>
				{/each}
			</div>
			{@render seat(me)}
		</div>
	</div>
{/snippet}

{#snippet side()}
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Score</h2>
			<span class={sideNote}>Game to {view.target}</span>
		</div>
		<table class="w-full border-collapse text-[13px]">
			<thead>
				<tr class="text-[11px] text-muted">
					<th scope="col" class="pb-1 text-left font-semibold">Player</th>
					<th scope="col" class="pb-1 text-right font-semibold">Hands</th>
					<th scope="col" class="pb-1 text-right font-semibold">Points</th>
				</tr>
			</thead>
			<tbody>
				{#each [me, them] as s (s)}
					<tr class={['border-t border-line-soft', s === me && 'font-bold']}>
						<td class="py-[5px]">
							<span class="inline-flex items-center gap-[7px]">
								<span class="size-2 rounded-full" style:background={seatColour(seats, s)}></span>
								{name(s)}
							</span>
						</td>
						<td class="py-[5px] text-right tabular-nums">{view.won[s]}</td>
						<td class="py-[5px] text-right tabular-nums">{view.scores[s]}</td>
					</tr>
				{/each}
			</tbody>
		</table>
		{#if lastText}<p class="m-0 text-xs text-muted">{lastText}</p>{/if}
	</div>
	<div class={sideSection}>
		<div class="grid grid-cols-3 gap-2">
			{#each [[deadwood, 'Your deadwood'], [knockLimit, 'Knock at'], [view.stock, 'In stock']] as [n, what] (what)}
				<div class="flex flex-col gap-px rounded-lg border border-line-soft bg-cream-soft px-2.5 py-2">
					<b class="text-base tabular-nums">{n}</b>
					<span class="text-[11.5px] text-muted">{what}</span>
				</div>
			{/each}
		</div>
		{#if knocks.length}
			<Button variant={knocking ? 'primary' : 'default'} onclick={() => (knocking = !knocking)}>
				{knocking ? 'Cancel knock' : 'Knock'}
			</Button>
		{:else}
			<Button disabled>Knock · needs {knockLimit} or less</Button>
		{/if}
	</div>
{/snippet}

<GameLayout {frame} label="Gin Rummy table" {hint} {rules} table={felt} {side} />

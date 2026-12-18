<!--
	Hearts for four: pick three cards to pass, then play to tricks. You sit
	at the bottom of the green table; the seat after you is on your left.
	The trick lies in the middle, and scores sit in the side panel.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import { sideNote, sideSection } from '../ui.ts';
	import PlayingCard from './PlayingCard.svelte';
	import DeckDefs from './cards/DeckDefs.svelte';
	import Hand from './cards/Hand.svelte';
	import MiniCard from './cards/MiniCard.svelte';
	import { cardName, suits } from './cards/deck.ts';
	import Backs from './table/Backs.svelte';
	import { arrive, depart, landing } from './motion.svelte.ts';
	import { onPosition, sound } from './sound.svelte.ts';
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
		phase: 'pass' | 'play';
		passTo: number;
		passed: boolean[];
		passing?: string[];
		received?: string[];
		trick: Play[];
		lastTrick?: Play[];
		turn: number;
		broken: boolean;
		taken: number[];
		scores: number[];
		history: number[][];
		target: number;
	}

	let { table, seats, me, canMove, onmove, frame }: BoardProps<View> = $props();

	const view = $derived(table.view);
	let picked = $state<string[]>([]);

	// A new hand, or the pass going through, clears the picks; other
	// players' moves don't.
	const handKey = $derived(`${view.phase}:${view.hand.length}`);
	$effect(() => {
		void handKey;
		picked = [];
	});

	// Places round the table, relative to you.
	const left = $derived((me + 1) % 4);
	const across = $derived((me + 2) % 4);
	const right = $derived((me + 3) % 4);
	const slotOf = $derived<Record<number, 'n' | 'w' | 'e' | 's'>>({
		[me]: 's',
		[left]: 'w',
		[across]: 'n',
		[right]: 'e'
	});

	const passing = $derived(view.phase === 'pass' && !view.passed[me] && view.passTo >= 0);
	const passMove = $derived(view.hand.filter((c) => picked.includes(c)).join(','));
	const canPass = $derived(canMove && picked.length === 3 && table.legal.includes(passMove));
	const direction = $derived(
		view.passTo === left ? 'left' : view.passTo === right ? 'right' : view.passTo < 0 ? 'none' : 'across'
	);
	const fresh = $derived(view.hand.length === 13 && view.phase === 'play' ? (view.received ?? []) : []);

	function play(card: string) {
		if (passing) {
			if (picked.includes(card)) picked = picked.filter((c) => c !== card);
			else if (picked.length < 3) picked = [...picked, card];
		} else if (canMove && table.legal.includes(card)) onmove(card);
	}
	const playable = (card: string) => passing || table.legal.includes(card);

	// The server clears a trick the moment its fourth card lands, so the
	// finished trick stays in the middle until the next card is led.
	const showingLast = $derived(
		view.trick.length === 0 && view.phase === 'play' && !!view.lastTrick?.length
	);
	const shownTrick = $derived(showingLast ? (view.lastTrick ?? []) : view.trick);
	/** Who takes the cards leaving the middle: the taker of the trick before this one. */
	const collector = $derived(view.lastTrick?.length ? takerOf(view.lastTrick) : -1);
	const ranks = '23456789TJQKA';
	/** Who took a finished trick: the highest card of the suit led. */
	function takerOf(trick: Play[]): number {
		const [lead, ...rest] = trick;
		let best = lead;
		for (const p of rest) {
			if (p.card[1] === best.card[1] && ranks.indexOf(p.card[0]) > ranks.indexOf(best.card[0]))
				best = p;
		}
		return best.seat;
	}
	// A card is laid as it lands (its flight is 240ms); a finished trick is
	// swept as it goes to its taker, and passed cards as they go. Cards
	// coming into your hand are heard there.
	const shownOf = (v: View) =>
		v.trick.length === 0 && v.phase === 'play' && v.lastTrick?.length ? v.lastTrick : v.trick;
	onPosition(
		() => table,
		(now, before) => {
			const move = now.lastMove?.move ?? '';
			if (move === 'pass' || move.includes(',')) sound.play('card-sweep');
			else if (move) sound.play('card-place', { delay: landing(0) });
			const gone = shownOf(before.view);
			if (gone.length && !shownOf(now.view).some((p) => p.card === gone[0].card))
				sound.play('card-sweep');
		}
	);
	const points = (trick: Play[]) =>
		trick.reduce((n, p) => n + (p.card[1] === 'H' ? 1 : p.card === 'QS' ? 13 : 0), 0);
	const name = (s: number) => who(seats, s, me);
	const fullName = (s: number) => seats.find((x) => x.seat === s)?.name || name(s);
	const away = (s: number) => {
		const x = seats.find((y) => y.seat === s);
		return !!x && x.kind !== 'bot' && !x.connected && s !== me;
	};

	const led = $derived(view.trick[0]?.card[1]);
	const myTurn = $derived(table.phase === 'playing' && table.toMove.includes(me));

	const middleText = $derived.by(() => {
		if (view.phase === 'pass') {
			if (direction === 'none') return 'No passing this round';
			return `Passing ${direction}`;
		}
		if (showingLast) {
			const t = takerOf(shownTrick);
			return `${t === me ? 'You' : name(t)} took the trick`;
		}
		if (view.trick.length > 0) {
			const leader = view.trick[0].seat;
			const text = `${leader === me ? 'You' : name(leader)} led ${suits[led ?? '']?.name ?? ''}`;
			return myTurn ? `${text} · your turn` : text;
		}
		if (myTurn) return 'Your lead';
		return view.broken ? 'Hearts are broken' : '';
	});

	const hint = $derived.by(() => {
		if (table.phase !== 'playing') return undefined;
		if (passing) return `Pick three cards to pass to ${name(view.passTo)}, then press Pass.`;
		if (view.phase === 'pass' && view.passed[me]) return 'Waiting for the others to pass.';
		if (!myTurn) return fresh.length ? 'The cards with a blue dot were passed to you.' : undefined;
		if (view.trick.length > 0 && led) {
			const suit = suits[led].name;
			const one = suit.replace(/s$/, '');
			const follows = table.legal.some((c) => c[1] === led);
			return follows
				? `${suit[0].toUpperCase()}${suit.slice(1)} were led, so play a ${one}. Your playable cards are raised.`
				: `You have no ${suit}, so play any card. Your playable cards are raised.`;
		}
		if (!view.broken && view.hand.some((c) => c[1] === 'H') && !table.legal.some((c) => c[1] === 'H'))
			return 'Your lead. Hearts aren’t broken yet, so lead another suit.';
		return 'Your lead. Your playable cards are raised.';
	});

	// You first, then round the table.
	const order = $derived([me, left, across, right]);
	const lastTrick = $derived(view.lastTrick?.length ? view.lastTrick : null);
	const lastTaker = $derived(lastTrick ? takerOf(lastTrick) : -1);
	const passWord: Record<string, string> = {
		left: 'Left',
		right: 'Right',
		across: 'Across',
		none: 'No passing'
	};
	const rules = $derived<[string, string][]>([
		[
			'Passing this round',
			direction === 'none'
				? 'No passing'
				: `${passWord[direction]}${view.phase === 'play' || view.passed[me] ? ' · done' : ''}`
		],
		['Hearts', view.broken ? 'Broken' : 'Not broken'],
		['Game ends at', `${view.target} points`]
	]);
</script>

<DeckDefs />

{#snippet seat(s: number)}
	<Seat
		name={name(s)}
		avatarName={fullName(s)}
		colour={seatColour(seats, s)}
		count={view.taken[s]}
		countLabel="points this round"
		turn={table.phase === 'playing' && table.toMove.includes(s)}
		away={away(s)}
	/>
{/snippet}

{#snippet felt()}
	<div
		class="grid min-h-[560px] grid-cols-[84px_minmax(0,1fr)_84px] grid-rows-[auto_1fr_auto] gap-2 px-2 pt-[18px] pb-3.5 sm:grid-cols-[118px_minmax(0,1fr)_118px] sm:px-4"
	>
		<div class="col-start-2 flex flex-col items-center gap-2" data-origin="seat-{across}">
			{@render seat(across)}
			<Backs count={view.counts[across]} label="{name(across)} has {view.counts[across]} cards" />
		</div>
		{#each [left, right] as s, i (s)}
			<div
				class={[
					'row-start-2 flex flex-col items-center justify-center gap-2.5',
					i === 0 ? 'col-start-1' : 'col-start-3'
				]}
				data-origin="seat-{s}"
			>
				{@render seat(s)}
				<Backs count={view.counts[s]} label="{name(s)} has {view.counts[s]} cards" sideways />
			</div>
		{/each}
		<div class="col-start-2 row-start-2 flex flex-col items-center justify-center gap-2.5">
			<div
				class="relative h-[206px] w-[236px] max-sm:-my-7 max-sm:scale-[0.72]"
				role="group"
				aria-label="Trick"
			>
				{#each order as s (s)}
					{@const play = shownTrick.find((p) => p.seat === s)}
					{@const where = slotOf[s]}
					<div
						class={[
							'absolute h-[88px] w-[63px]',
							where === 'n' && 'top-0 left-[87px] -rotate-3',
							where === 'w' && 'top-[58px] left-0 -rotate-8',
							where === 'e' && 'top-[58px] right-0 rotate-7',
							where === 's' && 'bottom-0 left-[87px] rotate-2'
						]}
					>
						<!-- A card flies in from its player, and the trick goes to its taker when the next is led. -->
						{#each play ? [play] : [] as c (c.card)}
							<div class="absolute inset-0" in:arrive={{ key: c.card, from: `seat-${s}` }} out:depart={{ to: `seat-${collector}` }}>
								<PlayingCard
									card={c.card}
									label="{name(s)}: {cardName(c.card)}"
									dim={showingLast && s !== takerOf(shownTrick)}
								/>
							</div>
						{/each}
						{#if !play && view.phase === 'play' && !showingLast && table.toMove.includes(s) && s === me}
							<span
								class="box-border flex h-[88px] w-[63px] items-center justify-center rounded-[7px] border-[1.5px] border-dashed border-[rgba(236,222,178,0.65)] bg-black/8 text-center text-[11px] leading-tight text-leather-text-hi"
								>Your<br />card</span
							>
						{/if}
					</div>
				{/each}
			</div>
			{#if middleText}
				<span
					class="rounded-full bg-black/25 px-3 py-1 text-[12.5px] font-semibold text-[#f3e9d4]"
					role="status">{middleText}</span
				>
			{/if}
			{#if passing}
				<Button variant="primary" class="focus-visible:outline-white!" disabled={!canPass} onclick={() => onmove(passMove)}>
					{picked.length === 3 ? `Pass to ${name(view.passTo)}` : `Pick ${3 - picked.length} more`}
				</Button>
			{/if}
		</div>
		<div class="col-span-3 row-start-3 flex flex-col items-center gap-2.5" data-origin="seat-{me}">
			<Hand
				cards={view.hand}
				active={passing || (canMove && view.phase === 'play')}
				{playable}
				{picked}
				picking={passing}
				marked={fresh}
				onplay={play}
			/>
			{@render seat(me)}
		</div>
	</div>
{/snippet}

{#snippet side()}
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Scores</h2>
			<span class={sideNote}>Lowest wins</span>
		</div>
		<table class="w-full border-collapse text-[13px]">
			<thead>
				<tr class="text-[11px] text-muted">
					<th scope="col" class="pb-1 text-left font-semibold">Player</th>
					<th scope="col" class="pb-1 text-right font-semibold">This round</th>
					<th scope="col" class="pb-1 text-right font-semibold">Total</th>
				</tr>
			</thead>
			<tbody>
				{#each order as s (s)}
					<tr class={['border-t border-line-soft', s === me && 'font-bold']}>
						<td class="py-[5px]">
							<span class="inline-flex items-center gap-[7px]">
								<span class="size-2 rounded-full" style:background={seatColour(seats, s)}></span>
								{name(s)}
							</span>
						</td>
						<td class="py-[5px] text-right tabular-nums">{view.taken[s]}</td>
						<td class="py-[5px] text-right tabular-nums">{view.scores[s]}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	{#if lastTrick}
		<div class={sideSection}>
			<div class="flex items-baseline justify-between">
				<h2 class="eyebrow m-0">Last trick</h2>
				<span class="text-xs text-muted">
					{lastTaker === me ? 'You' : name(lastTaker)} took it · {points(lastTrick)}
					{points(lastTrick) === 1 ? 'point' : 'points'}
				</span>
			</div>
			<div class="flex gap-1.5">
				{#each lastTrick as p (p.card)}<MiniCard card={p.card} />{/each}
			</div>
		</div>
	{/if}
{/snippet}

<GameLayout {frame} label="Hearts table" {hint} {rules} table={felt} {side} />

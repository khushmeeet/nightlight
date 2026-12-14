<!--
	Hearts for four: pick three cards to pass, then play to tricks. You sit
	at the bottom; the seat after you is on your left.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import PlayingCard from './PlayingCard.svelte';
	import { who, type BoardProps } from './types.ts';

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

	let { table, seats, me, canMove, onmove }: BoardProps<View> = $props();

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
	const places = $derived([
		{ seat: me, where: 'bottom' },
		{ seat: (me + 1) % 4, where: 'left' },
		{ seat: (me + 2) % 4, where: 'top' },
		{ seat: (me + 3) % 4, where: 'right' }
	]);
	const passing = $derived(view.phase === 'pass' && !view.passed[me] && view.passTo >= 0);
	const passMove = $derived(
		view.hand.filter((c) => picked.includes(c)).join(',')
	);
	const canPass = $derived(canMove && picked.length === 3 && table.legal.includes(passMove));
	const direction = $derived(
		view.passTo === (me + 1) % 4 ? 'left' : view.passTo === (me + 3) % 4 ? 'right' : 'across'
	);
	const fresh = $derived(view.hand.length === 13 ? new Set(view.received ?? []) : new Set());

	function pick(card: string) {
		if (picked.includes(card)) picked = picked.filter((c) => c !== card);
		else if (picked.length < 3) picked = [...picked, card];
	}

	function play(card: string) {
		if (passing) pick(card);
		else if (canMove && table.legal.includes(card)) onmove(card);
	}

	// The server clears a trick the moment its fourth card lands, so the
	// finished trick stays in the middle until the next card is led.
	const showingLast = $derived(
		view.trick.length === 0 && view.phase === 'play' && !!view.lastTrick?.length
	);
	const shownTrick = $derived(showingLast ? (view.lastTrick ?? []) : view.trick);
	const ranks = '23456789TJQKA';
	/** Who took the finished trick: the highest card of the suit led. */
	const taker = $derived.by(() => {
		if (!showingLast) return -1;
		const [lead, ...rest] = shownTrick;
		let best = lead;
		for (const p of rest) {
			if (p.card[1] === best.card[1] && ranks.indexOf(p.card[0]) > ranks.indexOf(best.card[0]))
				best = p;
		}
		return best.seat;
	});
	const trickCard = (seat: number) => shownTrick.find((p) => p.seat === seat)?.card;
	const name = (s: number) => who(seats, s, me);
</script>

<div class="flex flex-col items-center gap-4">
	<!-- The table: other players round the edge, the trick in the middle. -->
	<div
		class="grid w-full max-w-[520px] grid-cols-[1fr_auto_1fr] grid-rows-[auto_auto_auto] items-center gap-2 rounded-2xl border border-leather-line bg-linear-to-b from-[#2f7d4c] to-leather p-3 text-leather-text-hi shadow-leather"
	>
		{#each places.slice(1) as { seat, where } (seat)}
			<div
				class={[
					'flex flex-col items-center gap-1 text-center text-xs',
					where === 'top' && 'col-start-2 row-start-1',
					where === 'left' && 'col-start-1 row-start-2 justify-self-start',
					where === 'right' && 'col-start-3 row-start-2 justify-self-end'
				]}
			>
				<span
					class={[
						'rounded-full px-2 py-0.5 font-semibold',
						table.toMove.includes(seat) && 'bg-white/90 text-green-deep'
					]}>{name(seat)}</span
				>
				<span class="text-leather-text"
					>{view.counts[seat]} cards{view.phase === 'pass' && view.passed[seat] ? ' · passed' : ''}</span
				>
			</div>
		{/each}
		<div
			class="col-start-2 row-start-2 grid grid-cols-3 grid-rows-3 place-items-center gap-0.5"
			aria-label="Trick"
		>
			{#each places as { seat, where } (seat)}
				{@const card = trickCard(seat)}
				<div
					class={[
						'flex h-[68px] w-12 items-center justify-center',
						where === 'top' && 'col-start-2 row-start-1',
						where === 'left' && 'col-start-1 row-start-2',
						where === 'right' && 'col-start-3 row-start-2',
						where === 'bottom' && 'col-start-2 row-start-3'
					]}
				>
					{#if card}
						<PlayingCard {card} label="{name(seat)}: {card}" dim={showingLast && seat !== taker} />
					{:else}
						<span class="h-[68px] w-12 rounded-[7px] border border-dashed border-white/25"></span>
					{/if}
				</div>
			{/each}
			<span class="col-start-2 row-start-2 text-center text-[11px] leading-tight text-leather-text">
				{#if view.phase === 'pass'}
					Passing {direction}
				{:else if showingLast}
					{name(taker)} took the trick
				{:else if view.broken}
					Hearts broken
				{/if}
			</span>
		</div>
		<div class="col-span-3 row-start-3 text-center text-xs">
			<span
				class={[
					'rounded-full px-2 py-0.5 font-semibold',
					table.toMove.includes(me) && 'bg-white/90 text-green-deep'
				]}>You</span
			>
		</div>
	</div>

	<!-- What to do -->
	<p class="m-0 min-h-5 text-center text-[13px] text-ink-soft" role="status">
		{#if passing}
			Pick three cards to pass to {name(view.passTo)}.
		{:else if view.phase === 'pass' && view.passed[me]}
			Waiting for the others to pass.
		{:else if view.phase === 'pass'}
			No passing this hand.
		{:else if fresh.size > 0}
			The cards marked blue were passed to you.
		{/if}
	</p>

	<!-- Your hand -->
	<div class="flex flex-wrap justify-center gap-1 pt-2.5" aria-label="Your hand">
		{#each view.hand as card (card)}
			{@const playable = passing || (canMove && table.legal.includes(card))}
			<div class="relative">
				<PlayingCard
					{card}
					raised={picked.includes(card)}
					disabled={!playable}
					dim={!passing && canMove && !playable}
					onclick={() => play(card)}
				/>
				{#if fresh.has(card)}
					<span class="absolute -top-1 left-1/2 size-2 -translate-x-1/2 rounded-full bg-blue"></span>
				{/if}
			</div>
		{/each}
	</div>
	{#if passing}
		<Button variant="primary" disabled={!canPass} onclick={() => onmove(passMove)}>
			Pass {picked.length} of 3
		</Button>
	{/if}

	<!-- Scores -->
	<table class="w-full max-w-[520px] border-collapse text-[13px]">
		<caption class="eyebrow pb-1.5 text-left">Scores · game to {view.target}</caption>
		<thead>
			<tr class="text-left text-xs text-muted">
				<th class="py-1 font-semibold">Player</th>
				<th class="py-1 text-right font-semibold">This hand</th>
				<th class="py-1 text-right font-semibold">Total</th>
			</tr>
		</thead>
		<tbody>
			{#each [0, 1, 2, 3] as s (s)}
				<tr class="border-t border-line-soft">
					<td class={['py-1', s === me && 'font-semibold']}>{name(s)}</td>
					<td class="py-1 text-right tabular-nums">{view.taken[s]}</td>
					<td class="py-1 text-right font-semibold tabular-nums">{view.scores[s]}</td>
				</tr>
			{/each}
		</tbody>
	</table>
</div>

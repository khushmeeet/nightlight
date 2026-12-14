<!--
	Eights: play a card that matches the top of the pile by suit or rank,
	or an eight to name a new suit; draw when you can't play.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import PlayingCard from './PlayingCard.svelte';
	import { who, type BoardProps } from './types.ts';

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

	let { table, seats, me, canMove, onmove }: BoardProps<View> = $props();

	const view = $derived(table.view);
	let naming = $state<string | null>(null);

	$effect(() => {
		void table.v;
		naming = null;
	});

	const moves = $derived(canMove ? table.legal : []);
	const playable = (card: string) => moves.some((m) => m === card || m.startsWith(card + ':'));
	const others = $derived(
		Array.from({ length: view.counts.length - 1 }, (_, i) => (me + 1 + i) % view.counts.length)
	);
	const suits = [
		{ s: 'C', glyph: '♣', name: 'Clubs', red: false },
		{ s: 'D', glyph: '♦', name: 'Diamonds', red: true },
		{ s: 'S', glyph: '♠', name: 'Spades', red: false },
		{ s: 'H', glyph: '♥', name: 'Hearts', red: true }
	];
	const current = $derived(suits.find((x) => x.s === view.suit));

	function play(card: string) {
		if (card[0] === '8' && moves.some((m) => m.startsWith(card + ':'))) naming = card;
		else if (moves.includes(card)) onmove(card);
	}
</script>

<div class="flex flex-col items-center gap-4">
	<div
		class="flex w-full max-w-[560px] flex-col items-center gap-4 rounded-2xl border border-leather-line bg-linear-to-b from-[#2f7d4c] to-leather p-4 text-leather-text-hi shadow-leather"
	>
		<!-- The others, in the order play goes -->
		<div class="flex flex-wrap justify-center gap-3">
			{#each others as seat (seat)}
				<div
					class={[
						'flex flex-col items-center gap-1 rounded-xl px-2.5 py-1.5 text-xs',
						table.toMove.includes(seat) && 'bg-white/15 ring-1 ring-white/40'
					]}
				>
					<span class="font-semibold">{who(seats, seat, me)}</span>
					<span class="flex -space-x-6">
						{#each { length: Math.min(view.counts[seat], 7) }, i (i)}
							<PlayingCard back size="sm" />
						{/each}
					</span>
					<span class="text-leather-text">{view.counts[seat]} {view.counts[seat] === 1 ? 'card' : 'cards'}</span>
				</div>
			{/each}
		</div>

		<!-- Stock and pile -->
		<div class="flex items-center gap-5">
			<div class="flex flex-col items-center gap-1.5">
				<PlayingCard back label="Stock, {view.stock} cards" />
				<span class="text-[11px] text-leather-text">{view.stock} left</span>
			</div>
			<div class="flex flex-col items-center gap-1.5">
				<PlayingCard card={view.top} />
				<span class="text-[11px] text-leather-text">
					{#if current}
						Suit: <span class={current.red ? 'text-[#ffb3a3]' : ''}>{current.glyph}</span>
						{current.name}
					{/if}
				</span>
			</div>
			<span class="text-[11px] text-leather-text" title="Direction of play">
				{view.direction === 1 ? 'Play goes in seat order' : 'Play is reversed'}
			</span>
		</div>
	</div>

	{#if naming}
		<div role="group" aria-label="Name a suit" class="flex animate-drop items-center gap-2">
			<span class="text-[13px] text-ink-soft">Name a suit:</span>
			{#each suits as x (x.s)}
				{@const m = `${naming}:${x.s}`}
				{#if moves.includes(m)}
					<Button
						size="sm"
						aria-label={x.name}
						onclick={() => {
							naming = null;
							onmove(m);
						}}><span class={x.red ? 'text-[#c23b2a]' : ''}>{x.glyph}</span> {x.name}</Button
					>
				{/if}
			{/each}
			<Button size="sm" onclick={() => (naming = null)}>Cancel</Button>
		</div>
	{/if}

	<div class="flex flex-wrap justify-center gap-1 pt-2.5" aria-label="Your hand">
		{#each view.hand as card (card)}
			<PlayingCard
				{card}
				raised={naming === card}
				disabled={!playable(card)}
				dim={canMove && !playable(card)}
				onclick={() => play(card)}
			/>
		{/each}
	</div>
	{#if canMove && (moves.includes('draw') || moves.includes('pass'))}
		<div class="flex gap-2">
			{#if moves.includes('draw')}
				<Button variant="primary" onclick={() => onmove('draw')}>Draw a card</Button>
			{/if}
			{#if moves.includes('pass')}
				<Button onclick={() => onmove('pass')}>Pass</Button>
			{/if}
		</div>
	{/if}

	{#if view.hands}
		<div class="flex flex-col gap-2 text-[13px]">
			{#each view.hands as hand, seat (seat)}
				{#if hand.length && seat !== me}
					<div class="flex items-center gap-2">
						<span class="w-24 text-muted">{who(seats, seat, me)}</span>
						<span class="flex gap-0.5">
							{#each hand as card (card)}<PlayingCard {card} size="sm" />{/each}
						</span>
					</div>
				{/if}
			{/each}
		</div>
	{/if}
</div>

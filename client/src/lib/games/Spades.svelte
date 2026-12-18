<!--
	Spades for four, in two teams: you and your partner across the table
	against the players on your left and right. Bid the tricks you expect
	to take, then play them out; spades are trumps. Each seat shows its
	tricks won out of its bid, a dot a trick; team totals and bags are in
	the side panel.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import { sideNote, sideSection } from '../ui.ts';
	import PlayingCard from './PlayingCard.svelte';
	import DeckDefs from './cards/DeckDefs.svelte';
	import Hand from './cards/Hand.svelte';
	import MiniCard from './cards/MiniCard.svelte';
	import { cardName, rankLabel, suits } from './cards/deck.ts';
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
		phase: string;
		dealer: number;
		/** Each seat's bid, or -1 before they bid; 0 is nil. */
		bids: number[];
		tricks: number[];
		trick: Play[] | null;
		lastTrick?: Play[] | null;
		turn: number;
		broken: boolean;
		/** By team: seats 0 and 2 are team 0, seats 1 and 3 team 1. */
		scores: number[];
		/** Bags carried towards the next ten, by team. */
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

	// Bidding: pick a number, then confirm it.
	const bidding = $derived(canMove && view.phase === 'bid');
	let bid = $state<number | null>(null);
	$effect(() => {
		void table.v;
		bid = null;
	});
	const canBid = (b: number) => table.legal.includes(`bid:${b}`);

	const myTurn = $derived(table.phase === 'playing' && table.toMove.includes(me));
	/** Tricks taken this hand. */
	const played = $derived(view.tricks.reduce((a, b) => a + b, 0));
	// The server keeps the last trick when it deals again, so it only
	// belongs to this hand once a trick has been taken.
	const lastTrick = $derived(played > 0 && view.lastTrick?.length ? view.lastTrick : null);
	const showingLast = $derived(trick.length === 0 && view.phase === 'play' && !!lastTrick);
	/** Who takes the cards leaving the middle: the taker of the trick before this one. */
	const collector = $derived(view.lastTrick?.length ? takerOf(view.lastTrick) : -1);
	const shownTrick = $derived(showingLast ? (lastTrick ?? []) : trick);
	const ranks = '23456789TJQKA';
	/** Who takes a trick: the highest spade, else the highest card of the suit led. */
	function takerOf(t: Play[]): number {
		let best = t[0];
		for (const p of t.slice(1)) {
			const trumps = p.card[1] === 'S' && best.card[1] !== 'S';
			const higher =
				p.card[1] === best.card[1] && ranks.indexOf(p.card[0]) > ranks.indexOf(best.card[0]);
			if (trumps || higher) best = p;
		}
		return best.seat;
	}
	const winning = $derived(trick.length > 1 ? takerOf(trick) : -1);

	// A card is laid as it lands (its flight is 240ms), and a finished
	// trick swept as it goes to its taker; a bid is a quiet tap. Cards
	// coming into your hand are heard there.
	const shownOf = (v: View) => {
		const done = v.tricks.some((t) => t > 0) && v.lastTrick?.length;
		return !v.trick?.length && v.phase === 'play' && done ? (v.lastTrick ?? []) : (v.trick ?? []);
	};
	onPosition(
		() => table,
		(now, before) => {
			const move = now.lastMove?.move ?? '';
			if (move.startsWith('bid:')) sound.play('wood-hit', { volume: 0.4 });
			else if (move) sound.play('card-place', { delay: landing(0) });
			const gone = shownOf(before.view);
			if (gone.length && !shownOf(now.view).some((p) => p.card === gone[0].card))
				sound.play('card-sweep');
		}
	);

	const led = $derived(trick[0]?.card[1]);
	const suitName = (s: string | undefined) => suits[s ?? '']?.name ?? '';
	const one = (s: string | undefined) => suitName(s).replace(/s$/, '');
	const middleText = $derived.by(() => {
		if (view.phase === 'bid') return myTurn ? '' : `${name(view.turn)} to bid`;
		if (showingLast) {
			const t = takerOf(shownTrick);
			return `${t === me ? 'You' : name(t)} took the trick`;
		}
		if (trick.length) {
			const leader = trick[0].seat;
			const text = `${leader === me ? 'You' : name(leader)} led ${suitName(led)}`;
			if (winning < 0 || winning === leader) return text;
			return `${text} · ${winning === me ? 'you are' : `${name(winning)} is`} winning it`;
		}
		if (myTurn) return 'Your lead';
		return view.broken ? 'Spades are broken' : '';
	});

	const hint = $derived.by(() => {
		if (table.phase !== 'playing' || !canMove) return undefined;
		if (bidding) {
			const partner = view.bids[across];
			return partner >= 0
				? `Your partner bid ${bidText(partner).toLowerCase()}. How many tricks will you take? Nil means none, for 100 points if you make it.`
				: 'Say how many tricks you expect to take. Nil means none, for 100 points if you make it.';
		}
		if (trick.length && led) {
			const follows = table.legal.some((c) => c[1] === led);
			const ours = winning === across;
			if (follows) {
				const tip = ours
					? ` ${name(across)} is winning the trick, so a low ${one(led)} keeps it with your team.`
					: '';
				return `${suitName(led)[0].toUpperCase()}${suitName(led).slice(1)} were led, so play a ${one(led)}.${tip}`;
			}
			return ours
				? `You have no ${suitName(led)}. ${name(across)} is winning the trick, so you needn’t trump it.`
				: `You have no ${suitName(led)}: play any card, or trump with a spade.`;
		}
		if (!view.broken && !table.legal.some((c) => c[1] === 'S') && view.hand.some((c) => c[1] === 'S'))
			return 'Your lead. Spades aren’t broken yet, so lead another suit.';
		return 'Your lead. Your playable cards are raised.';
	});

	const teamName = (t: number) =>
		t === team(me) ? `You & ${name(across)}` : `${name(left)} & ${name(right)}`;
	const teamBid = (t: number) => {
		const bs = [t, t + 2].map((s) => view.bids[s]);
		return bs.some((b) => b < 0) ? '–' : String(bs[0] + bs[1]);
	};
	const teamWon = (t: number) => view.tricks[t] + view.tricks[t + 2];

	const rules = $derived<[string, string][]>(
		view.phase === 'bid'
			? [
					['Dealer', name(view.dealer)],
					['Nil', '100 if made'],
					['Game ends at', `${view.target} points`]
				]
			: [
					['Trumps', `Spades · ${view.broken ? 'broken' : 'not broken'}`],
					['Tricks left', `${13 - played} of 13`],
					['Game ends at', `${view.target} points`]
				]
	);

	const lastNote = $derived.by(() => {
		if (!lastTrick) return '';
		const t = takerOf(lastTrick);
		const win = lastTrick.find((p) => p.seat === t)!;
		const by = t === me ? 'You' : name(t);
		if (win.card[1] === 'S' && lastTrick[0].card[1] !== 'S')
			return `${by} trumped it with the ${rankLabel(win.card)}`;
		return `${by} took it`;
	});
</script>

<DeckDefs />

{#snippet seat(s: number)}
	<Seat
		name={name(s)}
		avatarName={fullName(s)}
		colour={seatColour(seats, s)}
		turn={table.phase === 'playing' && table.toMove.includes(s)}
		away={away(s)}
	/>
{/snippet}

<!-- Tricks won out of the bid, a dot a trick. -->
{#snippet tally(s: number)}
	{@const b = view.bids[s]}
	{@const won = view.tricks[s]}
	{#if b < 0}
		{#if view.phase === 'bid'}
			<span
				class="inline-flex items-center rounded-full bg-black/25 px-[7px] py-px text-xs font-semibold text-[#f3e9d4]"
				>{table.toMove.includes(s) ? 'Bidding…' : 'Yet to bid'}</span
			>
		{/if}
	{:else if view.phase === 'bid'}
		<span
			class="inline-flex items-center rounded-full bg-black/25 px-[7px] py-px text-xs font-semibold text-[#f3e9d4]"
			>Bid {bidText(b).toLowerCase()}</span
		>
	{:else}
		<span
			class="inline-flex items-center gap-1.5 rounded-full bg-black/25 py-px pr-[7px] pl-1.5 text-xs font-semibold text-[#f3e9d4]"
			role="img"
			aria-label="{name(s)}: {won} {won === 1 ? 'trick' : 'tricks'} of {b === 0
				? 'a nil bid'
				: `${b} bid`}"
		>
			<span><b class="text-[13px] text-white">{won}</b>/{bidText(b)}</span>
			{#if Math.max(b, won) > 0}
				<span class="inline-flex gap-[3px]" aria-hidden="true">
					{#each { length: Math.min(13, Math.max(b, won)) }, i (i)}
						<i
							class={[
								'size-1.5 rounded-full',
								i < won
									? i < b
										? 'bg-[#ffd36b]'
										: 'bg-[#e5603f]'
									: 'shadow-[inset_0_0_0_1.3px_rgba(255,255,255,0.7)]'
							]}
						></i>
					{/each}
				</span>
			{/if}
		</span>
	{/if}
{/snippet}

{#snippet bidBox()}
	{@const partner = view.bids[across]}
	{@const others = [across, left, right].filter((s) => view.bids[s] >= 0)}
	<div
		role="group"
		aria-label="Your bid"
		class="flex w-[300px] max-w-full animate-drop flex-col gap-2.5 rounded-xl bg-linear-to-b from-[#fffdf8] to-[#f7efe1] p-3 text-ink shadow-[inset_0_1px_0_#fff,0_1px_0_#c9b99d,0_10px_22px_-8px_rgba(0,0,0,0.55)]"
	>
		<div class="flex flex-col gap-px">
			<b class="text-[15px]">Your bid</b>
			<span class="text-xs text-muted">
				{others.length
					? others.map((s) => `${name(s)} bid ${bidText(view.bids[s]).toLowerCase()}`).join(' · ')
					: 'You bid first'}
			</span>
		</div>
		<div class="grid grid-cols-7 gap-[5px]">
			{#each { length: 14 }, b (b)}
				<button
					type="button"
					class={[
						'h-8 rounded-[7px] border text-[13px] leading-none font-bold shadow-[inset_0_1px_0_#fff,0_1px_0_#c9b99d] focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-blue disabled:cursor-default disabled:opacity-45',
						bid === b
							? 'border-blue-dark bg-linear-to-b from-blue-light to-blue text-white'
							: 'cursor-pointer border-line-strong border-b-line-deep bg-linear-to-b from-white to-card text-ink',
						b === 0 && 'text-xs'
					]}
					aria-pressed={bid === b}
					disabled={!canBid(b)}
					onclick={() => (bid = b)}>{bidText(b)}</button
				>
			{/each}
		</div>
		<div class="flex items-center justify-between gap-2 text-xs text-muted">
			<span>
				{#if partner >= 0 && bid !== null}
					You and {name(across)}: {partner + bid}
					{partner + bid === 1 ? 'trick' : 'tricks'}
				{:else if partner >= 0}
					{name(across)} bid {bidText(partner).toLowerCase()}
				{:else}
					{name(across)} bids after you
				{/if}
			</span>
			<Button
				variant="primary"
				disabled={bid === null}
				onclick={() => bid !== null && onmove(`bid:${bid}`)}
			>
				{bid === null ? 'Pick a bid' : `Bid ${bidText(bid).toLowerCase()}`}
			</Button>
		</div>
	</div>
{/snippet}

{#snippet felt()}
	<div
		class="grid min-h-[560px] grid-cols-[84px_minmax(0,1fr)_84px] grid-rows-[auto_1fr_auto] gap-2 px-2 pt-[18px] pb-3.5 sm:grid-cols-[118px_minmax(0,1fr)_118px] sm:px-4"
	>
		<div class="col-start-2 flex flex-col items-center gap-2" data-origin="seat-{across}">
			{@render seat(across)}
			{@render tally(across)}
			<Backs count={view.counts[across]} label="{name(across)} has {view.counts[across]} cards" />
			<span class="text-[11.5px] tracking-[0.02em] text-leather-text">Your partner</span>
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
				{@render tally(s)}
				<Backs count={view.counts[s]} label="{name(s)} has {view.counts[s]} cards" sideways />
			</div>
		{/each}
		<div class="col-start-2 row-start-2 flex flex-col items-center justify-center gap-2.5">
			{#if bidding}
				{@render bidBox()}
			{:else}
				<div
					class="relative h-[206px] w-[236px] max-sm:-my-7 max-sm:scale-[0.72]"
					role="group"
					aria-label="Trick"
				>
					{#each order as s (s)}
						{@const p = shownTrick.find((x) => x.seat === s)}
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
							{#each p ? [p] : [] as c (c.card)}
								<div class="absolute inset-0" in:arrive={{ key: c.card, from: `seat-${s}` }} out:depart={{ to: `seat-${collector}` }}>
									<PlayingCard
										card={c.card}
										label="{name(s)}: {cardName(c.card)}"
										dim={showingLast && s !== takerOf(shownTrick)}
									/>
								</div>
							{/each}
							{#if !p && view.phase === 'play' && !showingLast && s === me && myTurn}
								<span
									class="box-border flex h-[88px] w-[63px] items-center justify-center rounded-[7px] border-[1.5px] border-dashed border-[rgba(236,222,178,0.65)] bg-black/8 text-center text-[11px] leading-tight text-leather-text-hi"
									>Your<br />card</span
								>
							{/if}
						</div>
					{/each}
				</div>
			{/if}
			{#if middleText}
				<span
					class="rounded-full bg-black/25 px-3 py-1 text-[12.5px] font-semibold text-[#f3e9d4]"
					role="status">{middleText}</span
				>
			{/if}
		</div>
		<div class="col-span-3 row-start-3 flex flex-col items-center gap-2.5" data-origin="seat-{me}">
			<Hand
				cards={view.hand}
				active={canMove && view.phase === 'play'}
				{playable}
				onplay={play}
			/>
			{@render seat(me)}
			{@render tally(me)}
		</div>
	</div>
{/snippet}

{#snippet dot(s: number)}
	<span class="size-2 flex-none rounded-full" style:background={seatColour(seats, s)}></span>
{/snippet}

{#snippet side()}
	{#if view.phase === 'bid'}
		<div class={sideSection}>
			<h2 class="eyebrow m-0">Bids so far</h2>
			<table class="w-full border-collapse text-[13px]">
				<thead>
					<tr class="text-[11px] text-muted">
						<th scope="col" class="pb-1 text-left font-semibold">Player</th>
						<th scope="col" class="pb-1 text-right font-semibold">Bid</th>
					</tr>
				</thead>
				<tbody>
					{#each [me, across, left, right] as s (s)}
						<tr class={['border-t border-line-soft', s === me && 'font-bold']}>
							<td class="py-[5px]">
								<span class="inline-flex items-center gap-[7px]">{@render dot(s)}{name(s)}</span>
							</td>
							<td class="py-[5px] text-right tabular-nums">{bidText(view.bids[s])}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Teams</h2>
			<span class={sideNote}>Game to {view.target}</span>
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
					<tr class={['border-t border-line-soft', t === team(me) && 'font-bold']}>
						<td class="py-[5px]">
							<span class="inline-flex items-center gap-[7px]">
								{@render dot(t === team(me) ? me : left)}{teamName(t)}
							</span>
						</td>
						<td class="py-[5px] text-right tabular-nums">{teamBid(t)}</td>
						<td class="py-[5px] text-right tabular-nums">{teamWon(t)}</td>
						<td class="py-[5px] text-right tabular-nums">{view.scores[t]}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Bags</h2>
			<span class={sideNote}>Ten bags lose 100</span>
		</div>
		{#each [team(me), 1 - team(me)] as t (t)}
			<div class="flex justify-between gap-2 text-[13px]">
				<span class="text-muted">{teamName(t)}</span>
				<span class="tabular-nums">{view.bags[t]} of 10</span>
			</div>
		{/each}
	</div>
	{#if lastTrick && view.phase === 'play'}
		<div class={sideSection}>
			<div class="flex items-baseline justify-between gap-2">
				<h2 class="eyebrow m-0">Last trick</h2>
				<span class="text-right text-xs text-faint">{lastNote}</span>
			</div>
			<div class="flex gap-1.5">
				{#each lastTrick as p (p.card)}<MiniCard card={p.card} />{/each}
			</div>
		</div>
	{/if}
{/snippet}

<GameLayout {frame} label="Spades table" {hint} {rules} table={felt} {side} />

<!--
	Poker (Texas Hold'em): two cards of your own and five shared; bet,
	call, raise or fold round by round, and the best five-card hand takes
	the pot. The players sit round an oval table, you at the bottom and
	the others in the order play goes; the shared cards and the pot are in
	the middle. Your betting buttons are in a bar under the table.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import { sideNote, sideSection } from '../ui.ts';
	import PlayingCard from './PlayingCard.svelte';
	import DeckDefs from './cards/DeckDefs.svelte';
	import MiniCard from './cards/MiniCard.svelte';
	import { arrive, dealt, depart, landing, settleTime } from './motion.svelte.ts';
	import { onPosition, sound } from './sound.svelte.ts';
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
		/** Everything bet this hand, this round's bets included. */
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

	/** Which side of the table a seat is on, or null along the top. */
	type Side = 'left' | 'right' | null;

	let { table, seats, me, canMove, onmove, frame }: BoardProps<View> = $props();

	const view = $derived(table.view);
	const n = $derived(view.stacks.length);
	/** The others in the order play goes from you. */
	const others = $derived(Array.from({ length: n - 1 }, (_, i) => (me + 1 + i) % n));
	const name = (s: number) => who(seats, s, me);
	const fullName = (s: number) => seats.find((x) => x.seat === s)?.name || name(s);
	const away = (s: number) => {
		const x = seats.find((y) => y.seat === s);
		return !!x && x.kind !== 'bot' && !x.connected && s !== me;
	};
	const fmt = (x: number) => x.toLocaleString('en-US');

	const moves = $derived(canMove ? table.legal : []);
	const can = (m: string) => moves.includes(m);
	const raises = $derived(
		moves.filter((m) => m.startsWith('raise:')).map((m) => Number(m.slice(6)))
	);
	const toCall = $derived(Math.max(0, view.current - view.bets[me]));
	const allInAt = $derived(view.bets[me] + view.stacks[me]);
	const betting = $derived(view.current > 0);

	// The raise picked on the slider or with a quick button, by its place
	// among the raises the server offers.
	let pick = $state(0);
	let width = $state(785);
	let height = $state(600);
	/**
	 * Room for a side seat's bet beside it, between the seat and the shared
	 * cards. Without it the bet goes under the seat, and side seats leave
	 * out their card backs so two on a side still clear each other.
	 */
	const besideRoom = $derived(width >= 720);
	$effect(() => {
		void table.v;
		pick = 0;
	});
	const raiseTo = $derived(raises[Math.min(pick, raises.length - 1)]);
	/** The quick picks the server's raises line up with. */
	const quick = $derived.by(() => {
		const afterCall = view.pot + toCall;
		const marks: [string, number][] = [
			['Min', raises[0]],
			['Half pot', view.current + Math.floor(afterCall / 2)],
			['Pot', view.current + afterCall],
			['All in', allInAt]
		];
		return marks.filter(([, to]) => raises.includes(to));
	});
	const raiseLabel = (to: number) =>
		to === allInAt ? `All in · ${fmt(to)}` : betting ? `Raise to ${fmt(to)}` : `Bet ${fmt(to)}`;

	/**
	 * Where each of the others sits: spaced evenly along the rail, up the
	 * left side, across the top above the shared cards, and down the right
	 * side. Seats at the sides are centred on their spot; seats along the
	 * top hang from it.
	 */
	function place(i: number, k: number): { left: string; top: string; side: Side } {
		// In rough pixels. The sides run between these heights, far enough
		// apart that two seats on a side clear each other at eight players;
		// the top is as wide as the table allows.
		const [sideTop, sideBottom] = [20, 72];
		const span = sideBottom - sideTop;
		const sideLen = (span / 100) * height;
		const topLen = Math.max(150, width * 0.48);
		const d = ((i + 0.5) / k) * (2 * sideLen + topLen);
		const inset = width < 500 ? 50 : 64;
		const edge = (sign: number) => `calc(50% ${sign < 0 ? '-' : '+'} (50% - ${inset}px))`;
		if (d < sideLen) return { left: edge(-1), top: `${sideBottom - (d / sideLen) * span}%`, side: 'left' };
		if (d > sideLen + topLen) {
			const r = d - sideLen - topLen;
			return { left: edge(1), top: `${sideTop + (r / sideLen) * span}%`, side: 'right' };
		}
		return { left: `${26 + ((d - sideLen) / topLen) * 48}%`, top: '2%', side: null };
	}

	const status = (s: number) => {
		if (view.out[s]) return 'Out';
		if (view.folded[s]) return 'Folded';
		if (view.allIn[s]) return 'All in';
		if (s === view.small) return 'Small blind';
		if (s === view.big) return 'Big blind';
		return '';
	};
	const inHand = (s: number) => !view.out[s] && !view.folded[s] && !!view.round;

	const roundName: Record<string, string> = {
		preflop: 'Before the flop',
		flop: 'The flop',
		turn: 'The turn',
		river: 'The river'
	};
	const myTurn = $derived(table.phase === 'playing' && table.toMove.includes(me));
	const middleText = $derived.by(() => {
		const round = roundName[view.round] ?? '';
		if (myTurn && toCall > 0) return `${round} · ${fmt(toCall)} to call`;
		if (myTurn) return `${round} · your turn`;
		if (table.phase === 'playing' && view.turn !== me) return `${round} · ${name(view.turn)} to act`;
		return round;
	});

	const hint = $derived.by(() => {
		if (table.phase !== 'playing') return undefined;
		if (!canMove) return view.folded[me] ? 'You folded. Wait for the next hand.' : undefined;
		const holding = view.strength ? ` You have ${view.strength.toLowerCase()}.` : '';
		if (toCall > 0) return `${fmt(toCall)} to call. Call to stay in, raise, or fold.${holding}`;
		return `Check, or bet to raise the stakes.${holding}`;
	});
	const rules = $derived<[string, string][]>([
		['Blinds', `${view.blind / 2} / ${view.blind}`],
		['Blinds double', `Every ${view.every} hands`],
		['Hand', String(view.handNo)],
		['Chips', 'Play chips only']
	]);

	// One move can also end the round, turn shared cards, award the pot and
	// deal the next hand; each is heard in turn.
	onPosition(
		() => table,
		(t, before) => {
			const lm = t.lastMove;
			if (!lm) return;
			const [m, to] = lm.move.split(':');
			const was = before.view;
			if (m === 'fold') sound.play('card-sweep');
			else if (m === 'check') sound.play('wood-hit', { volume: 0.6 });
			else if (m === 'call' || m === 'raise') {
				// All in when the bet takes the whole stack.
				const put = m === 'call' ? was.current - was.bets[lm.seat] : Number(to) - was.bets[lm.seat];
				sound.play('chips', { volume: put >= was.stacks[lm.seat] ? 1 : 0.75 });
			}
			const v = t.view;
			if (v.handNo !== was.handNo || (!v.round && was.round)) {
				// The bets slide into the pot (220ms) and the winner gathers it
				// in, as your new cards are dealt (60ms apart, see below).
				sound.play('chips-rake', { delay: 260 });
				if (v.round) dealt(v.hole.length, { stagger: 60, time: settleTime });
				return;
			}
			// Shared cards land as they arrive: the flop a beat apart.
			for (let i = was.board.length; i < v.board.length; i++) {
				sound.play('card-place', { delay: landing(i < 3 ? i * 60 : 0, settleTime) });
			}
		}
	);
	const lastPots = $derived(view.last?.pots ?? []);
	const ranking: [string, string][] = [
		['Straight flush', 'Four of a kind'],
		['Full house', 'Flush'],
		['Straight', 'Three of a kind'],
		['Two pair', 'Pair · high card']
	];
</script>

<DeckDefs />

<!-- A short stack of chips, as a bet or the pot. -->
{#snippet chips(colours: string[])}
	{@const h = 10 + colours.length * 4}
	<svg width="22" height={h} viewBox="0 0 22 {h}" aria-hidden="true" class="block flex-none">
		{#each colours as c, i (i)}
			{@const y = h - 5 - i * 4}
			<ellipse cx="11" cy={y + 1.5} rx="10" ry="3.6" fill="rgba(0,0,0,.35)" />
			<ellipse cx="11" cy={y} rx="10" ry="3.6" fill={c} />
			<ellipse
				cx="11"
				cy={y}
				rx="6"
				ry="2"
				fill="none"
				stroke="#fff"
				stroke-width="1"
				stroke-dasharray="1.6 1.6"
				opacity=".9"
			/>
		{/each}
	</svg>
{/snippet}

{#snippet player(s: number, side: Side)}
	{@const st = status(s)}
	<div class="relative flex flex-col items-center gap-[5px]">
		{#if inHand(s) && (!side || besideRoom)}
			<div class="flex max-sm:hidden" role="img" aria-label="{name(s)} holds two cards">
				<PlayingCard back size="xs" label="" />
				<PlayingCard back size="xs" label="" class="-ml-2" />
			</div>
		{/if}
		<span class="inline-flex items-center gap-1">
			<Seat
				name={name(s)}
				avatarName={fullName(s)}
				colour={seatColour(seats, s)}
				turn={table.phase === 'playing' && table.toMove.includes(s)}
				away={away(s)}
				left={!!seats.find((x) => x.seat === s)?.out}
				out={view.folded[s] || view.out[s]}
			/>
			{#if s === view.dealer}
				<span
					class="inline-flex size-[18px] items-center justify-center rounded-full bg-white text-[10.5px] font-extrabold text-ink shadow-[0_1px_0_#c9b99d,0_2px_3px_rgba(0,0,0,0.4)]"
					title="Dealer"
					role="img"
					aria-label="Dealer">D</span
				>
			{/if}
		</span>
		<span class="text-[11.5px] whitespace-nowrap text-leather-text-hi">{fmt(view.stacks[s])} chips</span>
		{#if st}
			<span
				class={[
					'text-[11px] font-bold tracking-[0.06em] whitespace-nowrap uppercase',
					st === 'All in' ? 'text-[#ffd36b]' : 'text-leather-text-hi'
				]}>{st}</span
			>
		{/if}
		{#if view.bets[s]}
			<!-- A side seat's bet lies toward the pot, beside it, so the seat
			     above or below has room. -->
			<!-- When the betting round ends, the bets slide into the pot. -->
			<span
				out:depart={{ to: 'pot' }}
				class={[
					'inline-flex items-center gap-1 rounded-full bg-black/25 py-0.5 pr-2 pl-1 text-[12.5px] font-bold whitespace-nowrap text-white',
					side && besideRoom && 'absolute top-1/2 -translate-y-1/2',
					side === 'left' && besideRoom && 'left-full ml-2',
					side === 'right' && besideRoom && 'right-full mr-2'
				]}
			>
				{@render chips(['#d0202b', '#2b8254', '#1a5ae0'].slice(0, view.bets[s] >= view.blind * 2 ? 3 : 2))}
				<span><span class="visually-hidden">Bet </span>{fmt(view.bets[s])}</span>
			</span>
		{/if}
	</div>
{/snippet}

{#snippet felt()}
	<div class="relative h-[600px] max-sm:h-[560px]" bind:clientWidth={width} bind:clientHeight={height}>
		<div
			class="absolute inset-x-[5%] top-[11%] bottom-[14%] rounded-[50%] bg-[radial-gradient(60%_70%_at_50%_45%,rgba(255,255,255,0.07),rgba(255,255,255,0))] shadow-[inset_0_0_0_10px_rgba(0,0,0,0.18),inset_0_0_0_11px_rgba(255,255,255,0.12),0_0_0_1px_rgba(255,255,255,0.06)]"
			aria-hidden="true"
		></div>
		{#each others as s, i (s)}
			{@const at = place(i, others.length)}
			<div
				class={['absolute -translate-x-1/2', at.side && '-translate-y-1/2']}
				style:left={at.left}
				style:top={at.top}
			>
				{@render player(s, at.side)}
			</div>
		{/each}
		<div
			class="absolute top-[43%] left-1/2 flex -translate-x-1/2 -translate-y-1/2 flex-col items-center gap-2.5 max-sm:scale-[0.56]"
		>
			<div class="flex gap-2" role="group" aria-label="Shared cards">
				{#each { length: 5 }, i (i)}
					{#if view.board[i]}
						<!-- The flop comes down a card at a time. -->
						<div in:arrive={{ delay: i < 3 ? i * 60 : 0 }}>
							<PlayingCard card={view.board[i]} />
						</div>
					{:else}
						<span
							class="box-border block h-[88px] w-[63px] rounded-[7px] border-[1.5px] border-dashed border-white/35"
						></span>
					{/if}
				{/each}
			</div>
			<span
				class="inline-flex items-center gap-2 rounded-full bg-black/28 py-1 pr-3 pl-1.5 text-[13px] font-semibold whitespace-nowrap text-[#f3e9d4]"
				data-origin="pot"
			>
				{@render chips(['#f3e9d4', '#d0202b', '#2b8254', '#1a5ae0'])}
				Pot <b class="text-[15px] text-white">{fmt(view.pot)}</b>
			</span>
			{#if middleText}
				<span
					class="rounded-full bg-black/25 px-3 py-1 text-[12.5px] font-semibold whitespace-nowrap text-[#f3e9d4]"
					role="status">{middleText}</span
				>
			{/if}
		</div>
		<div
			class="absolute bottom-3 left-1/2 flex -translate-x-1/2 flex-col items-center gap-1.5 max-sm:origin-bottom max-sm:scale-[0.85]"
		>
			<div class={['flex gap-2', view.folded[me] && 'opacity-55']} role="group" aria-label="Your cards">
				{#each view.hole as c, i (c)}
					<div in:arrive={{ delay: i * 60 }}><PlayingCard card={c} size="lg" /></div>
				{/each}
			</div>
			<span class="inline-flex items-center gap-1">
				<Seat
					name={name(me)}
					avatarName={fullName(me)}
					colour={seatColour(seats, me)}
					count={fmt(view.stacks[me])}
					countLabel="chips"
					turn={myTurn}
				/>
				{#if me === view.dealer}
					<span
						class="inline-flex size-[18px] items-center justify-center rounded-full bg-white text-[10.5px] font-extrabold text-ink shadow-[0_1px_0_#c9b99d,0_2px_3px_rgba(0,0,0,0.4)]"
						title="Dealer"
						role="img"
						aria-label="Dealer">D</span
					>
				{/if}
			</span>
			{#if view.strength && !view.folded[me]}
				<span class="text-[12.5px] font-bold whitespace-nowrap text-[#ffe7a8]">{view.strength}</span>
			{:else if status(me)}
				<span class="text-[11px] font-bold tracking-[0.06em] text-leather-text uppercase">{status(me)}</span>
			{/if}
		</div>
	</div>
{/snippet}

{#snippet bar()}
	<div
		class="flex flex-wrap items-center gap-x-4 gap-y-2.5 rounded-xl border border-line bg-white px-3.5 py-3 shadow-panel"
		role="group"
		aria-label="Your action"
	>
		<div class="flex flex-wrap gap-2">
			<Button variant="dangerText" disabled={!can('fold')} onclick={() => onmove('fold')}>Fold</Button>
			{#if can('check') || (!canMove && toCall === 0)}
				<Button disabled={!can('check')} onclick={() => onmove('check')}>Check</Button>
			{:else}
				<Button disabled={!can('call')} onclick={() => onmove('call')}>
					{toCall >= view.stacks[me] ? `Call all in · ${fmt(view.stacks[me])}` : `Call ${fmt(toCall)}`}
				</Button>
			{/if}
			<Button
				variant="primary"
				disabled={raiseTo === undefined}
				onclick={() => raiseTo !== undefined && onmove(`raise:${raiseTo}`)}
			>
				{raiseTo === undefined ? (betting ? 'Raise' : 'Bet') : raiseLabel(raiseTo)}
			</Button>
		</div>
		<div class="flex min-w-[220px] flex-1 flex-col gap-1.5">
			<input
				type="range"
				class="w-full accent-blue"
				min="0"
				max={Math.max(0, raises.length - 1)}
				step="1"
				bind:value={pick}
				disabled={raises.length < 2}
				aria-label="Raise amount"
				aria-valuetext={raiseTo === undefined ? 'None' : fmt(raiseTo)}
			/>
			<div class="flex gap-[5px]">
				{#each [['Min', 0], ['Half pot', 0], ['Pot', 0], ['All in', 0]] as [label] (label)}
					{@const q = quick.find(([l]) => l === label)}
					<Button
						size="sm"
						class="flex-1"
						disabled={!q}
						onclick={() => q && (pick = raises.indexOf(q[1]))}>{label}</Button
					>
				{/each}
			</div>
		</div>
	</div>
{/snippet}

{#snippet side()}
	<div class={sideSection}>
		<h2 class="eyebrow m-0">Pot</h2>
		<div class="grid grid-cols-3 gap-2">
			{#each [[fmt(view.pot), 'In the pot'], [fmt(toCall), 'To call'], [raises.length ? fmt(raises[0]) : '–', betting ? 'Min raise' : 'Min bet']] as [v, what] (what)}
				<div class="flex flex-col gap-px rounded-lg border border-line-soft bg-cream-soft px-2.5 py-2">
					<b class="text-base tabular-nums">{v}</b>
					<span class="text-[11.5px] text-muted">{what}</span>
				</div>
			{/each}
		</div>
	</div>
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Players</h2>
			<span class={sideNote}>Hand {view.handNo}</span>
		</div>
		<table class="w-full border-collapse text-[13px]">
			<thead>
				<tr class="text-[11px] text-muted">
					<th scope="col" class="pb-1 text-left font-semibold">Player</th>
					<th scope="col" class="pb-1 text-right font-semibold">Chips</th>
					<th scope="col" class="pb-1 text-right font-semibold">This round</th>
				</tr>
			</thead>
			<tbody>
				{#each [me, ...others] as s (s)}
					<tr class={['border-t border-line-soft', s === me && 'font-bold', view.out[s] && 'text-faint']}>
						<td class="py-[5px]">
							<span class="inline-flex items-center gap-[7px]">
								<span class="size-2 rounded-full" style:background={seatColour(seats, s)}></span>
								{name(s)}
							</span>
						</td>
						<td class="py-[5px] text-right tabular-nums">{fmt(view.stacks[s])}</td>
						<td class="py-[5px] text-right tabular-nums">
							{view.out[s] ? 'Out' : view.folded[s] ? 'Folded' : view.allIn[s] ? 'All in' : view.bets[s] ? fmt(view.bets[s]) : '–'}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	{#if view.last && lastPots.length}
		{@const last = view.last}
		<div class={sideSection}>
			<h2 class="eyebrow m-0">Last hand</h2>
			{#each lastPots as pot, i (i)}
				<p class="m-0 text-xs text-ink-soft">
					{pot.winners.map((w) => name(w)).join(' and ')} took {fmt(pot.amount)}{pot.winners.length === 1 &&
					last.hands?.[pot.winners[0]]
						? ` with ${last.hands[pot.winners[0]]?.toLowerCase()}`
						: ''}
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
	<div class={sideSection}>
		<h2 class="eyebrow m-0">Hands, best first</h2>
		{#each ranking as [a, b] (a)}
			<div class="flex justify-between gap-2 text-[13px]">
				<span>{a}</span><span class="text-right">{b}</span>
			</div>
		{/each}
	</div>
{/snippet}

<GameLayout {frame} label="Poker table" {hint} {rules} table={felt} {side} below={bar} roomy />

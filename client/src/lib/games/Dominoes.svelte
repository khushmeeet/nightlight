<!--
	Dominoes: match a tile to either end of the line; draw from the
	boneyard (or pass, in the block game) when you can't. The first to
	play out every tile scores the pips left in the others' hands. A
	placeholder board until the Round 3 design for it arrives: the line
	across the felt, the others above, your tiles below.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import { sideNote, sideSection } from '../ui.ts';
	import GameLayout from './table/GameLayout.svelte';
	import Seat from './table/Seat.svelte';
	import { seatColour, who, type BoardProps } from './types.ts';

	interface View {
		variant: string;
		/** Tiles are written "3-5". */
		hand: string[] | null;
		counts: number[];
		/** The line from left to right, each tile turned to match its neighbours. */
		line: string[] | null;
		boneyard: number;
		turn: number;
		leader: number;
		lead?: string | null;
		scores: number[];
		target: number;
		round: number;
		last?: { winner: number; points: number; blocked: boolean } | null;
	}

	let { table, seats, me, canMove, onmove, frame }: BoardProps<View> = $props();

	const view = $derived(table.view);
	const hand = $derived(view.hand ?? []);
	const line = $derived(view.line ?? []);
	const n = $derived(view.counts.length);
	const others = $derived(Array.from({ length: n - 1 }, (_, i) => (me + 1 + i) % n));
	const name = (s: number) => who(seats, s, me);
	const fullName = (s: number) => seats.find((x) => x.seat === s)?.name || name(s);
	const moves = $derived(canMove ? table.legal : []);

	let choosing = $state<string | null>(null);
	$effect(() => {
		void table.v;
		choosing = null;
	});

	/** The moves that play a tile: on its own, or at the left or right end. */
	const optionsFor = (t: string) => moves.filter((m) => m === t || m.startsWith(`${t}:`));
	function press(t: string) {
		const opts = optionsFor(t);
		if (opts.length === 1) {
			choosing = null;
			onmove(opts[0]);
		} else if (opts.length > 1) choosing = choosing === t ? null : t;
	}

	const ends = $derived(line.length ? [line[0].split('-')[0], line[line.length - 1].split('-')[1]] : null);

	// Pips on a 3 × 3 grid, by number.
	const pips: Record<number, number[]> = {
		0: [],
		1: [4],
		2: [0, 8],
		3: [0, 4, 8],
		4: [0, 2, 6, 8],
		5: [0, 2, 4, 6, 8],
		6: [0, 2, 3, 5, 6, 8]
	};
	const tileName = (t: string) => {
		const [a, b] = t.split('-');
		return `${a}–${b}`;
	};

	const hint = $derived.by(() => {
		if (table.phase !== 'playing' || !canMove) return undefined;
		if (choosing) return 'Play it at the left end or the right.';
		if (moves.includes('draw')) return 'No tile fits, so draw from the boneyard.';
		if (moves.includes('pass')) return 'No tile fits, so pass.';
		if (!line.length) return 'Lead any tile.';
		return `Match a ${ends?.[0]} or a ${ends?.[1]}. Your playable tiles are raised.`;
	});
	const rules = $derived<[string, string][]>([
		['Game', view.variant === 'block' ? 'Block: pass when stuck' : 'Draw from the boneyard'],
		['Scoring', 'The others’ pips go to the winner'],
		['Game ends at', `${view.target} points`]
	]);
	const lastText = $derived.by(() => {
		const l = view.last;
		if (!l) return null;
		if (l.winner < 0) return 'The last hand was blocked and tied.';
		return `${l.winner === me ? 'You' : name(l.winner)} won the last hand${l.blocked ? ' (blocked)' : ''} for ${l.points} points.`;
	});
</script>

{#snippet face(v: number)}
	<span class="grid size-[26px] grid-cols-3 grid-rows-3 place-items-center p-[3px]">
		{#each { length: 9 }, i (i)}
			<span class={['size-[5px] rounded-full', pips[v]?.includes(i) && 'bg-ink']}></span>
		{/each}
	</span>
{/snippet}

{#snippet tile(t: string, upright = false)}
	{@const [a, b] = t.split('-').map(Number)}
	<span
		class={[
			'inline-flex flex-none items-center justify-center rounded-[5px] border border-line-strong bg-linear-to-b from-white to-cream shadow-[0_2px_3px_rgba(0,0,0,0.3)]',
			upright ? 'flex-col' : 'flex-row'
		]}
	>
		{@render face(a)}
		<span class={['bg-line-strong', upright ? 'h-px w-5' : 'h-5 w-px']}></span>
		{@render face(b)}
	</span>
{/snippet}

{#snippet felt()}
	<div class="flex min-h-[560px] flex-col items-center justify-between gap-4 px-4 pt-[18px] pb-3.5">
		<div class="flex flex-wrap items-start justify-center gap-x-6 gap-y-3">
			{#each others as s (s)}
				<Seat
					name={name(s)}
					avatarName={fullName(s)}
					colour={seatColour(seats, s)}
					count={view.counts[s]}
					countLabel={view.counts[s] === 1 ? 'tile' : 'tiles'}
					turn={table.phase === 'playing' && table.toMove.includes(s)}
					left={!!seats.find((x) => x.seat === s)?.out}
				/>
			{/each}
		</div>
		<div class="flex max-w-full flex-col items-center gap-2.5">
			<div class="flex max-w-full flex-wrap items-center justify-center gap-1" role="group" aria-label="The line">
				{#if choosing && optionsFor(choosing).some((m) => m.endsWith(':L'))}
					<Button size="sm" variant="primary" onclick={() => choosing && onmove(`${choosing}:L`)}>Play here</Button>
				{/if}
				{#each line as t, i (i)}
					{@const [a, b] = t.split('-')}
					<span role="img" aria-label={tileName(t)}>{@render tile(t, a === b)}</span>
				{:else}
					<span class="text-[13px] text-[#cfe3d6]">The line starts with the first tile played.</span>
				{/each}
				{#if choosing && optionsFor(choosing).some((m) => m.endsWith(':R'))}
					<Button size="sm" variant="primary" onclick={() => choosing && onmove(`${choosing}:R`)}>Play here</Button>
				{/if}
			</div>
			<span class="rounded-full bg-black/25 px-3 py-1 text-[12.5px] font-semibold text-[#f3e9d4]" role="status">
				{view.variant === 'draw' ? `${view.boneyard} in the boneyard` : 'Block game'} · round {view.round}
			</span>
			{#if moves.includes('draw') || moves.includes('pass')}
				<Button variant="primary" onclick={() => onmove(moves.includes('draw') ? 'draw' : 'pass')}>
					{moves.includes('draw') ? 'Draw a tile' : 'Pass'}
				</Button>
			{/if}
		</div>
		<div class="flex flex-col items-center gap-2.5">
			<div class="flex flex-wrap justify-center gap-1.5" role="group" aria-label="Your tiles">
				{#each hand as t (t)}
					{@const ok = optionsFor(t).length > 0}
					<button
						type="button"
						class={[
							'rounded-[6px] border-0 bg-transparent p-0 transition-transform duration-150',
							ok ? '-translate-y-1.5 cursor-pointer' : 'cursor-default opacity-75',
							choosing === t && 'ring-3 ring-[#f3d27a]',
							'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white'
						]}
						aria-label={tileName(t)}
						aria-disabled={!ok}
						aria-pressed={choosing === t}
						onclick={() => press(t)}
					>
						{@render tile(t, true)}
					</button>
				{/each}
			</div>
			<Seat
				name={name(me)}
				avatarName={fullName(me)}
				colour={seatColour(seats, me)}
				count={hand.length}
				countLabel={hand.length === 1 ? 'tile' : 'tiles'}
				turn={table.phase === 'playing' && table.toMove.includes(me)}
			/>
		</div>
	</div>
{/snippet}

{#snippet side()}
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Scores</h2>
			<span class={sideNote}>To {view.target}</span>
		</div>
		{#each [me, ...others] as s (s)}
			<div class={['flex justify-between text-[13px]', s === me && 'font-bold']}>
				<span>{name(s)}</span>
				<span class="tabular-nums">{view.scores[s]}</span>
			</div>
		{/each}
		{#if lastText}<p class="m-0 text-xs text-muted">{lastText}</p>{/if}
	</div>
{/snippet}

<GameLayout {frame} label="Dominoes table" {hint} {rules} table={felt} {side} />

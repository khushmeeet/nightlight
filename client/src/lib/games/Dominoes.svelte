<!--
	Dominoes: match a tile to either end of the line; draw from the
	boneyard (or pass, in the block game) when you can't. The first to
	play out every tile scores the pips left in the others' hands. The
	line snakes across the middle of the table, turning back at its edge
	so it never scrolls, with each open end marked with its number; the
	others sit round the table and your tiles stand below.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import { sideNote, sideSection } from '../ui.ts';
	import Domino from './dominoes/Domino.svelte';
	import { layout, square } from './dominoes/snake.ts';
	import { arrive, Arrivals, landing, rememberBefore, travel, watch, type Point } from './motion.svelte.ts';
	import { onPosition, sound } from './sound.svelte.ts';
	import GameLayout from './table/GameLayout.svelte';
	import Seat from './table/Seat.svelte';
	import { seatColour, who, type BoardProps } from './types.ts';

	interface View {
		variant: string;
		/** Tiles are written "3-5". */
		hand: string[] | null;
		counts: number[];
		/** The line from start to end, each tile turned to match its neighbours. */
		line: string[] | null;
		boneyard: number;
		turn: number;
		leader: number;
		/** The tile you must lead with, in the first hand. */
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
	/** The others in the order play goes from you. */
	const others = $derived(Array.from({ length: n - 1 }, (_, i) => (me + 1 + i) % n));
	// Round the table: the next player on your left, the last on your
	// right, anyone else across.
	const leftSeat = $derived(others.length >= 2 ? others[0] : null);
	const rightSeat = $derived(others.length >= 2 ? others[others.length - 1] : null);
	const topSeats = $derived(others.length >= 2 ? others.slice(1, -1) : others);

	const name = (s: number) => who(seats, s, me);
	const fullName = (s: number) => seats.find((x) => x.seat === s)?.name || name(s);
	const away = (s: number) => {
		const x = seats.find((y) => y.seat === s);
		return !!x && x.kind !== 'bot' && !x.connected && s !== me;
	};
	const tiles = (k: number) => `${k} ${k === 1 ? 'tile' : 'tiles'}`;
	const moves = $derived(canMove ? table.legal : []);

	let choosing = $state<string | null>(null);
	$effect(() => {
		void table.v;
		choosing = null;
	});

	/** The moves that play a tile: on its own, or at the start or end of the line. */
	const optionsFor = (t: string) => moves.filter((m) => m === t || m.startsWith(`${t}:`));
	function press(t: string) {
		const opts = optionsFor(t);
		if (opts.length === 1) {
			choosing = null;
			onmove(opts[0]);
		} else if (opts.length > 1) choosing = choosing === t ? null : t;
	}
	const choosable = (side: 'L' | 'R') => !!choosing && moves.includes(`${choosing}:${side}`);

	const tileName = (t: string) => t.replace('-', '–');
	const pips = (t: string) => t.split('-').map(Number) as [number, number];
	/** A tile's name whichever way round it lies, so one leaving your hand can be followed into the line. */
	const tileKey = (t: string) => `dom:${pips(t).sort((x, y) => x - y).join('-')}`;
	const arrivals = new Arrivals();
	$effect.pre(() => arrivals.note(hand.map(tileKey)));
	let handGroup = $state<HTMLElement>();
	rememberBefore(() => handGroup, () => hand);
	/** Each tile in the line by name; a tile can only be down once, but keep the keys apart regardless. */
	const lineKeys = $derived(
		line.map((t, i) => {
			const k = tileKey(t);
			const before = line.slice(0, i).filter((x) => tileKey(x) === k).length;
			return before ? `${k}#${before}` : k;
		})
	);

	// A tile clacks as it lands on the line (its flight is 240ms); a draw
	// is a quieter one. The last tile of a hand goes down, then the tiles
	// are washed as the new hands are dealt.
	onPosition(
		() => table,
		(now, before) => {
			const move = now.lastMove?.move;
			if (now.view.round !== before.view.round) {
				if (move && move !== 'pass') sound.play('tile');
				sound.play('chips-rake', { delay: 120 });
			} else if (move === 'draw') sound.play('tile', { delay: landing(0), volume: 0.5 });
			else if ((now.view.line?.length ?? 0) > (before.view.line?.length ?? 0)) sound.play('tile', { delay: landing(0) });
		}
	);

	let width = $state(0);
	const snake = $derived(layout(line, width));
	const ends = $derived(snake.ends);

	const canDraw = $derived(moves.includes('draw'));
	const canPass = $derived(moves.includes('pass'));
	const myTurn = $derived(table.phase === 'playing' && table.toMove.includes(me));
	const endsText = $derived.by(() => {
		if (!ends) return '';
		const [l, r] = [ends[0].value, ends[1].value];
		return l === r ? `a ${l}` : `a ${l} or a ${r}`;
	});

	const middleText = $derived.by(() => {
		if (table.phase !== 'playing') return '';
		if (!line.length) return myTurn ? 'Your lead' : `${name(view.turn)} leads`;
		const open = ends && ends[0].value !== ends[1].value ? `Open ends: ${ends[0].value} and ${ends[1].value}` : `Both ends: ${ends?.[0].value}`;
		return myTurn ? `${open} · play ${endsText}` : `${open} · ${name(view.turn)} to play`;
	});

	const hint = $derived.by(() => {
		if (table.phase !== 'playing' || !canMove) return undefined;
		if (choosing) return 'It fits both ends: pick the end to play it on.';
		if (canDraw) return 'No tile fits, so draw from the boneyard.';
		if (canPass) return 'No tile fits and the boneyard is empty, so pass.';
		if (!line.length)
			return view.lead ? `Lead the ${tileName(view.lead)}.` : 'Lead any tile.';
		return `Play a tile with ${endsText}. Your playable tiles are raised.${view.variant === 'draw' ? ' If you have none, draw from the boneyard.' : ''}`;
	});
	const rules = $derived<[string, string][]>([
		['Variant', view.variant === 'block' ? 'Block · pass when stuck' : 'Draw from the boneyard'],
		['Round', String(view.round)],
		['Out first', 'Scores the others’ pips'],
		['Game ends at', `${view.target} points`]
	]);
	const lastText = $derived.by(() => {
		const l = view.last;
		if (!l) return null;
		if (l.winner < 0) return 'The last hand was blocked and tied.';
		return `${l.winner === me ? 'You' : name(l.winner)} won the last hand${l.blocked ? ' (blocked)' : ''} for ${l.points} points.`;
	});
</script>

{#snippet seat(s: number)}
	<Seat
		name={name(s)}
		avatarName={fullName(s)}
		colour={seatColour(seats, s)}
		count={view.scores[s]}
		countLabel="points"
		turn={table.phase === 'playing' && table.toMove.includes(s)}
		away={away(s)}
		left={!!seats.find((x) => x.seat === s)?.out}
	/>
{/snippet}

<!-- Tiles face down: golden backs standing in a row, or lying in a column at the sides. -->
{#snippet backs(count: number, label: string, sideways = false)}
	<div class={['flex gap-[3px]', sideways && 'flex-col']} role="img" aria-label={label}>
		{#each { length: Math.min(count, 7) }, i (i)}
			<span
				class={[
					'box-border block flex-none rounded-[3px] bg-linear-to-b from-[#ecbb5c] to-[#cf9136] shadow-[inset_0_1px_0_rgba(255,255,255,0.4),inset_0_0_0_1px_rgba(120,75,15,0.35),0_2px_0_#f0e9d6,0_3px_3px_-1px_rgba(0,0,0,0.4)]',
					sideways ? 'h-[18px] w-[30px]' : 'h-[30px] w-[18px]'
				]}
			></span>
		{/each}
	</div>
{/snippet}

{#snippet end(e: { x: number; y: number; value: number }, side: 'L' | 'R')}
	{@const live = choosable(side)}
	{@const where = side === 'L' ? 'start' : 'end'}
	{#if live}
		<button
			type="button"
			class="absolute flex cursor-pointer items-center justify-center rounded-full border-0 bg-[#ffe7a8] text-[13px] font-extrabold text-ink shadow-[0_0_0_4px_rgba(255,231,168,0.55),0_0_16px_rgba(255,220,120,0.8)] focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-white"
			style:left="{e.x}px"
			style:top="{e.y}px"
			style:width="{square}px"
			style:height="{square}px"
			aria-label="Play the {choosing && tileName(choosing)} at the {where} of the line, on the {e.value}"
			onclick={() => choosing && onmove(`${choosing}:${side}`)}>{e.value}</button
		>
	{:else}
		<span
			class="absolute flex items-center justify-center rounded-full bg-[#ffe7a8] text-[13px] font-extrabold text-ink shadow-[0_0_0_4px_rgba(255,231,168,0.3),0_0_14px_rgba(255,220,120,0.6)]"
			style:left="{e.x}px"
			style:top="{e.y}px"
			style:width="{square}px"
			style:height="{square}px"
			role="img"
			aria-label="Open end at the {where} of the line: {e.value}">{e.value}</span
		>
	{/if}
{/snippet}

{#snippet felt()}
	<div
		class="grid min-h-[560px] grid-cols-[84px_minmax(0,1fr)_84px] grid-rows-[auto_1fr_auto] gap-2 px-2 pt-[18px] pb-3.5 sm:grid-cols-[118px_minmax(0,1fr)_118px] sm:px-4"
	>
		<div class="col-start-2 flex flex-wrap items-start justify-center gap-x-6 gap-y-3">
			{#each topSeats as s (s)}
				<div class="flex flex-col items-center gap-2" data-origin="seat-{s}">
					{@render seat(s)}
					{@render backs(view.counts[s], `${name(s)} has ${tiles(view.counts[s])}`)}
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
					{@render backs(view.counts[s], `${name(s)} has ${tiles(view.counts[s])}`, true)}
				</div>
			{/if}
		{/each}
		<div
			class="col-start-2 row-start-2 flex min-w-0 flex-col items-center justify-center gap-3"
			bind:clientWidth={width}
		>
			{#if line.length && width}
				<div
					class="relative w-full"
					style:height="{snake.height}px"
					role="group"
					aria-label="The line"
				>
					<!-- A tile comes from the hand that played it; when the line turns
					     to fit, the tiles already down slide along. -->
					{#each snake.tiles as t (lineKeys[t.index])}
						<span
							class="absolute"
							style:left="{t.x}px"
							style:top="{t.y}px"
							role="img"
							aria-label={tileName(line[t.index])}
							in:arrive={{ key: tileKey(line[t.index]), from: `seat-${table.lastMove?.seat ?? -1}` }}
							{@attach watch(
								(): Point => [t.x, t.y],
								(el, a, b) => travel(el, [a, b], { perStep: 200 })
							)}
						>
							<Domino a={t.a} b={t.b} upright={t.upright} />
						</span>
					{/each}
					{#if ends}
						{@render end(ends[0], 'L')}
						{@render end(ends[1], 'R')}
					{/if}
				</div>
			{:else if !line.length}
				<span class="text-[13px] text-leather-text">The line starts with the first tile played.</span>
			{/if}
			{#if middleText}
				<span
					class="rounded-full bg-black/25 px-3 py-1 text-center text-[12.5px] font-semibold text-[#f3e9d4]"
					role="status">{middleText}</span
				>
			{/if}
		</div>
		<div class="col-span-3 row-start-3 flex flex-col items-center gap-2.5" data-origin="seat-{me}">
			<div
				class="flex flex-wrap items-end justify-center gap-2 pt-3.5"
				role="group"
				aria-label="Your tiles"
				bind:this={handGroup}
			>
				{#each hand as t (t)}
					{@const ok = optionsFor(t).length > 0}
					{@const [a, b] = pips(t)}
					<button
						type="button"
						class={[
							'rounded-[6px] border-0 bg-transparent p-0 transition-[transform,filter] duration-[180ms] ease-settle',
							ok
								? '-translate-y-3 cursor-pointer hover:-translate-y-4 [&>span]:shadow-[inset_0_-1px_0_#ddd5c0,0_2px_0_#e9e1cb,0_4px_0_#d29a3c,0_5px_0_#a8731f,0_6px_7px_-3px_rgba(0,0,0,0.5),0_0_0_3px_rgba(255,235,160,0.8)]'
								: 'cursor-default',
							!ok && canMove && 'brightness-[0.82] saturate-[0.8]',
							choosing === t && '-translate-y-5 [&>span]:outline-3 [&>span]:outline-[#f3d27a]',
							'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white'
						]}
						aria-label={tileName(t)}
						aria-disabled={!ok}
						aria-pressed={choosing === t}
						data-fly={tileKey(t)}
						in:arrive={arrivals.params(tileKey(t), 'boneyard')}
						onclick={() => press(t)}
				>
						<Domino {a} {b} upright size="hand" />
					</button>
				{/each}
			</div>
			<div class="flex flex-wrap items-center justify-center gap-2.5">
				{@render seat(me)}
				{#if view.variant === 'draw'}
					<span class="inline-flex items-center gap-2" data-origin="boneyard">
						{@render backs(view.boneyard, `Boneyard: ${tiles(view.boneyard)}`)}
						<span class="text-[11.5px] whitespace-nowrap text-leather-text">Boneyard · {view.boneyard}</span>
					</span>
				{/if}
			</div>
		</div>
	</div>
{/snippet}

{#snippet side()}
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Scores</h2>
			<span class={sideNote}>Game to {view.target}</span>
		</div>
		<table class="w-full border-collapse text-[13px]">
			<thead>
				<tr class="text-[11px] text-muted">
					<th scope="col" class="pb-1 text-left font-semibold">Player</th>
					<th scope="col" class="pb-1 text-right font-semibold">Tiles</th>
					<th scope="col" class="pb-1 text-right font-semibold">Score</th>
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
						<td class="py-[5px] text-right tabular-nums">{view.scores[s]}</td>
					</tr>
				{/each}
			</tbody>
		</table>
		{#if lastText}<p class="m-0 text-xs text-muted">{lastText}</p>{/if}
	</div>
	{#if canDraw || canPass || (view.variant === 'draw' && table.phase === 'playing')}
		<div class={sideSection}>
			{#if canPass}
				<Button onclick={() => onmove('pass')}>Pass</Button>
			{:else}
				<Button disabled={!canDraw} onclick={() => onmove('draw')}>Draw from the boneyard</Button>
			{/if}
		</div>
	{/if}
{/snippet}

<GameLayout {frame} label="Dominoes table" {hint} {rules} table={felt} {side} />

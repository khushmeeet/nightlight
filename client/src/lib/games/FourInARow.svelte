<!--
	Four in a Row: press a column to drop a disc in it. A board game, so
	the frame sits on the page with the players above and below it.
-->
<script lang="ts">
	import { play, watch } from './motion.svelte.ts';
	import { onPosition, sound } from './sound.svelte.ts';
	import GameLayout from './table/GameLayout.svelte';
	import PlayerBar from './table/PlayerBar.svelte';
	import { seatColour, who, type BoardProps } from './types.ts';

	interface View {
		cells: number[][]; // [row][col], row 0 at the bottom; 0 empty, else seat + 1
		turn: number;
		last?: [number, number];
		over: boolean;
		winner: number;
		line?: [number, number][];
	}

	let { table, seats, me, canMove, onmove, frame }: BoardProps<View> = $props();

	const view = $derived(table.view);
	const rows = $derived(view.cells.length);
	const cols = $derived(view.cells[0]?.length ?? 7);
	const inLine = (r: number, c: number) => !!view.line?.some(([lr, lc]) => lr === r && lc === c);
	const isLast = (r: number, c: number) => view.last?.[0] === r && view.last?.[1] === c;

	/** The disc just played falls from the top of its column, faster the further it falls. */
	function drop(el: Element, r: number) {
		const rowsAbove = rows - 1 - r;
		if (rowsAbove <= 0) return;
		const gap = parseFloat(getComputedStyle(el.parentElement!).rowGap) || 0;
		const step = (el as HTMLElement).offsetHeight + gap;
		play(el, [{ transform: `translateY(${-rowsAbove * step}px)` }, { transform: 'none' }], {
			duration: fallTime(rowsAbove),
			easing: 'cubic-bezier(0.55, 0, 1, 0.45)'
		});
	}
	/** How long a disc takes to fall past the rows above where it lands. */
	const fallTime = (rowsAbove: number) => (rowsAbove > 0 ? Math.round(90 * Math.sqrt(rowsAbove + 1)) : 0);

	// The disc is heard as it lands at the bottom of its fall.
	onPosition(
		() => table,
		(t) => {
			const last = t.view.last;
			if (last) sound.play('chip', { delay: fallTime(t.view.cells.length - 1 - last[0]) });
		}
	);

	const disc = [
		'bg-radial-[at_35%_30%] from-[#5d8ff2] to-blue shadow-[inset_0_-2px_0_rgba(0,0,0,0.25)]',
		'bg-radial-[at_35%_30%] from-[#4a4136] to-[#1a1611] shadow-[inset_0_-2px_0_rgba(0,0,0,0.4)]'
	];
	const discName = ['blue', 'black'];

	const topSeat = $derived(me === 0 ? 1 : 0);
	const bottomSeat = $derived(1 - topSeat);
	const meta = (seat: number) => {
		const s = seats.find((x) => x.seat === seat);
		const tag = s?.kind === 'bot' ? 'Bot' : s?.handle ? `@${s.handle}` : 'Guest';
		return `${tag} · ${discName[seat]}`;
	};
	const fullName = (seat: number) => {
		const s = seats.find((x) => x.seat === seat);
		return s?.name || (s?.kind === 'bot' ? 'Bot' : 'Guest');
	};
	const hint = $derived(
		table.phase === 'playing' && canMove
			? 'Press a column to drop a disc. Four in a line, any way, wins.'
			: undefined
	);
	const rules = $derived<[string, string][]>([
		['Board', `${cols} columns × ${rows} rows`],
		['To win', 'Four in a line, any way']
	]);
</script>

{#snippet player(seat: number)}
	<PlayerBar
		name={fullName(seat)}
		colour={seatColour(seats, seat)}
		you={seat === me}
		meta={meta(seat)}
		clock={frame.clocks[seat] ?? null}
		running={table.phase === 'playing' && table.toMove.includes(seat)}
		surface="page"
	/>
{/snippet}

{#snippet boardView()}
	<div class="flex flex-col items-stretch gap-3.5">
		{@render player(topSeat)}
		<div
			data-board
			class="grid gap-1 rounded-2xl border border-green-deep bg-linear-to-b from-[#2f8a5a] to-green-dark p-2 shadow-[0_0_0_1px_rgba(20,60,35,0.35),0_24px_36px_-16px_rgba(20,60,35,0.5),0_2px_4px_rgba(20,60,35,0.2)] sm:gap-1.5 sm:p-3"
			style:grid-template-columns="repeat({cols}, minmax(0, 1fr))"
		>
			{#each { length: cols }, c (c)}
				{@const legal = canMove && table.legal.includes(String(c))}
				<button
					type="button"
					class={[
						'flex flex-col-reverse gap-1 rounded-xl border-0 bg-transparent p-0 sm:gap-1.5',
						legal ? 'cursor-pointer hover:bg-white/12 focus-visible:bg-white/12' : 'cursor-default',
						'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white'
					]}
					disabled={!legal}
					aria-label="Drop in column {c + 1}"
					onclick={() => onmove(String(c))}
				>
					{#each { length: rows }, r (r)}
						{@const v = view.cells[r][c]}
						<span
							{@attach watch(() => (isLast(r, c) ? table.v : 0), (el, _, v) => v && drop(el, r))}
							class={[
								'relative block aspect-square w-full rounded-full',
								v ? disc[v - 1] : 'bg-[#1b5235] inset-shadow-[0_2px_3px_rgba(0,0,0,0.45)]',
								inLine(r, c) && 'ring-3 ring-[#f6d77a]'
							]}
						>
							{#if isLast(r, c) && !inLine(r, c)}
								<span class="absolute inset-0 m-auto size-2 rounded-full bg-white/70"></span>
							{/if}
						</span>
					{/each}
				</button>
			{/each}
		</div>
		{@render player(bottomSeat)}
	</div>
{/snippet}

{#snippet side()}
	<div class="flex flex-col gap-2 border-t border-line-soft px-3.5 py-3">
		<h2 class="eyebrow m-0">Discs</h2>
		{#each [bottomSeat, topSeat] as s (s)}
			<div class="flex items-center justify-between text-[13px]">
				<span class="text-muted">{who(seats, s, me)}</span>
				<span class="inline-flex items-center gap-1.5">
					<span class={['size-3.5 rounded-full', disc[s]]}></span>{discName[s]}
				</span>
			</div>
		{/each}
	</div>
{/snippet}

<GameLayout {frame} label="Four in a Row board" surface="page" {hint} {rules} table={boardView} {side} />

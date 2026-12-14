<!-- Four in a Row: press a column to drop a disc in it. -->
<script lang="ts">
	import { who, type BoardProps } from './types.ts';

	interface View {
		cells: number[][]; // [row][col], row 0 at the bottom; 0 empty, else seat + 1
		turn: number;
		last?: [number, number];
		over: boolean;
		winner: number;
		line?: [number, number][];
	}

	let { table, seats, me, canMove, onmove }: BoardProps<View> = $props();

	const view = $derived(table.view);
	const rows = $derived(view.cells.length);
	const cols = $derived(view.cells[0]?.length ?? 7);
	const inLine = (r: number, c: number) => !!view.line?.some(([lr, lc]) => lr === r && lc === c);
	const isLast = (r: number, c: number) => view.last?.[0] === r && view.last?.[1] === c;

	const disc = [
		'bg-radial-[at_35%_30%] from-[#5d8ff2] to-blue shadow-[inset_0_-2px_0_rgba(0,0,0,0.25)]',
		'bg-radial-[at_35%_30%] from-[#4a4136] to-[#1a1611] shadow-[inset_0_-2px_0_rgba(0,0,0,0.4)]'
	];
</script>

<div class="flex flex-col items-center gap-3">
	<div
		class="grid gap-1 rounded-2xl border border-green-deep bg-linear-to-b from-[#2f8a5a] to-green-dark p-2 shadow-leather sm:gap-1.5 sm:p-2.5"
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
						class={[
							'relative block size-9 rounded-full sm:size-11',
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
	<div class="flex flex-wrap justify-center gap-x-4 gap-y-1 text-[12.5px] text-muted">
		{#each [0, 1] as s (s)}
			<span class="inline-flex items-center gap-1.5">
				<span class={['size-3 rounded-full', disc[s]]}></span>{who(seats, s, me)}
			</span>
		{/each}
	</div>
</div>

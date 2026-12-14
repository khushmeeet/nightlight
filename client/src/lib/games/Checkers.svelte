<!--
	Checkers: press one of your pieces, then where it should go. Squares
	are numbered 1 to 32 as the server writes moves ("11-15", "15x24x31").
	Each player sees their own pieces at the bottom.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import { who, type BoardProps } from './types.ts';

	interface View {
		board: string; // one letter per dark square: . b B w W
		turn: number;
		over: boolean;
		winner: number;
	}

	let { table, seats, me, canMove, onmove }: BoardProps<View> = $props();

	let selected = $state<number | null>(null);

	// Square n (1–32) sits at row (n-1)/4; on even rows the dark squares
	// are the odd columns. Seat 0 (dark) starts on rows 0–2, so it is
	// turned round to sit at the bottom.
	function coords(n: number): [number, number] {
		const i = n - 1;
		const row = Math.floor(i / 4);
		const col = 2 * (i % 4) + (row % 2 === 0 ? 1 : 0);
		return [row, col];
	}
	const flip = $derived(me !== 1);
	function squareAt(vr: number, vc: number): number | null {
		const row = flip ? 7 - vr : vr;
		const col = flip ? 7 - vc : vc;
		if ((row + col) % 2 === 0) return null;
		return row * 4 + Math.floor(col / 2) + 1;
	}

	const path = (m: string) => m.split(/[-x]/).map(Number);
	const moves = $derived(canMove ? table.legal : []);
	const sources = $derived(new Set(moves.map((m) => path(m)[0])));
	/** Where the selected piece may end up, and the moves that get it there. */
	const targets = $derived.by(() => {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- rebuilt whole by $derived, never changed after
		const out = new Map<number, string[]>();
		if (selected == null) return out;
		for (const m of moves) {
			const p = path(m);
			if (p[0] !== selected) continue;
			const end = p[p.length - 1];
			out.set(end, [...(out.get(end) ?? []), m]);
		}
		return out;
	});
	const lastSquares = $derived(new Set(table.lastMove ? path(table.lastMove.move) : []));

	/** The squares of the pieces a jump takes, in order. */
	function jumped(m: string): number[] {
		if (!m.includes('x')) return [];
		const p = path(m);
		return p.slice(1).map((to, i) => {
			const [r1, c1] = coords(p[i]);
			const [r2, c2] = coords(to);
			return ((r1 + r2) / 2) * 4 + Math.floor((c1 + c2) / 4) + 1;
		});
	}

	// Two jumps can end on the same square yet take different pieces: then
	// the player says which pieces to take.
	let routes = $state<string[] | null>(null);
	let preview = $state<string | null>(null);
	const previewTaken = $derived(new Set(preview ? jumped(preview) : []));
	const takes = (m: string) =>
		jumped(m)
			.sort((a, b) => a - b)
			.join(', ');

	// A new position clears the selection.
	$effect(() => {
		void table.v;
		selected = null;
		routes = null;
		preview = null;
	});

	function play(m: string) {
		selected = null;
		routes = null;
		preview = null;
		onmove(m);
	}

	function press(n: number | null) {
		if (n == null) return;
		const ms = targets.get(n);
		routes = null;
		preview = null;
		if (ms) {
			// Routes that take the same pieces end the same way.
			const distinct = [...new Map(ms.map((m) => [takes(m), m])).values()];
			if (distinct.length === 1) play(distinct[0]);
			else routes = distinct;
		} else if (sources.has(n)) {
			selected = selected === n ? null : n;
		} else {
			selected = null;
		}
	}

	const piece = (ch: string) =>
		ch === 'b' || ch === 'B'
			? 'bg-radial-[at_35%_30%] from-[#4a4136] to-[#1a1611] border-[#0f0c09]'
			: 'bg-radial-[at_35%_30%] from-white to-[#ead9b9] border-[#b9a27a]';
	const describe = (ch: string) =>
		({ b: 'dark piece', B: 'dark king', w: 'light piece', W: 'light king' })[ch] ?? 'empty';
	const label = (n: number) => {
		const [r, c] = coords(n);
		return `Square ${n}, ${describe(table.view.board[n - 1])}, row ${r + 1} column ${c + 1}`;
	};
</script>

<div class="flex flex-col items-center gap-3">
	<div
		class="grid grid-cols-8 overflow-hidden rounded-[10px] border-[6px] border-[#5a3a24] shadow-leather"
	>
		{#each { length: 8 }, vr (vr)}
			{#each { length: 8 }, vc (vc)}
				{@const n = squareAt(vr, vc)}
				{#if n == null}
					<span class="size-9 bg-[#f3e3c4] sm:size-12"></span>
				{:else}
					{@const ch = table.view.board[n - 1]}
					{@const target = targets.has(n)}
					<button
						type="button"
						class={[
							'relative flex size-9 items-center justify-center border-0 p-0 sm:size-12',
							lastSquares.has(n) ? 'bg-[#8d6a2e]' : 'bg-[#7a4f35]',
							(sources.has(n) || target) && 'cursor-pointer',
							!sources.has(n) && !target && 'cursor-default',
							'focus-visible:z-1 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-white'
						]}
						aria-label={label(n)}
						aria-pressed={selected === n}
						onclick={() => press(n)}
					>
						{#if ch !== '.'}
							<span
								class={[
									'flex size-[78%] items-center justify-center rounded-full border-2 shadow-[0_2px_3px_rgba(0,0,0,0.45)]',
									piece(ch),
									selected === n && 'ring-3 ring-[#f6d77a]',
									previewTaken.has(n) && 'ring-3 ring-[#e0533d]',
									sources.has(n) && selected !== n && 'ring-2 ring-white/50'
								]}
							>
								{#if ch === 'B' || ch === 'W'}
									<svg
										viewBox="0 0 24 24"
										class={['size-1/2', ch === 'B' ? 'text-[#e9b83a]' : 'text-[#b8452b]']}
										aria-hidden="true"
									>
										<path fill="currentColor" d="M3 8l4.5 4L12 5l4.5 7L21 8l-2 11H5z" />
									</svg>
								{/if}
							</span>
						{/if}
						{#if target}
							<span class="absolute size-3.5 rounded-full bg-[#f6d77a] shadow-[0_0_0_3px_rgba(246,215,122,0.35)]"
							></span>
						{/if}
					</button>
				{/if}
			{/each}
		{/each}
	</div>
	{#if routes}
		<div
			role="group"
			aria-label="Choose which pieces to take"
			class="flex animate-drop flex-wrap items-center justify-center gap-2"
		>
			<span class="text-[13px] text-ink-soft">Take the pieces on:</span>
			{#each routes as m (m)}
				<Button
					size="sm"
					onpointerenter={() => (preview = m)}
					onpointerleave={() => (preview = null)}
					onfocus={() => (preview = m)}
					onblur={() => (preview = null)}
					onclick={() => play(m)}>{takes(m)}</Button
				>
			{/each}
			<Button size="sm" onclick={() => (routes = null)}>Cancel</Button>
		</div>
	{/if}
	<div class="flex flex-wrap justify-center gap-x-4 gap-y-1 text-[12.5px] text-muted">
		{#each [0, 1] as s (s)}
			<span class="inline-flex items-center gap-1.5">
				<span class={['size-3 rounded-full border', piece(s === 0 ? 'b' : 'w')]}></span>{who(
					seats,
					s,
					me
				)}
			</span>
		{/each}
	</div>
</div>

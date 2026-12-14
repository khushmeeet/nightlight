<!--
	Chess: press a piece, then a square. Moves go to the server as UCI
	("e2e4", "e7e8q"); a pawn reaching the last rank asks what it becomes.
	Your side is at the bottom; the moves so far are listed beside.
-->
<script lang="ts">
	import { who, type BoardProps } from './types.ts';

	interface View {
		fen: string;
		white: number;
		check?: string;
		history: string[];
		end?: string;
	}

	let { table, seats, me, canMove, onmove }: BoardProps<View> = $props();

	let selected = $state<string | null>(null);
	let promoting = $state<string[] | null>(null);

	const files = 'abcdefgh';
	/** The board from the FEN: board["e4"] is a piece letter, as in FEN. */
	const board = $derived.by(() => {
		const out: Record<string, string> = {};
		const ranks = table.view.fen.split(' ')[0].split('/');
		ranks.forEach((row, i) => {
			let f = 0;
			for (const ch of row) {
				if (/\d/.test(ch)) f += Number(ch);
				else out[files[f++] + (8 - i)] = ch;
			}
		});
		return out;
	});
	/** Your side at the bottom. */
	const whiteBottom = $derived(me === table.view.white);
	const topSeat = $derived(whiteBottom ? 1 - table.view.white : table.view.white);
	const bottomSeat = $derived(1 - topSeat);
	const squareAt = (vr: number, vc: number) =>
		whiteBottom ? files[vc] + (8 - vr) : files[7 - vc] + (vr + 1);

	const moves = $derived(canMove ? table.legal : []);
	const sources = $derived(new Set(moves.map((m) => m.slice(0, 2))));
	const targets = $derived.by(() => {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- rebuilt whole by $derived, never changed after
		const out = new Map<string, string[]>();
		if (!selected) return out;
		for (const m of moves) {
			if (m.slice(0, 2) !== selected) continue;
			const to = m.slice(2, 4);
			out.set(to, [...(out.get(to) ?? []), m]);
		}
		return out;
	});
	const last = $derived(
		table.lastMove ? [table.lastMove.move.slice(0, 2), table.lastMove.move.slice(2, 4)] : []
	);

	$effect(() => {
		void table.v;
		selected = null;
		promoting = null;
	});

	function press(sq: string) {
		const ms = targets.get(sq);
		if (ms) {
			if (ms.length > 1) promoting = ms;
			else {
				selected = null;
				onmove(ms[0]);
			}
		} else {
			selected = sources.has(sq) && selected !== sq ? sq : null;
			promoting = null;
		}
	}

	function promote(m: string) {
		promoting = null;
		selected = null;
		onmove(m);
	}

	// Filled glyphs for both sides, coloured by CSS, so the shapes match;
	// U+FE0E keeps the pawn from turning into an emoji.
	const glyphs: Record<string, string> = { k: '♚', q: '♛', r: '♜', b: '♝', n: '♞', p: '♟' };
	const names: Record<string, string> = {
		k: 'king',
		q: 'queen',
		r: 'rook',
		b: 'bishop',
		n: 'knight',
		p: 'pawn'
	};
	const isWhite = (p: string) => p === p.toUpperCase();
	const describe = (sq: string) => {
		const p = board[sq];
		return p ? `${sq}, ${isWhite(p) ? 'white' : 'black'} ${names[p.toLowerCase()]}` : sq;
	};

	/** The moves as numbered pairs: 1. e4 e5 */
	const pairs = $derived.by(() => {
		const h = table.view.history;
		const out: [number, string, string?][] = [];
		for (let i = 0; i < h.length; i += 2) out.push([i / 2 + 1, h[i], h[i + 1]]);
		return out;
	});
	let list = $state<HTMLOListElement>();
	$effect(() => {
		void pairs.length;
		list?.scrollTo({ top: list.scrollHeight });
	});
</script>

<div class="flex flex-wrap items-start justify-center gap-4">
	<div class="flex flex-col items-center gap-2">
		<span class="text-[12.5px] text-muted"
			>{who(seats, topSeat, me)} · {topSeat === table.view.white ? 'White' : 'Black'}</span
		>
		<div class="relative">
			<div
				class="grid grid-cols-8 overflow-hidden rounded-[10px] border-[6px] border-[#3a332b] shadow-leather"
			>
				{#each { length: 8 }, vr (vr)}
					{#each { length: 8 }, vc (vc)}
						{@const sq = squareAt(vr, vc)}
						{@const p = board[sq]}
						{@const dark = (vr + vc) % 2 === 1}
						{@const target = targets.has(sq)}
						<button
							type="button"
							class={[
								'relative flex size-9 items-center justify-center border-0 p-0 sm:size-12',
								dark ? 'bg-[#b58863]' : 'bg-[#f0d9b5]',
								last.includes(sq) && (dark ? 'bg-[#aaa23a]!' : 'bg-[#cdd26a]!'),
								selected === sq && 'bg-[#7fb3e8]!',
								(sources.has(sq) || target) ? 'cursor-pointer' : 'cursor-default',
								'focus-visible:z-1 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-blue'
							]}
							aria-label={describe(sq)}
							aria-pressed={selected === sq}
							onclick={() => press(sq)}
						>
							{#if table.view.check === sq}
								<span
									class="absolute inset-0 bg-radial from-[#e5603f] from-10% to-transparent to-70%"
								></span>
							{/if}
							{#if p}
								<span
									aria-hidden="true"
									class={[
										'relative text-[28px] leading-none sm:text-[38px]',
										isWhite(p)
											? 'text-white [text-shadow:0_0_1px_#26221d,0_0_1px_#26221d,0_1px_1px_#26221d,0_-1px_1px_#26221d,1px_0_1px_#26221d,-1px_0_1px_#26221d]'
											: 'text-[#26221d] [text-shadow:0_1px_0_rgba(255,255,255,0.25)]'
									]}>{glyphs[p.toLowerCase()]}&#xFE0E;</span
								>
							{/if}
							{#if target}
								<span
									class={[
										'absolute rounded-full',
										p ? 'inset-0.5 border-[3px] border-black/25' : 'size-3 bg-black/25'
									]}
								></span>
							{/if}
							{#if vc === 0}
								<span
									class={[
										'absolute top-0.5 left-0.5 text-[9px] font-bold leading-none',
										dark ? 'text-[#f0d9b5]' : 'text-[#b58863]'
									]}>{sq[1]}</span
								>
							{/if}
							{#if vr === 7}
								<span
									class={[
										'absolute right-0.5 bottom-0.5 text-[9px] font-bold leading-none',
										dark ? 'text-[#f0d9b5]' : 'text-[#b58863]'
									]}>{sq[0]}</span
								>
							{/if}
						</button>
					{/each}
				{/each}
			</div>
			{#if promoting}
				<div
					class="absolute inset-0 flex items-center justify-center rounded-[10px] bg-[rgba(41,33,23,0.45)]"
				>
					<div
						role="group"
						aria-label="Promote to"
						class="flex animate-drop gap-1 rounded-xl border border-line bg-white p-2 shadow-lift"
					>
						{#each ['q', 'r', 'b', 'n'] as piece (piece)}
							{@const m = promoting.find((x) => x.endsWith(piece))}
							{#if m}
								<button
									type="button"
									class="flex size-12 cursor-pointer items-center justify-center rounded-lg border border-line bg-cream text-[34px] leading-none hover:bg-sand"
									aria-label="Promote to {names[piece]}"
									onclick={() => promote(m)}
									>{glyphs[piece]}&#xFE0E;</button
								>
							{/if}
						{/each}
					</div>
				</div>
			{/if}
		</div>
		<span class="text-[12.5px] text-muted"
			>{who(seats, bottomSeat, me)} · {bottomSeat === table.view.white ? 'White' : 'Black'}</span
		>
	</div>
	<section
		aria-label="Moves"
		class="flex max-h-[420px] w-[180px] flex-col rounded-xl border border-line bg-white shadow-panel"
	>
		<h3 class="eyebrow m-0 border-b border-line-soft px-3 py-2">Moves</h3>
		{#if pairs.length === 0}
			<p class="m-0 px-3 py-2 text-[12.5px] text-muted">White moves first.</p>
		{:else}
			<ol bind:this={list} class="m-0 list-none overflow-auto p-0 py-1 font-mono text-[12.5px]">
				{#each pairs as [n, w, b] (n)}
					<li class="grid grid-cols-[28px_1fr_1fr] px-3 py-0.5 even:bg-cream-soft">
						<span class="text-faint">{n}.</span><span>{w}</span><span>{b ?? ''}</span>
					</li>
				{/each}
			</ol>
		{/if}
	</section>
</div>

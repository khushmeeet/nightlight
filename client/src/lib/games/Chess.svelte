<!--
	Chess: press a piece, then a square. Moves go to the server as UCI
	("e2e4", "e7e8q"); a pawn reaching the last rank asks what it becomes.
	Your side is at the bottom, on the green table, with each player's
	clock beside them; the moves so far are listed in the side panel.
-->
<script lang="ts">
	import { sideNote, sideSection } from '../ui.ts';
	import { travel, watch } from './motion.svelte.ts';
	import { onPosition, sound } from './sound.svelte.ts';
	import GameLayout from './table/GameLayout.svelte';
	import PlayerBar from './table/PlayerBar.svelte';
	import { seatColour, who, type BoardProps } from './types.ts';

	interface View {
		fen: string;
		white: number;
		check?: string;
		history: string[];
		end?: string;
	}

	let { table, seats, me, canMove, onmove, frame }: BoardProps<View> = $props();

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
	/** Your side at the bottom; someone watching sees White at the bottom. */
	const whiteBottom = $derived(me === table.view.white || (me !== 0 && me !== 1));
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

	/** Where a square is drawn: its row and column on screen. */
	function viewOf(sq: string): [number, number] {
		const f = files.indexOf(sq[0]);
		const r = Number(sq[1]);
		return whiteBottom ? [8 - r, f] : [r - 1, 7 - f];
	}
	/**
	 * The piece that just moved slides in from the square it left; when a
	 * king castles, its rook slides too. Your own moves are quicker: you
	 * know what you did.
	 */
	function slide(el: Element, sq: string) {
		const lm = table.lastMove;
		if (!lm) return;
		const from = lm.move.slice(0, 2);
		const to = lm.move.slice(2, 4);
		let src = to === sq ? from : null;
		if (!src && board[to]?.toLowerCase() === 'k' && Math.abs(files.indexOf(to[0]) - files.indexOf(from[0])) === 2) {
			const short = to[0] === 'g';
			if (sq === (short ? 'f' : 'd') + to[1]) src = (short ? 'h' : 'a') + to[1];
		}
		if (!src) return;
		const w = (el.parentElement as HTMLElement).offsetWidth;
		const [r0, c0] = viewOf(src);
		const [r1, c1] = viewOf(sq);
		travel(el, [[c0 * w, r0 * w], [c1 * w, r1 * w]], { perStep: lm.seat === me ? 140 : 220 });
	}

	// A piece is heard as it lands; a capture knocks harder.
	onPosition(
		() => table,
		(t) => {
			const lm = t.lastMove;
			const san = t.view.history.at(-1);
			if (!lm || !san) return;
			sound.play(san.includes('x') ? 'wood-hit' : 'wood', { delay: lm.seat === me ? 140 : 220 });
		}
	);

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
	const sideOf = (seat: number) => (seat === table.view.white ? 'White' : 'Black');

	/** The moves as numbered pairs: 1. e4 e5 */
	const pairs = $derived.by(() => {
		const h = table.view.history;
		const out: [number, string, string?][] = [];
		for (let i = 0; i < h.length; i += 2) out.push([i / 2 + 1, h[i], h[i + 1]]);
		return out;
	});
	const plies = $derived(table.view.history.length);
	let list = $state<HTMLDivElement>();
	$effect(() => {
		void plies;
		list?.scrollTo({ top: list.scrollHeight });
	});

	/** "Theo castled kingside", "You played Nf3". */
	function lastMoveText(): string {
		const lm = table.lastMove;
		const san = table.view.history[plies - 1];
		if (!lm || !san) return '';
		const name = who(seats, lm.seat, me);
		if (san.startsWith('O-O-O')) return `${name} castled queenside.`;
		if (san.startsWith('O-O')) return `${name} castled kingside.`;
		return `${name} played ${san}.`;
	}
	const hint = $derived.by(() => {
		if (table.phase !== 'playing') return undefined;
		const parts = [lastMoveText()];
		if (canMove && table.view.check) parts.push('You are in check.');
		if (selected && board[selected]) {
			const p = names[board[selected].toLowerCase()];
			parts.push(`${p[0].toUpperCase()}${p.slice(1)} ${selected} is selected.`);
		} else if (canMove && plies === 0) {
			parts.push('Press a piece, then the square to move it to.');
		}
		return parts.filter(Boolean).join(' ') || undefined;
	});

	const running = (seat: number) => table.phase === 'playing' && table.toMove.includes(seat);
	const meta = (seat: number) => {
		const s = seats.find((x) => x.seat === seat);
		const tag = s?.kind === 'bot' ? 'Bot' : s?.handle ? `@${s.handle}` : 'Guest';
		return `${tag} · ${sideOf(seat)}`;
	};
	const fullName = (seat: number) => {
		const s = seats.find((x) => x.seat === seat);
		return s?.name || (s?.kind === 'bot' ? 'Bot' : 'Guest');
	};
</script>

<!-- The pieces, drawn once: white or black comes from the class on each use. -->
<svg width="0" height="0" aria-hidden="true" class="absolute">
	<defs>
		<symbol id="pc-p" viewBox="0 0 45 45">
			<path d="M15.5 34.5 18.5 27h8l3 7.5z" />
			<rect x="17" y="24.5" width="11" height="3" rx="1.5" />
			<circle cx="22.5" cy="18.5" r="5.5" />
			<rect x="11" y="34.5" width="23" height="5" rx="2" />
		</symbol>
		<symbol id="pc-r" viewBox="0 0 45 45">
			<path d="M16 34.5 17.5 19.5h10l1.5 15z" />
			<path d="M14.5 19.5V11h4v3h2v-3h4v3h2v-3h4v8.5z" />
			<rect x="11" y="34.5" width="23" height="5" rx="2" />
		</symbol>
		<symbol id="pc-b" viewBox="0 0 45 45">
			<path d="M16.5 34.5c1-5 2.5-7.5 3-9.5h6c.5 2 2 4.5 3 9.5z" />
			<rect x="17" y="22" width="11" height="3" rx="1.5" />
			<path d="M22.5 8c-5 4.5-6 9.5-4 14h8c2-4.5 1-9.5-4-14z" />
			<circle cx="22.5" cy="6.4" r="1.8" />
			<path d="M25 12.6 21 17" fill="none" style:stroke="var(--detail)" />
			<rect x="11" y="34.5" width="23" height="5" rx="2" />
		</symbol>
		<symbol id="pc-n" viewBox="0 0 45 45">
			<path
				d="M16 34.5c-.5-5.5 2-8 5-11-2.5.5-5.5 2.3-7.8 1.1-1.8-1-1.4-3.4 0-4.8l6.3-6.8c.3-1.8 1.1-3.6 2.5-4.8l1.2 2.4c5.3.2 9.3 4.6 9.3 11.9 0 5-1.7 8.5-1.7 12z"
			/>
			<circle cx="20.6" cy="15.4" r="1.15" style:fill="var(--detail)" style:stroke="none" />
			<path
				d="M24.6 12.2c3.6 1.6 5.4 5.4 5.2 10.4"
				fill="none"
				stroke-width="1"
				style:stroke="var(--detail)"
			/>
			<rect x="11" y="34.5" width="23" height="5" rx="2" />
		</symbol>
		<symbol id="pc-q" viewBox="0 0 45 45">
			<path d="M15.5 34.5 18 24.5h9l2.5 10z" />
			<path d="M15 22.5 12.5 12l5.5 5.5 2-8 2.5 7 2.5-7 2 8 5.5-5.5L30 22.5z" />
			<circle cx="12.5" cy="11.2" r="1.7" />
			<circle cx="20" cy="8.7" r="1.7" />
			<circle cx="25" cy="8.7" r="1.7" />
			<circle cx="32.5" cy="11.2" r="1.7" />
			<rect x="16" y="22" width="13" height="3" rx="1.5" />
			<rect x="11" y="34.5" width="23" height="5" rx="2" />
		</symbol>
		<symbol id="pc-k" viewBox="0 0 45 45">
			<path d="M15.5 34.5 18 24.5h9l2.5 10z" />
			<path d="M16.2 22.5c-2.7-5.6.4-9.8 6.3-7.2 5.9-2.6 9 1.6 6.3 7.2z" />
			<path d="M21.3 4.5h2.4v3h2.8v2.4h-2.8v4.6h-2.4V9.9h-2.8V7.5h2.8z" />
			<rect x="16" y="22" width="13" height="3" rx="1.5" />
			<rect x="11" y="34.5" width="23" height="5" rx="2" />
		</symbol>
	</defs>
</svg>

{#snippet piece(p: string, extra = '')}
	<svg
		viewBox="0 0 45 45"
		aria-hidden="true"
		class={[
			'relative size-[83%] [filter:drop-shadow(0_1.5px_1px_rgba(0,0,0,0.38))] [stroke-linecap:round] [stroke-linejoin:round] [stroke-width:1.5]',
			isWhite(p)
				? 'fill-[#fbf6ea] stroke-[#3a2e22] [--detail:#3a2e22]'
				: 'fill-[#2d2622] stroke-[#0f0c0a] [--detail:#d9ccb4]',
			extra
		]}
	>
		<use href="#pc-{p.toLowerCase()}" />
	</svg>
{/snippet}

{#snippet player(seat: number)}
	<PlayerBar
		name={fullName(seat)}
		colour={seatColour(seats, seat)}
		you={seat === me}
		meta={meta(seat)}
		clock={frame.clocks[seat] ?? null}
		running={running(seat)}
		width={480}
	/>
{/snippet}

{#snippet boardView()}
	<div class="flex flex-col items-center gap-3 px-3 py-4 sm:px-5">
		{@render player(topSeat)}
		<div
			class="relative w-full max-w-[480px] rounded-[10px] bg-linear-to-b from-[#6e482a] to-[#4e311b] p-1.5 shadow-[inset_0_1px_0_rgba(255,255,255,0.18),inset_0_-1px_0_rgba(0,0,0,0.3),0_3px_8px_-2px_rgba(0,0,0,0.45)] sm:p-2"
		>
			<div
				class="grid grid-cols-8 overflow-hidden rounded-[3px] shadow-[0_0_0_1px_rgba(0,0,0,0.4)]"
				role="group"
				aria-label="Board, {whiteBottom ? 'White' : 'Black'} at the bottom"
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
								'relative flex aspect-square items-center justify-center border-0 p-0 text-[10px] leading-none font-bold',
								dark ? 'bg-[#b5895b] text-[#33210f]' : 'bg-[#eee0c3] text-[#6e4b2a]',
								sources.has(sq) || target ? 'cursor-pointer' : 'cursor-default',
								'focus-visible:z-1 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ink'
							]}
							aria-label={describe(sq)}
							aria-pressed={selected === sq}
							onclick={() => press(sq)}
						>
							{#if selected === sq}
								<span class="absolute inset-0 bg-[rgba(43,130,84,0.5)]"></span>
							{:else if last.includes(sq)}
								<span class="absolute inset-0 bg-[rgba(236,190,64,0.45)]"></span>
							{/if}
							{#if table.view.check === sq}
								<span
									class="absolute inset-0 bg-radial from-[#e5603f] from-10% to-transparent to-70%"
								></span>
							{/if}
							{#if vc === 0}
								<span class="absolute top-[3px] left-[3px]" aria-hidden="true">{sq[1]}</span>
							{/if}
							{#if vr === 7}
								<span class="absolute right-[3px] bottom-[3px]" aria-hidden="true">{sq[0]}</span>
							{/if}
							<span
								class="absolute inset-0 z-10 flex items-center justify-center"
								{@attach watch(() => (table.lastMove ? table.v : 0), (el) => slide(el, sq))}
							>
								{#if p}{@render piece(p)}{/if}
							</span>
							{#if target}
								<span
									aria-hidden="true"
									class={[
										'absolute rounded-full',
										p
											? 'inset-[3px] border-[5px] border-[rgba(22,84,52,0.5)]'
											: 'size-[28%] bg-[rgba(22,84,52,0.5)]'
									]}
								></span>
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
						{#each ['q', 'r', 'b', 'n'] as kind (kind)}
							{@const m = promoting.find((x) => x.endsWith(kind))}
							{#if m}
								<button
									type="button"
									class="flex size-12 cursor-pointer items-center justify-center rounded-lg border border-line bg-cream hover:bg-sand"
									aria-label="Promote to {names[kind]}"
									onclick={() => promote(m)}
								>
									{@render piece(table.view.white === me ? kind.toUpperCase() : kind)}
								</button>
							{/if}
						{/each}
					</div>
				</div>
			{/if}
		</div>
		{@render player(bottomSeat)}
	</div>
{/snippet}

{#snippet movesSection()}
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Moves</h2>
			{#if plies}
				<span class={sideNote}>
					{plies % 2 === 0 ? `${plies / 2} each` : `${plies} ${plies === 1 ? 'move' : 'moves'}`}
				</span>
			{/if}
		</div>
		{#if pairs.length === 0}
			<p class="m-0 text-[13px] text-muted">White moves first.</p>
		{:else}
			<div
				bind:this={list}
				class="grid max-h-[210px] grid-cols-[26px_1fr_1fr] gap-y-px overflow-auto text-[13px]"
			>
				{#each pairs as [n, w, b] (n)}
					<span class="py-[3px] text-faint tabular-nums">{n}.</span>
					{#each [w, b] as san, i (i)}
						{@const cur = (n - 1) * 2 + i === plies - 1}
						<span
							class={[
								'rounded-md px-2 py-[3px] font-semibold',
								cur ? 'bg-sand text-ink shadow-[inset_0_0_0_1px_#ebdfcb]' : 'text-ink-soft'
							]}
							aria-current={cur ? 'step' : undefined}>{san ?? ''}</span
						>
					{/each}
				{/each}
			</div>
		{/if}
	</div>
{/snippet}

<GameLayout {frame} label="Chess board" {hint} table={boardView} side={movesSection} />

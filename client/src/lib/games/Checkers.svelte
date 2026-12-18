<!--
	Checkers: press one of your pieces, then where it should go. Squares
	are numbered 1 to 32 as the server writes moves ("11-15", "15x24x31").
	The first seat plays black, the second red; each player sees their own
	pieces at the bottom. The board sits on the page, without the felt.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import { sideNote, sideSection } from '../ui.ts';
	import { travel, vanish, watch, type Point } from './motion.svelte.ts';
	import { onPosition, sound } from './sound.svelte.ts';
	import GameLayout from './table/GameLayout.svelte';
	import PlayerBar from './table/PlayerBar.svelte';
	import { seatColour, who, type BoardProps } from './types.ts';

	interface View {
		board: string; // one letter per dark square: . b B w W
		turn: number;
		over: boolean;
		winner: number;
	}

	let { table, seats, me, canMove, onmove, frame }: BoardProps<View> = $props();

	let selected = $state<number | null>(null);

	// Square n (1–32) sits at row (n-1)/4; on even rows the dark squares
	// are the odd columns. Seat 0 (black) starts on rows 0–2, so it is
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
	/** Where square n is drawn, as view row and column. */
	function viewOf(n: number): [number, number] {
		const [r, c] = coords(n);
		return flip ? [7 - r, 7 - c] : [r, c];
	}
	/** Board coordinates as red sees them: a–h left to right, 1–8 from red's side. */
	const fileAt = (vc: number) => 'abcdefgh'[flip ? 7 - vc : vc];
	const rankAt = (vr: number) => String(flip ? vr + 1 : 8 - vr);
	const algebraic = (n: number) => {
		const [vr, vc] = viewOf(n);
		return fileAt(vc) + rankAt(vr);
	};

	const path = (m: string) => m.split(/[-x]/).map(Number);
	const moves = $derived(canMove ? table.legal : []);
	const sources = $derived(new Set(moves.map((m) => path(m)[0])));
	const mustCapture = $derived(moves.length > 0 && moves.every((m) => m.includes('x')));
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

	function press(n: number) {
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

	const describe = (ch: string) =>
		({ b: 'black piece', B: 'black king', w: 'red piece', W: 'red king' })[ch] ?? 'empty';
	const label = (n: number) =>
		`Square ${n}, ${algebraic(n)}, ${describe(table.view.board[n - 1])}${targets.has(n) ? ', move here' : ''}`;

	const colourOf = (seat: number) => (seat === 0 ? 'black' : 'red');
	const topSeat = $derived(me === 0 ? 1 : 0);
	const bottomSeat = $derived(1 - topSeat);
	/** Pieces each side has taken: twelve less what the other side has left. */
	const left = $derived({
		b: [...table.view.board].filter((c) => c === 'b' || c === 'B').length,
		w: [...table.view.board].filter((c) => c === 'w' || c === 'W').length
	});
	const taken = (seat: number) => 12 - (seat === 0 ? left.w : left.b);

	const meta = (seat: number) => {
		const s = seats.find((x) => x.seat === seat);
		const tag = s?.kind === 'bot' ? 'Bot' : s?.handle ? `@${s.handle}` : 'Guest';
		return `${tag} · ${colourOf(seat)}`;
	};
	const fullName = (seat: number) => {
		const s = seats.find((x) => x.seat === seat);
		return s?.name || (s?.kind === 'bot' ? 'Bot' : 'Guest');
	};
	const running = (seat: number) => table.phase === 'playing' && table.toMove.includes(seat);

	const hint = $derived.by(() => {
		if (table.phase !== 'playing' || !canMove) return undefined;
		if (routes) return 'Two jumps end there. Choose which pieces to take.';
		if (mustCapture)
			return selected == null
				? 'Captures are mandatory. Pick a ringed piece, then a highlighted square.'
				: 'Captures are mandatory. Pick a highlighted square.';
		return selected == null
			? 'Pick one of your pieces, then where it should go.'
			: 'Pick a highlighted square, or another piece.';
	});

	const rules: [string, string][] = [
		['Board', '8 × 8 · English draughts'],
		['Captures', 'Mandatory'],
		['Kings', 'Move both ways'],
		['Draw', '40 moves each with no progress']
	];

	const cx = (vc: number) => 20 + vc * 70 + 35;
	const cy = (vr: number) => 20 + vr * 70 + 35;
	const centreOf = (n: number): Point => {
		const [vr, vc] = viewOf(n);
		return [cx(vc), cy(vr)];
	};

	/**
	 * The piece that just moved travels its route from the square it left,
	 * hopping each jump in turn; what it took fades as it passes.
	 */
	function slide(el: Element, n: number) {
		const lm = table.lastMove;
		if (!lm) return;
		const route = path(lm.move);
		if (route[route.length - 1] !== n) return;
		const mine = lm.seat === me;
		const jumps = lm.move.includes('x');
		travel(el, route.map(centreOf), { perStep: stepTime(jumps, mine), lift: jumps ? 14 : 0 });
	}
	/** How long each step or hop of a move takes. */
	const stepTime = (jumps: boolean, mine: boolean) => (jumps ? (mine ? 120 : 150) : mine ? 140 : 220);
	const takenNow = $derived(new Set(table.lastMove ? jumped(table.lastMove.move) : []));

	// A step is heard as the piece lands; a jump knocks as it lands each hop.
	onPosition(
		() => table,
		(t) => {
			const lm = t.lastMove;
			if (!lm) return;
			const hops = jumped(lm.move).length;
			const step = stepTime(hops > 0, lm.seat === me);
			if (!hops) sound.play('wood', { delay: step });
			for (let i = 1; i <= hops; i++) sound.play('wood-hit', { delay: i * step });
		}
	);
</script>

{#snippet player(seat: number)}
	<PlayerBar
		name={fullName(seat)}
		colour={seatColour(seats, seat)}
		you={seat === me}
		meta={meta(seat)}
		clock={frame.clocks[seat] ?? null}
		running={running(seat)}
		surface="page"
	/>
{/snippet}

{#snippet boardView()}
	<div class="flex flex-col items-stretch gap-3.5">
		{@render player(topSeat)}
		<div class="relative aspect-square w-full" data-board>
			<svg
				viewBox="0 0 600 600"
				class="absolute inset-0 block size-full rounded-md shadow-[0_0_0_1px_rgba(60,35,10,0.45),0_24px_36px_-16px_rgba(80,50,20,0.55),0_2px_4px_rgba(80,50,20,0.2)]"
				aria-hidden="true"
			>
				<defs>
					<linearGradient id="ckWood" x1="0" y1="0" x2="1" y2="1">
						<stop offset="0" stop-color="#7a4b25" />
						<stop offset="1" stop-color="#5a3418" />
					</linearGradient>
					<radialGradient id="ckR" cx=".38" cy=".3" r=".8">
						<stop offset="0" stop-color="#e0574c" />
						<stop offset=".6" stop-color="#b3261e" />
						<stop offset="1" stop-color="#7d1711" />
					</radialGradient>
					<radialGradient id="ckB" cx=".38" cy=".3" r=".8">
						<stop offset="0" stop-color="#5a5a5a" />
						<stop offset=".6" stop-color="#262626" />
						<stop offset="1" stop-color="#0d0d0d" />
					</radialGradient>
				</defs>
				<rect width="600" height="600" rx="6" fill="url(#ckWood)" />
				<rect x="20" y="20" width="560" height="560" fill="#ecdcb8" />
				{#each { length: 8 }, vr (vr)}
					{#each { length: 8 }, vc (vc)}
						{@const n = squareAt(vr, vc)}
						{#if n != null}
							<rect x={20 + vc * 70} y={20 + vr * 70} width="70" height="70" fill="#6b4428" />
							{#if lastSquares.has(n)}
								<rect
									x={20 + vc * 70}
									y={20 + vr * 70}
									width="70"
									height="70"
									fill="rgba(236,190,64,.28)"
								/>
							{/if}
						{/if}
					{/each}
					<text
						x="10"
						y={cy(vr) + 3}
						text-anchor="middle"
						class="fill-[#e9d7b4] text-[9px] font-bold">{rankAt(vr)}</text
					>
					<text
						x={cx(vr)}
						y="594"
						text-anchor="middle"
						class="fill-[#e9d7b4] text-[9px] font-bold">{fileAt(vr)}</text
					>
				{/each}
				{#each [...targets.keys()] as n (n)}
					{@const [vr, vc] = viewOf(n)}
					<circle
						cx={cx(vc)}
						cy={cy(vr)}
						r="20"
						fill="rgba(243,210,122,.35)"
						stroke="#f3d27a"
						stroke-width="2"
						stroke-dasharray="5 4"
					/>
				{/each}
				{#each [...table.view.board] as ch, i (i)}
					{#if ch !== '.'}
						{@const n = i + 1}
						{@const [vr, vc] = viewOf(n)}
						{@const x = cx(vc)}
						{@const y = cy(vr)}
						{@const red = ch === 'w' || ch === 'W'}
						<g
							class="[transform-box:fill-box] [transform-origin:center]"
							{@attach watch(() => (table.lastMove ? table.v : 0), (el) => slide(el, n), { initial: true })}
							out:vanish={{ taken: takenNow.has(n), delay: 90 }}
						>
						<circle cx={x} cy={y + 3} r="27" fill="rgba(0,0,0,.35)" />
						<circle
							cx={x}
							cy={y}
							r="27"
							fill={red ? 'url(#ckR)' : 'url(#ckB)'}
							stroke={red ? '#5e0f0a' : '#000'}
							stroke-width="1.2"
						/>
						<circle
							cx={x}
							cy={y}
							r="20"
							fill="none"
							stroke={red ? '#7d1711' : '#4a4a4a'}
							stroke-width="1.6"
						/>
						<circle
							cx={x}
							cy={y}
							r="14"
							fill="none"
							stroke={red ? '#7d1711' : '#4a4a4a'}
							stroke-opacity=".6"
							stroke-width="1"
						/>
						{#if ch === 'B' || ch === 'W'}
							<path
								d="M{x - 14} {y + 6}l4 -11 5 7 5 -11 5 11 5 -7 4 11z"
								fill="#e8c25a"
								stroke="#8a6a1f"
								stroke-width=".8"
								stroke-linejoin="round"
							/>
						{/if}
						{#if selected === n}
							<circle cx={x} cy={y} r="31" fill="none" stroke="#f3d27a" stroke-width="3" />
						{:else if previewTaken.has(n)}
							<circle cx={x} cy={y} r="31" fill="none" stroke="#e0533d" stroke-width="3" />
						{:else if mustCapture && selected == null && sources.has(n)}
							<circle
								cx={x}
								cy={y}
								r="31"
								fill="none"
								stroke="#f3d27a"
								stroke-opacity=".55"
								stroke-width="2"
							/>
						{/if}
						</g>
					{/if}
				{/each}
			</svg>
			<!-- The squares you can press, over the drawing. -->
			<div class="absolute inset-[3.3333%] grid grid-cols-8 grid-rows-8">
				{#each { length: 8 }, vr (vr)}
					{#each { length: 8 }, vc (vc)}
						{@const n = squareAt(vr, vc)}
						{#if n == null}
							<span></span>
						{:else}
							{@const live = sources.has(n) || targets.has(n)}
							<button
								type="button"
								class={[
									'border-0 bg-transparent p-0',
									live ? 'cursor-pointer' : 'cursor-default',
									'focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-[#f3d27a]'
								]}
								aria-label={label(n)}
								aria-pressed={selected === n}
								onclick={() => press(n)}
							></button>
						{/if}
					{/each}
				{/each}
			</div>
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
		{@render player(bottomSeat)}
	</div>
{/snippet}

{#snippet side()}
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Captured</h2>
			<span class={sideNote}>Pieces taken</span>
		</div>
		{#each [bottomSeat, topSeat] as s (s)}
			{@const k = taken(s)}
			<div class="flex justify-between gap-2 text-[13px]">
				<span class="text-muted">{who(seats, s, me)} · {colourOf(s)}</span>
				<span class="flex flex-wrap items-center justify-end gap-[3px]" aria-label="{k} taken">
					{#each { length: k }, i (i)}
						<i
							class="block size-3.5 rounded-full shadow-[inset_0_-1.5px_0_rgba(0,0,0,0.3)]"
							style:background={s === 0 ? '#b3261e' : '#262626'}
						></i>
					{:else}
						<span class="text-faint">None</span>
					{/each}
				</span>
			</div>
		{/each}
	</div>
{/snippet}

<GameLayout
	{frame}
	label="Checkers board"
	surface="page"
	{hint}
	title={mustCapture ? 'You must capture' : undefined}
	{rules}
	table={boardView}
	{side}
/>

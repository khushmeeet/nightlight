<!--
	Ludo: roll, then press a glowing token to move it by the roll. The
	board is turned so your yard is at the bottom left; each player keeps
	the same colour on everyone's screen (the first quarter blue, then red,
	green and yellow, the order play goes round). The board sits on the
	page, without the felt, as the Round 3 design draws it.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import { sideNote, sideSection } from '../ui.ts';
	import GameLayout from './table/GameLayout.svelte';
	import { drawnIndex, homeColumns, isSafe, square, track } from './ludo.ts';
	import { Roller, rollOf, travel, tumble, watch, type Point } from './motion.svelte.ts';
	import { onPosition, sound } from './sound.svelte.ts';
	import { who, type BoardProps } from './types.ts';

	interface Last {
		seat: number;
		roll: number;
		/** -1 when the roll couldn't be used. */
		token: number;
		from: number;
		to: number;
		hit: boolean;
	}
	interface View {
		/** Each seat's quarter of the board, 0–3. */
		quarters: number[];
		/** Each seat's tokens: -1 in the yard, 0–50 on the track, 51–55 up the home column, 56 home. */
		tokens: number[][];
		turn: number;
		phase: 'roll' | 'move' | '';
		roll: number;
		last?: Last | null;
	}

	let { table, seats, me, canMove, onmove, frame }: BoardProps<View> = $props();

	const view = $derived(table.view);
	const n = $derived(view.tokens.length);
	const name = (s: number) => who(seats, s, me);

	// Colours by quarter, in the order play goes round.
	const palette = [
		{ name: 'blue', fill: '#2456b0', light: '#dde6f7', dark: '#0f2a57', id: 'b' },
		{ name: 'red', fill: '#d0202b', light: '#f8dcdc', dark: '#7d1410', id: 'r' },
		{ name: 'green', fill: '#2f8a5a', light: '#d9eee2', dark: '#163f2a', id: 'g' },
		{ name: 'yellow', fill: '#e9b530', light: '#fcefc9', dark: '#8f6a10', id: 'y' }
	];
	const grads: Record<string, [string, string, string]> = {
		r: ['#f47a72', '#d0202b', '#7a1310'],
		g: ['#6cc896', '#2f8a5a', '#163f2a'],
		y: ['#ffe395', '#e9b530', '#8f6a10'],
		b: ['#7ea2ea', '#2456b0', '#0f2a57']
	};

	/** The quarter at the bottom left: yours. */
	const mine = $derived(view.quarters[me] ?? 0);
	/** Where a quarter is drawn: 0 bottom left, then round clockwise. */
	const placeOf = (q: number) => (q - mine + 4) % 4;
	/** The quarter drawn at a place. */
	const quarterAt = (b: number) => (b + mine) % 4;
	const colourOfSeat = (s: number) => palette[view.quarters[s] ?? 0];

	/** A square's size, in the board's 600-unit drawing. */
	const C = 40;
	/** Where a place's yard starts, in pixels. */
	const yards: [number, number][] = [
		[0, 360],
		[0, 0],
		[360, 0],
		[360, 360]
	];
	const spots: [number, number][] = [
		[80, 80],
		[160, 80],
		[80, 160],
		[160, 160]
	];
	/** Where finished tokens stand, in each place's triangle. */
	const homeSpot: [number, number][] = [
		[300, 338],
		[262, 300],
		[300, 262],
		[338, 300]
	];
	const centre = (cell: [number, number]): [number, number] => [cell[1] * C + C / 2, cell[0] * C + C / 2];


	/** Where a seat's token is drawn, as the centre in pixels. */
	function at(s: number, t: number, pos: number): [number, number] {
		const b = placeOf(view.quarters[s] ?? 0);
		if (pos < 0) {
			const [x, y] = yards[b];
			return [x + spots[t][0], y + spots[t][1]];
		}
		if (pos >= 56) return homeSpot[b];
		if (pos > 50) return centre(homeColumns[b][pos - 51]);
		return centre(track[drawnIndex(square(view.quarters[s] ?? 0, pos), mine)]);
	}

	const starts = [0, 1, 2, 3].map((b) => 13 * b);
	const arrowTurn = [-90, 0, 90, 180];

	// Tokens drawn, grouped where they share a square so each shows.
	const pieces = $derived.by(() => {
		const out: { s: number; t: number; pos: number; x: number; y: number; scale: number }[] = [];
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- rebuilt whole by $derived, never changed after
		const byCell = new Map<string, { s: number; t: number; pos: number }[]>();
		view.tokens.forEach((ts, s) =>
			ts.forEach((pos, t) => {
				const [x, y] = at(s, t, pos);
				const k = `${x},${y}`;
				byCell.set(k, [...(byCell.get(k) ?? []), { s, t, pos }]);
			})
		);
		for (const [k, group] of byCell) {
			const [x, y] = k.split(',').map(Number);
			const offsets =
				group.length === 1
					? [[0, 0]]
					: group.map((_, i) => {
							const a = (i / group.length) * Math.PI * 2 - Math.PI / 2;
							return [Math.cos(a) * 8, Math.sin(a) * 6];
						});
			group.forEach((g, i) =>
				out.push({ ...g, x: x + offsets[i][0], y: y + offsets[i][1], scale: group.length === 1 ? 0.76 : 0.6 })
			);
		}
		// Draw from the back of the board to the front.
		return out.sort((a, b) => a.y - b.y);
	});

	type At = { s: number; t: number; pos: number; x: number; y: number };
	/**
	 * A token walks each square it passes. Coming out of the yard is one
	 * step; a token sent home glides back once the one that hit it lands.
	 */
	function walk(el: Element, from: At, to: At) {
		if (from.pos === to.pos) {
			travel(el, [[from.x, from.y], [to.x, to.y]], { perStep: 160 });
			return;
		}
		if (to.pos < 0) {
			const roll = view.last?.roll ?? 6;
			travel(el, [[from.x, from.y], [to.x, to.y]], { perStep: yardStep, delay: roll * stepTime(roll) });
			return;
		}
		const path: Point[] = [[from.x, from.y]];
		for (let p = Math.max(from.pos + 1, 0); p < to.pos; p++) path.push(at(to.s, to.t, p));
		path.push([to.x, to.y]);
		// Out of the yard is one long step, not a walk.
		travel(el, path, from.pos < 0 ? { perStep: yardStep } : { perStep: stepTime(path.length - 1), lift: 5 });
	}
	const stepTime = (steps: number) => Math.min(90, Math.max(40, 450 / steps));
	/** Out of the yard, and back to it, is one step this long. */
	const yardStep = 240;

	// A tap for each square walked, the last one louder; a token hit is
	// knocked as the other lands on it, and set down again in its yard.
	onPosition(
		() => table,
		(t) => {
			const l = t.view.last;
			if (t.lastMove?.move.split(':')[0] !== 'move' || !l || l.token < 0) return;
			if (l.from < 0) {
				sound.play('wood', { delay: yardStep * 0.75 });
				return;
			}
			const per = stepTime(l.roll);
			for (let i = 1; i < l.roll; i++) sound.play('wood', { delay: i * per, volume: 0.5 });
			sound.play(l.hit ? 'wood-hit' : 'wood', { delay: l.roll * per });
			if (l.hit) sound.play('wood', { delay: l.roll * per + yardStep, volume: 0.5 });
		}
	);

	const rollId = $derived(rollOf(table));
	const die = new Roller();

	const moves = $derived(canMove ? table.legal : []);
	const movable = $derived(
		new Set(moves.filter((m) => m.startsWith('move:')).map((m) => Number(m.slice(5))))
	);
	const canRoll = $derived(moves.includes('roll'));

	let preview = $state<number | null>(null);
	$effect(() => {
		void table.v;
		preview = null;
	});
	/** Where a token of yours would land with this roll. */
	function landing(t: number): [number, number] | null {
		const pos = view.tokens[me]?.[t];
		if (pos == null) return null;
		const to = pos < 0 ? 0 : pos + view.roll;
		return to > 56 ? null : at(me, t, to);
	}
	const previewAt = $derived(preview != null ? landing(preview) : null);

	function where(pos: number): string {
		if (pos < 0) return 'in the yard';
		if (pos >= 56) return 'home';
		if (pos > 50) return `${56 - pos} from home`;
		return `${pos} squares round`;
	}

	const out = (s: number) => view.tokens[s].filter((p) => p >= 0 && p < 56).length;
	const home = (s: number) => view.tokens[s].filter((p) => p >= 56).length;
	const order = $derived(Array.from({ length: n }, (_, i) => (me + i) % n));

	const myTurn = $derived(table.phase === 'playing' && view.turn === me);
	const title = $derived.by(() => {
		if (!myTurn) return undefined;
		if (view.phase === 'move' && view.roll) return `You rolled ${view.roll}`;
		return 'Your roll';
	});
	const hint = $derived.by(() => {
		if (table.phase !== 'playing' || !canMove) return undefined;
		if (canRoll)
			return out(me) === 0 && home(me) < 4
				? 'Roll the die. You need a 6 to bring a token out of the yard.'
				: 'Roll the die.';
		return `Pick a glowing token to move it ${view.roll} ${view.roll === 1 ? 'square' : 'squares'}. Landing on an opponent sends it home.`;
	});

	const lastText = $derived.by(() => {
		const l = view.last;
		if (!l) return null;
		const who = l.seat === me ? 'You' : name(l.seat);
		if (l.token < 0) return `${who} rolled ${l.roll} and couldn’t move.`;
		if (l.hit) return `${who} rolled ${l.roll} and sent a token back to its yard.`;
		if (l.to >= 56) return `${who} rolled ${l.roll} and brought a token home.`;
		if (l.from < 0) return `${who} rolled ${l.roll} and brought a token out.`;
		return `${who} rolled ${l.roll} and moved a token.`;
	});

	const rules: [string, string][] = [
		['Leave the yard', 'Roll a 6'],
		['Bonus roll', 'On a 6 or a capture'],
		['Safe squares', 'Starts and stars'],
		['Home', 'Needs the exact roll']
	];

	// Pips on a die face, on a 3 × 3 grid.
	const facePips: Record<number, number[]> = {
		1: [4],
		2: [0, 8],
		3: [0, 4, 8],
		4: [0, 2, 6, 8],
		5: [0, 2, 4, 6, 8],
		6: [0, 2, 3, 5, 6, 8]
	};
</script>

{#snippet pawn(X: number, Y: number, id: string, dark: string, scale: number)}
	<g transform="translate({X} {Y}) scale({scale}) translate({-X} {-Y})">
		<ellipse cx={X + 1.5} cy={Y + 1.5} rx="14" ry="5.5" fill="url(#ldSh)" />
		<path
			d="M{X - 10.5} {Y - 3.4}V{Y}A10.5 3.6 0 0 0 {X + 10.5} {Y}V{Y - 3.4}Z"
			fill="url(#ldB{id})"
			stroke={dark}
			stroke-width=".8"
		/>
		<ellipse cx={X} cy={Y - 3.4} rx="10.5" ry="3.6" fill="url(#ldT{id})" stroke={dark} stroke-width=".6" />
		<path
			d="M{X - 7.6} {Y - 4}C{X - 6.6} {Y - 10} {X - 3.4} {Y - 13} {X - 3.1} {Y - 18}H{X + 3.1}C{X + 3.4} {Y - 13} {X + 6.6} {Y - 10} {X + 7.6} {Y - 4}Q{X} {Y - 1} {X - 7.6} {Y - 4}Z"
			fill="url(#ldB{id})"
			stroke={dark}
			stroke-width=".8"
		/>
		<path
			d="M{X - 5.2} {Y - 6}C{X - 4.4} {Y - 10} {X - 2.6} {Y - 13} {X - 2.2} {Y - 16}"
			fill="none"
			stroke="#fff"
			stroke-opacity=".45"
			stroke-width="1.3"
			stroke-linecap="round"
		/>
		<ellipse cx={X} cy={Y - 18} rx="5.2" ry="1.9" fill="url(#ldT{id})" stroke={dark} stroke-width=".6" />
		<circle cx={X} cy={Y - 24.2} r="6.6" fill="url(#ldH{id})" stroke={dark} stroke-width=".7" />
		<ellipse cx={X - 2.3} cy={Y - 26.6} rx="2.3" ry="1.5" fill="#fff" fill-opacity=".85" />
	</g>
{/snippet}

{#snippet star(x: number, y: number)}
	<path
		d="M{x} {y - 11}l3.1 6.4 7 .9-5.1 4.9 1.3 7-6.3-3.4-6.3 3.4 1.3-7-5.1-4.9 7-.9z"
		fill="none"
		stroke="#9c958a"
		stroke-width="1.4"
		stroke-linejoin="round"
	/>
{/snippet}

{#snippet boardView()}
	<div class="relative aspect-square w-full">
		<svg
			viewBox="0 0 600 600"
			class="absolute inset-0 block size-full overflow-hidden rounded-lg shadow-[0_0_0_1px_rgba(60,35,10,0.45),0_24px_36px_-16px_rgba(80,50,20,0.55),0_2px_4px_rgba(80,50,20,0.2)]"
			role="img"
			aria-label="Ludo board"
		>
			<defs>
				{#each Object.entries(grads) as [id, [hi, mid, lo]] (id)}
					<linearGradient id="ldB{id}" x1="0" y1="0" x2="1" y2="0">
						<stop offset="0" stop-color={hi} />
						<stop offset=".42" stop-color={mid} />
						<stop offset="1" stop-color={lo} />
					</linearGradient>
					<radialGradient id="ldH{id}" cx=".36" cy=".3" r=".78">
						<stop offset="0" stop-color={hi} />
						<stop offset=".5" stop-color={mid} />
						<stop offset="1" stop-color={lo} />
					</radialGradient>
					<linearGradient id="ldT{id}" x1="0" y1="0" x2="0" y2="1">
						<stop offset="0" stop-color={hi} />
						<stop offset="1" stop-color={mid} />
					</linearGradient>
				{/each}
				<radialGradient id="ldSh" cx=".5" cy=".5" r=".5">
					<stop offset="0" stop-color="#000" stop-opacity=".38" />
					<stop offset="1" stop-color="#000" stop-opacity="0" />
				</radialGradient>
			</defs>
			<rect width="600" height="600" fill="#fffaf0" />

			<!-- The track. -->
			{#each track as [r, c], i (i)}
				{@const start = starts.indexOf(i)}
				<rect
					x={c * C}
					y={r * C}
					width={C}
					height={C}
					fill={start >= 0 ? palette[quarterAt(start)].fill : '#fffdf8'}
					stroke="#d8cdb9"
				/>
				{#if start >= 0}
					<path
						d="M{c * C + 13} {r * C + 20}h14m-5 -5l5 5-5 5"
						stroke="#fff"
						stroke-width="2.4"
						fill="none"
						stroke-linecap="round"
						stroke-linejoin="round"
						transform="rotate({arrowTurn[start]} {c * C + 20} {r * C + 20})"
					/>
				{:else if isSafe(i)}
					{@render star(c * C + 20, r * C + 20)}
				{/if}
			{/each}
			<!-- The home columns. -->
			{#each homeColumns as cells, b (b)}
				{#each cells as [r, c], i (i)}
					<rect
						x={c * C}
						y={r * C}
						width={C}
						height={C}
						fill={palette[quarterAt(b)].fill}
						stroke="#d8cdb9"
					/>
				{/each}
			{/each}
			<!-- The yards. -->
			{#each yards as [x, y], b (b)}
				{@const p = palette[quarterAt(b)]}
				<rect {x} {y} width="240" height="240" fill={p.fill} />
				<rect
					x={x + 32}
					y={y + 32}
					width="176"
					height="176"
					rx="18"
					fill="#fffdf8"
					stroke="rgba(0,0,0,.15)"
				/>
				{#each spots as [sx, sy], i (i)}
					<circle
						cx={x + sx}
						cy={y + sy}
						r="17"
						fill={p.light}
						stroke={p.fill}
						stroke-opacity=".45"
						stroke-width="1.5"
					/>
				{/each}
			{/each}
			<!-- The middle: each colour's triangle points home. -->
			<path d="M240 360L300 300L360 360z" fill={palette[quarterAt(0)].fill} />
			<path d="M240 240L300 300L240 360z" fill={palette[quarterAt(1)].fill} />
			<path d="M240 240L300 300L360 240z" fill={palette[quarterAt(2)].fill} />
			<path d="M360 240L300 300L360 360z" fill={palette[quarterAt(3)].fill} />

			<!-- Where the token you point at would land. -->
			{#if previewAt}
				<circle
					cx={previewAt[0]}
					cy={previewAt[1]}
					r="15"
					fill="rgba(243,210,122,.45)"
					stroke="#e5a50f"
					stroke-width="2"
					stroke-dasharray="4 3"
				/>
			{/if}

			{#each pieces as p (`${p.s}:${p.t}`)}
				{@const colour = colourOfSeat(p.s)}
				<g {@attach watch(() => ({ s: p.s, t: p.t, pos: p.pos, x: p.x, y: p.y }), walk)}>
				{#if p.s === me && movable.has(p.t)}
					<ellipse
						cx={p.x}
						cy={p.y + 9}
						rx="17"
						ry="7"
						fill="#f3d27a"
						stroke="#e5a50f"
						stroke-width="2.2"
						class="motion-safe:animate-pulse"
					/>
				{/if}
				{@render pawn(p.x, p.y + 9, colour.id, colour.dark, p.scale)}
				</g>
			{/each}
		</svg>
		<!-- Your tokens that can move, over the drawing. -->
		{#each pieces as p (`${p.s}:${p.t}`)}
			{#if p.s === me && movable.has(p.t)}
				<button
					type="button"
					class="absolute size-[7%] -translate-x-1/2 -translate-y-1/2 cursor-pointer rounded-full border-0 bg-transparent p-0 focus-visible:outline-2 focus-visible:outline-[#e5a50f]"
					style:left="{(p.x / 600) * 100}%"
					style:top="{(p.y / 600) * 100}%"
					aria-label="Move your token {p.t + 1}, {where(p.pos)}"
					onpointerenter={() => (preview = p.t)}
					onpointerleave={() => (preview = null)}
					onfocus={() => (preview = p.t)}
					onblur={() => (preview = null)}
					onclick={() => onmove(`move:${p.t}`)}
				></button>
			{/if}
		{/each}
	</div>
{/snippet}

{#snippet side()}
	<div class="flex items-center gap-3 border-t border-line-soft px-3.5 py-3">
		<span
			class="grid size-[46px] flex-none grid-cols-3 grid-rows-3 place-items-center rounded-[10px] border border-line-strong bg-linear-to-b from-white to-cream p-1.5 shadow-[0_2px_3px_rgba(0,0,0,0.25)]"
			role="img"
			aria-label={view.roll ? `The die shows ${view.roll}` : 'The die, not rolled'}
			{@attach watch(
				() => rollId,
				(el, _, r) => {
					if (!r) return;
					die.roll(1);
					tumble(el);
				}
			)}
		>
			{#each { length: 9 }, i (i)}
				<span class={['size-2 rounded-full', view.roll && facePips[die.face(0, view.roll)]?.includes(i) && 'bg-ink']}></span>
			{/each}
		</span>
		{#if canRoll}
			<Button class="flex-1" variant="primary" onclick={() => onmove('roll')}>Roll</Button>
		{:else if canMove}
			<span class="text-[13px] text-ink-soft">Pick a glowing token.</span>
		{:else if table.phase === 'playing'}
			<span class="text-[13px] text-muted">{name(view.turn)} {view.turn === me ? 'are' : 'is'} playing.</span>
		{/if}
	</div>
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Players</h2>
			<span class={sideNote}>Tokens</span>
		</div>
		{#each order as s (s)}
			{@const colour = colourOfSeat(s)}
			<div
				class={['flex items-center gap-2 border-t border-line-soft pt-1.5 text-[13px]', s === me && 'font-bold']}
			>
				<span class="size-2 flex-none rounded-full" style:background={colour.fill}></span>
				<span class="flex-1 truncate"
					>{name(s)}{#if seats.find((x) => x.seat === s)?.out}<span class="text-muted">
							· left</span
						>{/if}</span
				>
				<span class="w-16 text-right text-muted tabular-nums">
					{home(s) ? `${home(s)} home` : `${out(s)} out`}
				</span>
				<span class="flex gap-[3px]" aria-hidden="true">
					{#each view.tokens[s] as pos, i (i)}
						<i
							class="block size-[9px] rounded-full shadow-[inset_0_0_0_1px_rgba(0,0,0,0.18)]"
							style:background={pos >= 56 ? colour.fill : pos >= 0 ? colour.fill : '#ece6da'}
							style:opacity={pos >= 0 && pos < 56 ? 0.5 : 1}
						></i>
					{/each}
				</span>
			</div>
		{/each}
		{#if lastText}
			<p class="m-0 pt-1 text-xs text-muted">{lastText}</p>
		{/if}
	</div>
{/snippet}

<GameLayout {frame} label="Ludo board" surface="page" {hint} {title} {rules} table={boardView} {side} />

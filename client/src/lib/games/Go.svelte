<!--
	Go on a 9, 13 or 19 line board, on the page without the felt. Press a
	point to place a stone; points are named as the server writes them
	("D4": columns A to T without I, rows from the bottom). After two
	passes the board goes to counting: press a group to mark it dead or
	alive, then accept the count, or resume play.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import { sideNote, sideSection } from '../ui.ts';
	import { setDown, vanish } from './motion.svelte.ts';
	import { onPosition, sound } from './sound.svelte.ts';
	import GameLayout from './table/GameLayout.svelte';
	import PlayerBar from './table/PlayerBar.svelte';
	import { seatColour, who, type BoardProps } from './types.ts';

	interface Count {
		territory: number[];
		prisoners: number[];
		/** Totals in half points, komi included: [black, white]. */
		halves: number[];
	}

	interface View {
		size: number;
		/** Size×Size points, row by row from the top: . x (black) o (white). */
		board: string;
		blackSeat: number;
		turn: string;
		/** Stones each colour has captured: [black's, white's]. */
		prisoners: number[];
		komi: number;
		moves: number;
		last?: string;
		lastBy?: string;
		phase: string;
		dead: string[];
		accepted: boolean[];
		count?: Count;
	}

	let { table, seats, me, canMove, onmove, frame }: BoardProps<View> = $props();

	const view = $derived(table.view);
	const n = $derived(view.size);
	const counting = $derived(view.phase === 'count');
	const columns = 'ABCDEFGHJKLMNOPQRST';

	// The board is drawn in a 472-unit square with the lines 26 in from the
	// edge, as in the design, whatever the size.
	const edge = 26;
	const step = $derived((472 - 2 * edge) / (n - 1));
	const at = (i: number) => edge + i * step;
	const radius = $derived(step * 0.457);

	const nameOf = (p: number) => columns[p % n] + String(n - Math.floor(p / n));
	const pointOf = (name: string) => {
		const c = columns.indexOf(name[0]);
		const r = Number(name.slice(1));
		return (n - r) * n + c;
	};
	const stars = $derived.by(() => {
		const lines = n === 9 ? [2, 4, 6] : n === 13 ? [3, 6, 9] : [3, 9, 15];
		const out: [number, number][] = [];
		for (const r of lines) for (const c of lines) out.push([r, c]);
		return n === 9 || n === 13
			? out.filter(([r, c]) => r === c || r + c === n - 1 || (r !== lines[1] && c !== lines[1]))
			: out;
	});

	const legal = $derived(new Set(canMove ? table.legal : []));
	const dead = $derived(new Set(view.dead.map(pointOf)));
	const lastPoint = $derived(view.last && view.last !== 'pass' ? pointOf(view.last) : -1);

	const colourOfSeat = (seat: number) => (seat === view.blackSeat ? 'black' : 'white');
	const myColour = $derived(colourOfSeat(me));
	const topSeat = $derived(me === 0 ? 1 : 0);
	const bottomSeat = $derived(1 - topSeat);
	const seatOfColour = (c: string) => (c === 'black' ? view.blackSeat : 1 - view.blackSeat);

	/** Who owns each empty point while counting, with the dead stones taken off. */
	const owners = $derived.by(() => {
		const out: (string | null)[] = [];
		if (!counting && !view.count) return out;
		const b = [...view.board].map((ch, p) => (dead.has(p) ? '.' : ch));
		const seen = new Array<boolean>(b.length).fill(false);
		const near = (p: number) => {
			const r = Math.floor(p / n);
			const c = p % n;
			return [r > 0 && p - n, r < n - 1 && p + n, c > 0 && p - 1, c < n - 1 && p + 1].filter(
				(q): q is number => q !== false
			);
		};
		for (let start = 0; start < b.length; start++) {
			if (b[start] !== '.' || seen[start]) continue;
			const region: number[] = [];
			let x = false;
			let o = false;
			const stack = [start];
			seen[start] = true;
			while (stack.length) {
				const p = stack.pop()!;
				region.push(p);
				for (const q of near(p)) {
					if (b[q] === '.' && !seen[q]) {
						seen[q] = true;
						stack.push(q);
					} else if (b[q] === 'x') x = true;
					else if (b[q] === 'o') o = true;
				}
			}
			const owner = x && !o ? 'black' : o && !x ? 'white' : null;
			for (const p of region) out[p] = owner;
		}
		return out;
	});

	// A stone is heard as it settles (setDown takes 160ms); stones it
	// captures are gathered in just after (vanish takes 150ms). Marking a
	// group dead or alive is a quiet tap.
	onPosition(
		() => table,
		(now, before) => {
			const move = now.lastMove?.move ?? '';
			if (move.startsWith('mark:')) sound.play('glass', { volume: 0.4 });
			if (!/^[A-T]\d+$/.test(move)) return;
			sound.play('glass', { delay: 160 });
			const taken = (v: View) => v.prisoners[0] + v.prisoners[1];
			if (taken(now.view) > taken(before.view)) sound.play('chips-rake', { delay: 160 + 150 });
		}
	);

	function press(p: number) {
		const name = nameOf(p);
		if (counting) {
			if (legal.has('mark:' + name)) onmove('mark:' + name);
		} else if (legal.has(name)) onmove(name);
	}

	const stoneName = (ch: string) => (ch === 'x' ? 'black stone' : ch === 'o' ? 'white stone' : 'empty');
	function label(p: number): string {
		const ch = view.board[p];
		let s = `${nameOf(p)}, ${stoneName(ch)}`;
		if (dead.has(p)) s += ', marked dead';
		if (p === lastPoint) s += ', last move';
		if (!counting && legal.has(nameOf(p))) s += ', play here';
		return s;
	}
	const actionable = (p: number) =>
		counting ? legal.has('mark:' + nameOf(p)) : legal.has(nameOf(p));

	const fullName = (seat: number) => {
		const s = seats.find((x) => x.seat === seat);
		return s?.name || (s?.kind === 'bot' ? 'Bot' : 'Guest');
	};
	const meta = (seat: number) => {
		const s = seats.find((x) => x.seat === seat);
		const tag = s?.kind === 'bot' ? 'Bot' : s?.handle ? `@${s.handle}` : 'Guest';
		const c = colourOfSeat(seat);
		return `${tag} · ${c[0].toUpperCase()}${c.slice(1)}`;
	};
	const running = (seat: number) => table.phase === 'playing' && table.toMove.includes(seat);

	const points = (halves: number) => (halves % 2 ? `${(halves - 1) / 2}.5` : String(halves / 2));
	const capColour = (c: string) => (c === 'black' ? 0 : 1);

	const lastText = $derived.by(() => {
		if (!view.last || !view.lastBy) return '';
		const by = who(seats, seatOfColour(view.lastBy), me);
		if (view.last === 'pass') return `${by} passed.`;
		return `${by} played ${view.last}.`;
	});
	const hint = $derived.by(() => {
		if (table.phase !== 'playing') return undefined;
		if (counting) {
			if (!canMove) return 'Waiting for the other player to accept the count.';
			return 'Both players passed. Press a group to mark it dead or alive, then accept the count.';
		}
		if (!canMove) return lastText || undefined;
		const lead = lastText ? lastText + ' ' : '';
		return view.last === 'pass'
			? `${lead}Pass too to end the game, or press a point to play on.`
			: `${lead}Press any point to place a stone.`;
	});
	const title = $derived(
		table.phase !== 'playing'
			? undefined
			: counting
				? 'Counting'
				: canMove
					? `Your move · ${myColour[0].toUpperCase()}${myColour.slice(1)}`
					: undefined
	);

	const rules = $derived<[string, string][]>([
		['Board', `${n} × ${n}`],
		['Komi', `${view.komi} points`],
		['Rules', 'Japanese'],
		['Ko', 'No position may repeat']
	]);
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

{#snippet stone(cx: number, cy: number, black: boolean, faded: boolean)}
	<g opacity={faded ? 0.45 : 1}>
		<circle cx={cx + 1.2} cy={cy + 2} r={radius} fill="rgba(0,0,0,.28)" />
		<circle
			{cx}
			{cy}
			r={radius}
			fill={black ? 'url(#goB)' : 'url(#goW)'}
			stroke={black ? '#000' : '#a8a294'}
			stroke-width=".6"
		/>
	</g>
{/snippet}

{#snippet boardView()}
	<div class="flex w-full flex-col items-stretch gap-3.5">
		{@render player(topSeat)}
		<div class="relative aspect-square w-full" data-board>
			<svg
				viewBox="0 0 472 472"
				class="absolute inset-0 block size-full rounded-[4px] shadow-[0_0_0_1px_rgba(120,80,30,0.35),0_24px_36px_-16px_rgba(80,50,20,0.55),0_2px_4px_rgba(80,50,20,0.2)]"
				role="img"
				aria-label="Go board, {n} by {n}"
			>
				<defs>
					<linearGradient id="goWood" x1="0" y1="0" x2="1" y2="1">
						<stop offset="0" stop-color="#e8c27a" />
						<stop offset="1" stop-color="#d6a656" />
					</linearGradient>
					<radialGradient id="goB" cx=".36" cy=".3" r=".75">
						<stop offset="0" stop-color="#6b6b6b" />
						<stop offset=".45" stop-color="#262626" />
						<stop offset="1" stop-color="#0d0d0d" />
					</radialGradient>
					<radialGradient id="goW" cx=".36" cy=".3" r=".8">
						<stop offset="0" stop-color="#ffffff" />
						<stop offset=".7" stop-color="#efece4" />
						<stop offset="1" stop-color="#cdc8bc" />
					</radialGradient>
				</defs>
				<rect width="472" height="472" fill="url(#goWood)" />
				<g stroke="#a7792f" stroke-opacity=".18" stroke-width="1.2" fill="none">
					<path
						d="M0 60C120 48 300 76 472 58M0 170C140 160 300 186 472 168M0 300C160 290 320 318 472 296M0 410C130 400 330 428 472 404"
					/>
				</g>
				<g stroke="#3d2b12" stroke-width="1">
					{#each { length: n }, i (i)}
						<line x1={edge} y1={at(i)} x2={472 - edge} y2={at(i)} />
						<line x1={at(i)} y1={edge} x2={at(i)} y2={472 - edge} />
					{/each}
				</g>
				{#each stars as [r, c] (r * n + c)}
					<circle cx={at(c)} cy={at(r)} r="3.6" fill="#3d2b12" />
				{/each}
				{#each { length: n }, i (i)}
					<text x={at(i)} y="466" text-anchor="middle" class="fill-[#7a5a2a] text-[9px] font-semibold"
						>{columns[i]}</text
					>
					<text x="9" y={at(i) + 3.5} text-anchor="middle" class="fill-[#7a5a2a] text-[9px] font-semibold"
						>{n - i}</text
					>
				{/each}
				{#each [...view.board] as ch, p (p)}
					{@const cx = at(p % n)}
					{@const cy = at(Math.floor(p / n))}
					{#if ch !== '.'}
						<!-- A stone is set down; captured stones fade off the board. -->
						<g class="[transform-box:fill-box] [transform-origin:center]" in:setDown out:vanish>
							{@render stone(cx, cy, ch === 'x', dead.has(p))}
						</g>
						{#if dead.has(p)}
							<path
								d="M{cx - radius * 0.4} {cy - radius * 0.4}l{radius * 0.8} {radius * 0.8}m0 {-radius *
									0.8}l{-radius * 0.8} {radius * 0.8}"
								stroke="#c0392b"
								stroke-width="2"
								stroke-linecap="round"
							/>
						{/if}
						{#if p === lastPoint}
							<circle
								{cx}
								{cy}
								r={radius * 0.4}
								fill="none"
								stroke={ch === 'x' ? '#f4f1ea' : '#1d1d1d'}
								stroke-width="1.8"
							/>
						{/if}
					{/if}
					{#if owners[p] && (ch === '.' || dead.has(p))}
						<rect
							x={cx - radius * 0.32}
							y={cy - radius * 0.32}
							width={radius * 0.64}
							height={radius * 0.64}
							fill={owners[p] === 'black' ? '#1d1d1d' : '#f4f1ea'}
							stroke={owners[p] === 'black' ? 'none' : '#8a8274'}
							stroke-width=".6"
						/>
					{/if}
				{/each}
			</svg>
			<!-- The points you can press, over the drawing. -->
			<div
				class="absolute grid"
				style:inset="{((edge - step / 2) / 472) * 100}%"
				style:grid-template-columns="repeat({n}, minmax(0, 1fr))"
				style:grid-template-rows="repeat({n}, minmax(0, 1fr))"
			>
				{#each { length: n * n }, p (p)}
					{#if actionable(p)}
						<button
							type="button"
							class="group flex cursor-pointer items-center justify-center border-0 bg-transparent p-0 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-[#276e3f]"
							aria-label={label(p)}
							onclick={() => press(p)}
						>
							{#if !counting}
								<span
									class={[
										'block size-[84%] rounded-full opacity-0 group-hover:opacity-50 group-focus-visible:opacity-50',
										myColour === 'black' ? 'bg-[#1d1d1d]' : 'bg-white ring-1 ring-[#a8a294]'
									]}
								></span>
							{/if}
						</button>
					{:else}
						<span></span>
					{/if}
				{/each}
			</div>
		</div>
		{@render player(bottomSeat)}
	</div>
{/snippet}

{#snippet side()}
	{#if view.count}
		{@const c = view.count}
		<div class={sideSection}>
			<div class="flex items-baseline justify-between">
				<h2 class="eyebrow m-0">Count</h2>
				<span class={sideNote}>Territory + prisoners</span>
			</div>
			{#each ['black', 'white'] as colour (colour)}
				{@const i = capColour(colour)}
				{@const seat = seatOfColour(colour)}
				<div class="flex justify-between gap-2 text-[13px]">
					<span class="flex items-center gap-1.5">
						{@render capIcon(colour)}
						{who(seats, seat, me)} · {colour === 'black' ? 'Black' : 'White'}
						{#if counting && view.accepted[seat]}<span class="text-green-dark">· accepted</span>{/if}
					</span>
					<span class="tabular-nums"
						>{c.territory[i]} + {c.prisoners[i]}{#if i === 1}&nbsp;+ {view.komi}{/if} =
						<b>{points(c.halves[i])}</b></span
					>
				</div>
			{/each}
			{#if counting && canMove}
				<div class="flex gap-2">
					<Button class="flex-1" onclick={() => onmove('resume')}>Resume play</Button>
					<Button class="flex-1" variant="primary" onclick={() => onmove('accept')}
						>Accept count</Button
					>
				</div>
			{/if}
		</div>
	{:else}
		<div class={sideSection}>
			<div class="flex items-baseline justify-between">
				<h2 class="eyebrow m-0">Captures</h2>
				<span class={sideNote}>Stones taken</span>
			</div>
			{#each [bottomSeat, topSeat] as seat (seat)}
				{@const colour = colourOfSeat(seat)}
				<div class="flex justify-between gap-2 text-[13px]">
					<span class="flex items-center gap-1.5">
						{@render capIcon(colour)}
						{who(seats, seat, me)} · {colour === 'black' ? 'Black' : 'White'}
					</span>
					<span class="tabular-nums"
						>{view.prisoners[capColour(colour)]}{#if colour === 'white'}&nbsp;+ {view.komi} komi{/if}</span
					>
				</div>
			{/each}
			{#if canMove && legal.has('pass')}
				<Button onclick={() => onmove('pass')}>Pass</Button>
			{/if}
		</div>
	{/if}
{/snippet}

{#snippet capIcon(colour: string)}
	<svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true">
		{#if colour === 'black'}
			<circle cx="6" cy="6" r="5.5" fill="#1d1d1d" />
		{:else}
			<circle cx="6" cy="6" r="5.2" fill="#f4f1ea" stroke="#a8a294" />
		{/if}
	</svg>
{/snippet}

<GameLayout {frame} label="Go board" surface="page" {hint} {title} {rules} table={boardView} {side} />

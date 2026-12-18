<!--
	Backgammon: roll, then press a checker and where it should go. When a
	checker can go to only one place it goes there. Points are numbered
	from your side, 1 to 24, with your home board at the bottom right and
	the tray for borne-off checkers beside it. The board sits on the page,
	without the felt, as the Round 3 design draws it.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import { sideNote, sideSection } from '../ui.ts';
	import { Roller, rollOf, travel, tumble, watch, type Point } from './motion.svelte.ts';
	import { onPosition, sound } from './sound.svelte.ts';
	import GameLayout from './table/GameLayout.svelte';
	import PlayerBar from './table/PlayerBar.svelte';
	import { seatColour, who, type BoardProps } from './types.ts';

	interface Turn {
		seat: number;
		roll: number[];
		moves: string[] | null;
	}
	interface View {
		/** Your (r+1)-point: positive for your checkers, negative for theirs. */
		points: number[];
		/** By seat. */
		bar: number[];
		off: number[];
		pips: number[];
		turn: number;
		phase: string;
		roll: number[];
		/** Dice still to play. */
		dice: number[] | null;
		moves: string[] | null;
		last?: Turn | null;
		cube: boolean;
		cubeValue: number;
		/** -1 while the cube is in the middle. */
		cubeOwner: number;
		crawford: boolean;
		match: number;
		score: number[];
		games: { winner: number; points: number; kind: string }[] | null;
	}

	let { table, seats, me, canMove, onmove, frame }: BoardProps<View> = $props();

	const view = $derived(table.view);
	const them = $derived(1 - me);
	const name = (s: number) => who(seats, s, me);
	const fullName = (s: number) => {
		const x = seats.find((y) => y.seat === s);
		return x?.name || (x?.kind === 'bot' ? 'Bot' : 'Guest');
	};
	/** The first seat plays the light checkers. */
	const colourOf = (s: number) => (s === 0 ? 'light' : 'dark');
	const light = (s: number) => s === 0;

	// The board, as the design measures it.
	const W = 612;
	const H = 404;
	const pw = (562 - 309) / 6;
	const bar = { x: 271, w: 38 };
	const tray = { x: 572, w: 28 };
	/** The centre of your point p (1–24) across the board, and whether it is on the top row. */
	function spot(p: number): { x: number; top: boolean } {
		const top = p >= 13;
		const c = top ? p - 13 : 12 - p;
		const x = c < 6 ? 18 + pw * (c + 0.5) : 309 + pw * (c - 6 + 0.5);
		return { x, top };
	}
	const stackY = (top: boolean, k: number) => (top ? 35 + 34 * k : 369 - 34 * k);

	// Moves are steps such as "13/8", "bar/22" and "3/off:5".
	interface Step {
		move: string;
		from: string;
		to: string;
		die: number;
	}
	function parse(m: string): Step | null {
		const [from, rest] = m.split('/');
		if (rest == null) return null;
		if (rest.startsWith('off:')) return { move: m, from, to: 'off', die: Number(rest.slice(4)) };
		const start = from === 'bar' ? 25 : Number(from);
		return { move: m, from, to: rest, die: start - Number(rest) };
	}
	const steps = $derived(
		(canMove && view.phase === 'move' ? table.legal : [])
			.map(parse)
			.filter((s): s is Step => s !== null)
	);
	const sources = $derived(new Set(steps.map((s) => s.from)));

	let selected = $state<string | null>(null);
	$effect(() => {
		void table.v;
		selected = null;
	});

	/** Where the selected checker may go, with the step that takes it there using the smaller die. */
	const targets = $derived.by(() => {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- rebuilt whole by $derived, never changed after
		const out = new Map<string, Step>();
		if (!selected) return out;
		for (const s of steps) {
			if (s.from !== selected) continue;
			const had = out.get(s.to);
			if (!had || s.die < had.die) out.set(s.to, s);
		}
		return out;
	});

	function pickFrom(from: string) {
		if (!sources.has(from)) {
			selected = null;
			return;
		}
		const ends = new Set(steps.filter((s) => s.from === from).map((s) => s.to));
		if (ends.size === 1) {
			selected = from;
			const [only] = ends;
			goTo(only);
		} else {
			selected = selected === from ? null : from;
		}
	}
	function goTo(to: string) {
		const s = targets.get(to);
		if (!s) return;
		selected = null;
		onmove(s.move);
	}
	function press(p: string) {
		if (selected && targets.has(p)) goTo(p);
		else pickFrom(p);
	}

	/**
	 * The checker move just played, on your numbering: each player counts
	 * from their own side, so the other player's points are turned round.
	 */
	const lastStep = $derived.by(() => {
		const lm = table.lastMove;
		const st = lm ? parse(lm.move) : null;
		if (!lm || !st) return null;
		const mine = lm.seat === me;
		const turn = (p: string) => (p === 'bar' || p === 'off' || mine ? p : String(25 - Number(p)));
		return { v: table.v, seat: lm.seat, mine, from: turn(st.from), to: turn(st.to) };
	});
	const stepTime = (mine: boolean) => (mine ? 140 : 220);
	/** Where the checker that just moved stood before it moved. */
	function startOf(step: NonNullable<typeof lastStep>): Point {
		if (step.from === 'bar') {
			const left = view.bar[step.seat];
			return step.mine ? [bar.x + bar.w / 2, 252 + 34 * Math.min(left, 2)] : [bar.x + bar.w / 2, 152 - 34 * Math.min(left, 2)];
		}
		const p = Number(step.from);
		const { x, top } = spot(p);
		return [x, stackY(top, Math.min(Math.abs(view.points[p - 1]), 4))];
	}
	/** The checker on top of point p slides in from where the last move took it. */
	function arriveOn(el: Element, p: string, at: Point) {
		const step = lastStep;
		if (!step || step.to !== p) return;
		travel(el, [startOf(step), at], { perStep: stepTime(step.mine) });
	}
	/** A checker that was hit goes from where it stood to the bar, once the hitter lands. */
	function knocked(el: Element, from: { v: number; n: number }, to: { v: number; n: number }, at: Point, seat: number) {
		const step = lastStep;
		if (!step || to.n <= from.n || step.to === 'off' || step.seat === seat) return;
		if (Math.abs(view.points[Number(step.to) - 1]) !== 1) return;
		const { x, top } = spot(Number(step.to));
		travel(el, [[x, stackY(top, 0)], at], { perStep: 240, delay: stepTime(step.mine) });
	}
	/** A checker borne off goes from its point to the tray. */
	function borneOff(el: Element, from: number, to: number, at: Point, seat: number) {
		const step = lastStep;
		if (!step || to <= from || step.to !== 'off' || step.seat !== seat) return;
		travel(el, [startOf(step), at], { perStep: stepTime(step.mine) });
	}

	// A checker is heard as it lands: a knock when it hits one, a chip when
	// it goes into the tray. The cube and an undo are a quiet tap.
	onPosition(
		() => table,
		(now, before) => {
			const lm = now.lastMove;
			if (!lm) return;
			if (lm.move === 'double' || lm.move === 'take' || lm.move === 'undo') {
				sound.play('wood', { volume: 0.5 });
				return;
			}
			const st = parse(lm.move);
			if (!st) return;
			const delay = stepTime(lm.seat === me);
			const other = 1 - lm.seat;
			if (st.to === 'off') sound.play('chip', { delay });
			else if (now.view.bar[other] > before.view.bar[other]) sound.play('wood-hit', { delay });
			else sound.play('wood', { delay });
		}
	);

	const rollId = $derived(rollOf(table));
	const dice = new Roller();

	const onBar = $derived(view.bar[me]);
	const theirBar = $derived(view.bar[them]);

	// The dice on the board: the roll, with those already played dimmed.
	const shownDice = $derived.by(() => {
		if (view.phase !== 'move' || !view.roll[0]) return [];
		const [a, b] = view.roll;
		const all = a === b ? [a, a, a, a] : [a, b];
		const left = [...(view.dice ?? [])];
		return all.map((d) => {
			const i = left.indexOf(d);
			if (i >= 0) left.splice(i, 1);
			return { face: d, used: i < 0 };
		});
	});
	const diceOnRight = $derived(view.turn === me);

	const pips: Record<number, [number, number][]> = {
		1: [[15, 15]],
		2: [
			[8, 8],
			[22, 22]
		],
		3: [
			[8, 8],
			[15, 15],
			[22, 22]
		],
		4: [
			[8, 8],
			[22, 8],
			[8, 22],
			[22, 22]
		],
		5: [
			[8, 8],
			[22, 8],
			[15, 15],
			[8, 22],
			[22, 22]
		],
		6: [
			[8, 7],
			[22, 7],
			[8, 15],
			[22, 15],
			[8, 23],
			[22, 23]
		]
	};

	const canRoll = $derived(canMove && table.legal.includes('roll'));
	const canDouble = $derived(canMove && table.legal.includes('double'));
	const canUndo = $derived(canMove && table.legal.includes('undo'));
	const deciding = $derived(canMove && table.legal.includes('take'));

	const myTurn = $derived(table.phase === 'playing' && view.turn === me);
	const title = $derived.by(() => {
		if (table.phase !== 'playing') return undefined;
		if (view.phase === 'decide')
			return view.turn === me ? `You doubled to ${view.cubeValue * 2}` : `${name(them)} doubles`;
		if (!myTurn) return undefined;
		if (view.phase === 'move' && view.roll[0])
			return view.roll[0] === view.roll[1]
				? `Your roll · double ${view.roll[0]}s`
				: `Your roll · ${view.roll[0]} and ${view.roll[1]}`;
		return 'Your turn';
	});

	const hint = $derived.by(() => {
		if (table.phase !== 'playing' || !canMove) return undefined;
		if (deciding)
			return `Take, and play on for ${view.cubeValue * 2} points, or drop and give up this game for ${view.cubeValue}.`;
		if (canRoll) return canDouble ? 'Roll the dice, or offer a double first.' : 'Roll the dice.';
		if (onBar > 0 && steps.length) return 'Enter your checker from the bar first.';
		if (selected) return 'Pick a highlighted point.';
		return 'Press a checker to move it. Use as many dice as you can.';
	});

	const cubeText = $derived.by(() => {
		if (!view.cube) return 'Not used';
		if (view.crawford) return 'Crawford game: no doubling';
		if (view.cubeOwner < 0) return `Centred at ${view.cubeValue}`;
		return view.cubeOwner === me ? `Yours at ${view.cubeValue}` : `${name(view.cubeOwner)}’s at ${view.cubeValue}`;
	});
	const rules = $derived<[string, string][]>([
		['Match', `First to ${view.match} ${view.match === 1 ? 'point' : 'points'}`],
		['Score', `You ${view.score[me]} · ${name(them)} ${view.score[them]}`],
		['Cube', cubeText]
	]);

	const lastText = $derived.by(() => {
		const l = view.last;
		if (!l || l.seat === me) return null;
		const ms = l.moves ?? [];
		return `${name(l.seat)} rolled ${l.roll[0]}–${l.roll[1]}${ms.length ? `: ${ms.join(' ').replace(/:\d/g, '')}` : ', and couldn’t move'}`;
	});

	const meta = (s: number) => {
		const x = seats.find((y) => y.seat === s);
		const tag = x?.kind === 'bot' ? 'Bot' : x?.handle ? `@${x.handle}` : 'Guest';
		const off = view.off[s] ? ` · ${view.off[s]} off` : '';
		return `${tag} · ${colourOf(s)} · pip ${view.pips[s]}${off}`;
	};
	const pipTiles = $derived<[number, string][]>([
		[me, 'Your pip count'],
		[them, `${name(them)}’s pip count`]
	]);
	const running = (s: number) => table.phase === 'playing' && table.toMove.includes(s);

	const pointLabel = (p: number) => {
		const n = view.points[p - 1];
		const what = n === 0 ? 'empty' : `${Math.abs(n)} ${n > 0 ? 'yours' : 'theirs'}`;
		return `Point ${p}, ${what}${targets.has(String(p)) ? ', move here' : ''}`;
	};
</script>

{#snippet checker(x: number, y: number, isLight: boolean, ring = '', label = '')}
	<circle cx={x} cy={y + 2.2} r="17" fill="rgba(0,0,0,.3)" />
	<circle
		cx={x}
		cy={y}
		r="17"
		fill={isLight ? 'url(#bgIv)' : 'url(#bgDk)'}
		stroke={isLight ? '#a99b7c' : '#140706'}
		stroke-width="1"
	/>
	<circle
		cx={x}
		cy={y}
		r="11"
		fill="none"
		stroke={isLight ? '#a99b7c' : '#140706'}
		stroke-opacity=".55"
		stroke-width="1"
	/>
	{#if label}
		<text
			x={x}
			y={y + 4.5}
			text-anchor="middle"
			style:font="800 12px system-ui, sans-serif"
			fill={isLight ? '#3a2a14' : '#f3e9d4'}>{label}</text
		>
	{/if}
	{#if ring}
		<circle cx={x} cy={y} r="20" fill="none" stroke={ring} stroke-width="3" />
	{/if}
{/snippet}

{#snippet ghost(x: number, y: number)}
	<circle
		cx={x}
		cy={y}
		r="15"
		fill="rgba(243,210,122,.35)"
		stroke="#f3d27a"
		stroke-width="2"
		stroke-dasharray="5 4"
	/>
{/snippet}

{#snippet die(x: number, y: number, face: number, used: boolean, k: number)}
	<g
		class="[transform-box:fill-box] [transform-origin:center]"
		{@attach watch(
			() => rollId,
			(el, from, r) => {
				if (!r) return;
				if (k === 0) dice.roll(shownDice.length, undefined, { heard: from !== undefined });
				tumble(el, k);
			},
			{ initial: true }
		)}
	>
		<svg {x} {y} width="30" height="30" viewBox="0 0 30 30" opacity={used ? 0.35 : 1}>
			<rect x="1" y="1" width="28" height="28" rx="6" fill="#fffdf7" stroke="#c9bfa8" />
			{#each pips[dice.face(k, face)] ?? [] as [cx, cy], i (i)}
				<circle {cx} {cy} r="2.7" fill="#1a1a1a" />
			{/each}
		</svg>
	</g>
{/snippet}

{#snippet player(s: number)}
	<PlayerBar
		name={fullName(s)}
		colour={seatColour(seats, s)}
		you={s === me}
		meta={meta(s)}
		clock={frame.clocks[s] ?? null}
		running={running(s)}
		surface="page"
	/>
{/snippet}

{#snippet boardView()}
	<div class="flex flex-col items-stretch gap-3.5">
		{@render player(them)}
		<div class="relative w-full" style:aspect-ratio="{W} / {H}" data-board>
			<svg
				viewBox="0 0 {W} {H}"
				class="absolute inset-0 block size-full rounded-lg shadow-[0_0_0_1px_rgba(60,35,10,0.45),0_24px_36px_-16px_rgba(80,50,20,0.55),0_2px_4px_rgba(80,50,20,0.2)]"
				role="img"
				aria-label="Backgammon board"
			>
				<defs>
					<linearGradient id="bgWood" x1="0" y1="0" x2="1" y2="1">
						<stop offset="0" stop-color="#7a4b25" />
						<stop offset="1" stop-color="#5a3418" />
					</linearGradient>
					<radialGradient id="bgIv" cx=".38" cy=".32" r=".8">
						<stop offset="0" stop-color="#ffffff" />
						<stop offset=".65" stop-color="#f1ead9" />
						<stop offset="1" stop-color="#cfc3a6" />
					</radialGradient>
					<radialGradient id="bgDk" cx=".38" cy=".32" r=".8">
						<stop offset="0" stop-color="#5b2a24" />
						<stop offset=".6" stop-color="#3a1714" />
						<stop offset="1" stop-color="#1e0b09" />
					</radialGradient>
				</defs>
				<rect width={W} height={H} rx="8" fill="url(#bgWood)" />
				<path
					d="M0 6C150 2 400 12 {W} 5M0 398C200 402 380 393 {W} 399"
					stroke="#3a1f0c"
					stroke-opacity=".25"
					fill="none"
				/>
				<rect x="18" y="18" width={bar.x - 18} height="368" fill="#ecdcb8" />
				<rect x={bar.x + bar.w} y="18" width={562 - bar.x - bar.w} height="368" fill="#ecdcb8" />
				{#each { length: 24 }, i (i)}
					{@const p = i + 1}
					{@const { x, top } = spot(p)}
					<path
						d={top
							? `M${x - pw / 2} 18L${x} 178L${x + pw / 2} 18z`
							: `M${x - pw / 2} 386L${x} 226L${x + pw / 2} 386z`}
						fill={p % 2 === 0 ? '#2e4a3d' : '#a8432c'}
					/>
					<text
						{x}
						y={top ? 13 : 399}
						text-anchor="middle"
						style:font="700 8.5px system-ui, sans-serif"
						fill="#e9d7b4">{p}</text
					>
				{/each}
				<!-- The bar. -->
				<rect x={bar.x} y="14" width={bar.w} height="376" fill="url(#bgWood)" />
				<path d="M{bar.x + bar.w / 2} 18V386" stroke="#3a1f0c" stroke-opacity=".4" />
				<!-- The tray for borne-off checkers. -->
				<rect x={tray.x} y="18" width={tray.w} height="368" rx="3" fill="#3f2410" />
				<path d="M{tray.x} 202H{tray.x + tray.w}" stroke="#7a4b25" stroke-width="2" />
				{#each { length: view.off[them] }, k (k)}
					<rect
						{@attach watch(
							() => view.off[them],
							(el, a, b) => k === b - 1 && borneOff(el, a ?? b - 1, b, [tray.x + tray.w / 2, 22 + k * 11 + 4.5], them),
							{ initial: true }
						)}
						x={tray.x + 3}
						y={22 + k * 11}
						width={tray.w - 6}
						height="9"
						rx="2"
						fill={light(them) ? '#efe6d2' : '#3a1714'}
						stroke={light(them) ? '#a99b7c' : '#140706'}
					/>
				{/each}
				{#each { length: view.off[me] }, k (k)}
					<rect
						{@attach watch(
							() => view.off[me],
							(el, a, b) => k === b - 1 && borneOff(el, a ?? b - 1, b, [tray.x + tray.w / 2, 373 - k * 11 + 4.5], me),
							{ initial: true }
						)}
						x={tray.x + 3}
						y={373 - k * 11}
						width={tray.w - 6}
						height="9"
						rx="2"
						fill={light(me) ? '#efe6d2' : '#3a1714'}
						stroke={light(me) ? '#a99b7c' : '#140706'}
					/>
				{/each}
				{#if targets.has('off')}
					<rect
						x={tray.x + 1}
						y="206"
						width={tray.w - 2}
						height="178"
						rx="3"
						fill="rgba(243,210,122,.3)"
						stroke="#f3d27a"
						stroke-width="2"
						stroke-dasharray="5 4"
					/>
				{/if}

				<!-- The cube. -->
				{#if view.cube}
					{@const cy = view.cubeOwner < 0 ? 187 : view.cubeOwner === me ? 352 : 22}
					<g transform="translate({bar.x + 4} {cy})">
						<rect width="30" height="30" rx="5" fill="#fbf7ec" stroke="#c9bfa8" />
						<text
							x="15"
							y="20.5"
							text-anchor="middle"
							style:font="800 14px 'Bodoni Moda', 'Bodoni 72', Didot, serif"
							fill="#1b2340">{view.cubeOwner < 0 && view.cubeValue === 1 ? 64 : view.cubeValue}</text
						>
					</g>
				{/if}

				<!-- Checkers on the points. -->
				{#each view.points as n, i (i)}
					{#if n !== 0}
						{@const p = i + 1}
						{@const { x, top } = spot(p)}
						{@const count = Math.abs(n)}
						{@const mine = n > 0}
						{#each { length: Math.min(count, 5) }, k (k)}
							{@const last = k === Math.min(count, 5) - 1}
							<g
								{@attach watch(
									() => (last ? (lastStep?.v ?? 0) : 0),
									(el, _, v) => v && arriveOn(el, String(p), [x, stackY(top, k)]),
									{ initial: true }
								)}
							>
								{@render checker(
									x,
									stackY(top, k),
									light(mine ? me : them),
									last && selected === String(p) ? '#f3d27a' : '',
									last && count > 5 ? String(count) : ''
								)}
							</g>
						{/each}
					{/if}
				{/each}
				<!-- Checkers on the bar: yours below the middle, theirs above. -->
				{#each { length: Math.min(onBar, 3) }, k (k)}
					{@const last = k === Math.min(onBar, 3) - 1}
					<g
						{@attach watch(
							() => ({ v: lastStep?.v ?? 0, n: last ? onBar : 0 }),
							(el, a, b) => knocked(el, a ?? { v: 0, n: b.n - 1 }, b, [bar.x + bar.w / 2, 252 + 34 * k], me),
							{ initial: true }
						)}
					>
						{@render checker(
							bar.x + bar.w / 2,
							252 + 34 * k,
							light(me),
							last && selected === 'bar' ? '#f3d27a' : '',
							last && onBar > 3 ? String(onBar) : ''
						)}
					</g>
				{/each}
				{#each { length: Math.min(theirBar, 3) }, k (k)}
					{@const last = k === Math.min(theirBar, 3) - 1}
					<g
						{@attach watch(
							() => ({ v: lastStep?.v ?? 0, n: last ? theirBar : 0 }),
							(el, a, b) => knocked(el, a ?? { v: 0, n: b.n - 1 }, b, [bar.x + bar.w / 2, 152 - 34 * k], them),
							{ initial: true }
						)}
					>
						{@render checker(
							bar.x + bar.w / 2,
							152 - 34 * k,
							light(them),
							'',
							last && theirBar > 3 ? String(theirBar) : ''
						)}
					</g>
				{/each}

				<!-- Where the selected checker can go. -->
				{#each [...targets.keys()] as to (to)}
					{#if to !== 'off'}
						{@const p = Number(to)}
						{@const { x, top } = spot(p)}
						{@const n = view.points[p - 1]}
						{@render ghost(x, stackY(top, n > 0 ? Math.min(n, 5) : 0))}
					{/if}
				{/each}

				<!-- The dice. -->
				{#each shownDice as d, i (i)}
					{@const half = diceOnRight ? 309 : 18}
					{@const width = shownDice.length * 30 + (shownDice.length - 1) * 10}
					{@render die(half + (253 - width) / 2 + i * 40, 187, d.face, d.used, i)}
				{/each}
			</svg>
			<!-- What you can press, over the drawing. -->
			<div class="absolute inset-0">
				{#each { length: 24 }, i (i)}
					{@const p = i + 1}
					{@const { x, top } = spot(p)}
					{@const live = sources.has(String(p)) || targets.has(String(p))}
					<button
						type="button"
						class={[
							'absolute border-0 bg-transparent p-0',
							live ? 'cursor-pointer' : 'cursor-default',
							'focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ink focus-visible:shadow-[inset_0_0_0_4px_#fff]'
						]}
						style:left="{((x - pw / 2) / W) * 100}%"
						style:width="{(pw / W) * 100}%"
						style:top="{((top ? 18 : 202) / H) * 100}%"
						style:height="{(184 / H) * 100}%"
						aria-label={pointLabel(p)}
						aria-pressed={selected === String(p)}
						onclick={() => press(String(p))}
					></button>
				{/each}
				{#if onBar > 0}
					<button
						type="button"
						class="absolute cursor-pointer border-0 bg-transparent p-0 focus-visible:outline-2 focus-visible:outline-[#f3d27a]"
						style:left="{(bar.x / W) * 100}%"
						style:width="{(bar.w / W) * 100}%"
						style:top="{(232 / H) * 100}%"
						style:height="{(110 / H) * 100}%"
						aria-label="Your {onBar === 1 ? 'checker' : `${onBar} checkers`} on the bar"
						aria-pressed={selected === 'bar'}
						onclick={() => pickFrom('bar')}
					></button>
				{/if}
				{#if targets.has('off')}
					<button
						type="button"
						class="absolute cursor-pointer border-0 bg-transparent p-0 focus-visible:outline-2 focus-visible:outline-[#f3d27a]"
						style:left="{(tray.x / W) * 100}%"
						style:width="{(tray.w / W) * 100}%"
						style:top="{(206 / H) * 100}%"
						style:height="{(178 / H) * 100}%"
						aria-label="Bear off"
						onclick={() => goTo('off')}
					></button>
				{/if}
				{#if canRoll}
					<div
						class="absolute top-1/2 -translate-x-1/2 -translate-y-1/2"
						style:left="{((309 + 253 / 2) / W) * 100}%"
					>
						<Button variant="primary" onclick={() => onmove('roll')}>Roll</Button>
					</div>
				{/if}
			</div>
		</div>
		{@render player(me)}
	</div>
{/snippet}

{#snippet side()}
	<div class={sideSection}>
		<div class="grid grid-cols-2 gap-2">
			{#each pipTiles as [s, label] (s)}
				<div class="flex flex-col gap-px rounded-lg border border-[#f4ead8] bg-[#fcf8f0] px-2.5 py-2">
					<b class="text-base tabular-nums">{view.pips[s]}</b>
					<span class="text-[11.5px] text-muted">{label}</span>
				</div>
			{/each}
		</div>
	</div>
	{#if canMove}
		<div class="flex gap-2 border-t border-line-soft px-3.5 py-3">
			{#if deciding}
				<Button class="flex-1" variant="primary" onclick={() => onmove('take')}>Take</Button>
				<Button class="flex-1" onclick={() => onmove('drop')}>Drop</Button>
			{:else if canRoll}
				<Button class="flex-1" variant="primary" onclick={() => onmove('roll')}>Roll</Button>
				<Button class="flex-1" disabled={!canDouble} onclick={() => onmove('double')}>Offer double</Button>
			{:else}
				<Button class="flex-1" disabled={!canUndo} onclick={() => onmove('undo')}>Undo</Button>
				<Button class="flex-1" disabled>Offer double</Button>
			{/if}
		</div>
	{/if}
	{#if lastText || (view.games?.length ?? 0) > 0}
		<div class={sideSection}>
			<div class="flex items-baseline justify-between">
				<h2 class="eyebrow m-0">This match</h2>
				<span class={sideNote}>Game {(view.games?.length ?? 0) + 1}</span>
			</div>
			{#if lastText}
				<p class="m-0 text-[13px] text-ink-soft">{lastText}</p>
			{/if}
			{#each view.games ?? [] as g, i (i)}
				<div class="flex justify-between text-[13px]">
					<span class="text-muted">Game {i + 1}</span>
					<span>{name(g.winner)} · {g.points} {g.points === 1 ? 'point' : 'points'}{g.kind !== 'single' ? ` (${g.kind})` : ''}</span>
				</div>
			{/each}
		</div>
	{/if}
{/snippet}

<GameLayout
	{frame}
	label="Backgammon board"
	surface="page"
	{hint}
	{title}
	{rules}
	table={boardView}
	{side}
/>

<!--
	Solitaire (Klondike): press a card to move it. When it can go to only
	one place it goes there; otherwise the places it can go light up and
	you press one. Press the stock to turn cards over. The layout is laid
	out on the felt as the Round 3 design draws it: stock, waste and the
	four foundations along the top, the seven columns below.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import PlayingCard from './PlayingCard.svelte';
	import DeckDefs from './cards/DeckDefs.svelte';
	import { cardName, suits } from './cards/deck.ts';
	import type { Attachment } from 'svelte/attachments';
	import { landing, play, travel, type Point } from './motion.svelte.ts';
	import { onPosition, sound } from './sound.svelte.ts';
	import GameLayout from './table/GameLayout.svelte';
	import type { BoardProps } from './types.ts';

	interface View {
		draw: number;
		stock: number;
		/** The top three at most, the top last. */
		waste: string[];
		wasteCount: number;
		/** By suit: clubs, diamonds, spades, hearts. */
		foundations: (string[] | null)[];
		columns: { hidden: number; shown: string[] | null }[];
		moves: number;
		score: number;
		passes: number;
		won: boolean;
	}

	let { table, canMove, onmove, frame }: BoardProps<View> = $props();

	const view = $derived(table.view);
	/** The foundations' suits, in the order the server keeps them. */
	const foundationSuits = ['C', 'D', 'S', 'H'];

	// Where things sit, in pixels, as the design places them.
	const pitch = 77;
	const tableauTop = 112;
	const hiddenStep = 9;
	const shownStep = 24;

	const moves = $derived(canMove ? table.legal : []);

	/**
	 * Where a card move comes from, as a key the layout uses: "w" for the
	 * waste, "fS" for a foundation, "tN.K" for column N from its Kth
	 * face-up card. A move from the top of a column is written "tN".
	 */
	function source(m: string): string {
		const from = m.split('-')[0];
		if (/^t\d$/.test(from)) {
			const col = view.columns[Number(from.slice(1))];
			return `${from}.${(col.shown?.length ?? 1) - 1}`;
		}
		return from;
	}
	const cardMoves = $derived(moves.filter((m) => m.includes('-')));
	/** Each source's moves. */
	const bySource = $derived.by(() => {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- rebuilt whole by $derived, never changed after
		const out = new Map<string, string[]>();
		for (const m of cardMoves) {
			const k = source(m);
			out.set(k, [...(out.get(k) ?? []), m]);
		}
		return out;
	});

	let selected = $state<string | null>(null);
	let hinted = $state<string | null>(null);
	$effect(() => {
		void table.v;
		selected = null;
		hinted = null;
	});

	/** Where the selected card may go: "f" or "tN", with the move. */
	const targets = $derived(
		new Map((selected ? (bySource.get(selected) ?? []) : []).map((m) => [m.split('-')[1], m]))
	);

	function press(key: string) {
		hinted = null;
		const ms = bySource.get(key);
		if (!ms) {
			selected = null;
			return;
		}
		if (ms.length === 1) {
			selected = null;
			onmove(ms[0]);
		} else {
			selected = selected === key ? null : key;
		}
	}

	function put(to: string) {
		const m = targets.get(to);
		if (!m) return;
		selected = null;
		onmove(m);
	}

	/** A move worth making, best first: what the Hint button shows. */
	const best = $derived.by(() => {
		const score = (m: string) => {
			const [from, to] = m.split('-');
			if (to === 'f') return 50;
			if (from.startsWith('t')) {
				const [col, k] = source(m).slice(1).split('.').map(Number);
				// Uncovering a face-down card is worth most.
				if (k === 0 && view.columns[col].hidden > 0) return 40;
				if (k === 0) return 5;
				return 10;
			}
			if (from === 'w') return 30;
			return 1; // back off a foundation
		};
		const ranked = [...cardMoves].sort((a, b) => score(b) - score(a));
		return ranked[0] ?? (moves.includes('draw') ? 'draw' : null);
	});

	/** The card at a source key. */
	function cardAt(key: string): string | undefined {
		if (key === 'w') return view.waste[view.waste.length - 1];
		if (key.startsWith('f')) {
			const f = view.foundations[foundationSuits.indexOf(key[1])] ?? [];
			return f[f.length - 1];
		}
		const [col, k] = key.slice(1).split('.').map(Number);
		return view.columns[col]?.shown?.[k];
	}
	const where = (to: string) =>
		to === 'f' ? 'its foundation' : `column ${Number(to.slice(1)) + 1}`;
	function describe(m: string): string {
		if (m === 'draw') return view.stock > 0 ? 'Turn over the stock.' : 'Turn the waste back over.';
		const card = cardAt(source(m));
		return `Move the ${card ? cardName(card) : 'card'} to ${where(m.split('-')[1])}.`;
	}

	const canDraw = $derived(moves.includes('draw'));
	const canUndo = $derived(moves.includes('undo'));

	const hint = $derived.by(() => {
		if (table.phase !== 'playing') return undefined;
		if (view.won) return 'Every card is home.';
		if (!canMove) return undefined;
		if (hinted) return describe(hinted);
		if (selected) {
			const card = cardAt(selected);
			return `Pick where the ${card ? cardName(card) : 'card'} goes.`;
		}
		if (!cardMoves.length && canDraw) return 'Nothing to move: turn over the stock.';
		return 'Build down in alternating colours. Press a card to move it.';
	});

	const rules = $derived<[string, string][]>([
		['Game', 'Klondike'],
		['Draw', view.draw === 1 ? '1 card' : `${view.draw} cards`],
		['Passes', 'Unlimited'],
		['Recycling', view.draw === 1 ? '−100 points' : '−20 points']
	]);

	/** The source key a pressed card stands for, if it can move. */
	const movable = (key: string) => bySource.has(key);
	const isHinted = (key: string) => hinted != null && hinted !== 'draw' && source(hinted) === key;

	// Each face-up card's last place in the layout, so a card that moves
	// (or undoes a move) travels from where it was. A card turned from the
	// stock comes from the stock; one turned up in a column flips over.
	// eslint-disable-next-line svelte/prefer-svelte-reactivity -- read only as cards move, never drawn from
	const lastAt = new Map<string, Point>();
	$effect.pre(() => {
		const showing = new Set([
			...view.waste,
			...view.foundations.flatMap((f) => f ?? []),
			...view.columns.flatMap((c) => c.shown ?? [])
		]);
		for (const c of lastAt.keys()) if (!showing.has(c)) lastAt.delete(c);
	});
	// Nothing moves as the layout first appears.
	let laidOut = false;
	$effect(() => {
		laidOut = true;
	});
	function placed(c: string, x: number, y: number): Attachment {
		return (el) => {
			const was = lastAt.get(c);
			lastAt.set(c, [x, y]);
			if (!laidOut) return;
			if (was) {
				if (was[0] !== x || was[1] !== y) travel(el, [was, [x, y]], { perStep: 200 });
			} else if (y === 0) {
				travel(el, [[0, 0], [x, y]], { perStep: 200 });
			} else if (y >= tableauTop) {
				play(el, [{ transform: 'scaleX(0)' }, { transform: 'none' }], { duration: 160 });
			}
		};
	}

	// A card travels 200ms to its place (see placed); it is heard as it lands.
	onPosition(
		() => table,
		(t, before) => {
			const m = t.lastMove?.move;
			if (!m || m === 'end') return;
			if (m === 'undo') {
				sound.play('card-slide');
				return;
			}
			if (m === 'draw') {
				// With the stock empty, the waste is turned back over.
				sound.play(before.view.stock > 0 ? 'card-slide' : 'card-sweep');
				return;
			}
			sound.play('card-place', { delay: landing(0, 200) });
			// A card turned up where the move came from, after it lands.
			if (t.view.columns.some((c, i) => c.hidden < (before.view.columns[i]?.hidden ?? 0))) {
				sound.play('card-place', { delay: 280, volume: 0.5 });
			}
		}
	);

	const columnTop = (col: { hidden: number; shown: string[] | null }) =>
		tableauTop + col.hidden * hiddenStep + Math.max(0, (col.shown?.length ?? 0) - 1) * shownStep;
	// On a narrow screen the whole layout shrinks to fit.
	let width = $state(557);
	const fit = $derived(Math.min(1, Math.max(0.5, (width - 32) / 525)));
	const height = $derived(
		Math.max(470, ...view.columns.map((c) => columnTop(c) + 88 + 12))
	);
</script>

<DeckDefs />

{#snippet empty(symbol?: string)}
	<span
		class="box-border flex h-[88px] w-[63px] items-center justify-center rounded-[6px] border-[1.5px] border-dashed border-[rgba(236,222,178,0.55)] bg-black/8"
	>
		{#if symbol}
			<svg viewBox="0 0 20 20" class="size-[22px] opacity-45" fill="#ecdeb2" aria-hidden="true">
				<use href="#{symbol}" />
			</svg>
		{/if}
	</span>
{/snippet}

{#snippet card(c: string, key: string, x: number, y: number)}
	{@const live = movable(key)}
	{@const on = selected === key || isHinted(key)}
	<button
		type="button"
		class={[
			'absolute block rounded-[6px] border-0 bg-transparent p-0',
			live ? 'cursor-pointer' : 'cursor-default',
			on && 'ring-3 ring-[#f3d27a]',
			'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white'
		]}
		style:left="{x}px"
		style:top="{y}px"
		{@attach placed(c, x, y)}
		aria-label={isHinted(key) ? `${cardName(c)}, suggested` : cardName(c)}
		aria-pressed={selected === key}
		aria-disabled={!live}
		onclick={() => press(key)}
	>
		<PlayingCard card={c} label="" />
	</button>
{/snippet}

{#snippet target(to: string, x: number, y: number, label: string)}
	{#if targets.has(to)}
		<button
			type="button"
			class="absolute z-10 h-[88px] w-[63px] cursor-pointer rounded-[6px] border-2 border-dashed border-[#f3d27a] bg-[rgba(243,210,122,0.22)] p-0 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
			style:left="{x}px"
			style:top="{y}px"
			aria-label={label}
			onclick={() => put(to)}
		></button>
	{/if}
{/snippet}

{#snippet felt()}
	<div class="px-4 pt-5 pb-4" bind:clientWidth={width}>
		<div
			class="relative mx-auto w-[525px]"
			style:height="{height}px"
			style:zoom={fit}
			role="group"
			aria-label="Klondike layout"
		>
			<!-- The stock. -->
			<button
				type="button"
				class={[
					'absolute top-0 left-0 block rounded-[6px] border-0 bg-transparent p-0',
					canDraw ? 'cursor-pointer' : 'cursor-default',
					hinted === 'draw' && 'ring-3 ring-[#f3d27a]',
					'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white'
				]}
				aria-label={view.stock > 0
					? `Stock, ${view.stock} cards: turn over ${view.draw === 1 ? 'a card' : `${view.draw} cards`}`
					: 'Turn the waste back over'}
				aria-disabled={!canDraw}
				onclick={() => {
					if (!canDraw) return;
					selected = null;
					hinted = null;
					onmove('draw');
				}}
			>
				{#if view.stock > 0}
					<span class="relative block h-[88px] w-[63px]">
						<PlayingCard back label="" />
						{#if view.stock > 1}
							<span class="absolute top-[-2px] left-[2px]"><PlayingCard back label="" /></span>
						{/if}
					</span>
				{:else}
					<span
						class="box-border flex h-[88px] w-[63px] items-center justify-center rounded-[6px] border-[1.5px] border-dashed border-[rgba(236,222,178,0.55)] bg-black/8"
					>
						{#if view.wasteCount > 0}
							<svg viewBox="0 0 24 24" class="size-6 opacity-60" fill="none" stroke="#ecdeb2" stroke-width="2" stroke-linecap="round" aria-hidden="true">
								<path d="M20 12a8 8 0 1 1-2.3-5.6M20 4v5h-5" />
							</svg>
						{/if}
					</span>
				{/if}
			</button>

			<!-- The waste, its top three fanned. -->
			{#each view.waste as c, i (c)}
				{#if i === view.waste.length - 1}
					{@render card(c, 'w', pitch + i * 18, 0)}
				{:else}
					<div class="absolute" style:left="{pitch + i * 18}px" style:top="0px" {@attach placed(c, pitch + i * 18, 0)}>
						<PlayingCard card={c} label="" />
					</div>
				{/if}
			{/each}

			<!-- The foundations. -->
			{#each foundationSuits as s, i (s)}
				{@const f = view.foundations[i] ?? []}
				{@const x = (3 + i) * pitch}
				<div class="absolute top-0" style:left="{x}px">
					{@render empty(suits[s].symbol)}
				</div>
				{#if f.length}
					{@render card(f[f.length - 1], `f${s}`, x, 0)}
				{/if}
				{@render target('f', x, 0, `Put it on the ${suits[s].name} foundation`)}
			{/each}

			<!-- The columns. -->
			{#each view.columns as col, i (i)}
				{@const x = i * pitch}
				{@const shown = col.shown ?? []}
				{#if col.hidden === 0 && shown.length === 0}
					<div class="absolute" style:left="{x}px" style:top="{tableauTop}px">{@render empty()}</div>
				{/if}
				{#each { length: col.hidden }, h (h)}
					<div class="absolute" style:left="{x}px" style:top="{tableauTop + h * hiddenStep}px">
						<PlayingCard back label="" />
					</div>
				{/each}
				{#each shown as c, k (c)}
					{@render card(c, `t${i}.${k}`, x, tableauTop + col.hidden * hiddenStep + k * shownStep)}
				{/each}
				{@render target(`t${i}`, x, columnTop(col), `Put it on column ${i + 1}`)}
			{/each}
		</div>
	</div>
{/snippet}

{#snippet side()}
	<div class="flex flex-col gap-2 border-t border-line-soft px-3.5 py-3">
		<div class="grid grid-cols-3 gap-2">
			{#each [[view.moves, 'Moves'], [view.stock, 'Stock'], [view.score, 'Score']] as [n, label] (label)}
				<div class="flex flex-col gap-px rounded-lg border border-[#f4ead8] bg-[#fcf8f0] px-2.5 py-2">
					<b class="text-base tabular-nums">{n}</b>
					<span class="text-[11.5px] text-muted">{label}</span>
				</div>
			{/each}
		</div>
	</div>
	{#if canMove}
		<div class="flex gap-2 border-t border-line-soft px-3.5 py-3">
			<Button class="flex-1" disabled={!canUndo} onclick={() => onmove('undo')}>Undo</Button>
			<Button
				class="flex-1"
				disabled={!best}
				onclick={() => {
					selected = null;
					hinted = best;
				}}>Hint</Button
			>
		</div>
	{/if}
{/snippet}

<GameLayout
	{frame}
	label="Solitaire table"
	{hint}
	title={view.won ? 'Solved' : table.phase === 'playing' ? 'Your game' : undefined}
	{rules}
	table={felt}
	{side}
/>

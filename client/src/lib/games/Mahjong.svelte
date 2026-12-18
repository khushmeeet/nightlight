<!--
	Riichi Mahjong for four. You sit at the bottom of the green table; the
	next player to move is on your right, the one before you on your left.
	Each player's discards lie in a pond in front of them, round a box
	with the round and the tiles left in the wall. Your hand runs along
	the bottom: click a tile to discard it. Calls, riichi and wins are
	buttons in the side panel, and a finished hand is shown in the middle.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import { sideNote, sideSection } from '../ui.ts';
	import { arrive, flyFrom, landing, rememberOne, watch } from './motion.svelte.ts';
	import { onPosition, sound } from './sound.svelte.ts';
	import GameLayout from './table/GameLayout.svelte';
	import Seat from './table/Seat.svelte';
	import TileDefs from './mahjong/TileDefs.svelte';
	import Tile from './mahjong/Tile.svelte';
	import { doraAfter, tileName, windName } from './mahjong/tiles.ts';
	import type { Meld, Outcome, View } from './mahjong/view.ts';
	import { seatColour, who, type BoardProps } from './types.ts';

	let { table, seats, me, canMove, onmove, frame }: BoardProps<View> = $props();

	const view = $derived(table.view);
	const legal = $derived(new Set(table.legal));
	const playing = $derived(table.phase === 'playing');

	// Places round the table: play goes to the right.
	const right = $derived((me + 1) % 4);
	const across = $derived((me + 2) % 4);
	const left = $derived((me + 3) % 4);
	const order = $derived([me, right, across, left]);

	const name = (s: number) => who(seats, s, me);
	const fullName = (s: number) => seats.find((x) => x.seat === s)?.name || name(s);
	const away = (s: number) => {
		const x = seats.find((y) => y.seat === s);
		return !!x && x.kind !== 'bot' && !x.connected && s !== me;
	};
	const points = (n: number) => n.toLocaleString('en-GB');
	const signed = (n: number) => (n > 0 ? `+${points(n)}` : n < 0 ? `−${points(-n)}` : '0');

	// Riichi: press Declare riichi, then the tile to discard with it.
	let riichiMode = $state(false);
	const riichiTiles = $derived(
		new Set(table.legal.filter((m) => m.startsWith('riichi:')).map((m) => m.slice(7)))
	);
	$effect(() => {
		if (riichiTiles.size === 0) riichiMode = false;
	});

	const discarding = $derived(canMove && view.phase === 'discard');
	const moveFor = (code: string) =>
		riichiMode ? (riichiTiles.has(code) ? `riichi:${code}` : '') : legal.has(`d:${code}`) ? `d:${code}` : '';
	function discard(code: string) {
		const m = moveFor(code);
		if (discarding && m) {
			riichiMode = false;
			onmove(m);
		}
	}

	const kans = $derived(
		table.legal.filter((m) => m.startsWith('ankan:') || m.startsWith('kakan:')).map((m) => m.split(':'))
	);
	const chis = $derived(table.legal.filter((m) => m.startsWith('chi:')));
	/** The run a chi makes, low to high: "3-4-5 of characters". */
	function chiLabel(move: string): string {
		const tiles = [view.call?.tile ?? '', ...move.slice(4).split(',')];
		const nums = tiles.map((t) => Number(t[1])).sort((a, b) => a - b);
		return `${nums.join('-')} of ${tileName(tiles[0]).split(' of ')[1]}`;
	}

	const resultShown = $derived((view.phase === 'shown' || view.phase === 'over') && !!view.last);
	const waitingFor = $derived(
		view.phase === 'shown' ? order.filter((s) => !view.ready?.[s]).map(name) : []
	);

	const title = $derived.by(() => {
		if (!playing || !canMove) return undefined;
		if (view.phase === 'discard') return 'Your discard';
		if (view.phase === 'call') return 'Your call';
		if (view.phase === 'shown') return 'Hand over';
		return undefined;
	});

	const hint = $derived.by(() => {
		if (!playing) return undefined;
		if (view.phase === 'call' && canMove && view.call) {
			const c = view.call;
			if (c.chankan) return `${name(c.from)} added the ${tileName(c.tile)} to a set. You can rob it to win.`;
			return `${name(c.from)} discarded the ${tileName(c.tile)}. Call it, or skip.`;
		}
		if (view.phase === 'shown') {
			return legal.has('next')
				? 'Press Next hand when you’re ready.'
				: `Waiting for ${waitingFor.join(', ')}.`;
		}
		if (!discarding) return undefined;
		if (riichiMode) return 'Pick the tile to discard as you declare riichi. It must leave you ready.';
		if (view.players[me]?.riichi)
			return 'You’re in riichi, so the tile you drew goes out unless it wins.';
		if (view.drawn) return `You drew the ${tileName(view.drawn)}. Click a tile to discard it.`;
		return 'Click a tile to discard it.';
	});

	const rules = $derived<[string, string][]>([
		['Round', `${view.round}${view.honba ? ` · ${view.honba} ${view.honba === 1 ? 'repeat' : 'repeats'}` : ''}`],
		...(view.sticks ? [['Riichi sticks', `${view.sticks} on the table`] as [string, string]] : []),
		['Rules', 'Riichi, red fives off'],
		['Length', view.length === 'south' ? 'East and South rounds' : 'East round']
	]);

	/** A called set's tiles in table order, with the called tile turned towards whom it came from. */
	function meldTiles(m: Meld, seat: number): { code: string; sideways: boolean; back: boolean }[] {
		if (m.kind === 'ankan') {
			return m.tiles.map((code, i) => ({ code, sideways: false, back: i === 0 || i === 3 }));
		}
		const [called, ...rest] = m.tiles;
		const tiles = rest.map((code) => ({ code, sideways: false, back: false }));
		const rel = (m.from - seat + 4) % 4;
		const at = rel === 3 ? 0 : rel === 2 ? 1 : tiles.length;
		tiles.splice(at, 0, { code: called, sideways: true, back: false });
		return tiles;
	}

	const handOver = $derived(view.last);
	function outcomeTitle(o: Outcome): string {
		if (o.kind === 'draw') return 'Draw: the wall ran out';
		const w = o.winner === me ? 'You' : name(o.winner);
		if (o.kind === 'tsumo') return `${w} won on ${o.winner === me ? 'your' : 'their'} own draw`;
		return `${w} won on ${o.from === me ? 'your' : `${name(o.from)}’s`} discard`;
	}
	function scoreLine(o: Outcome): string {
		const s = o.score;
		if (!s) return '';
		const gain = Math.max(...o.changes);
		const value = s.yakuman ? (s.limit ?? 'Yakuman') : `${s.han} han ${s.fu} fu${s.limit ? ` · ${s.limit}` : ''}`;
		return `${value} · ${points(gain)} points`;
	}

	const dora = $derived(view.indicators.map(doraAfter));

	// Draws happen by themselves, so each sound is read from what changed,
	// not the move. A discard clacks as it lands in the pond (240ms); a
	// riichi lays its stick after. A call lays its set at once; a win is
	// shown, then paid. Only your own draw is heard, quietly, and after a
	// discard so the two don't merge.
	const discardCount = (v: View) => v.players.reduce((n, p) => n + p.discards.length, 0);
	const meldTileCount = (v: View) =>
		v.players.reduce((n, p) => n + p.melds.reduce((k, m) => k + m.tiles.length, 0), 0);
	onPosition(
		() => table,
		(now, before) => {
			const [a, b] = [now.view, before.view];
			if (b.phase === 'shown' && a.phase !== 'shown') {
				sound.play('chips-rake');
				return;
			}
			if ((a.phase === 'shown' || a.phase === 'over') && b.phase !== 'shown' && b.phase !== 'over') {
				if (a.last && a.last.kind !== 'draw') sound.play('tile');
				if (a.last?.changes.some((c) => c !== 0)) sound.play('coins', { delay: 350 });
				return;
			}
			const discarded = discardCount(a) > discardCount(b);
			if (discarded) {
				sound.play('tile', { delay: landing(0) });
				const newest = a.players.find((p, i) => p.discards.length > (b.players[i]?.discards.length ?? 0));
				if (newest?.discards.at(-1)?.riichi) sound.play('chip', { delay: 380 });
			}
			if (meldTileCount(a) > meldTileCount(b)) {
				sound.play('tile');
				sound.play('tile', { delay: 90 });
			}
			if (a.drawn && a.wall !== b.wall) sound.play('tile', { delay: discarded ? 370 : 200, volume: 0.4 });
		}
	);
</script>

<TileDefs />

{#snippet back(sideways: boolean)}
	<span
		class={[
			'box-border flex-none rounded-[3px] bg-linear-to-b from-[#ecbb5c] to-[#cf9136] shadow-[inset_0_1px_0_rgba(255,255,255,0.4),inset_0_0_0_1px_rgba(120,75,15,0.35),0_2px_0_#f0e9d6,0_3px_3px_-1px_rgba(0,0,0,0.4)]',
			sideways ? 'h-[18px] w-[26px]' : 'h-[26px] w-[18px]'
		]}
	></span>
{/snippet}

{#snippet melds(seat: number)}
	{@const ms = view.players[seat]?.melds ?? []}
	{#if ms.length}
		<div class="flex flex-wrap items-end justify-center gap-2" role="group" aria-label="{name(seat)}’s called sets">
			{#each ms as m, i (i)}
				<span class="flex items-end gap-px" role="img" aria-label="{m.kind === 'ankan' ? 'Concealed kan' : m.kind === 'chi' ? 'Chi' : m.kind === 'pon' ? 'Pon' : 'Kan'} of {tileName(m.tiles[1] ?? m.tiles[0])}">
					{#each meldTiles(m, seat) as t, j (j)}
						{#if t.back}
							<span class="box-border h-[30px] w-[22px] flex-none rounded-[3px] bg-linear-to-b from-[#ecbb5c] to-[#cf9136] shadow-[inset_0_0_0_1px_rgba(120,75,15,0.35)]"></span>
						{:else}
							<Tile code={t.code} size="sm" sideways={t.sideways} label="" />
						{/if}
					{/each}
				</span>
			{/each}
		</div>
	{/if}
{/snippet}

{#snippet seat(s: number)}
	<span class="inline-flex flex-col items-center gap-1">
		<Seat
			name={name(s)}
			avatarName={fullName(s)}
			colour={seatColour(seats, s)}
			count={windName(view.players[s]?.wind ?? '')[0]}
			countLabel="({windName(view.players[s]?.wind ?? '')} seat)"
			turn={playing && table.toMove.includes(s)}
			away={away(s)}
		/>
		{#if view.players[s]?.riichi}
			<span
				class="rounded-full bg-[#fbf8ef] px-2 py-0.5 text-[11px] font-bold text-[#b3261e] shadow-[0_1px_0_#c9b99d]"
				>Riichi</span
			>
		{/if}
	</span>
{/snippet}

{#snippet backs(s: number, sideways: boolean)}
	{@const n = (view.players[s]?.tiles ?? 0) + (view.players[s]?.drawn ? 1 : 0)}
	<div
		class={['flex gap-0.5', sideways && 'flex-col']}
		role="img"
		aria-label="{name(s)} has {n} tiles"
	>
		{#each { length: n }, i (i)}{@render back(sideways)}{/each}
	</div>
{/snippet}

{#snippet pond(s: number)}
	{@const tiles = (view.players[s]?.discards ?? []).filter((d) => !d.called)}
	<div class="grid grid-cols-[repeat(6,22px)] content-start gap-x-0.5 gap-y-[3px]" role="group" aria-label="{name(s)}’s discards">
		<!-- A discard comes from the hand that let it go. -->
		{#each tiles as d, i (i)}
			<span class="flex" in:arrive={{ key: `mj:${d.tile}`, from: `seat-${s}` }}>
				<Tile
					code={d.tile}
					size="sm"
					sideways={d.riichi}
					label={d.riichi ? `${tileName(d.tile)}, declaring riichi` : undefined}
				/>
			</span>
		{/each}
	</div>
{/snippet}

{#snippet result(o: Outcome)}
	<div
		class="flex w-full max-w-[420px] flex-col items-center gap-2.5 rounded-xl bg-black/28 px-4 py-3.5 text-center shadow-[inset_0_1px_3px_rgba(0,0,0,0.35)]"
		role="status"
	>
		<span class="text-[11px] font-bold tracking-wider text-leather-text uppercase">{o.round}</span>
		<span class="text-[17px] font-extrabold">{outcomeTitle(o)}</span>
		{#if o.hand}
			<div class="flex flex-wrap items-end justify-center gap-px" role="group" aria-label="Winning hand">
				{#each o.hand as t, i (i)}
					<span class={i === o.hand.length - 1 ? 'ml-2' : ''}>
						<Tile code={t} size="sm" label={i === o.hand.length - 1 ? `${tileName(t)}, the winning tile` : undefined} />
					</span>
				{/each}
				{#each o.melds ?? [] as m, i (i)}
					<span class="ml-2 flex items-end gap-px">
						{#each m.tiles as t, j (j)}<Tile code={t} size="sm" />{/each}
					</span>
				{/each}
			</div>
		{/if}
		{#if o.score}
			<ul class="m-0 flex list-none flex-wrap justify-center gap-x-3 gap-y-0.5 p-0 text-[13px] text-[#f3e9d4]">
				{#each o.score.yaku as y (y.name)}
					<li>{y.name}{#if !o.score.yakuman}&nbsp;<span class="text-leather-text">{y.han}</span>{/if}</li>
				{/each}
			</ul>
			<span class="text-[14px] font-bold">{scoreLine(o)}</span>
		{/if}
		{#if o.ura?.length}
			<span class="flex items-center gap-1.5 text-xs text-leather-text">
				Ura dora indicators
				{#each o.ura as t, i (i)}<Tile code={t} size="sm" />{/each}
			</span>
		{/if}
		{#if o.kind === 'draw' && o.tenpai}
			<span class="text-[13px] text-[#f3e9d4]">
				{#if o.tenpai.some(Boolean)}
					Ready: {order.filter((s) => o.tenpai?.[s]).map(name).join(', ')}
				{:else}
					Nobody was ready.
				{/if}
			</span>
		{/if}
		<div class="grid w-full grid-cols-4 gap-1 text-[12.5px]">
			{#each order as s (s)}
				<span class="flex flex-col">
					<span class="text-leather-text">{name(s)}</span>
					<b class="tabular-nums">{signed(o.changes[s] ?? 0)}</b>
				</span>
			{/each}
		</div>
		{#if canMove && legal.has('next')}
			<Button variant="primary" class="focus-visible:outline-white!" onclick={() => onmove('next')}>Next hand</Button>
		{:else if waitingFor.length}
			<span class="text-xs text-leather-text">Waiting for {waitingFor.join(', ')}</span>
		{/if}
	</div>
{/snippet}

{#snippet felt()}
	<div
		class="grid min-h-[560px] grid-cols-[64px_minmax(0,1fr)_64px] grid-rows-[auto_1fr_auto] gap-2 px-2 pt-[18px] pb-3.5 sm:grid-cols-[118px_minmax(0,1fr)_118px] sm:px-4"
	>
		<div class="col-start-2 flex flex-col items-center gap-2" data-origin="seat-{across}">
			{@render seat(across)}
			{@render backs(across, false)}
			{@render melds(across)}
		</div>
		{#each [left, right] as s, i (s)}
			<div
				class={[
					'row-start-2 flex flex-col items-center justify-center gap-2.5',
					i === 0 ? 'col-start-1' : 'col-start-3'
			]}
			data-origin="seat-{s}"
		>
			{@render seat(s)}
			{@render backs(s, true)}
				{@render melds(s)}
			</div>
		{/each}
		<div class="col-start-2 row-start-2 flex flex-col items-center justify-center gap-2.5">
			{#if resultShown && handOver}
				{@render result(handOver)}
			{:else}
				<div
					class="relative my-4 size-[330px] max-sm:-my-10 max-sm:scale-[0.72]"
					role="group"
					aria-label="Discards"
				>
					{#each order as s, i (s)}
						<div
							class="absolute h-[68px] w-[142px]"
							style:left={['94px', '190px', '94px', '-2px'][i]}
							style:top={['227px', '131px', '35px', '131px'][i]}
							style:transform="rotate({[0, -90, 180, 90][i]}deg)"
						>
							{@render pond(s)}
						</div>
					{/each}
					<div
						class="absolute top-[110px] left-[110px] box-border flex size-[110px] flex-col items-center justify-center gap-0.5 rounded-[10px] bg-black/28 text-center shadow-[inset_0_1px_3px_rgba(0,0,0,0.35)]"
						data-origin="wall"
					>
						{#each order as s, i (s)}
							<span
								class="absolute text-[11px] font-extrabold text-leather-text"
								style:top={i === 2 ? '5px' : i === 0 ? undefined : 'calc(50% - 7px)'}
								style:bottom={i === 0 ? '5px' : undefined}
								style:left={i === 3 ? '6px' : undefined}
								style:right={i === 1 ? '6px' : undefined}
								style:transform={i === 1 ? 'rotate(-90deg)' : i === 3 ? 'rotate(90deg)' : undefined}
								aria-hidden="true">{windName(view.players[s]?.wind ?? '')[0]}</span
							>
						{/each}
						<span class="text-base font-extrabold text-white">{view.round}</span>
						<span class="text-[11.5px] text-leather-text">{view.wall} tiles left</span>
					</div>
				</div>
			{/if}
			{#if view.phase === 'call' && view.call && !resultShown}
				<span class="rounded-full bg-black/25 px-3 py-1 text-[12.5px] font-semibold text-[#f3e9d4]">
					{name(view.call.from)} {view.call.chankan ? 'added' : 'discarded'} the {tileName(view.call.tile)}
				</span>
			{/if}
		</div>
		<div class="col-span-3 row-start-3 flex flex-col items-center gap-2.5" data-origin="seat-{me}">
			<div class="flex max-w-full flex-wrap items-end justify-center gap-x-4 gap-y-2">
				<!-- The tile you draw comes from the wall. -->
				<div
					class="flex items-end gap-[3px]"
					role="group"
					aria-label="Your hand"
					{@attach watch(
						() => (view.drawn ? view.wall : -1),
						(el, _, w) => w >= 0 && el.lastElementChild && flyFrom(el.lastElementChild, 'wall')
					)}
				>
					{#each [...view.hand.map((code) => ({ code, drawn: false })), ...(view.drawn ? [{ code: view.drawn, drawn: true }] : [])] as t, i (i)}
						{@const move = discarding ? moveFor(t.code) : ''}
						{#if move}
							<button
								type="button"
								class={[
									'cursor-pointer rounded-[5px] border-0 bg-transparent p-0 transition-transform duration-150 hover:-translate-y-2 focus-visible:-translate-y-2 focus-visible:outline-2 focus-visible:outline-offset-3 focus-visible:outline-white',
									t.drawn && 'ml-3',
									riichiMode && '-translate-y-2'
								]}
								aria-label={riichiMode
									? `Discard ${tileName(t.code)} and declare riichi`
									: `Discard ${tileName(t.code)}`}
								onclick={(e) => {
									rememberOne(`mj:${t.code}`, e.currentTarget);
									discard(t.code);
								}}
							>
								<Tile code={t.code} label="" />
							</button>
						{:else}
							<span class={t.drawn ? 'ml-3' : ''}>
								<Tile code={t.code} dim={discarding} label={t.drawn ? `${tileName(t.code)}, just drawn` : undefined} />
							</span>
						{/if}
					{/each}
				</div>
				{@render melds(me)}
			</div>
			{@render seat(me)}
		</div>
	</div>
{/snippet}

{#snippet side()}
	{#if canMove && (view.phase === 'call' || (view.phase === 'discard' && (legal.has('tsumo') || kans.length || riichiTiles.size)))}
		<div class={sideSection}>
			<h2 class="eyebrow m-0">{view.phase === 'call' ? 'Call' : 'Your options'}</h2>
			<div class="flex flex-wrap gap-2">
				{#if legal.has('ron')}
					<Button variant="primary" class="flex-1" onclick={() => onmove('ron')}>Win (ron)</Button>
				{/if}
				{#if legal.has('tsumo')}
					<Button variant="primary" class="flex-1" onclick={() => onmove('tsumo')}>Win (tsumo)</Button>
				{/if}
				{#if legal.has('pon')}
					<Button class="flex-1" onclick={() => onmove('pon')}>Pon</Button>
				{/if}
				{#if legal.has('kan')}
					<Button class="flex-1" onclick={() => onmove('kan')}>Kan</Button>
				{/if}
				{#each chis as c (c)}
					<Button class="flex-1" onclick={() => onmove(c)}>Chi {chiLabel(c)}</Button>
				{/each}
				{#each kans as [kind, code] (kind + code)}
					<Button class="flex-1" onclick={() => onmove(`${kind}:${code}`)}>
						Kan {tileName(code)}
					</Button>
				{/each}
				{#if riichiTiles.size}
					<Button
						class="flex-1"
						variant={riichiMode ? 'primary' : 'default'}
						aria-pressed={riichiMode}
						onclick={() => (riichiMode = !riichiMode)}>Declare riichi</Button
					>
				{/if}
				{#if legal.has('skip')}
					<Button class="flex-1" onclick={() => onmove('skip')}>Skip</Button>
				{/if}
			</div>
		</div>
	{/if}
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Points</h2>
			<span class={sideNote}>Riichi</span>
		</div>
		<table class="w-full border-collapse text-[13px]">
			<thead>
				<tr class="text-[11px] text-muted">
					<th scope="col" class="pb-1 text-left font-semibold">Player</th>
					<th scope="col" class="pb-1 text-left font-semibold">Seat</th>
					<th scope="col" class="pb-1 text-right font-semibold">Points</th>
				</tr>
			</thead>
			<tbody>
				{#each order as s (s)}
					<tr class={['border-t border-line-soft', s === me && 'font-bold']}>
						<td class="py-[5px]">
							<span class="inline-flex items-center gap-[7px]">
								<span class="size-2 rounded-full" style:background={seatColour(seats, s)}></span>
								{name(s)}
							</span>
						</td>
						<td class="py-[5px]">{windName(view.players[s]?.wind ?? '')}</td>
						<td class="py-[5px] text-right tabular-nums">{points(view.players[s]?.points ?? 0)}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Dora {view.indicators.length === 1 ? 'indicator' : 'indicators'}</h2>
			<span class={sideNote}>Bonus {dora.length === 1 ? 'tile' : 'tiles'}: {dora.map(tileName).join(', ')}</span>
		</div>
		<div class="flex items-center gap-2.5">
			<span class="flex gap-1.5">
				{#each view.indicators as t, i (i)}<Tile code={t} size="dora" />{/each}
			</span>
			<span class="text-[12.5px] text-muted"
				>Each {dora.map(tileName).join(' or ')} in a winning hand adds a han.</span
			>
		</div>
	</div>
	{#if view.waits.length}
		<div class={sideSection}>
			<div class="flex items-baseline justify-between">
				<h2 class="eyebrow m-0">Waiting on</h2>
				<span class={sideNote}>You’re ready</span>
			</div>
			<span class="flex flex-wrap gap-1">
				{#each view.waits as t (t)}<Tile code={t} size="sm" />{/each}
			</span>
			{#if view.furiten}
				<p class="m-0 text-xs text-muted">
					Furiten: you discarded a winning tile, or let one pass, so you can only win on your own draw.
				</p>
			{/if}
		</div>
	{/if}
	{#if view.last && !resultShown}
		<div class={sideSection}>
			<h2 class="eyebrow m-0">Last hand</h2>
			<p class="m-0 text-[13px]">
				{outcomeTitle(view.last)}{#if view.last.score}. {scoreLine(view.last)}{/if}
			</p>
		</div>
	{/if}
{/snippet}

<GameLayout {frame} label="Mahjong table" {hint} {title} {rules} table={felt} {side} />

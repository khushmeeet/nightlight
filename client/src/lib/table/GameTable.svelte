<!--
	A game in play: the seats with whose turn it is and their clocks, the
	board, and the table's own actions (draw, resign). At the end it shows
	the result and offers a rematch.
-->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { onMount } from 'svelte';
	import type { GameInfo } from '../api.ts';
	import { resultText, seatName } from '../format.ts';
	import { clockLeft, formatClock, type TableLive } from '../live.svelte.ts';
	import { myTables } from '../state.svelte.ts';
	import { panel } from '../ui.ts';
	import Avatar from '../components/Avatar.svelte';
	import Button from '../components/Button.svelte';
	import Dialog from '../components/Dialog.svelte';
	import GameArt from '../components/GameArt.svelte';
	import Notice from '../components/Notice.svelte';
	import Board from '../games/Board.svelte';

	let { live, game }: { live: TableLive; game?: GameInfo } = $props();

	let busy = $state(false);
	let error = $state('');
	let resigning = $state(false);
	let wantRematch = $state(false);
	let now = $state(performance.now());
	let wall = $state(Date.now());

	onMount(() => {
		const t = setInterval(() => {
			now = performance.now();
			wall = Date.now();
		}, 200);
		return () => clearInterval(t);
	});

	const st = $derived(live.state);
	const seats = $derived(st?.seats ?? []);
	const playing = $derived(live.phase === 'playing');
	const finished = $derived(live.phase === 'finished');
	// A bot plays on for a player who resigned from a bigger game; the seat's
	// turns are no longer theirs. (One who drops out gets the seat back on
	// coming back, so a player here with a bot on their seat has resigned.)
	const resigned = $derived(
		playing && !!seats.find((s) => s.seat === live.seat)?.botPlaying
	);
	const myTurn = $derived(playing && !resigned && !!st?.toMove.includes(live.seat));
	const canMove = $derived(
		myTurn && !busy && live.status === 'open' && (st?.legal.length ?? 0) > 0
	);
	const name = (s: number) => {
		if (s === live.seat) return 'You';
		const x = seats.find((y) => y.seat === s);
		return x ? seatName(x) : `Seat ${s + 1}`;
	};

	const turnText = $derived.by(() => {
		if (!st) return '';
		if (finished) return 'Game over';
		if (resigned) return 'You resigned. A bot plays your seat.';
		if (myTurn) return st.toMove.length > 1 ? 'Your move, with the others' : 'Your move';
		if (st.toMove.length === 1) return `${name(st.toMove[0])}’s turn`;
		return 'Waiting for the others';
	});
	const result = $derived(st?.result ? resultText(st.result, seats, live.seat) : null);
	const iWon = $derived(!!st?.result?.winners.includes(live.seat));

	// Moves the server refused are shown until the next position arrives.
	$effect(() => {
		void st?.v;
		error = '';
	});

	// Asked for a rematch: go there once the server has made it.
	$effect(() => {
		if (wantRematch && live.rematch) void goto(resolve('/t/[slug]', { slug: live.rematch.slug }));
	});

	async function act(fn: () => Promise<unknown>) {
		busy = true;
		error = '';
		try {
			await fn();
		} catch (e) {
			error = e instanceof Error ? e.message : 'That did not work.';
		} finally {
			busy = false;
		}
	}

	const move = (m: string) => act(() => live.move(m));
	const resign = () => {
		resigning = false;
		return act(() => live.send('resign'));
	};
	const offerDraw = () => act(() => live.send('offer-draw'));
	const answerDraw = (accept: boolean) => act(() => live.send('answer-draw', { accept }));
	const claim = (seat: number) => act(() => live.send('claim', { seat }));
	const rematch = () => {
		if (live.rematch) return goto(resolve('/t/[slug]', { slug: live.rematch.slug }));
		wantRematch = true;
		return act(() => live.send('rematch')).then(() => void myTables.refresh());
	};

	const drawOpen = $derived(live.draw);
	const drawFromMe = $derived(drawOpen?.from === live.seat);
	const away = $derived(
		Object.entries(live.away)
			.map(([seat, a]) => ({ seat: Number(seat), ...a }))
			.filter((a) => a.seat !== live.seat)
	);
	const anyBots = $derived(seats.some((s) => s.kind === 'bot' || s.botPlaying));
	const canOfferDraw = $derived(playing && !!game?.draws && !drawOpen && !anyBots && seats.length > 1);

	const heldFor = (until?: number) => {
		if (!until) return '';
		const s = Math.max(0, Math.ceil((until - wall) / 1000));
		return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
	};
</script>

<main class="mx-auto flex w-full max-w-[1072px] flex-col gap-4 px-4 pt-[18px] pb-9">
	<div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2.5">
		<div class="flex items-center gap-3">
			<GameArt game={live.game} variant="stub" />
			<div class="flex flex-col gap-0.5">
				<h1 class="m-0 text-xl font-bold tracking-[-0.015em]">{game?.name ?? live.game}</h1>
				<span
					class={['text-[13px] font-semibold', myTurn ? 'text-green-dark' : 'text-muted']}
					role="status">{turnText}</span
				>
			</div>
		</div>
		<div class="flex flex-wrap gap-2">
			{#if playing}
				{#if canOfferDraw}
					<Button disabled={busy} onclick={offerDraw}>Offer a draw</Button>
				{/if}
				{#if resigned}
					<Button href={resolve('/')}>Back to the games</Button>
				{:else}
					<Button disabled={busy} onclick={() => (resigning = true)}>Resign</Button>
				{/if}
			{:else}
				<Button href={resolve('/')}>Back to the games</Button>
			{/if}
		</div>
	</div>

	{#if live.notice}<Notice tone="warn">{live.notice}</Notice>{/if}
	{#if error}<Notice>{error}</Notice>{/if}

	{#if drawOpen && playing}
		<div
			class="flex flex-wrap items-center gap-2 rounded-xl border border-blue-line bg-blue-mist px-3.5 py-2.5 text-[13px]"
			role="status"
		>
			<span class="mr-auto">
				{drawFromMe ? 'You offered a draw. Waiting for an answer.' : `${name(drawOpen.from)} offers a draw.`}
			</span>
			{#if !drawFromMe}
				<Button size="sm" disabled={busy} onclick={() => answerDraw(false)}>Decline</Button>
				<Button size="sm" variant="primary" disabled={busy} onclick={() => answerDraw(true)}
					>Accept draw</Button
				>
			{/if}
		</div>
	{/if}

	{#each away as a (a.seat)}
		{#if playing}
			<div
				class="flex flex-wrap items-center gap-2 rounded-xl border border-line-mid bg-card px-3.5 py-2.5 text-[13px]"
				role="status"
			>
				<span class="mr-auto">
					{#if a.claimable}
						{name(a.seat)} hasn’t come back.
					{:else if a.heldUntil}
						{name(a.seat)} dropped out. Their seat is held for {heldFor(a.heldUntil)}.
					{:else}
						{name(a.seat)} isn’t here right now.
					{/if}
				</span>
				{#if a.claimable}
					<Button size="sm" variant="primary" disabled={busy} onclick={() => claim(a.seat)}
						>Claim the win</Button
					>
				{/if}
			</div>
		{/if}
	{/each}

	{#if finished && result}
		<section
			class="flex flex-wrap items-center gap-4 rounded-xl border border-leather-line bg-linear-to-b from-[#2f7d4c] to-leather px-[18px] py-4 text-leather-text-hi shadow-leather"
			aria-labelledby="gt-result"
		>
			<div class="mr-auto flex flex-col gap-0.5">
				<h2 id="gt-result" class="m-0 text-lg font-bold text-white">
					{result.title}{result.detail ? ` ${result.detail}` : ''}
				</h2>
				<span class="text-[13px] text-leather-text">
					{#if live.rematch && !wantRematch}
						{name(live.rematch.from)} started a rematch.
					{:else if iWon}
						Well played.
					{:else}
						Rematch to play the same people again.
					{/if}
				</span>
			</div>
			{#if st?.result?.scores}
				<dl class="m-0 flex gap-4 text-[13px]">
					{#each st.result.scores as score, s (s)}
						<div class="flex flex-col items-center">
							<dt class="text-leather-text">{name(s)}</dt>
							<dd class="m-0 text-base font-bold tabular-nums text-white">{score}</dd>
						</div>
					{/each}
				</dl>
			{/if}
			<Button variant="go" disabled={busy} onclick={rematch}>
				{live.rematch ? 'Join the rematch' : 'Rematch'}
			</Button>
		</section>
	{/if}

	<!-- Seats: whose turn, clocks, who has dropped out -->
	<ul class="m-0 flex list-none flex-wrap gap-2 p-0" aria-label="Players">
		{#each seats as s (s.seat)}
			{@const turn = playing && !!st?.toMove.includes(s.seat)}
			{@const ms = live.clock ? clockLeft(live.clock, s.seat, now) : null}
			<li
				class={[
					'flex items-center gap-2.5 rounded-xl border bg-white px-3 py-2 shadow-panel',
					turn ? 'border-green ring-2 ring-green/25' : 'border-line',
					st?.result?.winners.includes(s.seat) && 'border-[#e9b83a] ring-2 ring-[#e9b83a]/30'
				]}
			>
				<Avatar
					name={seatName(s)}
					colour={s.kind === 'bot' ? '#8a8276' : s.colour || '#7a6a58'}
					size={28}
					online={s.kind === 'bot' ? undefined : s.connected}
				/>
				<span class="flex flex-col leading-tight">
					<span class="text-[13px] font-semibold">
						{s.seat === live.seat ? `${seatName(s)} (you)` : seatName(s)}
					</span>
					<span class="text-[11.5px] text-muted">
						{#if finished && st?.result}
							{st.result.winners.includes(s.seat)
								? 'Won'
								: st.result.winners.length
									? s.kind === 'bot'
										? 'Bot'
										: 'Played'
									: 'Draw'}
						{:else if s.botPlaying}
							A bot is playing for them
						{:else if s.kind === 'bot'}
							Bot
						{:else if turn}
							To move
						{:else if !s.connected}
							Away
						{:else}
							Waiting
						{/if}
					</span>
				</span>
				{#if ms !== null}
					<span
						class={[
							'ml-1 rounded-md px-1.5 py-0.5 font-mono text-[13px] font-semibold tabular-nums',
							turn ? 'bg-ink text-white' : 'bg-sand text-ink-soft',
							ms < 20_000 && turn && 'bg-danger!'
						]}
						aria-label="{formatClock(ms)} left">{formatClock(ms)}</span
					>
				{/if}
			</li>
		{/each}
	</ul>

	<section class="{panel} px-3 py-5 sm:px-5" aria-label="Board">
		{#if st}
			<Board game={live.game} table={st} {seats} me={live.seat} {canMove} onmove={move} />
		{:else}
			<p class="m-0 py-6 text-center text-[13px] text-muted">Setting up the board…</p>
		{/if}
	</section>
</main>

{#if resigning}
	<Dialog title="Resign this game?" width={400} onclose={() => (resigning = false)}>
		<p class="m-0 px-[18px] py-3.5 text-[13px] text-ink-soft">
			{seats.length > 2
				? 'A bot plays the rest of the game for you.'
				: 'The game ends, and the other player wins.'}
		</p>
		{#snippet footer()}
			<Button onclick={() => (resigning = false)}>Keep playing</Button>
			<Button variant="danger" data-autofocus onclick={resign}>Resign</Button>
		{/snippet}
	</Dialog>
{/if}

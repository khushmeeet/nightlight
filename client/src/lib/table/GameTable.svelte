<!--
	A game in play. A top bar names the game and the people at the table,
	with the table's link and a way out; below it the board, beside a
	side panel that says whose turn it is and holds the table's own
	actions (draw, resign). At the end it shows the result and offers a
	rematch.
-->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { onMount, untrack } from 'svelte';
	import type { GameInfo, Setup } from '../api.ts';
	import {
		bareLink,
		firstName,
		listNames,
		outOfGame,
		resultText,
		seatName,
		tableLink
	} from '../format.ts';
	import { clockLeft, type TableLive } from '../live.svelte.ts';
	import { sfx, sound } from '../sound.svelte.ts';
	import { myTables } from '../state.svelte.ts';
	import { sideSection } from '../ui.ts';
	import { artFor } from '../components/gameArt.ts';
	import Button from '../components/Button.svelte';
	import CopyButton from '../components/CopyButton.svelte';
	import Dialog from '../components/Dialog.svelte';
	import GameArt from '../components/GameArt.svelte';
	import Icon from '../components/Icon.svelte';
	import Notice from '../components/Notice.svelte';
	import Board from '../games/Board.svelte';
	import { subtitleFor } from '../games/subtitles.ts';
	import { freeFormMove, type Frame } from '../games/types.ts';

	let { live, game, setup }: { live: TableLive; game?: GameInfo; setup?: Setup } = $props();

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
	// A bot plays on for a player who resigned from a bigger game, and a
	// player who left a game that played on without them is out of it:
	// either way the seat's turns are no longer theirs.
	const mySeat = $derived(seats.find((s) => s.seat === live.seat));
	const iLeft = $derived(playing && !!mySeat?.out);
	const resigned = $derived(playing && (!!mySeat?.botPlaying || iLeft));
	const sittingOut = $derived(playing ? outOfGame(mySeat) : null);
	const myTurn = $derived(playing && !resigned && !!st?.toMove.includes(live.seat));
	const canMove = $derived(
		myTurn && !busy && live.status === 'open' && (st?.legal.length ?? 0) > 0
	);
	const name = (s: number) => {
		if (s === live.seat) return 'You';
		const x = seats.find((y) => y.seat === s);
		return x ? firstName(seatName(x)) : `Seat ${s + 1}`;
	};

	const result = $derived(st?.result ? resultText(st.result, seats, live.seat) : null);
	const iWon = $derived(!!st?.result?.winners.includes(live.seat));

	// Board games speak of moves; card and dice games of turns.
	const boardGames = new Set(['chess', 'checkers', 'four-in-a-row']);
	const turnText = $derived.by(() => {
		if (!st) return '';
		if (finished) return result ? `${result.title}${result.detail ? ` ${result.detail}` : ''}` : 'Game over';
		if (sittingOut) return sittingOut.title;
		if (myTurn) {
			if (st.toMove.length > 1) return 'Your turn, with the others';
			return boardGames.has(live.game) ? 'Your move' : 'Your turn';
		}
		if (st.toMove.length === 1) return `${name(st.toMove[0])}’s turn`;
		return 'Waiting for the others';
	});
	const turnDetail = (hint?: string) => {
		if (finished) return iWon ? 'Well played.' : 'Rematch to play the same people again.';
		if (sittingOut) return sittingOut.detail;
		if (hint) return hint;
		if (!myTurn && st?.toMove.length === 1) return `Waiting for ${name(st.toMove[0])} to move.`;
		return '';
	};

	// The table speaks up when it wants you. Your turn chimes only after a
	// wait, so a quick back-and-forth (with a bot, say) stays quiet; the
	// end of the game chimes as won, lost or drawn, after the last move is
	// heard; an offer of a draw or a rematch chimes too.
	let wasMyTurn: boolean | undefined;
	let waitingSince = 0;
	$effect(() => {
		const mine = myTurn;
		untrack(() => {
			const now = performance.now();
			if (wasMyTurn === false && mine && seats.length > 1 && now - waitingSince > 5000) sfx.turn(250);
			if (!mine && wasMyTurn !== false) waitingSince = now;
			wasMyTurn = mine;
		});
	});
	let wasPlaying: boolean | undefined;
	$effect(() => {
		const done = finished;
		const res = st?.result;
		untrack(() => {
			if (wasPlaying && done && res) {
				if (iWon) sfx.win(450);
				else if (!mySeat || !res.winners.length || res.reason === 'draw') sfx.drawn(450);
				else sfx.lose(450);
			}
			wasPlaying = playing;
		});
	});
	$effect(() => {
		if (live.draw && live.draw.from !== live.seat) untrack(() => sfx.ask());
	});
	$effect(() => {
		if (live.rematch && live.rematch.from !== live.seat) untrack(() => sfx.ask());
	});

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

	const move = (m: string) => {
		if (import.meta.env.DEV && st && !st.legal.includes(m) && !freeFormMove(m)) {
			// A board bug: the server will only refuse it.
			console.error('Move not offered by the server', m, st.legal);
		}
		return act(() => live.move(m));
	};
	const resign = () => {
		resigning = false;
		return act(() => live.send('resign'));
	};
	const offerDraw = () => act(() => live.send('offer-draw'));
	const answerDraw = (accept: boolean) => act(() => live.send('answer-draw', { accept }));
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
			.filter((a) => a.seat !== live.seat && !seats.find((s) => s.seat === a.seat)?.out)
	);
	/** Who is away, without the countdown, for the status region. */
	const awayNews = $derived(
		away
			.map((a) =>
				a.heldUntil
					? `${name(a.seat)} dropped out, and leaves the game if they aren’t back soon.`
					: `${name(a.seat)} isn’t here right now.`
			)
			.join(' ')
	);
	const leftGame = $derived(seats.filter((s) => s.out && s.seat !== live.seat));
	const botsFor = $derived(seats.filter((s) => s.botPlaying && s.seat !== live.seat));
	const anyBots = $derived(seats.some((s) => s.kind === 'bot' || s.botPlaying));
	const canOfferDraw = $derived(playing && !!game?.draws && !drawOpen && !anyBots && seats.length > 1);

	const heldFor = (until?: number) => {
		if (!until) return '';
		const s = Math.max(0, Math.ceil((until - wall) / 1000));
		return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
	};

	/** Each seat's clock, by seat number. */
	const clocks = $derived.by(() => {
		const out: (number | null)[] = [];
		for (const s of seats) out[s.seat] = live.clock ? clockLeft(live.clock, s.seat, now) : null;
		return out;
	});

	// The top bar: "Chess with Theo", "Live · 5 min + 3 s · you play White".
	const others = $derived(
		seats.filter((s) => s.seat !== live.seat && s.kind !== 'open').map((s) => firstName(seatName(s)))
	);
	const gameName = $derived(game?.name ?? live.game);
	const title = $derived(others.length ? `${gameName} with ${listNames(others)}` : gameName);
	const timeControl = $derived.by(() => {
		const c = setup?.clock;
		if (!c) return '';
		const mins = c.initial / 60;
		const base = Number.isInteger(mins) ? `${mins} min` : `${mins.toFixed(1)} min`;
		return c.increment ? `${base} + ${c.increment} s` : base;
	});
	const subtitle = $derived(
		[
			setup?.pace === 'slow' ? 'Slow' : 'Live',
			timeControl,
			st ? subtitleFor(live.game, st.view, live.seat) : ''
		]
			.filter(Boolean)
			.join(' · ')
	);
	const link = $derived(tableLink(live.slug));
	const linkShown = $derived(bareLink(link));
	const linkBase = $derived(linkShown.slice(0, linkShown.length - live.slug.length));

	/** The table's settings, after the game's own rules. */
	const tableRows = $derived.by(() => {
		const rows: [string, string][] = [];
		if (timeControl) rows.push(['Time control', timeControl]);
		if (setup?.pace === 'slow') rows.push(['Pace', 'Slow, over days']);
		const people = seats.filter((s) => s.kind !== 'open');
		rows.push([
			'Players',
			listNames(
				people
					.sort((a, b) => Number(b.seat === live.seat) - Number(a.seat === live.seat))
					.map((s) => (s.seat === live.seat ? 'You' : firstName(seatName(s))))
			)
		]);
		return rows;
	});
</script>

{#snippet status(hint?: string, title?: string)}
	{@const detail = turnDetail(hint)}
	<div class="flex items-start gap-2.5 border-t border-line-soft px-3.5 py-3 first:border-t-0">
		<span
			aria-hidden="true"
			class={[
				'mt-1.5 size-2 flex-none rounded-full',
				finished
					? iWon
						? 'bg-[#e9b83a] shadow-[0_0_0_3px_rgba(233,184,58,0.25)]'
						: 'bg-line-deep'
					: myTurn
						? 'bg-online shadow-[0_0_0_3px_rgba(63,174,111,0.2)]'
						: 'bg-line-deep shadow-[0_0_0_3px_rgba(201,185,157,0.2)]'
			]}
		></span>
		<div class="flex min-w-0 flex-col gap-0.5" role="status">
			<span class="text-[15px] font-bold">{(myTurn && title) || turnText}</span>
			{#if detail}<span class="text-[12.5px] text-muted">{detail}</span>{/if}
		</div>
	</div>
	{#if live.notice || error}
		<div class={sideSection}>
			{#if live.notice}<Notice tone="warn">{live.notice}</Notice>{/if}
			{#if error}<Notice>{error}</Notice>{/if}
		</div>
	{/if}
	{#if drawOpen && playing}
		<div class="{sideSection} bg-blue-mist" role="status">
			<span class="text-[13px]">
				{drawFromMe ? 'You offered a draw. Waiting for an answer.' : `${name(drawOpen.from)} offers a draw.`}
			</span>
			{#if !drawFromMe}
				<div class="flex gap-2">
					<Button class="flex-1" disabled={busy} onclick={() => answerDraw(false)}>Decline</Button>
					<Button class="flex-1" variant="primary" disabled={busy} onclick={() => answerDraw(true)}
						>Accept draw</Button
					>
				</div>
			{/if}
		</div>
	{/if}
	<!-- Says who dropped out, once. It is always there and holds no
	     countdown, so screen readers announce each change and not every tick. -->
	<span class="visually-hidden" role="status">{playing ? awayNews : ''}</span>
	{#if playing}
		{#each away as a (a.seat)}
			<div class={sideSection}>
				<span class="text-[13px]">
					{#if a.heldUntil}
						{name(a.seat)} dropped out. If they aren’t back in
						<span class="tabular-nums">{heldFor(a.heldUntil)}</span>, they leave the game.
					{:else}
						{name(a.seat)} isn’t here right now.
					{/if}
				</span>
			</div>
		{/each}
		{#if iLeft}
			<div class={sideSection} role="status">
				<span class="text-[13px] text-muted"
					>You were away too long, so the game went on without you. You can still watch.</span
				>
			</div>
		{/if}
		{#if leftGame.length}
			<div class={sideSection}>
				<span class="text-[13px] text-muted">
					{listNames(leftGame.map((s) => firstName(seatName(s))))}
					left, so the game goes on without them.
				</span>
			</div>
		{/if}
		{#if botsFor.length}
			<div class={sideSection}>
				<span class="text-[13px] text-muted">
					{listNames(botsFor.map((s) => firstName(seatName(s))))}
					{botsFor.length === 1 ? 'resigned, so a bot plays their seat.' : 'resigned, so bots play their seats.'}
				</span>
			</div>
		{/if}
	{/if}
{/snippet}

{#snippet actions()}
	{#if playing && !resigned}
		<div class={sideSection}>
			<div class="flex gap-2">
				{#if canOfferDraw}
					<Button class="flex-1" disabled={busy} onclick={offerDraw}>Offer draw</Button>
				{/if}
				<Button class="flex-1" variant="dangerText" disabled={busy} onclick={() => (resigning = true)}
					>Resign</Button
				>
			</div>
		</div>
	{/if}
{/snippet}

{#snippet info(rows: [string, string][])}
	<div class={sideSection}>
		{#each [...rows, ...tableRows] as [label, value] (label)}
			<div class="flex justify-between gap-2 text-[13px]">
				<span class="text-muted">{label}</span>
				<span class="text-right">{value}</span>
			</div>
		{/each}
	</div>
{/snippet}

<main
	class="mx-auto flex w-full max-w-[1072px] flex-col gap-3.5 px-4 pt-4 pb-8 has-[[data-surface=page]]:max-w-[972px]"
>
	<div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2.5">
		<div class="flex min-w-0 items-center gap-3">
			<a
				href={resolve('/')}
				class="-ml-1 inline-flex items-center gap-1 rounded-md py-1 pr-2 pl-1 text-[13px] text-muted no-underline hover:bg-sand hover:text-ink"
			>
				<Icon name="chevron" stroke={2.2} />Games
			</a>
			<span class="h-7 w-px flex-none bg-line" aria-hidden="true"></span>
			<span
				class="inline-flex size-10 flex-none overflow-hidden rounded-[9px] border border-line shadow-panel"
				style:background={artFor(live.game).background}
				aria-hidden="true"
			>
				<GameArt game={live.game} variant="icon" class="block" />
			</span>
			<div class="flex min-w-0 flex-col gap-px">
				<h1 class="m-0 truncate text-[17px] font-bold tracking-[-0.01em]">{title}</h1>
				<span class="truncate text-[12.5px] text-muted">{subtitle}</span>
			</div>
		</div>
		<div class="flex max-w-full min-w-0 flex-wrap items-stretch gap-2">
			<div class="mb-px flex max-w-full min-w-0 items-stretch" role="group" aria-label="Table link">
				<span
					class="flex min-w-0 items-center gap-[7px] rounded-l-lg border border-r-0 border-line-strong border-t-line-deep bg-white px-2.5 text-[13px] inset-shadow-field"
				>
					<Icon name="link" stroke={2.2} class="flex-none text-faint" />
					<span class="truncate"><span class="text-muted">{linkBase}</span>{live.slug}</span>
				</span>
				<CopyButton
					text={link}
					size="md"
					class="mb-0! min-w-[74px] rounded-l-none! shadow-[inset_0_1px_0_#fff]!"
				/>
			</div>
			<Button
				class="px-2.5!"
				aria-label="Sound"
				aria-pressed={sound.on}
				title={sound.on ? 'Sound on' : 'Sound off'}
				onclick={() => sound.toggle()}
			>
				<Icon name={sound.on ? 'sound' : 'muted'} size={16} stroke={2} />
			</Button>
			<Button href={resolve('/')}>Leave table</Button>
		</div>
	</div>

	{#if finished && result}
		<section
			class="flex flex-wrap items-center gap-4 rounded-[14px] border border-leather-line bg-linear-to-b from-[#2f7d4c] to-leather px-[18px] py-4 text-leather-text-hi shadow-leather"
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

	{#if st}
		{@const frame = { status, actions, info, clocks } satisfies Frame}
		<Board game={live.game} table={st} {seats} me={live.seat} {canMove} onmove={move} {frame} />
	{:else}
		<p class="m-0 py-6 text-center text-[13px] text-muted">Setting up the board…</p>
	{/if}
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

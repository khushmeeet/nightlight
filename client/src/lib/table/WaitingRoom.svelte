<!--
	The waiting room: seats filling up, ready flags, the settings and the
	link to share. The host starts the game once everyone is ready, and can
	take back the seat of someone who isn't coming; the others say when they
	are ready, or leave.
-->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api, ApiError, guestTokens, type GameInfo, type SeatInfo } from '../api.ts';
	import { bareLink, listNames, plural, seatName, setupRows, tableLink } from '../format.ts';
	import type { TableLive } from '../live.svelte.ts';
	import { myTables } from '../state.svelte.ts';
	import { panel, panelHead } from '../ui.ts';
	import Button from '../components/Button.svelte';
	import CopyButton from '../components/CopyButton.svelte';
	import Dialog from '../components/Dialog.svelte';
	import GameArt from '../components/GameArt.svelte';
	import Notice from '../components/Notice.svelte';
	import SeatList from './SeatList.svelte';

	let { live, game }: { live: TableLive; game?: GameInfo } = $props();

	let busy = $state(false);
	let error = $state('');
	let confirming = $state(false);
	let removing = $state<SeatInfo | null>(null);

	const lobby = $derived(live.lobby);
	const me = $derived(lobby?.seats.find((s) => s.seat === live.seat));
	const seated = $derived(lobby?.seats.filter((s) => s.kind !== 'open').length ?? 0);
	const link = $derived(tableLink(live.slug));
	const notReady = $derived(
		lobby?.seats.filter((s) => (s.kind === 'member' || s.kind === 'guest') && !s.host && !s.ready) ??
			[]
	);

	const status = $derived.by(() => {
		if (!lobby) return '';
		if (lobby.canStart) {
			return lobby.openSeats > 0
				? `Ready to start. ${plural(lobby.openSeats, 'empty seat')} will get bots.`
				: 'Everyone’s ready.';
		}
		if (notReady.length) return `Waiting for ${listNames(notReady.map(seatName))} to get ready.`;
		if (lobby.openSeats > 0) return `Waiting for ${plural(lobby.openSeats, 'more player')}.`;
		return '';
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

	const toggleReady = () => act(() => live.send(me?.ready ? 'unready' : 'ready'));
	const start = () => act(() => live.send('start'));
	const remove = (s: SeatInfo) =>
		act(async () => {
			removing = null;
			await api.removePlayer(live.slug, s.seat, s.name ?? '');
		});
	const leave = () =>
		act(async () => {
			live.leaving();
			try {
				await api.leaveTable(live.slug);
			} catch (e) {
				live.leaving(false);
				throw e;
			}
			live.stop();
			guestTokens.remove(live.slug);
			void myTables.refresh();
			await goto(resolve('/'));
		});
	const cancel = () =>
		act(async () => {
			confirming = false;
			live.leaving();
			try {
				await api.cancelTable(live.slug);
			} catch (e) {
				if (!(e instanceof ApiError) || e.status !== 404) {
					live.leaving(false);
					throw e;
				}
			}
			live.stop();
			guestTokens.remove(live.slug);
			void myTables.refresh();
			await goto(resolve('/'));
		});
</script>

<main class="mx-auto flex w-full max-w-[1072px] flex-col gap-4 px-4 pt-[18px] pb-9">
	<div class="flex flex-wrap items-center gap-3">
		<GameArt game={live.game} variant="stub" />
		<div class="flex flex-col gap-0.5">
			<h1 class="m-0 text-xl font-bold tracking-[-0.015em]">{game?.name ?? live.game}</h1>
			<span class="text-[13px] text-muted">
				Waiting room{lobby ? ` · ${seated} of ${plural(lobby.seats.length, 'seat')} taken` : ''}
			</span>
		</div>
	</div>

	{#if error}<Notice>{error}</Notice>{/if}

	<div class="flex flex-wrap items-start gap-4">
		<section class="{panel} min-w-0 flex-[999_1_540px]" aria-labelledby="wr-seats">
			<div class="{panelHead} flex flex-col gap-px rounded-t-[11px] px-3.5 py-3">
				<h2 id="wr-seats" class="m-0 text-base font-bold">Seats</h2>
				<span class="text-[12.5px] text-muted">
					{live.host ? 'Start when everyone’s ready.' : 'The host starts the game.'}
				</span>
			</div>
			{#if lobby}
				<SeatList
					seats={lobby.seats}
					me={live.seat}
					lobby
					fillWithBots={lobby.setup.fillWithBots}
					onremove={live.host ? (s: SeatInfo) => (removing = s) : undefined}
				/>
			{:else}
				<p class="m-0 px-3.5 py-6 text-center text-[13px] text-muted">Connecting…</p>
			{/if}
			<div
				class="flex flex-wrap items-center justify-end gap-2 rounded-b-[11px] border-t border-line-soft bg-cream px-3.5 py-3"
			>
				<span class="mr-auto text-[13px] text-ink-soft" role="status">{status}</span>
				{#if live.host}
					<Button disabled={busy} onclick={() => (confirming = true)}>Cancel table</Button>
					<Button variant="go" disabled={busy || !lobby?.canStart} onclick={start}>Start game</Button>
				{:else}
					<Button disabled={busy} onclick={leave}>Leave table</Button>
					<Button variant={me?.ready ? 'default' : 'go'} disabled={busy || !lobby} onclick={toggleReady}>
						{me?.ready ? 'Not ready' : 'I’m ready'}
					</Button>
				{/if}
			</div>
		</section>

		<aside class="{panel} flex min-w-0 flex-[1_1_260px] flex-col" aria-labelledby="wr-settings">
			<h2 id="wr-settings" class="eyebrow m-0 px-3.5 pt-3.5 pb-1.5">Settings</h2>
			{#if lobby}
				<dl class="m-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 px-3.5 pb-3.5 text-[13px]">
					{#each setupRows(game, lobby.setup) as [k, v] (k)}
						<dt class="text-muted">{k}</dt>
						<dd class="m-0">{v}</dd>
					{/each}
				</dl>
			{/if}
			<div class="flex flex-col gap-1.5 rounded-b-[11px] border-t border-line-soft bg-cream px-3.5 pt-3 pb-3.5">
				<span class="text-xs text-muted">Anyone with the link can take a seat</span>
				<div class="flex items-center gap-2">
					<span class="min-w-0 flex-1 truncate font-mono text-[12.5px]">{bareLink(link)}</span>
					<CopyButton text={link} />
				</div>
			</div>
		</aside>
	</div>
</main>

{#if confirming}
	<Dialog title="Cancel this table?" width={400} onclose={() => (confirming = false)}>
		<p class="m-0 px-[18px] py-3.5 text-[13px] text-ink-soft">
			Everyone at it is sent back to the games, and the link stops working.
		</p>
		{#snippet footer()}
			<Button onclick={() => (confirming = false)}>Keep it</Button>
			<Button variant="danger" data-autofocus onclick={cancel}>Cancel table</Button>
		{/snippet}
	</Dialog>
{/if}

{#if removing}
	{@const s = removing}
	<Dialog title="Remove {seatName(s)}?" width={400} onclose={() => (removing = null)}>
		<p class="m-0 px-[18px] py-3.5 text-[13px] text-ink-soft">
			They can join again with the link.
			{lobby?.setup.fillWithBots
				? 'If nobody takes the seat, a bot will.'
				: 'You can’t start until someone takes the seat.'}
		</p>
		{#snippet footer()}
			<Button onclick={() => (removing = null)}>Keep them</Button>
			<Button variant="danger" data-autofocus onclick={() => remove(s)}>Remove</Button>
		{/snippet}
	</Dialog>
{/if}

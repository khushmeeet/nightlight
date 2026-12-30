<!--
	A table's link. Without a seat it shows the join card; with one it
	connects live and shows the waiting room, then the game. A table that
	is gone, closed, or open in another tab says so.
-->
<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { untrack } from 'svelte';
	import { api, ApiError, type TableSummary } from '#lib/api.ts';
	import { TableLive } from '#lib/live.svelte.ts';
	import { games, myTables, session } from '#lib/state.svelte.ts';
	import Button from '#lib/components/Button.svelte';
	import Card from '#lib/components/Card.svelte';
	import GameTable from '#lib/table/GameTable.svelte';
	import JoinTable from '#lib/table/JoinTable.svelte';
	import WaitingRoom from '#lib/table/WaitingRoom.svelte';

	const slug = $derived(page.params.slug ?? '');

	let summary = $state<TableSummary | null>(null);
	let failed = $state<{ title: string; message: string } | null>(null);
	let live = $state<TableLive | null>(null);

	$effect(() => {
		if (!session.ready) return;
		const s = slug;
		untrack(() => void open(s));
		return () => {
			untrack(() => live?.stop());
			live = null;
		};
	});

	async function open(s: string) {
		summary = null;
		failed = null;
		void games.load();
		try {
			const t = await api.table(s);
			if (s !== slug) return;
			summary = t;
			if (t.yourSeat !== undefined && t.yourSeat !== null) connect(s);
		} catch (e) {
			if (s !== slug) return;
			failed =
				e instanceof ApiError && e.status === 404
					? {
							title: 'Table not found',
							message:
								'Check the code or link. If it’s right, the table has closed: a table closes a little while after its game ends.'
						}
					: {
							title: 'Can’t open this table',
							message: e instanceof Error ? e.message : 'Something went wrong.'
						};
		}
	}

	function connect(s: string) {
		live?.stop();
		const l = new TableLive(s);
		live = l;
		l.start();
	}

	function joined() {
		void myTables.refresh();
		connect(slug);
	}

	const game = $derived(games.value?.find((g) => g.id === (live?.game || summary?.game)));
	const title = $derived(game ? `${game.name} · Nightlight` : 'Table · Nightlight');
</script>

<svelte:head><title>{title}</title></svelte:head>

{#if live?.status === 'reconnecting'}
	<div class="sticky top-0 z-30 flex justify-center px-4 pt-2" role="status">
		<span
			class="inline-flex items-center gap-2 rounded-full border border-line-mid bg-card px-3 py-1 text-[13px] font-semibold text-ink-soft shadow-lift"
		>
			<span class="size-2 animate-pulse rounded-full bg-amber"></span>Reconnecting…
		</span>
	</div>
{/if}

{#if failed}
	<main class="flex flex-1 items-start justify-center px-4 pt-10 pb-12">
		<Card title={failed.title}>
			<p class="m-0 text-[13px] text-ink-soft">{failed.message}</p>
			{#snippet footer()}
				<Button href={resolve('/')} variant="primary">Go to the games</Button>
			{/snippet}
		</Card>
	</main>
{:else if live?.closed}
	<main class="flex flex-1 items-start justify-center px-4 pt-10 pb-12">
		{#if live.closed.reason === 'replaced'}
			<Card title="Open somewhere else">
				<p class="m-0 text-[13px] text-ink-soft">{live.closed.message}</p>
				{#snippet footer()}
					<Button href={resolve('/')}>Go to the games</Button>
					<Button variant="primary" onclick={() => live?.resume()}>Play here instead</Button>
				{/snippet}
			</Card>
		{:else}
			<Card
				title={live.closed.reason === 'removed'
					? 'You’re no longer at this table'
					: 'This table has closed'}
			>
				<p class="m-0 text-[13px] text-ink-soft">{live.closed.message}</p>
				{#snippet footer()}
					<Button href={resolve('/')} variant="primary">Go to the games</Button>
				{/snippet}
			</Card>
		{/if}
	</main>
{:else if live && live.phase === 'lobby' && live.lobby}
	<WaitingRoom {live} {game} />
{:else if live && (live.phase === 'playing' || live.phase === 'finished') && live.state}
	<GameTable {live} {game} setup={summary?.setup ?? live.lobby?.setup} />
{:else if summary && !live}
	<main class="flex flex-1 items-start justify-center px-4 pt-10 pb-12">
		<JoinTable table={summary} {game} onjoined={joined} />
	</main>
{:else}
	<main class="flex flex-1 items-start justify-center px-4 pt-16 pb-12">
		<p class="m-0 text-[13px] text-muted" role="status">Opening the table…</p>
	</main>
{/if}

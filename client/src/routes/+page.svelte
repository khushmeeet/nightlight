<!--
	Home: the profile panel, invites waiting for you, Your games, and the
	game grid with Play now and Invite. A first-time visitor without an
	account sees the intro first.
-->
<script lang="ts">
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api, ApiError, keepGuestToken, type GameInfo, type Invite, type TableSummary } from '#lib/api.ts';
	import { ago, deadlineText, firstName, listNames, otherPlayers, playersLabel, seatName } from '#lib/format.ts';
	import { friends, games, invites, myTables, session } from '#lib/state.svelte.ts';
	import Button from '#lib/components/Button.svelte';
	import GameCard from '#lib/components/GameCard.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import InviteDialog from '#lib/components/InviteDialog.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import ProfilePanel from '#lib/components/ProfilePanel.svelte';
	import SectionTitle from '#lib/components/SectionTitle.svelte';
	import Stub from '#lib/components/Stub.svelte';

	let inviting = $state<GameInfo | null>(null);
	let starting = $state<string | null>(null);
	let answering = $state<number | null>(null);
	let error = $state('');

	// Load on arrival, and again whoever signs in or out.
	$effect(() => {
		if (!session.ready) return;
		const member = session.member;
		untrack(() => {
			if (!member && !session.welcomed) {
				void goto(resolve('/welcome'), { replace: true });
				return;
			}
			void games.load();
			void myTables.refresh();
			if (member) {
				void invites.refresh();
				void friends.load();
			}
		});
	});

	// Coming from Invite on the Friends screen: ?invite=<friend ids, comma separated>.
	const inviteFor = $derived.by(() => {
		const ids = page.url.searchParams.get('invite');
		return ids ? ids.split(',').map(Number).filter(Boolean) : [];
	});
	const inviteNames = $derived(
		inviteFor
			.map((id) => friends.value?.find((f) => f.id === id)?.name)
			.filter((n): n is string => !!n)
			.map(firstName)
	);

	const gameName = (id: string) => games.value?.find((g) => g.id === id)?.name ?? id;

	/** Play now: a table of one with bots in the empty seats, started at once. */
	async function playNow(g: GameInfo) {
		starting = g.id;
		error = '';
		try {
			const res = keepGuestToken(
				await api.createTable({
					game: g.id,
					setup: { players: g.minPlayers, fillWithBots: g.bots, pace: 'live' },
					name: session.member ? undefined : session.guestName
				})
			);
			await api.startTable(res.slug);
			await goto(resolve('/t/[slug]', { slug: res.slug }));
		} catch (e) {
			error = e instanceof ApiError ? e.message : 'Could not start the game. Try again.';
		} finally {
			starting = null;
		}
	}

	async function accept(inv: Invite) {
		answering = inv.id;
		error = '';
		try {
			await api.acceptInvite(inv.id);
			await goto(resolve('/t/[slug]', { slug: inv.table }));
		} catch (e) {
			error = e instanceof ApiError ? e.message : 'Could not join that table.';
			void invites.refresh();
		} finally {
			answering = null;
		}
	}

	async function decline(inv: Invite) {
		answering = inv.id;
		try {
			await api.declineInvite(inv.id);
		} catch {
			// Already answered or gone: the refresh shows how things stand.
		}
		answering = null;
		void invites.refresh();
		void session.refreshMe();
	}

	function tableTitle(t: TableSummary): string {
		const others = otherPlayers(t);
		if (others.length) return `${gameName(t.game)} with ${listNames(others)}`;
		if (t.phase !== 'lobby' && t.seats.some((s) => s.kind === 'bot')) return `${gameName(t.game)} with bots`;
		return `${gameName(t.game)} table`;
	}

	function yourMove(t: TableSummary): boolean {
		return t.phase === 'playing' && t.yourSeat !== undefined && !!t.toMove?.includes(t.yourSeat);
	}

	function tableStatus(t: TableSummary): string {
		if (t.phase === 'lobby') {
			const seated = t.seats.length - t.openSeats;
			return `${seated} of ${t.seats.length} seated · waiting`;
		}
		if (t.phase === 'finished') return 'Game over';
		const turn = (t.toMove ?? []).filter((s) => s !== t.yourSeat);
		if (turn.length === 1) return `${firstName(seatName(t.seats[turn[0]]))}'s turn`;
		return 'Waiting for the others';
	}
</script>

<svelte:head><title>Nightlight</title></svelte:head>

<main class="mx-auto flex w-full max-w-[1072px] flex-col gap-[22px] px-4 pt-4 pb-8">
	<h1 class="visually-hidden">Nightlight</h1>
	{#if session.ready}
		<ProfilePanel />
	{:else}
		<div class="h-[82px] rounded-xl bg-leather/90" aria-hidden="true"></div>
	{/if}

	{#if inviteNames.length > 0}
		<div
			role="status"
			class="flex items-center justify-between gap-3 rounded-[9px] border border-dashed border-blue-line bg-blue-mist px-3 py-2 text-[13px]"
		>
			<span>Pick a game to invite {listNames(inviteNames)} to.</span>
			<Button size="icon" aria-label="Never mind" onclick={() => goto(resolve('/'), { replace: true })}>
				<Icon name="close" size={12} />
			</Button>
		</div>
	{/if}

	{#if error}<Notice>{error}</Notice>{/if}

	{#if session.member && invites.value && invites.value.length > 0}
		<section aria-labelledby="home-invites" class="flex flex-col gap-2">
			<SectionTitle id="home-invites">Invites</SectionTitle>
			<div class="grid grid-cols-[repeat(auto-fill,minmax(300px,1fr))] gap-3.5">
				{#each invites.value as inv (inv.id)}
					<Stub game={inv.game} title="{inv.gameName} with {firstName(inv.from.name)}">
						{#snippet status()}
							<span class="text-xs text-muted">Invited you · {ago(inv.createdAt)}</span>
						{/snippet}
						{#snippet actions()}
							<Button onclick={() => decline(inv)} disabled={answering === inv.id}>Decline</Button>
							<Button variant="go" onclick={() => accept(inv)} disabled={answering === inv.id}
								>Join</Button
							>
						{/snippet}
					</Stub>
				{/each}
			</div>
		</section>
	{/if}

	{#if myTables.value && myTables.value.length > 0}
		<section aria-labelledby="home-yours" class="flex flex-col gap-2">
			<SectionTitle id="home-yours">Your games</SectionTitle>
			<div class="grid grid-cols-[repeat(auto-fill,minmax(300px,1fr))] gap-3.5">
				{#each myTables.value as t (t.slug)}
					<Stub game={t.game} title={tableTitle(t)}>
						{#snippet status()}
							{#if yourMove(t)}
								<span class="inline-flex items-center gap-[5px] text-xs font-semibold text-green-dark">
									<span class="size-1.5 rounded-full bg-green"></span>Your move{t.moveBy
										? ` by ${deadlineText(t.moveBy)}`
										: ''}
								</span>
							{:else}
								<span class="text-xs text-muted">{tableStatus(t)}</span>
							{/if}
						{/snippet}
						{#snippet actions()}
							{#if yourMove(t)}
								<Button variant="go" href={resolve('/t/[slug]', { slug: t.slug })}>Resume</Button>
							{:else}
								<Button href={resolve('/t/[slug]', { slug: t.slug })}>Open</Button>
							{/if}
						{/snippet}
					</Stub>
				{/each}
			</div>
		</section>
	{/if}

	<section aria-labelledby="home-games" class="flex flex-col gap-2">
		<SectionTitle id="home-games">Games</SectionTitle>
		{#if games.error && !games.value}
			<Notice>
				{games.error.message}
				<button type="button" class="ml-1 cursor-pointer border-0 bg-transparent p-0 font-semibold text-blue underline" onclick={() => games.refresh()}>Try again</button>
			</Notice>
		{/if}
		<div class="grid grid-cols-[repeat(auto-fill,minmax(220px,1fr))] gap-x-3.5 gap-y-4">
			{#each games.value ?? [] as g (g.id)}
				{@const solo = g.maxPlayers === 1}
				{@const canPlayNow = g.bots || g.minPlayers === 1}
				<GameCard game={g.id} name={g.name} players={playersLabel(g)}>
					{#snippet actions()}
						{#if canPlayNow && !inviteFor.length}
							<Button
								variant={solo ? 'primary' : 'default'}
								class="flex-1"
								disabled={starting !== null}
								onclick={() => playNow(g)}>{starting === g.id ? 'Starting…' : 'Play now'}</Button
							>
						{/if}
						{#if !solo}
							<Button variant="primary" class="flex-1" onclick={() => (inviting = g)}>Invite</Button>
						{/if}
					{/snippet}
				</GameCard>
			{/each}
		</div>
	</section>
</main>

{#if inviting}
	<InviteDialog
		game={inviting}
		preselect={inviteFor}
		onclose={() => {
			inviting = null;
			if (inviteFor.length) void goto(resolve('/'), { replace: true });
		}}
	/>
{/if}

<!--
	What a table's link opens for someone without a seat: the game, who is
	there, the settings, and Take a seat. Guests give a name first.
-->
<script lang="ts">
	import { resolve } from '$app/paths';
	import { api, ApiError, keepGuestToken, type GameInfo, type TableSummary } from '../api.ts';
	import { firstName, plural, setupRows } from '../format.ts';
	import { withNext } from '../paths.ts';
	import { session } from '../state.svelte.ts';
	import { field } from '../ui.ts';
	import Button from '../components/Button.svelte';
	import Card from '../components/Card.svelte';
	import FormField from '../components/FormField.svelte';
	import GameArt from '../components/GameArt.svelte';
	import Notice from '../components/Notice.svelte';
	import SeatList from './SeatList.svelte';

	let {
		table,
		game,
		onjoined
	}: { table: TableSummary; game?: GameInfo; onjoined: () => void } = $props();

	let name = $state(session.guestName);
	let error = $state('');
	let busy = $state(false);

	const gameName = $derived(game?.name ?? table.game);
	const host = $derived(table.seats.find((s) => s.host));
	const taken = $derived(table.seats.filter((s) => s.kind !== 'open').length);
	const title = $derived(
		host?.name
			? `Join ${/^Guest \d+$/.test(host.name) ? host.name : firstName(host.name)}’s ${gameName} table`
			: `Join a ${gameName} table`
	);
	const open = $derived(table.phase === 'lobby' && table.openSeats > 0);
	const slowForGuest = $derived(!session.member && table.setup.pace === 'slow');

	async function join(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		busy = true;
		try {
			if (!session.member) {
				const n = name.trim();
				if (!n) {
					error = 'Give a name so the others know who you are.';
					return;
				}
				session.setGuestName(n);
				keepGuestToken(await api.joinTable(table.slug, { name: n }));
			} else {
				await api.joinTable(table.slug);
			}
			onjoined();
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Could not take a seat.';
		} finally {
			busy = false;
		}
	}
</script>

<form class="contents" onsubmit={join}>
	<Card
		{title}
		subtitle={open
			? `${taken} of ${plural(table.seats.length, 'seat')} taken`
			: table.phase === 'lobby'
				? 'Every seat is taken.'
				: 'This game has already started.'}
		width={440}
	>
		{#snippet head()}
			<GameArt game={table.game} variant="stub" />
		{/snippet}
		<div class="-mx-[18px] -mt-4 border-b border-line-soft">
			<SeatList seats={table.seats} fillWithBots={table.setup.fillWithBots} />
		</div>
		<dl class="m-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-[13px]">
			{#each setupRows(game, table.setup) as [k, v] (k)}
				<dt class="text-muted">{k}</dt>
				<dd class="m-0">{v}</dd>
			{/each}
		</dl>
		{#if open && slowForGuest}
			<Notice tone="warn">Slow games are for members. Sign in or create an account to join.</Notice>
		{:else if open && !session.member}
			<FormField id="join-name" label="Your name" error={error} hint="Shown to the others at this table.">
				<!-- svelte-ignore a11y_autofocus -->
				<input
					id="join-name"
					class={field}
					type="text"
					maxlength="40"
					autocomplete="nickname"
					required
					autofocus
					bind:value={name}
				/>
			</FormField>
		{:else if open}
			<p class="m-0 text-[13px] text-ink-soft">You’ll sit down as {session.me?.name}.</p>
			{#if error}<Notice>{error}</Notice>{/if}
		{:else}
			<p class="m-0 text-[13px] text-ink-soft">
				{table.phase === 'lobby'
					? 'Ask the host to make room, or start a table of your own.'
					: 'Seats can only be taken before a game starts. You can start a table of your own.'}
			</p>
		{/if}
		{#snippet footer()}
			{#if !session.member}
				<a
					class="mr-auto self-center text-[13px]"
					href={withNext('/signin', resolve('/t/[slug]', { slug: table.slug }))}>Have an account? Sign in</a
				>
			{/if}
			{#if open && !slowForGuest}
				<Button type="submit" variant="primary" disabled={busy}>Take a seat</Button>
			{:else}
				<Button href={resolve('/')} variant="primary">Go to the games</Button>
			{/if}
		{/snippet}
	</Card>
</form>

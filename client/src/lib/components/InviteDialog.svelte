<!--
	The invite dialog. First the host sets up the table and, as a member,
	ticks friends or whole groups; Set up table creates the table and sends the
	invites. Then it shows the settings, who was invited and how they
	answered, and the link anyone can join by. Edit and Change go back to
	the setup, which then updates the table instead of making another.
-->
<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import {
		api,
		ApiError,
		keepGuestToken,
		type GameInfo,
		type Invite,
		type Setup,
		type TableSummary
	} from '#lib/api.ts';
	import { bareLink, firstName, listNames, plural } from '#lib/format.ts';
	import { friends, groups, myTables, serverEvents, session } from '#lib/state.svelte.ts';
	import { linkBtn } from '#lib/ui.ts';
	import Avatar from './Avatar.svelte';
	import Button from './Button.svelte';
	import CopyButton from './CopyButton.svelte';
	import Dialog from './Dialog.svelte';
	import FriendPick from './FriendPick.svelte';
	import GroupChip from './GroupChip.svelte';
	import Notice from './Notice.svelte';
	import Seg from './Seg.svelte';

	let {
		game,
		preselect = [],
		onclose
	}: {
		game: GameInfo;
		/** Friends to tick from the start, as when inviting from the Friends screen. */
		preselect?: number[];
		onclose: () => void;
	} = $props();

	const clocks = [
		{ value: 'none', label: 'No clock' },
		{ value: '180+2', label: '3 + 2' },
		{ value: '300+0', label: '5 min' },
		{ value: '600+0', label: '10 min' },
		{ value: '900+10', label: '15 + 10' }
	];
	// Only Chess is played on a clock by default; the server allows one for any game.
	const hasClock = $derived(game.id === 'chess');

	// Setup
	let players = $state(0);
	let emptySeats = $state('wait');
	let pace = $state<'live' | 'slow'>('live');
	let clock = $state('none');
	let options = $state<Record<string, string>>({});
	let picked = $state<number[]>([]);

	// The table, once made
	let step = $state<'setup' | 'ready'>('setup');
	let table = $state<TableSummary | null>(null);
	let link = $state('');
	let invites = $state<Invite[]>([]);

	let busy = $state(false);
	let error = $state('');

	onMount(() => {
		players = Math.min(game.maxPlayers, Math.max(game.minPlayers, 2));
		emptySeats = game.bots ? 'bots' : 'wait';
		options = Object.fromEntries(game.options.map((o) => [o.key, o.default]));
		picked = [...preselect];
		if (session.member) {
			void friends.load();
			void groups.load();
		}

		// Answers to the invites arrive as events; so do people taking seats.
		const onInvites = () => void refreshTable();
		serverEvents.addEventListener('invites', onInvites);
		return () => serverEvents.removeEventListener('invites', onInvites);
	});

	async function refreshTable() {
		if (!table) return;
		try {
			const [t, inv] = await Promise.all([
				api.table(table.slug),
				session.member ? api.tableInvites(table.slug) : Promise.resolve([])
			]);
			table = t;
			invites = inv;
		} catch {
			// The dialog keeps what it had; the table page shows any problem.
		}
	}

	const seated = $derived(table ? table.seats.filter((s) => s.kind !== 'open').length : 1);
	const openSeats = $derived(Math.max(0, players - seated));
	const fillWithBots = $derived(emptySeats === 'bots');

	function currentSetup(): Partial<Setup> {
		const [initial, increment] = clock.split('+').map(Number);
		return {
			players,
			fillWithBots,
			pace,
			clock: hasClock && pace === 'live' && clock !== 'none' ? { initial, increment } : null,
			options
		};
	}

	// Friends and groups
	const friendList = $derived(friends.value ?? []);
	const friendIds = $derived(new Set(friendList.map((f) => f.id)));
	const groupList = $derived(
		(groups.value ?? [])
			.map((g) => ({ ...g, memberIds: g.memberIds.filter((id) => friendIds.has(id)) }))
			.filter((g) => g.memberIds.length > 0)
	);

	function toggle(id: number) {
		picked = picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id];
	}

	function groupPressed(ids: number[]): boolean {
		return ids.every((id) => picked.includes(id));
	}

	function toggleGroup(ids: number[]) {
		if (groupPressed(ids)) picked = picked.filter((id) => !ids.includes(id));
		else picked = [...new Set([...picked, ...ids])];
	}

	async function done() {
		busy = true;
		error = '';
		try {
			if (!table) {
				const res = keepGuestToken(
					await api.createTable({
						game: game.id,
						setup: currentSetup(),
						name: session.member ? undefined : session.guestName
					})
				);
				table = res.table;
				link = res.link;
			} else {
				table = await api.configureTable(table.slug, currentSetup());
			}
			if (session.member) {
				// Unticking someone already invited takes their invite back.
				const dropped = invites.filter((i) => i.status === 'pending' && !picked.includes(i.to.id));
				await Promise.all(dropped.map((i) => api.withdrawInvite(i.id)));
				// Someone who declined can be asked again: the server renews it.
				const fresh = picked.filter(
					(id) => !invites.some((i) => i.to.id === id && i.status !== 'declined')
				);
				invites = fresh.length
					? await api.inviteToTable(table.slug, { userIds: fresh })
					: await api.tableInvites(table.slug);
			}
			void myTables.refresh();
			step = 'ready';
		} catch (e) {
			error = e instanceof ApiError ? e.message : 'Something went wrong. Try again.';
		} finally {
			busy = false;
		}
	}

	function edit() {
		picked = invites.filter((i) => i.status !== 'declined').map((i) => i.to.id);
		error = '';
		step = 'setup';
	}

	function cancel() {
		if (table) step = 'ready';
		else onclose();
	}

	// The ready step's summary of the table
	const settings = $derived.by(() => {
		const rows: [string, string][] = [];
		if (game.minPlayers !== game.maxPlayers) rows.push(['Players', plural(players, 'player')]);
		for (const o of game.options) {
			rows.push([o.label, o.choices.find((c) => c.value === options[o.key])?.label ?? '']);
		}
		if (hasClock && pace === 'live') {
			rows.push(['Clock', clocks.find((c) => c.value === clock)?.label ?? '']);
		}
		if (session.member) rows.push(['Pace', pace === 'live' ? 'Live' : 'Slow, over days']);
		if (game.bots) rows.push(['Empty seats', fillWithBots ? 'Fill with bots' : 'Wait for friends']);
		return rows;
	});

	function inviteStatus(inv: Invite): { text: string; good: boolean } {
		if (inv.status === 'accepted') return { text: 'Joined', good: true };
		if (inv.status === 'declined') return { text: 'Declined', good: false };
		const online = friendList.find((f) => f.id === inv.to.id)?.online ?? false;
		return online ? { text: 'Notified', good: true } : { text: 'Invite sent', good: false };
	}

	const waiting = $derived.by(() => {
		const open = table?.openSeats ?? openSeats;
		const pending = invites.filter((i) => i.status === 'pending').map((i) => firstName(i.to.name));
		let text = pending.length
			? `Waiting for ${listNames(pending)}`
			: open > 0
				? `Waiting for ${plural(open, 'more player')}`
				: 'Every seat is taken';
		if (fillWithBots && open > 0) text += ' · empty seats get bots';
		return text;
	});

	const isOnline = (id: number) => friendList.find((f) => f.id === id)?.online ?? false;

	const title = $derived(
		step === 'setup' || !table ? `Invite to ${game.name}` : `${game.name} table is ready`
	);
	const subtitle = $derived(
		step === 'setup' || !table
			? `${plural(players, 'seat')} · set up the table, then ${session.member ? 'invite friends or share the link' : 'share the link'}`
			: invites.length
				? 'Friends invited. Anyone with the link can join too.'
				: 'Anyone with the link can join.'
	);
</script>

<Dialog {title} {subtitle} {onclose}>
	{#if step === 'setup'}
		<div class="flex flex-col gap-3.5 px-[18px] pt-4 pb-[18px]">
			{#if game.minPlayers !== game.maxPlayers}
				<div class="flex flex-col gap-1.5">
					<span class="eyebrow">Players</span>
					<Seg
						label="Players"
						bind:value={() => String(players), (v) => (players = Number(v))}
						options={Array.from({ length: game.maxPlayers - Math.max(game.minPlayers, 2) + 1 }, (_, i) => {
							const n = Math.max(game.minPlayers, 2) + i;
							return { value: String(n), label: String(n) };
						})}
					/>
				</div>
			{/if}
			{#each game.options as o (o.key)}
				<div class="flex flex-col gap-1.5">
					<span class="eyebrow">{o.label}</span>
					<Seg label={o.label} options={o.choices} bind:value={options[o.key]} />
				</div>
			{/each}
			{#if session.member}
				<div class="flex flex-col gap-1.5">
					<span class="eyebrow">Pace</span>
					<Seg
						label="Pace"
						bind:value={pace}
						options={[
							{ value: 'live', label: 'Live' },
							{ value: 'slow', label: 'Slow, over days' }
						]}
					/>
				</div>
			{/if}
			{#if hasClock}
				<div class="flex flex-col gap-1.5">
					<span class="eyebrow">Clock</span>
					<Seg
						label="Clock"
						bind:value={clock}
						options={clocks.map((c) => ({ ...c, disabled: pace === 'slow' && c.value !== 'none' }))}
					/>
				</div>
			{/if}
			{#if game.bots}
				<div class="flex flex-col gap-1.5">
					<span class="eyebrow">Empty seats</span>
					<Seg
						label="Empty seats"
						bind:value={emptySeats}
						options={[
							{ value: 'wait', label: 'Wait for friends' },
							{ value: 'bots', label: 'Fill with bots' }
						]}
					/>
				</div>
			{/if}

			{#if session.member}
				<div class="flex flex-col gap-2 border-t border-line-soft pt-3.5">
					<div class="flex items-baseline justify-between gap-2">
						<span class="eyebrow">Invite friends</span>
						<span class="text-xs text-muted"
							>{picked.length} picked · {plural(openSeats, 'open seat')}</span
						>
					</div>
					{#if friends.value && friendList.length === 0}
						<p class="m-0 text-[12.5px] text-muted">
							No friends yet. <a href={resolve('/friends')}>Add friends</a>, or share the link once the table is
							set up.
						</p>
					{:else}
						{#if groupList.length > 0}
							<div class="flex flex-wrap gap-1.5">
								{#each groupList as g (g.id)}
									<GroupChip
										name={g.name}
										colour={g.colour}
										pressed={groupPressed(g.memberIds)}
										onclick={() => toggleGroup(g.memberIds)}
									/>
								{/each}
							</div>
						{/if}
						<div
							role="group"
							aria-label="Friends"
							class="flex max-h-[196px] flex-col overflow-auto rounded-[9px] border border-line bg-white p-[3px] inset-shadow-well"
						>
							{#each friendList as f (f.id)}
								<FriendPick friend={f} checked={picked.includes(f.id)} ontoggle={() => toggle(f.id)} />
							{:else}
								<span class="px-2 py-2.5 text-[12.5px] text-muted">Loading friends…</span>
							{/each}
						</div>
					{/if}
					{#if picked.length > openSeats && openSeats > 0}
						<Notice tone="warn"
							>More friends than open seats. The first {openSeats} to accept get seats.</Notice
						>
					{/if}
				</div>
			{/if}
			{#if error}<Notice>{error}</Notice>{/if}
		</div>

	{:else if table}
		<div class="flex animate-drop flex-col gap-4 px-[18px] pt-4 pb-[18px]">
			<div class="flex flex-col gap-2">
				<div class="flex items-center justify-between gap-2">
					<span class="eyebrow">Table settings</span>
					{#if table.phase === 'lobby'}
						<button type="button" class={linkBtn} onclick={edit}>Edit</button>
					{/if}
				</div>
				<div class="flex flex-col overflow-hidden rounded-[9px] border border-line bg-cream">
					{#each settings as [label, value] (label)}
						<div
							class="flex items-baseline justify-between gap-4 border-t border-line-soft px-3 py-2 text-[13px] first:border-t-0"
						>
							<span class="text-muted">{label}</span>
							<span class="text-right font-semibold">{value}</span>
						</div>
					{/each}
				</div>
			</div>

			{#if invites.length > 0}
				<div class="flex flex-col gap-2">
					<div class="flex items-center justify-between gap-2">
						<span class="eyebrow">Invited</span>
						{#if table.phase === 'lobby'}
							<button type="button" class={linkBtn} onclick={edit}>Change</button>
						{/if}
					</div>
					<div class="flex flex-col overflow-hidden rounded-[9px] border border-line bg-white">
						{#each invites as inv (inv.id)}
							{@const st = inviteStatus(inv)}
							<div class="flex items-center gap-2.5 border-t border-line-soft px-3 py-[7px] first:border-t-0">
								<Avatar
									name={inv.to.name}
									colour={inv.to.avatarColour}
									size={28}
									online={isOnline(inv.to.id) ? true : undefined}
								/>
								<span class="min-w-0 flex-1 text-[13px] font-semibold">{inv.to.name}</span>
								<span class={['text-xs', st.good ? 'text-green-dark' : 'text-muted']}>{st.text}</span>
							</div>
						{/each}
					</div>
				</div>
			{/if}

			<div class="flex flex-col gap-2">
				<span class="eyebrow">{invites.length ? 'Or share the link' : 'Share the link'}</span>
				<div
					class="flex items-center gap-2 rounded-[9px] border border-dashed border-blue-line bg-blue-mist py-2 pr-2 pl-3"
				>
					<span class="min-w-0 flex-1 font-mono text-[12.5px] leading-[1.4] font-semibold wrap-anywhere text-ink"
						>{bareLink(link)}</span
					>
					<CopyButton text={link} />
				</div>
			</div>

			<span class="inline-flex items-center gap-[7px] px-0.5 text-[12.5px] text-ink-soft">
				<span
					class="size-[7px] flex-none rounded-full bg-green shadow-[0_0_0_3px_rgba(43,130,84,0.15)]"
				></span>
				{waiting}
			</span>
		</div>

	{/if}

	{#snippet footer()}
		{#if step === 'setup'}
			<Button onclick={cancel}>Cancel</Button>
			<Button variant="primary" onclick={done} disabled={busy} data-autofocus
				>{table ? (busy ? 'Saving…' : 'Save changes') : busy ? 'Setting up…' : 'Set up table'}</Button
			>
		{:else if table}
			<Button onclick={onclose}>Close</Button>
			<Button variant="primary" href={resolve('/t/[slug]', { slug: table.slug })}>Open table</Button>
		{/if}
	{/snippet}
</Dialog>

<!--
	Friends: requests waiting on you or them, your groups down the side,
	and your friends with where they are. Members only; a guest is sent to
	sign in.
-->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { untrack } from 'svelte';
	import { api, ApiError, type Friend, type Group } from '#lib/api.ts';
	import { withNext } from '#lib/paths.ts';
	import { friendRequests, friends, groups, session } from '#lib/state.svelte.ts';
	import { ago, friendStatus, plural } from '#lib/format.ts';
	import { chip, fieldSm, groupColours, onlineText, panel, panelHead, row } from '#lib/ui.ts';
	import AddFriend from '#lib/components/AddFriend.svelte';
	import Avatar from '#lib/components/Avatar.svelte';
	import Button from '#lib/components/Button.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import FriendMenu from '#lib/components/FriendMenu.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';

	type View = 'all' | 'online' | number;

	let view = $state<View>('all');
	let query = $state('');
	let adding = $state(false);
	let error = $state('');
	let busy = $state<Record<string, boolean>>({});

	// New group, in the sidebar
	let making = $state(false);
	let groupName = $state('');
	let groupColour = $state(groupColours[0].hex);
	let groupError = $state('');

	// Confirmations
	let confirm = $state<
		{ kind: 'group'; group: Group } | { kind: 'friend'; friend: Friend } | null
	>(null);

	$effect(() => {
		if (!session.ready) return;
		if (!session.member) {
			void goto(withNext('/signin', resolve('/friends')), { replace: true });
			return;
		}
		untrack(() => {
			void friends.refresh();
			void groups.refresh();
			void friendRequests.refresh();
		});
	});

	const all = $derived(
		[...(friends.value ?? [])].sort(
			(a, b) =>
				Number(b.online) - Number(a.online) ||
				Number(!!b.playing?.table) - Number(!!a.playing?.table) ||
				b.lastSeenAt.localeCompare(a.lastSeenAt) ||
				a.name.localeCompare(b.name)
		)
	);
	const online = $derived(all.filter((f) => f.online));
	const groupList = $derived(groups.value ?? []);
	const group = $derived(typeof view === 'number' ? groupList.find((g) => g.id === view) : undefined);

	// A group that was deleted, here or elsewhere, falls back to All friends.
	$effect(() => {
		if (typeof view === 'number' && groups.value && !group) view = 'all';
	});

	const shown = $derived.by(() => {
		const list = view === 'all' ? all : view === 'online' ? online : all.filter((f) => group?.memberIds.includes(f.id));
		const q = query.trim().toLowerCase().replace(/^@/, '');
		return q
			? list.filter((f) => f.name.toLowerCase().includes(q) || f.handle.includes(q))
			: list;
	});

	const received = $derived(friendRequests.value?.received ?? []);
	const sent = $derived(friendRequests.value?.sent ?? []);
	const counts = $derived(`${plural(all.length, 'friend')} · ${online.length} online`);
	const groupsOf = (f: Friend) => groupList.filter((g) => g.memberIds.includes(f.id));

	/** Runs an action once at a time per key, showing its error at the top. */
	async function act(key: string, fn: () => Promise<unknown>) {
		if (busy[key]) return;
		busy[key] = true;
		error = '';
		try {
			await fn();
		} catch (e) {
			error = e instanceof ApiError ? e.message : 'That did not work. Try again.';
		} finally {
			busy[key] = false;
		}
	}

	const accept = (id: number) =>
		act(`req${id}`, async () => {
			await api.acceptFriendRequest(id);
			await Promise.all([friendRequests.refresh(), friends.refresh(), session.refreshMe()]);
		});
	const decline = (id: number) =>
		act(`req${id}`, async () => {
			await api.declineFriendRequest(id);
			await Promise.all([friendRequests.refresh(), session.refreshMe()]);
		});
	const cancel = (id: number) =>
		act(`req${id}`, async () => {
			await api.cancelFriendRequest(id);
			await friendRequests.refresh();
		});

	function setMember(g: Group, f: Friend, member: boolean) {
		// Shown at once; the server's answer replaces it.
		g.memberIds = member ? [...g.memberIds, f.id] : g.memberIds.filter((id) => id !== f.id);
		return act(`grp${g.id}:${f.id}`, async () => {
			try {
				if (member) await api.addGroupMembers(g.id, [f.id]);
				else await api.removeGroupMember(g.id, f.id);
			} finally {
				await groups.refresh();
			}
		});
	}

	async function createGroup(e: SubmitEvent) {
		e.preventDefault();
		groupError = '';
		const name = groupName.trim();
		if (!name) {
			groupError = 'Give the group a name.';
			return;
		}
		try {
			const g = await api.createGroup({ name, colour: groupColour });
			await groups.refresh();
			view = g.id;
			making = false;
			groupName = '';
			groupColour = groupColours[groupList.length % groupColours.length].hex;
		} catch (err) {
			groupError = err instanceof ApiError ? err.message : 'Could not make that group.';
		}
	}

	function confirmed() {
		const c = confirm;
		confirm = null;
		if (c?.kind === 'group') {
			void act(`del${c.group.id}`, async () => {
				await api.deleteGroup(c.group.id);
				view = 'all';
				await groups.refresh();
			});
		} else if (c?.kind === 'friend') {
			void act(`rm${c.friend.id}`, async () => {
				await api.removeFriend(c.friend.id);
				await Promise.all([friends.refresh(), groups.refresh()]);
			});
		}
	}

	const side = (on: boolean) => [
		'box-border flex min-h-[34px] w-full cursor-pointer items-center gap-[9px] rounded-lg border px-2.5 text-left text-sm',
		on
			? 'border-line-mid bg-linear-to-b from-white to-card font-semibold text-ink shadow-side'
			: 'border-transparent bg-transparent text-ink-soft hover:bg-sand-soft'
	];
</script>

<svelte:head><title>Friends · Nightlight</title></svelte:head>

{#if session.member}
	<main class="mx-auto flex w-full max-w-[1072px] flex-col gap-4 px-4 pt-[18px] pb-9">
		<div class="relative flex flex-wrap items-center justify-between gap-x-4 gap-y-2.5">
			<div class="flex items-baseline gap-2.5">
				<h1 class="m-0 text-xl font-bold tracking-[-0.015em]">Friends</h1>
				{#if friends.value}<span class="text-[13px] text-muted">{counts}</span>{/if}
			</div>
			<div class="flex max-w-full min-w-0 items-center gap-2">
				<label for="fr-search" class="sr-only">Search friends</label>
				<input
					id="fr-search"
					class="{fieldSm} w-[200px] min-w-0"
					type="search"
					placeholder="Search friends"
					autocomplete="off"
					bind:value={query}
				/>
				<Button
					variant="primary"
					aria-expanded={adding}
					aria-controls="fr-addpop"
					onclick={() => (adding = !adding)}
				>
					<Icon name="plus" size={13} stroke={2.6} />Add friend
				</Button>
			</div>
			{#if adding}
				<AddFriend id="fr-addpop" onclose={() => (adding = false)} />
			{/if}
		</div>

		{#if error}<Notice>{error}</Notice>{/if}

		{#if received.length + sent.length > 0}
			<section class="{panel} overflow-hidden" aria-labelledby="fr-req">
				<div class="{panelHead} flex items-center gap-2 px-3.5 py-2.5">
					<h2 id="fr-req" class="eyebrow m-0">Friend requests</h2>
					{#if received.length > 0}
						<span
							class="inline-flex h-5 items-center rounded-full border border-blue-dark bg-blue px-[7px] text-[11.5px] font-semibold text-white"
							>{received.length}</span
						>
					{/if}
				</div>
				<ul class="m-0 list-none p-0">
					{#each received as r (r.id)}
						<li class="{row} flex-wrap">
							<Avatar name={r.user.name} colour={r.user.avatarColour} />
							<span class="flex min-w-[140px] flex-1 flex-col gap-px">
								<span
									><span class="font-bold">{r.user.name}</span>
									<span class="text-[13px] text-muted">@{r.user.handle}</span></span
								>
								<span class="text-[12.5px] text-muted">Asked to be friends {ago(r.createdAt)}</span>
							</span>
							<span class="ml-auto flex gap-2">
								<Button
									size="sm"
									variant="primary"
									disabled={busy[`req${r.id}`]}
									onclick={() => accept(r.id)}>Accept</Button
								>
								<Button size="sm" disabled={busy[`req${r.id}`]} onclick={() => decline(r.id)}
									>Decline</Button
								>
							</span>
						</li>
					{/each}
					{#each sent as r (r.id)}
						<li class="{row} flex-wrap">
							<Avatar name={r.user.name} colour={r.user.avatarColour} />
							<span class="flex min-w-[140px] flex-1 flex-col gap-px">
								<span
									><span class="font-bold">{r.user.name}</span>
									<span class="text-[13px] text-muted">@{r.user.handle}</span></span
								>
								<span class="text-[12.5px] text-muted">Request sent · waiting for them to accept</span>
							</span>
							<Button size="sm" class="ml-auto" disabled={busy[`req${r.id}`]} onclick={() => cancel(r.id)}
								>Cancel request</Button
							>
						</li>
					{/each}
				</ul>
			</section>
		{/if}

		<div class="flex flex-wrap items-start gap-4">
			<aside
				class="{panel} flex min-w-0 flex-[1_1_242px] flex-col gap-0.5 p-2.5"
				aria-labelledby="fr-groups"
			>
				<h2 id="fr-groups" class="eyebrow m-0 px-2 pt-1 pb-1.5">Groups</h2>
				{#snippet sideItem(v: View, label: string, dot: string, count: number)}
					<button
						type="button"
						class={side(view === v)}
						aria-current={view === v ? 'true' : undefined}
						onclick={() => (view = v)}
					>
						<span aria-hidden="true" class="size-2 flex-none rounded-full" style:background={dot}
						></span>
						<span class="min-w-0 flex-1 truncate">{label}</span>
						<span class="text-xs font-normal text-muted">{count}</span>
					</button>
				{/snippet}
				{@render sideItem('all', 'All friends', '#c9b99d', all.length)}
				{@render sideItem('online', 'Online now', '#3fae6f', online.length)}
				{#each groupList as g (g.id)}
					{@render sideItem(g.id, g.name, g.colour, g.memberIds.length)}
				{/each}
				<div class="mt-1.5 border-t border-line-soft pt-2">
					{#if making}
						<form class="flex flex-col gap-2 px-1 pb-1" onsubmit={createGroup}>
							<label for="fr-gname" class="sr-only">Group name</label>
							<!-- svelte-ignore a11y_autofocus -->
							<input
								id="fr-gname"
								class={fieldSm}
								type="text"
								placeholder="Group name"
								maxlength="40"
								autocomplete="off"
								autofocus
								bind:value={groupName}
								onkeydown={(e) => e.key === 'Escape' && (making = false)}
							/>
							<div role="radiogroup" aria-label="Colour" class="flex flex-wrap gap-1">
								{#each groupColours as { name, hex: c } (c)}
									<label
										class={[
											'inline-flex size-[22px] cursor-pointer items-center justify-center rounded-full border-2 has-focus-visible:outline-2 has-focus-visible:outline-offset-1 has-focus-visible:outline-blue',
											groupColour === c ? 'border-ink' : 'border-transparent'
										]}
									>
										<input
											type="radio"
											name="fr-gcolour"
											value={c}
											class="sr-only"
											bind:group={groupColour}
										/>
										<span class="size-3.5 rounded-full" style:background={c}></span>
										<span class="sr-only">{name}</span>
									</label>
								{/each}
							</div>
							{#if groupError}<Notice>{groupError}</Notice>{/if}
							<div class="flex gap-1.5">
								<Button type="submit" size="sm" variant="primary">Make group</Button>
								<Button size="sm" onclick={() => (making = false)}>Cancel</Button>
							</div>
						</form>
					{:else}
						<button
							type="button"
							class={[side(false), 'font-semibold text-blue!']}
							onclick={() => {
								making = true;
								groupError = '';
							}}
						>
							<Icon name="plus" size={12} stroke={2.6} />New group
						</button>
					{/if}
				</div>
			</aside>

			<section
				class="{panel} min-w-0 flex-[999_1_540px]"
				aria-labelledby="fr-list"
			>
				<div
					class="{panelHead} flex flex-wrap items-center justify-between gap-x-3 gap-y-2 rounded-t-[11px] px-3.5 py-3"
				>
					<div class="flex flex-col gap-px">
						<h2 id="fr-list" class="m-0 text-base font-bold">
							{group?.name ?? (view === 'online' ? 'Online now' : 'All friends')}
						</h2>
						<span class="text-[12.5px] text-muted">
							{#if group}
								{plural(group.memberIds.length, 'friend')} in this group · add friends from All friends
							{:else if view === 'online'}
								{online.length} of {plural(all.length, 'friend')} online
							{:else}
								{counts}
							{/if}
						</span>
					</div>
					{#if group}
						<div class="flex gap-1.5">
							{#if group.memberIds.length > 0}
								<Button size="sm" variant="primary" href={resolve(`/?invite=${group.memberIds.join(',')}`)}
									>Invite group to a game</Button
								>
							{/if}
							<Button
								size="sm"
								disabled={busy[`del${group.id}`]}
								onclick={() => (confirm = { kind: 'group', group })}>Delete group</Button
							>
						</div>
					{/if}
				</div>
				{#if !friends.value}
					<p class="m-0 px-3.5 py-6 text-center text-[13px] text-muted">
						{friends.error ? 'Could not load your friends.' : 'Loading…'}
					</p>
				{:else if shown.length === 0}
					<p class="m-0 px-3.5 py-6 text-center text-[13px] text-muted">
						{#if query.trim()}
							No friends match “{query.trim()}”.
						{:else if group}
							Nobody in this group yet. Add friends from All friends with the
							<span class="whitespace-nowrap">··· button</span>.
						{:else if view === 'online'}
							None of your friends are online right now.
						{:else}
							No friends yet. Use Add friend to send a request by handle, or share your friend link.
						{/if}
					</p>
				{:else}
					<ul class="m-0 list-none p-0">
						{#each shown as f (f.id)}
							<!-- Not clipped by the panel, so the … menu can hang below it. -->
							<li class="{row} last:rounded-b-[11px]">
								<Avatar name={f.name} colour={f.avatarColour} online={f.online} />
								<span class="flex min-w-0 flex-1 flex-col gap-[3px]">
									<span
										><span class="font-bold">{f.name}</span>
										<span class="text-[13px] text-muted">@{f.handle}</span></span
									>
									<span class="flex flex-wrap items-center gap-x-2 gap-y-1">
										<span class={['text-[12.5px]', f.online ? onlineText : 'text-muted']}
											>{friendStatus(f, true)}</span
										>
										{#if !group}
											{#each groupsOf(f) as g (g.id)}
												<span class={chip}>
													<span
														aria-hidden="true"
														class="size-1.5 rounded-full"
														style:background={g.colour}
													></span>{g.name}
												</span>
											{/each}
										{/if}
									</span>
								</span>
								{#if group}
									<Button
										size="sm"
										disabled={busy[`grp${group.id}:${f.id}`]}
										onclick={() => setMember(group, f, false)}>Remove from group</Button
									>
								{/if}
								<Button size="sm" href={resolve(`/?invite=${f.id}`)}>Invite</Button>
								{#if !group}
									<FriendMenu
										friend={f}
										groups={groupList}
										ontoggle={(g: Group, member: boolean) => setMember(g, f, !member)}
										onremove={() => (confirm = { kind: 'friend', friend: f })}
									/>
								{/if}
							</li>
						{/each}
					</ul>
				{/if}
			</section>
		</div>
	</main>
{/if}

{#if confirm}
	<Dialog
		title={confirm.kind === 'group' ? `Delete ${confirm.group.name}?` : `Remove ${confirm.friend.name}?`}
		width={400}
		onclose={() => (confirm = null)}
	>
		<p class="m-0 px-[18px] py-3.5 text-[13px] text-ink-soft">
			{#if confirm.kind === 'group'}
				The group goes, but everyone in it stays your friend.
			{:else}
				You’ll leave each other’s friend lists and your groups. They won’t get a notice, and either
				of you can send a new request later.
			{/if}
		</p>
		{#snippet footer()}
			<Button onclick={() => (confirm = null)}>Cancel</Button>
			<Button variant="danger" data-autofocus onclick={confirmed}
				>{confirm?.kind === 'group' ? 'Delete group' : 'Remove friend'}</Button
			>
		{/snippet}
	</Dialog>
{/if}

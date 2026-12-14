<!--
	A member's friend link: who it belongs to, and a button to ask them to
	be friends. Guests are asked to sign in or sign up first; your own
	link says so and offers to copy it.
-->
<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api, ApiError, type Profile } from '#lib/api.ts';
	import { firstName } from '#lib/format.ts';
	import { withNext } from '#lib/paths.ts';
	import { friendRequests, friends, session } from '#lib/state.svelte.ts';
	import Avatar from '#lib/components/Avatar.svelte';
	import Button from '#lib/components/Button.svelte';
	import Card from '#lib/components/Card.svelte';
	import CopyButton from '#lib/components/CopyButton.svelte';
	import Notice from '#lib/components/Notice.svelte';

	const handle = $derived(page.params.handle ?? '');
	let profile = $state<Profile | null>(null);
	let missing = $state(false);
	let error = $state('');
	let busy = $state(false);

	$effect(() => {
		if (!session.ready) return;
		void session.member; // signing in changes how they relate to you
		void load(handle);
	});

	async function load(h: string) {
		missing = false;
		error = '';
		try {
			profile = await api.friendLink(h);
		} catch (e) {
			profile = null;
			if (e instanceof ApiError && e.status === 404) missing = true;
			else error = e instanceof ApiError ? e.message : 'Could not open this link.';
		}
	}

	async function add() {
		if (!profile) return;
		busy = true;
		error = '';
		try {
			profile = { ...profile, relation: (await api.sendFriendRequest(profile.handle)).relation };
			void friendRequests.refresh();
			if (profile.relation === 'friend') {
				void friends.refresh();
				void session.refreshMe();
			}
		} catch (e) {
			error = e instanceof ApiError ? e.message : 'Could not send the request.';
		} finally {
			busy = false;
		}
	}

	const here = $derived(resolve('/add/[handle]', { handle }));
	const first = $derived(profile ? firstName(profile.name) : '');
</script>

<svelte:head>
	<title>{profile ? `${profile.name} on Nightlight` : 'Friend link · Nightlight'}</title>
</svelte:head>

<main class="flex flex-1 items-start justify-center px-4 pt-10 pb-12">
	{#if missing}
		<Card title="No one by that handle">
			<p class="m-0 text-[13px] text-ink-soft">
				There’s no member called @{handle}. They may have changed their handle; ask them for their
				new link.
			</p>
			{#snippet footer()}
				<Button href={resolve('/')} variant="primary">Go to the games</Button>
			{/snippet}
		</Card>
	{:else if profile}
		<Card
			title={profile.relation === 'self'
				? 'Your friend link'
				: profile.relation === 'friend'
					? `You’re friends with ${first}`
					: `Be friends with ${first}`}
			subtitle={profile.relation === 'self'
				? 'Send it to people you play with, so they can add you.'
				: `${first} shared their friend link with you.`}
		>
			<div class="flex items-center gap-3">
				<Avatar name={profile.name} colour={profile.avatarColour} size={44} />
				<span class="flex min-w-0 flex-col gap-px">
					<span class="text-[15px] font-bold">{profile.name}</span>
					<span class="text-[13px] text-muted">@{profile.handle}</span>
				</span>
			</div>
			{#if profile.relation === 'self'}
				<div class="flex items-center gap-2 rounded-lg border border-line-soft bg-cream px-3 py-2">
					<span class="min-w-0 flex-1 truncate font-mono text-[12.5px]"
						>{page.url.host}/add/{profile.handle}</span
					>
					<CopyButton text={page.url.href} />
				</div>
			{:else if !session.member}
				<p class="m-0 text-[13px] text-ink-soft">
					Friends are for members. Sign in, or make an account in a minute, to add {first}.
				</p>
			{:else if profile.relation === 'friend'}
				<p class="m-0 text-[13px] text-ink-soft">Invite {first} to a game, or see all your friends.</p>
			{:else if profile.relation === 'sent'}
				<Notice tone="note">Request sent. You’ll be friends once {first} accepts.</Notice>
			{:else if profile.relation === 'received'}
				<p class="m-0 text-[13px] text-ink-soft">{first} has already asked to be friends.</p>
			{/if}
			{#if error}<Notice>{error}</Notice>{/if}
			{#snippet footer()}
				{#if profile?.relation === 'self'}
					<Button href={resolve('/friends')} variant="primary">Go to Friends</Button>
				{:else if !session.member}
					<Button href={withNext('/signup', here)}>Create an account</Button>
					<Button href={withNext('/signin', here)} variant="primary">Sign in</Button>
				{:else if profile?.relation === 'friend'}
					<Button href={resolve('/friends')}>See your friends</Button>
					<Button href={resolve(`/?invite=${profile.id}`)} variant="primary">Invite to a game</Button>
				{:else if profile?.relation === 'sent'}
					<Button href={resolve('/')} variant="primary">Go to the games</Button>
				{:else}
					<Button href={resolve('/')}>Not now</Button>
					<Button variant="primary" disabled={busy} onclick={add}>
						{profile?.relation === 'received' ? 'Accept' : 'Send friend request'}
					</Button>
				{/if}
			{/snippet}
		</Card>
	{:else if error}
		<Card title="Can’t open this link">
			<Notice>{error}</Notice>
			{#snippet footer()}
				<Button href={resolve('/')} variant="primary">Go to the games</Button>
			{/snippet}
		</Card>
	{:else}
		<p class="m-0 text-[13px] text-muted" role="status">Opening the link…</p>
	{/if}
</main>

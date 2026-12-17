<!--
	The leather panel at the top of home. Members see their name, handle,
	games played and which friends are online; guests see the name they
	play under, which they can change in place.
-->
<script lang="ts">
	import { resolve } from '$app/paths';
	import { firstName, listNames, plural } from '#lib/format.ts';
	import { friends, games, session } from '#lib/state.svelte.ts';
	import Avatar from './Avatar.svelte';
	import JoinCode from './JoinCode.svelte';
	import Leather from './Leather.svelte';

	const me = $derived(session.me);

	const played = $derived.by(() => {
		if (!me) return '';
		const counts = Object.entries(me.playCounts);
		const total = counts.reduce((n, [, c]) => n + c, 0);
		if (total === 0) return 'No games played yet';
		const [top] = counts.sort((a, b) => b[1] - a[1])[0];
		const name = games.value?.find((g) => g.id === top)?.name ?? top;
		return `${plural(total, 'game')} · mostly ${name}`;
	});

	const online = $derived((friends.value ?? []).filter((f) => f.online));
	const onlineText = $derived.by(() => {
		const names = online.map((f) => firstName(f.name));
		if (names.length <= 3) return `${listNames(names)} online`;
		return `${names.slice(0, 3).join(', ')} and ${names.length - 3} more online`;
	});

	// Follows the saved name until edited.
	let nameInput = $derived(session.guestName);

	function saveName() {
		session.setGuestName(nameInput);
		nameInput = session.guestName;
	}
</script>

<!-- A guest's line is longer, so the pieces sit further right. -->
<Leather
	pieces
	piecesLeft={me ? '26%' : '47%'}
	aria-label="Player"
	class="flex flex-wrap items-center gap-x-6 gap-y-3 rounded-xl px-5 py-[18px]"
>
	<div class="relative flex min-w-0 flex-[1_1_320px] items-center gap-3">
		{#if me}
			<Avatar variant="me" name={me.name} colour={me.avatarColour} />
			<div class="flex min-w-0 flex-col gap-0.5">
				<span class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
					<span class="text-[17px] font-bold [text-shadow:0_1px_0_rgba(0,0,0,0.2)]">{me.name}</span>
					<span class="text-[13px] text-leather-text">@{me.handle}</span>
				</span>
				<span class="text-[12.5px] text-leather-text">{played}</span>
			</div>
		{:else}
			<Avatar variant="pawn" name="" />
			<div class="flex min-w-0 flex-col gap-px">
				<label for="guest-name" class="sr-only">Your name</label>
				<input
					id="guest-name"
					type="text"
					maxlength="40"
					autocomplete="nickname"
					bind:value={nameInput}
					onblur={saveName}
					onkeydown={(e) => {
						if (e.key === 'Enter') e.currentTarget.blur();
						if (e.key === 'Escape') {
							nameInput = session.guestName;
							e.currentTarget.blur();
						}
					}}
					class="-ml-[7px] box-border min-h-[30px] w-[220px] max-w-full rounded-[7px] border border-transparent bg-transparent px-1.5 py-[3px] text-[17px] leading-[1.2] font-bold text-white transition-colors duration-150 [text-shadow:0_1px_0_rgba(0,0,0,0.2)] hover:border-white/35 focus:border-line-deep focus:bg-white focus:text-ink focus:inset-shadow-field focus:outline-none focus:[text-shadow:none]"
				/>
				<span class="text-[12.5px] text-leather-text">
					Guest on this device. <a href={resolve('/signin')} class="text-white underline hover:text-white focus-visible:outline-white"
						>Sign in</a
					> to keep friends and game history.
				</span>
			</div>
		{/if}
	</div>

	{#if me && online.length > 0}
		<a
			href={resolve('/friends')}
			class="relative flex items-center gap-2 px-1 text-leather-text-hi no-underline hover:text-white focus-visible:outline-white"
		>
			<span class="flex">
				{#each online.slice(0, 3) as f, i (f.id)}
					<Avatar variant="leather" name={f.name} colour={f.avatarColour} online overlap={i > 0} />
				{/each}
			</span>
			<span class="text-[13px]">{onlineText}</span>
		</a>
	{/if}

	<div class="relative max-w-full min-w-0">
		<JoinCode />
	</div>
</Leather>

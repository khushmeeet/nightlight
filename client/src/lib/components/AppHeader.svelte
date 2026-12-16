<!--
	The header on every screen. The logo leads home; members see
	Friends · Settings · Sign out, guests just Sign in (they rename
	themselves on the home screen).
-->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { plural } from '#lib/format.ts';
	import { withNext } from '#lib/paths.ts';
	import { session } from '#lib/state.svelte.ts';
	import Logo from './Logo.svelte';

	const link =
		'inline-flex min-h-[30px] items-center gap-1.5 rounded-md border-0 bg-transparent px-2 text-[13px] whitespace-nowrap text-muted no-underline hover:bg-sand hover:text-ink aria-[current=page]:bg-sand aria-[current=page]:font-semibold aria-[current=page]:text-ink';

	const current = (path: string) => (page.url.pathname.startsWith(path) ? 'page' : undefined);
	const requests = $derived(session.me?.badges.friendRequests ?? 0);
	// Signing in from a page comes back to it.
	const signin = $derived(
		page.route.id === '/signin' || page.route.id === '/signup'
			? resolve('/signin')
			: withNext('/signin', page.url.pathname + page.url.search)
	);

	async function signOut() {
		await session.signOut();
		await goto(resolve('/'));
	}
</script>

<header class="border-b border-line bg-linear-to-b from-white to-cream">
	<div
		data-header-row
		class="relative mx-auto flex min-h-11 max-w-[1072px] items-center justify-between gap-3 px-4"
	>
		<a href={resolve('/')} class="flex items-center gap-2 text-ink no-underline hover:text-ink">
			<!-- Members' three links fill a phone's header, so the wordmark steps aside. -->
			<Logo compact={session.member} />
		</a>
		{#if session.ready}
			<nav aria-label="Account" class="flex items-center gap-0.5">
				{#if session.member}
					<a href={resolve('/friends')} class={link} aria-current={current('/friends')}>
						Friends
						{#if requests > 0}
							<span
								class="inline-flex h-4 min-w-4 items-center justify-center rounded-full border border-blue-dark bg-blue px-1 text-[10.5px] font-semibold text-white"
								aria-hidden="true">{requests}</span
							>
							<span class="visually-hidden">, {plural(requests, 'request')} waiting</span>
						{/if}
					</a>
					<a href={resolve('/settings')} class={link} aria-current={current('/settings')}>Settings</a>
					<button type="button" class={link} onclick={signOut}>Sign out</button>
				{:else}
					<a href={signin} class={link} aria-current={current('/signin')}>Sign in</a>
				{/if}
			</nav>
		{/if}
	</div>
</header>

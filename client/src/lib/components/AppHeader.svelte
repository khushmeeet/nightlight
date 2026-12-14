<!--
	The header on every screen. The logo leads home; members see
	Friends · Settings · Sign out, guests Settings · Sign in.
-->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { session } from '#lib/state.svelte.ts';
	import Logo from './Logo.svelte';

	const link =
		'inline-flex min-h-[30px] items-center gap-1.5 rounded-md border-0 bg-transparent px-2 text-[13px] text-muted no-underline hover:bg-sand hover:text-ink aria-[current=page]:bg-sand aria-[current=page]:font-semibold aria-[current=page]:text-ink';

	const current = (path: string) => (page.url.pathname.startsWith(path) ? 'page' : undefined);
	const requests = $derived(session.me?.badges.friendRequests ?? 0);
	const next = $derived(
		page.url.pathname === '/' || page.url.pathname.startsWith('/sign')
			? ''
			: `?next=${encodeURIComponent(page.url.pathname + page.url.search)}`
	);

	async function signOut() {
		await session.signOut();
		await goto('/');
	}
</script>

<header class="border-b border-line bg-linear-to-b from-white to-cream">
	<div
		class="relative mx-auto flex min-h-11 max-w-[1072px] items-center justify-between gap-3 px-4"
	>
		<a href="/" class="flex items-center gap-2 text-ink no-underline hover:text-ink">
			<Logo />
		</a>
		{#if session.ready}
			<nav aria-label="Account" class="flex items-center gap-0.5">
				{#if session.member}
					<a href="/friends" class={link} aria-current={current('/friends')}>
						Friends
						{#if requests > 0}
							<span
								class="inline-flex h-4 min-w-4 items-center justify-center rounded-full border border-blue-dark bg-blue px-1 text-[10.5px] font-semibold text-white"
								aria-label="{requests} waiting">{requests}</span
							>
						{/if}
					</a>
					<a href="/settings" class={link} aria-current={current('/settings')}>Settings</a>
					<button type="button" class={link} onclick={signOut}>Sign out</button>
				{:else}
					<a href="/settings" class={link} aria-current={current('/settings')}>Settings</a>
					<a href="/signin{next}" class={link} aria-current={current('/signin')}>Sign in</a>
				{/if}
			</nav>
		{/if}
	</div>
</header>

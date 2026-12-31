<script lang="ts">
	import '../app.css';
	import favicon from '#lib/assets/favicon.svg';
	import AppHeader from '#lib/components/AppHeader.svelte';
	import AppFooter from '#lib/components/AppFooter.svelte';
	import { session } from '#lib/state.svelte.ts';
	import { onMount } from 'svelte';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	onMount(() => {
		void session.init();
	});
</script>

<svelte:head>
	<link rel="icon" type="image/svg+xml" href={favicon} />
	<meta name="theme-color" content="#fdfaf6" />
</svelte:head>

<div class="flex min-h-dvh flex-col">
	<AppHeader />
	{@render children()}
	<AppFooter />
</div>

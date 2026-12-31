<!--
	Intro: what Nightlight is, in one paragraph, and the ways in: straight
	to the games, or making an account first.
-->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import hero from '#lib/assets/hero.svg';
	import Button from '#lib/components/Button.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { session } from '#lib/state.svelte.ts';

	function enter(e: MouseEvent) {
		e.preventDefault();
		session.markWelcomed();
		void goto(resolve('/'));
	}
</script>

<svelte:head><title>Nightlight · Play classic games with friends</title></svelte:head>

<main class="flex flex-1 items-center justify-center px-4 pt-10 pb-12">
	<div class="flex w-full max-w-[560px] flex-col items-center gap-[22px] text-center">
		<img
			src={hero}
			alt="Two friends playing a board game under a hanging lamp at night"
			width="598"
			height="390"
			class="block h-auto w-full rounded-2xl"
		/>
		<div class="flex max-w-[500px] flex-col items-center gap-2">
			<h1 class="m-0 text-[22px] font-bold tracking-[-0.015em]">Nightlight</h1>
			<p class="m-0 text-start text-[15px] leading-[1.6] text-pretty text-ink-soft">
				A place to play classic games in your browser — chess, checkers, hearts, dice and a few
				others. Play on your own, or start a game and send the link to a friend; they join straight
				from it. You don’t need an account to play, though one lets you add friends and keep slow
				games going. There are no ads.
			</p>
		</div>
		<div class="flex flex-col items-center gap-2.5">
			<div class="flex flex-wrap justify-center gap-2.5">
				<Button variant="primary" size="lg" href={resolve('/')} onclick={enter}>
					Go to the games<Icon name="arrow" />
				</Button>
				{#if !session.member}
					<Button size="lg" href={resolve('/signup')}>Create an account</Button>
				{/if}
			</div>
			{#if !session.member}
				<span class="text-[13px] text-muted">Have an account? <a href={resolve('/signin')}>Sign in</a></span>
			{/if}
		</div>
	</div>
</main>

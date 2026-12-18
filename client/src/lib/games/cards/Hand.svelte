<!--
	Your hand, fanned along the bottom of the table. Cards you can play now
	stand raised; the others are darkened. Picked cards (to pass, say)
	stand higher still, with a ring.

	A card that leaves the hand flies from where it stood to where it
	lands; cards that come in fly from where they were, a new hand being
	dealt one card after another; the rest close up.
-->
<script lang="ts">
	import { untrack } from 'svelte';
	import { flip } from 'svelte/animate';
	import PlayingCard from '../PlayingCard.svelte';
	import { arrive, Arrivals, reducedMotion, rememberBefore, settleFn } from '../motion.svelte.ts';

	let {
		cards,
		playable,
		active,
		picked = [],
		picking = false,
		marked = [],
		from = 'deck',
		onplay
	}: {
		cards: string[];
		/** Whether a card may be pressed now. */
		playable: (card: string) => boolean;
		/** True when it is your turn to choose: unplayable cards are then darkened. */
		active: boolean;
		picked?: string[];
		/** Pressing a card picks it rather than playing it. */
		picking?: boolean;
		/** Cards to point out, such as those passed to you; they get a dot. */
		marked?: string[];
		/** The [data-origin] a card drawn into the hand comes from, if it wasn't seen on the table. */
		from?: string;
		onplay: (card: string) => void;
	} = $props();

	let group = $state<HTMLElement>();
	const arrivals = new Arrivals();
	$effect.pre(() => {
		arrivals.note(cards);
		untrack(() => arrivals.heard());
	});
	rememberBefore(() => group, () => cards);
	const closeUp = (node: Element, rects: { from: DOMRect; to: DOMRect }) =>
		flip(node, rects, { duration: reducedMotion() ? 0 : 180, easing: settleFn });
</script>

<div class="flex justify-center pt-3.5" role="group" aria-label="Your hand" bind:this={group}>
	{#each cards as card, i (card)}
		{@const ok = active && playable(card)}
		{@const up = picked.includes(card)}
		<button
			type="button"
			class={[
				'relative block rounded-lg border-0 bg-transparent p-0 transition-transform duration-[180ms] ease-settle',
				i > 0 && '-ml-9 sm:-ml-5',
				up
					? '-translate-y-6 cursor-pointer'
					: ok
						? '-translate-y-3 cursor-pointer hover:-translate-y-5'
						: 'cursor-default',
				'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white'
			]}
			aria-disabled={!ok}
			aria-pressed={picking ? up : undefined}
			data-fly={card}
			in:arrive={arrivals.params(card, from)}
			animate:closeUp
			onclick={() => ok && onplay(card)}
		>
			<PlayingCard
				{card}
				dim={active && !ok && !up}
				class={up ? 'rounded-[6px] outline-3 outline-offset-0 outline-[#f3d27a]' : ''}
			/>
			{#if marked.includes(card)}
				<span class="visually-hidden">, passed to you</span>
				<span
					class="absolute -top-2.5 left-1/2 size-2 -translate-x-1/2 rounded-full bg-[#7fb0ff] shadow-[0_0_0_2px_rgba(255,255,255,0.8)]"
					aria-hidden="true"
				></span>
			{/if}
		</button>
	{/each}
</div>

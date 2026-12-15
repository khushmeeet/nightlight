<!--
	A card from the classic deck, such as "QS" or "TH", drawn face up; or
	a card back. Needs DeckDefs on the page. It is only the picture: a
	hand of cards that can be played is made of these inside buttons.
-->
<script lang="ts">
	import type { ClassValue } from 'svelte/elements';
	import { cardName, ink, pipSize, pips, rankLabel, red, suits } from './cards/deck.ts';

	let {
		card,
		back = false,
		colour = 'r',
		size = 'md',
		sideways = false,
		dim = false,
		label,
		class: extra = ''
	}: {
		card?: string;
		/** Shows the back instead of the face. */
		back?: boolean;
		/** The back's colour: classic red or classic blue. */
		colour?: 'r' | 'b';
		/** md is a card on the table; lg the deck sheet; sm and xs a stack of backs. */
		size?: 'xs' | 'sm' | 'md' | 'lg';
		/** Lies on its side, for a player at the left or right of the table. */
		sideways?: boolean;
		/** Darkened, for cards that can't be played now. */
		dim?: boolean;
		/** What a screen reader hears; the card's name by default. Empty hides it. */
		label?: string;
		class?: ClassValue;
	} = $props();

	const suit = $derived(card ? suits[card[1]] : undefined);
	const rank = $derived(card?.[0] ?? '');
	const fill = $derived(suit?.red ? red : ink);
	const name = $derived(label ?? (back || !card ? 'face-down card' : cardName(card)));
	const court = $derived(rank === 'J' || rank === 'Q' || rank === 'K');

	const sizes = {
		xs: 'h-[38px] w-[26px]',
		sm: 'h-[50px] w-9',
		md: 'h-[88px] w-[63px]',
		lg: 'h-28 w-20'
	};
	const flatSizes = { xs: 'h-[26px] w-[38px]', sm: 'h-9 w-[50px]', md: 'h-[63px] w-[88px]', lg: 'h-20 w-28' };
	const shadow = $derived(
		back && (size === 'xs' || size === 'sm')
			? 'drop-shadow(0 1px 1px rgba(0,0,0,.35))'
			: 'drop-shadow(0 1px 0 rgba(0,0,0,.12)) drop-shadow(0 4px 5px rgba(0,0,0,.28))'
	);
</script>

{#snippet index()}
	<text
		x="0"
		y="0"
		transform="translate(4.2 17.5) scale(.78 1)"
		style:font="800 17px 'Bodoni Moda', 'Bodoni 72', Didot, 'Times New Roman', serif"
		style:letter-spacing="-0.3px">{rankLabel(card ?? '')}</text
	>
	<use href="#{suit?.symbol}" x="4.4" y="20.5" width="9" height="9" />
{/snippet}

<svg
	viewBox={sideways ? '0 0 112 80' : '0 0 80 112'}
	class={['block flex-none overflow-visible', sideways ? flatSizes[size] : sizes[size], extra]}
	style:filter={dim ? `brightness(.8) saturate(.7) ${shadow}` : shadow}
	role={label === '' ? undefined : 'img'}
	aria-label={label === '' ? undefined : name}
	aria-hidden={label === '' ? 'true' : undefined}
>
	<g transform={sideways ? 'translate(112 0) rotate(90)' : undefined}>
		{#if back || !card || !suit}
			<use href="#vc-back-{colour}" width="80" height="112" />
		{:else}
			<rect x=".5" y=".5" width="79" height="111" rx="5" fill="#ffffff" stroke="#cfcfcf" />
			<g {fill}>
				{@render index()}
				<g transform="rotate(180 40 56)">{@render index()}</g>
				{#if rank === 'A' && card[1] === 'S'}
					<!-- The ace of spades is printed large, with a white inner line. -->
					<use href="#s-spade" x="14" y="27" width="52" height="52" />
					<use
						href="#s-spade"
						x="21"
						y="34"
						width="38"
						height="38"
						fill="none"
						stroke="#ffffff"
						stroke-width=".9"
					/>
					<circle cx="40" cy="47" r="2.4" fill="#ffffff" />
				{:else if rank === 'A'}
					<use href="#{suit.symbol}" x="26" y="42" width="28" height="28" />
				{:else if !court}
					{#each pips[rank] ?? [] as [x, y, flipped], i (i)}
						<use
							href="#{suit.symbol}"
							{x}
							{y}
							width={pipSize}
							height={pipSize}
							transform={flipped
								? `rotate(180 ${x + pipSize / 2} ${y + pipSize / 2})`
								: undefined}
						/>
					{/each}
				{/if}
			</g>
			{#if court}
				<use href="#vc-{rank}" x="15.5" y="10" width="49" height="92" />
				<g {fill}>
					<use href="#{suit.symbol}" x="18" y="16.6" width="9" height="9" />
					<use
						href="#{suit.symbol}"
						x="53"
						y="86.4"
						width="9"
						height="9"
						transform="rotate(180 57.5 90.9)"
					/>
				</g>
			{/if}
		{/if}
	</g>
</svg>

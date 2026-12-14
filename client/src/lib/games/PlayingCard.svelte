<!--
	A playing card such as "QS", face up, or a card back. Given onclick it
	is a button; raised marks it as picked.
-->
<script lang="ts">
	import type { ClassValue } from 'svelte/elements';

	let {
		card,
		back = false,
		size = 'md',
		raised = false,
		disabled = false,
		dim = false,
		label,
		onclick,
		class: extra = ''
	}: {
		card?: string;
		back?: boolean;
		size?: 'sm' | 'md';
		raised?: boolean;
		disabled?: boolean;
		/** Faded, for cards that can't be played now. */
		dim?: boolean;
		label?: string;
		onclick?: () => void;
		class?: ClassValue;
	} = $props();

	const suits: Record<string, { glyph: string; name: string; red: boolean }> = {
		C: { glyph: '♣', name: 'clubs', red: false },
		D: { glyph: '♦', name: 'diamonds', red: true },
		S: { glyph: '♠', name: 'spades', red: false },
		H: { glyph: '♥', name: 'hearts', red: true }
	};
	const ranks: Record<string, string> = { T: '10', J: 'J', Q: 'Q', K: 'K', A: 'A' };
	const rankNames: Record<string, string> = { T: 'ten', J: 'jack', Q: 'queen', K: 'king', A: 'ace' };

	const rank = $derived(card ? (ranks[card[0]] ?? card[0]) : '');
	const suit = $derived(card ? suits[card[1]] : undefined);
	const name = $derived(
		label ?? (card && suit ? `${rankNames[card[0]] ?? card[0]} of ${suit.name}` : 'card')
	);

	const box = $derived([
		'relative box-border inline-flex flex-none flex-col rounded-[7px] border select-none',
		size === 'md' ? 'h-[68px] w-12 p-1' : 'h-[50px] w-9 p-[3px]',
		back
			? 'border-[#1f4d8a] bg-[repeating-linear-gradient(45deg,#2f6ac0_0_4px,#2a5fae_4px_8px)] shadow-[inset_0_0_0_2px_#fff,0_1px_2px_rgba(0,0,0,0.25)]'
			: 'border-line-strong bg-linear-to-b from-white to-cream shadow-[0_1px_2px_rgba(97,45,0,0.18)]',
		suit?.red ? 'text-[#c23b2a]' : 'text-ink',
		raised && '-translate-y-2.5 shadow-[0_6px_12px_-4px_rgba(26,90,224,0.5)] ring-2 ring-blue',
		dim && 'opacity-55',
		'transition-[translate,box-shadow,opacity] duration-150 ease-settle',
		extra
	]);
</script>

{#snippet face()}
	{#if !back && suit}
		<span class={['leading-none font-bold', size === 'md' ? 'text-[15px]' : 'text-xs']}>{rank}</span>
		<span class={['leading-none', size === 'md' ? 'text-[13px]' : 'text-[10px]']}>{suit.glyph}</span>
		<span
			class={[
				'absolute right-1 bottom-0.5 leading-none',
				size === 'md' ? 'text-[26px]' : 'text-[18px]'
			]}>{suit.glyph}</span
		>
	{/if}
{/snippet}

{#if onclick}
	<button
		type="button"
		class={[
			box,
			'cursor-pointer enabled:hover:-translate-y-1 disabled:cursor-default focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue'
		]}
		aria-label={name}
		aria-pressed={raised}
		{disabled}
		{onclick}
	>
		{@render face()}
	</button>
{:else}
	<span class={box} role="img" aria-label={back ? 'face-down card' : name}>{@render face()}</span>
{/if}

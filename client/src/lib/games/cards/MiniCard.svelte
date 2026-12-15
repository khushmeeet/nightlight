<!-- A small card showing only its corner index, for lists beside the table. -->
<script lang="ts">
	import { cardName, rankLabel, suits } from './deck.ts';

	let { card, dim = false }: { card: string; dim?: boolean } = $props();
	const suit = $derived(suits[card[1]]);
</script>

<span
	class={[
		'relative box-border block h-[50px] w-9 flex-none rounded-[5px] border border-[#cfcfcf] bg-white shadow-[inset_0_1px_0_#fff,0_1px_0_#bfae8e]',
		suit?.red ? 'text-[#d0202b]' : 'text-[#141414]',
		dim && 'opacity-60'
	]}
	role="img"
	aria-label={cardName(card)}
>
	<span
		class="absolute top-1 left-1 flex flex-col items-center gap-0.5 font-['Bodoni_Moda','Bodoni_72',Didot,serif] text-xs leading-none font-extrabold tracking-[-0.02em]"
	>
		{rankLabel(card)}
		<svg viewBox="0 0 20 20" fill="currentColor" class="size-2.5" aria-hidden="true">
			<use href="#{suit?.symbol}" />
		</svg>
	</span>
</span>

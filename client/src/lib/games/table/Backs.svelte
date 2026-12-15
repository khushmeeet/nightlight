<!-- Another player's hand, face down: a fan of small card backs. -->
<script lang="ts">
	import PlayingCard from '../PlayingCard.svelte';

	let {
		count,
		label,
		sideways = false,
		max = 13
	}: { count: number; label: string; sideways?: boolean; max?: number } = $props();
</script>

<div class={['flex', sideways && 'flex-col']} role="img" aria-label={label}>
	{#each { length: Math.min(count, max) }, i (i)}
		<PlayingCard
			back
			size="xs"
			{sideways}
			label=""
			class={i > 0 ? (sideways ? '-mt-[18px]' : '-ml-[18px]') : ''}
		/>
	{/each}
</div>

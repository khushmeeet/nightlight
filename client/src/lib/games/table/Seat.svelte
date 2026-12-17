<!--
	A player at a card table: avatar, name and a count (points this round,
	or cards left). The player whose turn it is lights up.
-->
<script lang="ts">
	import TableAvatar from './TableAvatar.svelte';

	let {
		name,
		avatarName = name,
		colour,
		count,
		countLabel,
		turn = false,
		away = false,
		left = false,
		out = false
	}: {
		name: string;
		/** The name the initials come from, when name is "You". */
		avatarName?: string;
		colour: string;
		/** A number such as points or cards left, or a short tag such as a seat wind. */
		count?: number | string;
		/** What the count means, for screen readers: "points". */
		countLabel?: string;
		turn?: boolean;
		away?: boolean;
		/** The player left the game, which went on without them. */
		left?: boolean;
		/** Out of this hand, such as a folded poker player. */
		out?: boolean;
	} = $props();
</script>

<span
	class={[
		'inline-flex items-center gap-2 rounded-full py-[3px] pr-2.5 pl-[3px] text-[13px] font-semibold whitespace-nowrap',
		turn
			? 'bg-linear-to-b from-[#fffdf8] to-[#f3e9d4] text-ink shadow-[inset_0_1px_0_#fff,0_1px_0_#c9b99d,0_3px_6px_-2px_rgba(0,0,0,0.45)]'
			: 'bg-black/22 shadow-[inset_0_1px_2px_rgba(0,0,0,0.28)]'
	]}
>
	<!-- Only the avatar fades for a player who is away, left or out: faded
	     text would be too faint to read on the felt. -->
	<span class={['inline-flex', (left || out) && 'opacity-50', away && !left && !out && 'opacity-70']}>
		<TableAvatar name={avatarName} {colour} size={28} />
	</span>
	<span>{name}{#if turn}<span class="visually-hidden">, to play</span>{/if}</span>
	{#if left}
		<span class="text-[11.5px] font-medium text-leather-text">left</span>
	{:else if away}
		<span class={['text-[11.5px] font-medium', turn ? 'text-muted' : 'text-leather-text']}>away</span>
	{/if}
	{#if count !== undefined}
		<span
			class={[
				'rounded-full px-[7px] py-px text-[11.5px] font-bold tabular-nums',
				turn ? 'bg-[#efe2c6] text-ink-soft' : 'bg-white/14 text-leather-text-hi'
			]}
			>{count}{#if countLabel}<span class="visually-hidden">&nbsp;{countLabel}</span>{/if}</span
		>
	{/if}
</span>

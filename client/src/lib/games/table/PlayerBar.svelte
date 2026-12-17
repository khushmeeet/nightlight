<!--
	A player beside a board: avatar, name, a line about them (handle and
	colour), and their clock, lit while it runs.
-->
<script lang="ts">
	import { formatClock } from '../../live.svelte.ts';
	import TableAvatar from './TableAvatar.svelte';

	let {
		name,
		colour,
		you = false,
		meta,
		clock = null,
		running = false,
		surface = 'felt',
		width
	}: {
		name: string;
		colour: string;
		you?: boolean;
		meta: string;
		/** Milliseconds left, or null without a clock. */
		clock?: number | null;
		running?: boolean;
		surface?: 'felt' | 'page';
		/** The widest the bar grows, in pixels, to line up with its board. */
		width?: number;
	} = $props();

	const page = $derived(surface === 'page');
</script>

<div class="flex w-full items-center gap-2.5" style:max-width={width ? `${width}px` : undefined}>
	<TableAvatar {name} {colour} />
	<div class="flex min-w-0 flex-col">
		<span
			class={[
				'truncate text-sm font-bold',
				page ? 'text-ink' : '[text-shadow:0_1px_0_rgba(0,0,0,0.2)]'
			]}
		>
			{name}
			{#if you}
				<span class={['font-medium', page ? 'text-muted' : 'text-leather-text']}>(you)</span>
			{/if}
		</span>
		<span class={['truncate text-[12.5px]', page ? 'text-muted' : 'text-leather-text']}>{meta}</span>
	</div>
	{#if clock !== null}
		<span
			class={[
				'ml-auto rounded-lg px-3 py-2 font-mono text-[17px] leading-none font-bold tabular-nums',
				running
					? clock < 20_000
						? 'bg-linear-to-b from-[#e0574c] to-[#b3261e] text-white shadow-[inset_0_1px_0_rgba(255,255,255,0.3),0_3px_6px_-2px_rgba(0,0,0,0.45)]'
						: 'bg-linear-to-b from-[#fffdf8] to-[#f3e9d4] text-ink shadow-[inset_0_1px_0_#fff,0_1px_0_#c9b99d,0_3px_6px_-2px_rgba(0,0,0,0.45)]'
					: page
						? 'bg-sand text-ink-soft shadow-[inset_0_0_0_1px_#ebdfcb]'
						: 'bg-black/22 text-leather-text shadow-[inset_0_1px_2px_rgba(0,0,0,0.3)]'
			]}
			role="timer"
			aria-label="{you ? 'Your' : `${name}’s`} clock: {formatClock(clock)}">{formatClock(clock)}</span
		>
	{/if}
</div>

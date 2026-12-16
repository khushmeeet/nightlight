<!--
	A game screen's body: the table on the left and a 300px side panel on
	the right, one above the other on narrower screens (up to 1024px for a
	table that needs the room, such as Poker's eight seats). Card and tile games
	sit on the green felt; board games ("page") put the board on the page,
	and the screen narrows to line the board up with the header. A game
	may add a bar under the table. A board with a player above it marks
	itself data-board, and the side panel starts level with the board.
-->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import { panel } from '../../ui.ts';
	import type { Frame } from '../types.ts';

	let {
		frame,
		label,
		surface = 'felt',
		hint,
		title,
		rules = [],
		table,
		side,
		below,
		roomy = false
	}: {
		frame: Frame;
		/** Names the table for screen readers: "Chess board", "Hearts table". */
		label: string;
		surface?: 'felt' | 'page';
		/** What to do now, under whose turn it is. */
		hint?: string;
		/** Says whose turn it is in the game's own words, in place of "Your move". */
		title?: string;
		/** The game's rules as label and value rows, above the table's settings. */
		rules?: [string, string][];
		table: Snippet;
		/** The game's own side panel sections, between the status and the actions. */
		side?: Snippet;
		/** A bar under the table, such as Poker's betting buttons. */
		below?: Snippet;
		/** The table needs more width: the side panel stays below it until 1024px. */
		roomy?: boolean;
	} = $props();

	let section = $state<HTMLElement>();
	/** How far below the table's top the board starts, when a player sits above it. */
	let boardTop = $state(0);
	$effect(() => {
		const top = section;
		const board = top?.querySelector<HTMLElement>('[data-board]');
		if (!top || !board) return;
		const measure = () => {
			boardTop = board.getBoundingClientRect().top - top.getBoundingClientRect().top;
		};
		const watch = new ResizeObserver(measure);
		watch.observe(top);
		watch.observe(board);
		return () => watch.disconnect();
	});
</script>

<div
	class={[
		'grid items-start gap-4',
		roomy
			? 'min-[1024px]:grid-cols-[minmax(0,1fr)_300px]'
			: 'min-[861px]:grid-cols-[minmax(0,1fr)_300px]'
	]}
	data-surface={surface}
>
	{#snippet felt()}
		<section
			bind:this={section}
			aria-label={label}
			class={[
				'relative min-w-0',
				surface === 'felt' &&
					'overflow-hidden rounded-[14px] border border-leather-line bg-leather bg-linear-to-b from-white/8 via-white/0 to-black/10 text-white shadow-panel'
			]}
		>
			{@render table()}
		</section>
	{/snippet}
	{#if below}
		<div class="flex min-w-0 flex-col gap-3">
			{@render felt()}
			{@render below()}
		</div>
	{:else}
		{@render felt()}
	{/if}
	<!-- Beside the table, the panel lines up with the board's top edge. -->
	<aside
		class={[
			panel,
			'flex flex-col overflow-hidden',
			roomy ? 'min-[1024px]:mt-(--board-top)' : 'min-[861px]:mt-(--board-top)'
		]}
		style:--board-top="{boardTop}px"
		aria-label="Game"
	>
		{@render frame.status(hint, title)}
		{@render side?.()}
		{@render frame.actions()}
		{@render frame.info(rules)}
	</aside>
</div>

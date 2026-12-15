<!--
	A game screen's body: the table on the left and a 300px side panel on
	the right, one above the other on narrow screens. Card and tile games
	sit on the green felt; board games ("page") put the board on the page,
	and the screen narrows to line the board up with the header.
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
		side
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
	} = $props();
</script>

<div
	class="grid items-start gap-4 min-[861px]:grid-cols-[minmax(0,1fr)_300px]"
	data-surface={surface}
>
	<section
		aria-label={label}
		class={[
			'relative min-w-0',
			surface === 'felt' &&
				'overflow-hidden rounded-[14px] border border-leather-line bg-leather bg-linear-to-b from-white/8 via-white/0 to-black/10 text-white shadow-panel'
		]}
	>
		{@render table()}
	</section>
	<aside class="{panel} flex flex-col overflow-hidden" aria-label="Game">
		{@render frame.status(hint, title)}
		{@render side?.()}
		{@render frame.actions()}
		{@render frame.info(rules)}
	</aside>
</div>

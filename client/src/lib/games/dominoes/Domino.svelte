<!--
	One domino face up, in Mahjong's ivory on a gold back: two squares of
	pips with a brass pin between them. It lies across the line, or stands
	up (a double in the line, a tile in your hand, the turn of the line).
-->
<script lang="ts">
	let {
		a,
		b,
		upright = false,
		size = 'line'
	}: {
		/** The pips on the left half, or the top half when upright. */
		a: number;
		b: number;
		upright?: boolean;
		/** line: 26px squares, in the line of play; hand: 34px, in your hand. */
		size?: 'line' | 'hand';
	} = $props();

	const s = $derived(size === 'hand' ? 34 : 26);
	const w = $derived(upright ? s : s * 2);
	const h = $derived(upright ? s * 2 : s);

	// Pips on a 3 × 3 grid of quarters, by number; six stands in two columns.
	const layout: Record<number, [number, number][]> = {
		0: [],
		1: [[2, 2]],
		2: [
			[1, 1],
			[3, 3]
		],
		3: [
			[1, 1],
			[2, 2],
			[3, 3]
		],
		4: [
			[1, 1],
			[3, 1],
			[1, 3],
			[3, 3]
		],
		5: [
			[1, 1],
			[3, 1],
			[2, 2],
			[1, 3],
			[3, 3]
		],
		6: [
			[1, 1],
			[1, 2],
			[1, 3],
			[3, 1],
			[3, 2],
			[3, 3]
		]
	};
	/** Each pip's centre on the whole tile. */
	const pips = $derived(
		[a, b].flatMap((v, half) =>
			(layout[v] ?? []).map(([x, y]) => {
				const px = (x * s) / 4;
				const py = (y * s) / 4;
				return upright ? [px, py + half * s] : [px + half * s, py];
			})
		)
	);
</script>

<span
	class="relative box-border inline-block flex-none rounded-[5px] bg-linear-to-b from-[#fffdf6] to-[#f3eedf] align-middle shadow-[inset_0_-1px_0_#ddd5c0,0_2px_0_#e9e1cb,0_4px_0_#d29a3c,0_5px_0_#a8731f,0_6px_7px_-3px_rgba(0,0,0,0.5)]"
	style:width="{w}px"
	style:height="{h}px"
>
	<svg viewBox="0 0 {w} {h}" width={w} height={h} aria-hidden="true" class="block">
		{#each pips as [x, y], i (i)}
			<circle cx={x} cy={y} r={s * 0.085} fill="#292117" />
		{/each}
		{#if upright}
			<path d="M{s * 0.18} {s} H{s * 0.82}" stroke="#c9b99d" stroke-width="1.2" />
			<circle cx={s / 2} cy={s} r={s * 0.06} fill="#b08540" />
		{:else}
			<path d="M{s} {s * 0.18} V{s * 0.82}" stroke="#c9b99d" stroke-width="1.2" />
			<circle cx={s} cy={s / 2} r={s * 0.06} fill="#b08540" />
		{/if}
	</svg>
</span>

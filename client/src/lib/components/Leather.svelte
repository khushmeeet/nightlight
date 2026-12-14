<!--
	The green leather panel, drawn in the same flat style as the game art:
	one green with a hard-edged lit corner and a shaded lower edge, a
	pebbled pattern for the grain, and a stitch line of rounded dashes
	with its shadow under it.
-->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLAttributes } from 'svelte/elements';

	let {
		class: extra = '',
		stitchRadius = 8,
		children,
		...rest
	}: HTMLAttributes<HTMLElement> & { stitchRadius?: number; children: Snippet } = $props();

	const uid = $props.id();
	const pebbles = `nl-pebbles-${uid}`;
	// The stitch runs 7px inside the edge, so its corners sit inside the panel's.
	const stitch = $derived(Math.max(stitchRadius - 1, 0));
</script>

<section
	class="relative overflow-hidden border border-leather-line bg-leather text-white shadow-leather inset-shadow-[0_1px_0_rgba(255,255,255,0.16),0_-5px_0_rgba(0,0,0,0.1)] [&>:not(.lx)]:relative [&>:not(.lx)]:z-1 {extra}"
	{...rest}
>
	<svg aria-hidden="true" class="lx pointer-events-none absolute inset-0 size-full">
		<defs>
			<pattern id={pebbles} width="14" height="12" patternUnits="userSpaceOnUse">
				<circle cx="3" cy="3" r="1.1" fill="#1c5532" opacity=".45" />
				<circle cx="10" cy="9" r="1.1" fill="#1c5532" opacity=".45" />
				<circle cx="10" cy="2.4" r=".7" fill="#fff" opacity=".08" />
				<circle cx="3" cy="8.4" r=".7" fill="#fff" opacity=".08" />
			</pattern>
		</defs>
		<rect width="100%" height="100%" fill="url(#{pebbles})" />
		<!-- The lit corner: a flat, hard-edged shape rather than a glow. -->
		<ellipse cx="24%" cy="-8%" rx="58%" ry="62%" fill="#fff" opacity=".07" />
		<ellipse cx="18%" cy="-12%" rx="30%" ry="34%" fill="#fff" opacity=".05" />
	</svg>
	<svg
		aria-hidden="true"
		class="lx pointer-events-none absolute inset-[7px] size-[calc(100%-14px)] overflow-visible"
	>
		<rect
			width="100%"
			height="100%"
			rx={stitch}
			y="1.2"
			fill="none"
			stroke="#0f3d22"
			stroke-opacity=".45"
			stroke-width="1.6"
			stroke-dasharray="6 4"
			stroke-linecap="round"
		/>
		<rect
			width="100%"
			height="100%"
			rx={stitch}
			fill="none"
			stroke="#ecdeb2"
			stroke-opacity=".75"
			stroke-width="1.6"
			stroke-dasharray="6 4"
			stroke-linecap="round"
		/>
	</svg>
	{@render children()}
</section>

<!--
	The green leather panel in its illustrated style: a smooth green, lit
	from above and darker below. With `pieces`, game silhouettes in deeper
	and lighter greens (fanned cards, a pawn, stones) sit low behind the
	content, `piecesLeft` from the left edge. They show only on wide
	screens, where they fall in the gap between the panel's contents.
-->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLAttributes } from 'svelte/elements';

	let {
		class: extra = '',
		pieces = false,
		piecesLeft = '26%',
		children,
		...rest
	}: HTMLAttributes<HTMLElement> & {
		pieces?: boolean;
		piecesLeft?: string;
		children: Snippet;
	} = $props();
</script>

<section
	class="relative overflow-hidden border border-leather-line bg-leather text-white shadow-leather [&>:not(.lx)]:relative [&>:not(.lx)]:z-1 {extra}"
	style:background-image="linear-gradient(180deg, rgba(255,255,255,.08), rgba(255,255,255,0) 50%, rgba(0,0,0,.10))"
	{...rest}
>
	{#if pieces}
		<svg
			viewBox="0 0 340 150"
			aria-hidden="true"
			class="lx pointer-events-none absolute -bottom-[30px] hidden h-[101px] w-[230px] lg:block"
			style:left={piecesLeft}
		>
			<!-- fanned cards -->
			<g transform="rotate(-18 150 150)">
				<rect x="118" y="20" width="62" height="88" rx="8" fill="#1f5c39" stroke="rgba(255,255,255,.12)" />
			</g>
			<g transform="rotate(-4 150 150)">
				<rect x="118" y="20" width="62" height="88" rx="8" fill="#2f7a4c" stroke="rgba(255,255,255,.14)" />
				<path
					d="M149 66 C140 60 138 53 142 50 C145 48 148 50 149 53 C150 50 153 48 156 50 C160 53 158 60 149 66 Z"
					fill="#1f5c39"
				/>
			</g>
			<g transform="rotate(12 150 150)">
				<rect x="118" y="20" width="62" height="88" rx="8" fill="#3a8a5a" stroke="rgba(255,255,255,.16)" />
				<path d="M149 50 l8 11 -8 11 -8 -11z" fill="#245f3c" />
			</g>
			<!-- pawn -->
			<path
				d="M48 128 h44 a4 4 0 0 0 -4 -8 h-36 a4 4 0 0 0 -4 8z M55 120 C57 108 63 100 64 92 h12 C77 100 83 108 85 120 Z"
				fill="#174a2d"
			/>
			<rect x="58" y="86" width="24" height="7" rx="3.5" fill="#174a2d" />
			<circle cx="70" cy="74" r="13" fill="#174a2d" />
			<!-- stones -->
			<circle cx="250" cy="96" r="16" fill="#173f29" />
			<circle cx="278" cy="110" r="16" fill="#4a9a6b" />
			<circle cx="226" cy="118" r="12" fill="#173f29" />
		</svg>
	{/if}
	{@render children()}
</section>

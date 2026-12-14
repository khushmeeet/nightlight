<!--
	The green leather panel: grain from an SVG noise filter, a lit corner,
	a darkened edge and a double stitch line.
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
	const grain = `nl-grain-${uid}`;
</script>

<section
	class="relative overflow-hidden border border-leather-line bg-leather text-white shadow-leather [&>:not(.lx)]:relative [&>:not(.lx)]:z-1 {extra}"
	style:background-image="radial-gradient(90% 130% at 28% 0%, rgba(255,255,255,.13), rgba(255,255,255,0) 60%), radial-gradient(120% 160% at 50% 45%, rgba(0,0,0,0) 50%, rgba(0,0,0,.22) 100%)"
	{...rest}
>
	<svg
		aria-hidden="true"
		class="lx pointer-events-none absolute inset-0 size-full opacity-45 mix-blend-multiply"
	>
		<filter id={grain} x="0" y="0" width="100%" height="100%">
			<feTurbulence type="fractalNoise" baseFrequency="0.75" numOctaves="4" seed="11" result="n" />
			<feDiffuseLighting in="n" lighting-color="#fff" surfaceScale="1.6" result="l">
				<feDistantLight azimuth="235" elevation="58" />
			</feDiffuseLighting>
			<feColorMatrix in="l" type="saturate" values="0" />
		</filter>
		<rect width="100%" height="100%" filter="url(#{grain})" />
	</svg>
	<span
		aria-hidden="true"
		class="lx pointer-events-none absolute inset-1.5 translate-y-px border border-dashed border-black/22"
		style:border-radius="{stitchRadius}px"
	></span>
	<span
		aria-hidden="true"
		class="lx pointer-events-none absolute inset-1.5 border border-dashed border-[rgba(236,222,178,0.5)]"
		style:border-radius="{stitchRadius}px"
	></span>
	{@render children()}
</section>

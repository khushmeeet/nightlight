<!--
	A round avatar with initials in the person's colour, and optionally a
	presence dot: green when online, sand when away. "leather" sizes and
	rings it for the profile panel; "pawn" draws the guest's pawn instead.
-->
<script lang="ts">
	import { initials } from '#lib/format.ts';

	let {
		name,
		colour = '#7a6a58',
		size = 36,
		online,
		variant = 'plain',
		overlap = false
	}: {
		name: string;
		colour?: string;
		size?: 28 | 36 | 44;
		/** Shows a presence dot when set. */
		online?: boolean;
		variant?: 'plain' | 'leather' | 'pawn' | 'me';
		overlap?: boolean;
	} = $props();

	const text = $derived({ 28: 'text-[10.5px]', 36: 'text-xs', 44: 'text-sm' }[size]);
	const dark = $derived(isLight(colour));

	/** Light colours, such as the designs' yellow, take dark initials. */
	function isLight(hex: string): boolean {
		const m = /^#?([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(hex);
		if (!m) return false;
		const [r, g, b] = m.slice(1).map((x) => parseInt(x, 16) / 255);
		return 0.2126 * r + 0.7152 * g + 0.0722 * b > 0.62;
	}
</script>

{#if variant === 'pawn'}
	<span
		aria-hidden="true"
		class="inline-flex size-11 flex-none items-center justify-center rounded-full border border-line-deep bg-linear-to-b from-white to-[#f1e5d1] shadow-[inset_0_1px_0_#fff,0_1px_2px_rgba(0,0,0,0.25)]"
	>
		<svg width="20" height="20" viewBox="0 0 64 64">
			<circle cx="32" cy="17" r="9" fill="#8a8276" />
			<path d="M24 46 Q26 32 29 27 H35 Q38 32 40 46 Z" fill="#8a8276" />
			<rect x="18" y="45" width="28" height="9" rx="4.5" fill="#8a8276" />
		</svg>
	</span>
{:else if variant === 'me'}
	<!-- The member's own avatar on the profile panel: a glossy disc. -->
	<span
		aria-hidden="true"
		class={[
			'inline-flex size-11 flex-none items-center justify-center rounded-full border border-black/20 text-sm font-bold shadow-[inset_0_1px_0_rgba(255,255,255,0.3),0_1px_2px_rgba(0,0,0,0.25)]',
			dark ? 'text-ink' : 'text-white'
		]}
		style:background="linear-gradient(rgba(255,255,255,.18), rgba(0,0,0,.06)), {colour}"
		>{initials(name)}</span
	>
{:else if variant === 'leather'}
	<span
		aria-hidden="true"
		class={[
			'relative inline-flex size-7 flex-none items-center justify-center rounded-full border-2 border-white text-[10px] font-bold shadow-[0_1px_2px_rgba(0,0,0,0.25)]',
			overlap && '-ml-[7px]',
			dark ? 'text-ink' : 'text-white'
		]}
		style:background={colour}
	>
		{initials(name)}
		{#if online}
			<span
				class="absolute -right-[3px] -bottom-[3px] size-[9px] rounded-full border-2 border-leather-dot-ring bg-leather-dot"
			></span>
		{/if}
	</span>
{:else}
	<span
		aria-hidden="true"
		class={[
			'relative inline-flex flex-none items-center justify-center rounded-full font-bold shadow-avatar',
			text,
			{ 28: 'size-7', 36: 'size-9', 44: 'size-11' }[size],
			dark ? 'text-ink' : 'text-white'
		]}
		style:background={colour}
	>
		{initials(name)}
		{#if online !== undefined}
			<span
				class={[
					'absolute -right-px -bottom-px rounded-full border-2 border-white',
					size === 28 ? 'size-[9px]' : 'size-2.5',
					online ? 'bg-online' : 'bg-line-deep'
				]}
			></span>
		{/if}
	</span>
{/if}

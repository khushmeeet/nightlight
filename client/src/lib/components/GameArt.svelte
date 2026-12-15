<!--
	Original art for each game, drawn on a 160×100 canvas. "card" fills the
	art well of a game card; "stub" crops it for the narrow end of a ticket
	stub; "icon" crops a square for a game screen's title, filling its box. Games without art of their own get a card and a die.
-->
<script lang="ts">
	import { artFor } from './gameArt.ts';

	let {
		game,
		variant = 'card',
		class: extra = ''
	}: { game: string; variant?: 'card' | 'stub' | 'icon'; class?: string } = $props();

	const art = $derived(artFor(game));
	const sizes = { card: [150, 94], stub: [50, 41], icon: ['100%', '100%'] };
</script>

<svg
	viewBox={variant === 'card' ? '0 0 160 100' : variant === 'icon' ? art.icon : art.crop}
	width={sizes[variant][0]}
	height={sizes[variant][1]}
	aria-hidden="true"
	class={extra}
>
	{#if game === 'chess'}
		<g>
			{#each [0, 1, 2, 3, 4] as i (i)}
				<rect x={40 + i * 16} y="64" width="16" height="14" fill={i % 2 ? '#fff' : '#26221d'} />
				<rect x={40 + i * 16} y="78" width="16" height="14" fill={i % 2 ? '#26221d' : '#fff'} />
			{/each}
			<rect x="40" y="64" width="80" height="28" fill="none" stroke="#d6cfc3" />
		</g>
		<circle cx="64" cy="30" r="8" fill="#1a5ae0" />
		<path d="M56 56 Q58 44 61 40 H67 Q70 44 72 56 Z" fill="#1a5ae0" />
		<rect x="53" y="55" width="22" height="7" rx="3.5" fill="#1a5ae0" />
		<path d="M87 22 h5 v5 h4 v-5 h6 v5 h4 v-5 h5 v12 h-24 z" fill="#26221d" />
		<rect x="90" y="33" width="18" height="22" fill="#26221d" />
		<rect x="85" y="55" width="28" height="7" rx="3.5" fill="#26221d" />
	{:else if game === 'checkers'}
		<g transform="translate(46 16)">
			<rect width="68" height="68" rx="4" fill="#ecdcb8" stroke="#2b2620" stroke-width="2" />
			{#each [[18, 2], [50, 2], [2, 18], [34, 18], [18, 34], [50, 34], [2, 50], [34, 50]] as [x, y] (`${x},${y}`)}
				<rect {x} {y} width="16" height="16" fill="#6b4428" />
			{/each}
			{#each [[26, 10], [58, 10], [42, 26]] as [cx, cy] (`${cx},${cy}`)}
				<circle {cx} {cy} r="6" fill="#1f1f1f" />
			{/each}
			{#each [[10, 58], [42, 58], [26, 42]] as [cx, cy] (`${cx},${cy}`)}
				<circle {cx} {cy} r="6" fill="#c0281f" />
			{/each}
		</g>
	{:else if game === 'four-in-a-row'}
		<circle cx="104" cy="9" r="5.4" fill="#1a5ae0" />
		<rect x="44" y="17" width="72" height="62" rx="7" fill="#3f9a6b" />
		<rect x="40" y="77" width="80" height="7" rx="3.5" fill="#2f7d55" />
		{#each [30, 42, 54, 66] as y, r (y)}
			{#each [56, 68, 80, 92, 104] as x, c (x)}
				{@const disc = [
					['', '', '', 'b', ''],
					['', 'i', 'b', 'i', ''],
					['i', 'b', 'i', 'i', ''],
					['b', 'i', 'i', 'b', '']
				][r][c]}
				<circle
					cx={x}
					cy={y}
					r="4.8"
					fill={disc === 'b' ? '#1a5ae0' : disc === 'i' ? '#26221d' : '#eaf6ef'}
				/>
			{/each}
		{/each}
	{:else if game === 'yacht'}
		<rect x="40" y="16" width="38" height="56" rx="4" fill="#fff" stroke="#c6d3ea" />
		<path d="M40 20 a4 4 0 0 1 4 -4 h30 a4 4 0 0 1 4 4 v6 h-38 z" fill="#1a5ae0" />
		<g stroke="#dbe3f1" stroke-width="1.4">
			<path d="M45 34H73M45 42H73M45 50H73M45 58H73M45 66H73M62 30V70" />
		</g>
		<path d="M65 36 l2 2 l4 -4 M65 52 l2 2 l4 -4" fill="none" stroke="#2b8254" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
		<g transform="rotate(-12 102 34)">
			<rect x="88" y="20" width="28" height="28" rx="6" fill="#fff" stroke="#c6d3ea" />
			<circle cx="95" cy="27" r="2.6" fill="#26221d" />
			<circle cx="109" cy="27" r="2.6" fill="#26221d" />
			<circle cx="102" cy="34" r="2.6" fill="#26221d" />
			<circle cx="95" cy="41" r="2.6" fill="#26221d" />
			<circle cx="109" cy="41" r="2.6" fill="#26221d" />
		</g>
		<g transform="rotate(14 106 66)">
			<rect x="93" y="53" width="26" height="26" rx="6" fill="#1a5ae0" />
			<circle cx="100" cy="60" r="2.5" fill="#fff" />
			<circle cx="106" cy="66" r="2.5" fill="#fff" />
			<circle cx="112" cy="72" r="2.5" fill="#fff" />
		</g>
	{:else if game === 'hearts'}
		<g transform="rotate(-12 80 80)">
			<rect x="60" y="16" width="40" height="58" rx="6" fill="#fff" stroke="#ecc9be" />
		</g>
		<rect x="62" y="16" width="40" height="58" rx="6" fill="#fff" stroke="#ecc9be" />
		<text x="68" y="30" font-family="system-ui, sans-serif" font-size="11" font-weight="700" fill="#e5603f">Q</text>
		<path d="M82 58 C71 50 69 42 74 39 C77 37 81 39 82 42 C83 39 87 37 90 39 C95 42 93 50 82 58 Z" fill="#e5603f" />
	{:else if game === 'eights'}
		<g transform="rotate(-16 80 92)">
			<rect x="62" y="20" width="36" height="52" rx="6" fill="#e9b83a" />
		</g>
		<rect x="62" y="20" width="36" height="52" rx="6" fill="#3f9a6b" />
		<g transform="rotate(16 80 92)">
			<rect x="62" y="20" width="36" height="52" rx="6" fill="#1a5ae0" />
			<ellipse cx="80" cy="46" rx="12" ry="18" transform="rotate(20 80 46)" fill="#fff" />
			<text x="80" y="53" text-anchor="middle" font-family="system-ui, sans-serif" font-size="19" font-weight="800" fill="#1a5ae0">8</text>
		</g>
	{:else if game === 'solitaire'}
		<g fill="#fff" stroke="#c6d3ea">
			<rect x="38" y="14" width="26" height="36" rx="3.5" />
			<rect x="38" y="22" width="26" height="36" rx="3.5" />
			<rect x="38" y="30" width="26" height="36" rx="3.5" />
			<rect x="68" y="14" width="26" height="36" rx="3.5" />
			<rect x="68" y="22" width="26" height="36" rx="3.5" />
			<rect x="98" y="14" width="26" height="36" rx="3.5" />
			<rect x="98" y="22" width="26" height="36" rx="3.5" />
			<rect x="98" y="30" width="26" height="36" rx="3.5" />
			<rect x="98" y="38" width="26" height="36" rx="3.5" />
		</g>
		<path d="M51 41 L57 48 L51 55 L45 48 Z" fill="#e5603f" />
		<circle cx="81" cy="38" r="5" fill="#26221d" />
		<path d="M79 41 L77 47 H85 L83 41 Z" fill="#26221d" />
		<path d="M111 64 C104 59 103 53 107 51 C109 50 111 51 111 53 C111 51 113 50 115 51 C119 53 118 59 111 64 Z" fill="#e5603f" />
	{:else if game === 'landlord'}
		<path d="M44 50 L62 34 L80 50 V76 H44 Z" fill="#8a63d2" />
		<rect x="57" y="60" width="10" height="16" rx="2" fill="#f3eefd" />
		<rect x="40" y="76" width="44" height="4" rx="2" fill="#8a63d2" />
		<g transform="rotate(-12 106 36)">
			<rect x="94" y="24" width="24" height="24" rx="5" fill="#fff" stroke="#d6cdea" />
			<circle cx="100" cy="30" r="2.4" fill="#26221d" />
			<circle cx="112" cy="42" r="2.4" fill="#26221d" />
			<circle cx="112" cy="30" r="2.4" fill="#26221d" />
			<circle cx="100" cy="42" r="2.4" fill="#26221d" />
		</g>
		<circle cx="104" cy="70" r="10" fill="#e9b83a" stroke="#c4952a" stroke-width="2" />
		<circle cx="118" cy="64" r="10" fill="#f2c75a" stroke="#c4952a" stroke-width="2" />
	{:else if game === 'backgammon'}
		<rect x="32" y="16" width="96" height="68" rx="7" fill="#fff" stroke="#d6cfc3" />
		<path d="M36 20h14l-7 26z M64 20h14l-7 26z M92 20h14l-7 26z M50 80h14l-7-26z M78 80h14l-7-26z M106 80h14l-7-26z" fill="#e5603f" />
		<path d="M50 20h14l-7 26z M78 20h14l-7 26z M106 20h14l-7 26z M36 80h14l-7-26z M64 80h14l-7-26z M92 80h14l-7-26z" fill="#26221d" />
		<circle cx="43" cy="72" r="6" fill="#fff" stroke="#9c958a" />
		<circle cx="43" cy="60" r="6" fill="#fff" stroke="#9c958a" />
		<circle cx="113" cy="28" r="6" fill="#1a5ae0" />
		<circle cx="113" cy="40" r="6" fill="#1a5ae0" />
	{:else if game === 'go'}
		<g stroke="#c9a14f" stroke-width="1.2">
			<path d="M42 22V78M56 22V78M70 22V78M84 22V78M98 22V78M112 22V78M42 22H112M42 36H112M42 50H112M42 64H112M42 78H112" />
		</g>
		<circle cx="56" cy="36" r="6.5" fill="#26221d" />
		<circle cx="70" cy="50" r="6.5" fill="#26221d" />
		<circle cx="98" cy="64" r="6.5" fill="#26221d" />
		<circle cx="70" cy="36" r="6.5" fill="#fff" stroke="#c2baac" />
		<circle cx="84" cy="50" r="6.5" fill="#fff" stroke="#c2baac" />
		<circle cx="84" cy="64" r="6.5" fill="#fff" stroke="#c2baac" />
	{:else if game === 'mahjong'}
		<rect x="46" y="22" width="34" height="50" rx="6" fill="#3f9a6b" />
		<rect x="46" y="18" width="34" height="48" rx="6" fill="#fff" stroke="#c9dccf" />
		<circle cx="56" cy="30" r="4.5" fill="none" stroke="#3f9a6b" stroke-width="2.4" />
		<circle cx="63" cy="42" r="4.5" fill="none" stroke="#e5603f" stroke-width="2.4" />
		<circle cx="70" cy="54" r="4.5" fill="none" stroke="#1a5ae0" stroke-width="2.4" />
		<g transform="rotate(8 102 44)">
			<rect x="86" y="22" width="34" height="50" rx="6" fill="#3f9a6b" />
			<rect x="86" y="18" width="34" height="48" rx="6" fill="#fff" stroke="#c9dccf" />
			<g stroke="#3f9a6b" stroke-width="3.2" stroke-linecap="round">
				<path d="M96 27V39M103 27V39M110 27V39M96 46V58M110 46V58" />
			</g>
			<path d="M103 46V58" stroke="#e5603f" stroke-width="3.2" stroke-linecap="round" />
		</g>
	{:else if game === 'ludo'}
		<rect x="44" y="14" width="72" height="72" rx="7" fill="#fff" stroke="#d6cfc3" />
		<rect x="44" y="14" width="30" height="30" rx="7" fill="#d0202b" />
		<rect x="86" y="14" width="30" height="30" rx="7" fill="#2f8a5a" />
		<rect x="86" y="56" width="30" height="30" rx="7" fill="#e9b530" />
		<rect x="44" y="56" width="30" height="30" rx="7" fill="#2456b0" />
		<path d="M74 44 L80 50 L86 44 Z" fill="#2f8a5a" />
		<path d="M74 44 L80 50 L74 56 Z" fill="#d0202b" />
		<path d="M86 44 L80 50 L86 56 Z" fill="#e9b530" />
		<path d="M74 56 L80 50 L86 56 Z" fill="#2456b0" />
		<circle cx="59" cy="29" r="6" fill="#fff" />
		<circle cx="101" cy="71" r="6" fill="#fff" />
	{:else if game === 'spades'}
		<g transform="rotate(-10 80 80)">
			<rect x="58" y="18" width="40" height="58" rx="6" fill="#fff" stroke="#c6d3ea" />
		</g>
		<rect x="64" y="16" width="40" height="58" rx="6" fill="#fff" stroke="#c6d3ea" />
		<text x="70" y="30" font-family="system-ui, sans-serif" font-size="11" font-weight="700" fill="#26221d">A</text>
		<path d="M84 34 C76 44 72 48 72 53 C72 57 76 59 80 57 L78 63 H90 L88 57 C92 59 96 57 96 53 C96 48 92 44 84 34 Z" fill="#26221d" />
	{:else if game === 'gin-rummy'}
		<g fill="#fff" stroke="#ecc9be">
			<rect x="40" y="24" width="30" height="44" rx="4" transform="rotate(-14 55 70)" />
			<rect x="56" y="20" width="30" height="44" rx="4" transform="rotate(-5 71 66)" />
			<rect x="72" y="20" width="30" height="44" rx="4" transform="rotate(5 87 66)" />
			<rect x="88" y="24" width="30" height="44" rx="4" transform="rotate(14 103 70)" />
		</g>
		<g font-family="system-ui, sans-serif" font-size="10" font-weight="700">
			<text x="62" y="34" fill="#e5603f">7</text>
			<text x="78" y="33" fill="#e5603f">8</text>
			<text x="94" y="36" fill="#e5603f">9</text>
		</g>
	{:else if game === 'poker'}
		<g transform="rotate(-10 70 80)">
			<rect x="48" y="18" width="38" height="54" rx="6" fill="#fff" stroke="#d6cfc3" />
			<text x="54" y="32" font-family="system-ui, sans-serif" font-size="11" font-weight="700" fill="#26221d">A</text>
		</g>
		<g transform="rotate(8 90 80)">
			<rect x="70" y="18" width="38" height="54" rx="6" fill="#fff" stroke="#d6cfc3" />
			<text x="76" y="32" font-family="system-ui, sans-serif" font-size="11" font-weight="700" fill="#e5603f">K</text>
		</g>
		<ellipse cx="114" cy="76" rx="13" ry="5" fill="#1a5ae0" />
		<ellipse cx="114" cy="71" rx="13" ry="5" fill="#e5603f" />
		<ellipse cx="114" cy="66" rx="13" ry="5" fill="#26221d" stroke="#fff" stroke-dasharray="3 3" />
	{:else if game === 'dominoes'}
		<g transform="rotate(-14 66 50)">
			<rect x="52" y="20" width="28" height="56" rx="5" fill="#fff" stroke="#d6cfc3" />
			<path d="M54 48H78" stroke="#d6cfc3" />
			<circle cx="66" cy="34" r="3" fill="#26221d" />
			<circle cx="60" cy="58" r="3" fill="#26221d" />
			<circle cx="72" cy="66" r="3" fill="#26221d" />
		</g>
		<g transform="rotate(10 98 50)">
			<rect x="84" y="20" width="28" height="56" rx="5" fill="#fff" stroke="#d6cfc3" />
			<path d="M86 48H110" stroke="#d6cfc3" />
			<circle cx="92" cy="28" r="3" fill="#1a5ae0" />
			<circle cx="104" cy="40" r="3" fill="#1a5ae0" />
			<circle cx="98" cy="62" r="3" fill="#26221d" />
		</g>
	{:else}
		<g transform="rotate(-8 74 50)">
			<rect x="52" y="18" width="40" height="58" rx="6" fill="#fff" stroke="#d6cfc3" />
			<path d="M72 58 C62 51 60 44 64 41 C67 39 71 41 72 44 C73 41 77 39 80 41 C84 44 82 51 72 58 Z" fill="#e5603f" />
		</g>
		<g transform="rotate(12 108 56)">
			<rect x="94" y="42" width="28" height="28" rx="6" fill="#fff" stroke="#d6cfc3" />
			<circle cx="101" cy="49" r="2.6" fill="#26221d" />
			<circle cx="108" cy="56" r="2.6" fill="#1a5ae0" />
			<circle cx="115" cy="63" r="2.6" fill="#26221d" />
		</g>
	{/if}
</svg>

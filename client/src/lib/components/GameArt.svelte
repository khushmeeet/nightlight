<!--
	Original art for each game, drawn on a 160×100 canvas. "card" fills the
	art well of a game card; "stub" crops it for the narrow end of a ticket
	stub. Games without art of their own get a card and a die.
-->
<script lang="ts" module>
	/** The tinted well behind each game's art. */
	export const artBackground: Record<string, string> = {
		chess: '#f8f4ec',
		checkers: '#fbf3dc',
		'four-in-a-row': '#eaf6ef',
		hearts: '#fdeeea',
		eights: '#fff3e6',
		yacht: '#eef4fe',
		solitaire: '#eef4fe',
		landlord: '#f3eefd',
		backgammon: '#f8f4ec',
		go: '#fbf3dc',
		mahjong: '#eaf6ef'
	};

	const stubCrop: Record<string, string> = {
		chess: '18 2 124 102',
		checkers: '18 2 124 102',
		'four-in-a-row': '28 2 104 86'
	};

	export function artFor(game: string) {
		return {
			background: artBackground[game] ?? '#f8f4ec',
			crop: stubCrop[game] ?? '30 10 100 82'
		};
	}
</script>

<script lang="ts">
	let {
		game,
		variant = 'card',
		class: extra = ''
	}: { game: string; variant?: 'card' | 'stub'; class?: string } = $props();

	const crop = $derived(artFor(game).crop);
</script>

<svg
	viewBox={variant === 'card' ? '0 0 160 100' : crop}
	width={variant === 'card' ? 150 : 50}
	height={variant === 'card' ? 94 : 41}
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
		<g>
			{#each [0, 1, 2, 3, 4] as i (i)}
				<rect x={40 + i * 16} y="64" width="16" height="14" fill={i % 2 ? '#f3e3c4' : '#26221d'} />
				<rect x={40 + i * 16} y="78" width="16" height="14" fill={i % 2 ? '#26221d' : '#f3e3c4'} />
			{/each}
			<rect x="40" y="64" width="80" height="28" fill="none" stroke="#d9c79f" />
		</g>
		<!-- a coral man -->
		<ellipse cx="62" cy="55" rx="15" ry="6" fill="#b8452b" />
		<rect x="47" y="47" width="30" height="8" fill="#c94e32" />
		<ellipse cx="62" cy="47" rx="15" ry="6" fill="#e5603f" />
		<ellipse cx="62" cy="47" rx="9.5" ry="3.6" fill="none" stroke="#f3967c" stroke-width="1.4" />
		<!-- a crowned king: two dark men stacked -->
		<ellipse cx="99" cy="57" rx="15" ry="6" fill="#0f0c09" />
		<rect x="84" y="49" width="30" height="8" fill="#1a1611" />
		<ellipse cx="99" cy="49" rx="15" ry="6" fill="#26221d" />
		<ellipse cx="99" cy="46" rx="15" ry="6" fill="#0f0c09" />
		<rect x="84" y="38" width="30" height="8" fill="#1a1611" />
		<ellipse cx="99" cy="38" rx="15" ry="6" fill="#26221d" />
		<path d="M91 40 L92 34 L95.5 37 L99 32.5 L102.5 37 L106 34 L107 40 Z" fill="#e9b83a" />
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

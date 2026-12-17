<!--
	Intro: what Nightlight is, in one paragraph, and the ways in: straight
	to the games, or making an account first.
-->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import Button from '#lib/components/Button.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Leather from '#lib/components/Leather.svelte';
	import { session } from '#lib/state.svelte.ts';

	function enter(e: MouseEvent) {
		e.preventDefault();
		session.markWelcomed();
		void goto(resolve('/'));
	}
</script>

<svelte:head><title>Nightlight · Play classic games with friends</title></svelte:head>

<main class="flex flex-1 items-center justify-center px-4 pt-10 pb-12">
	<div class="flex w-full max-w-[560px] flex-col items-center gap-[22px] text-center">
		<Leather class="box-border block w-full rounded-2xl px-6 pt-[22px] pb-[18px]" aria-label="Nightlight">
			<svg
				viewBox="0 0 520 400"
				role="img"
				aria-label="Illustration: playing cards, a chess pawn, game stones, a tile and a die on a green table"
				class="mx-auto block h-auto w-full max-w-[420px]"
			>
				<defs>
					<filter id="intro-shadow" x="-40%" y="-40%" width="180%" height="180%">
						<feDropShadow dx="0" dy="8" stdDeviation="8" flood-color="#06200f" flood-opacity=".38" />
					</filter>
					<pattern id="intro-lattice" width="12" height="12" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
						<path d="M0 6h12M6 0v12" stroke="#7fa8f7" stroke-width="1.4" />
					</pattern>
				</defs>
				<g filter="url(#intro-shadow)">
					<g transform="rotate(-20 262 300)">
						<rect x="204" y="90" width="116" height="164" rx="12" fill="#1a5ae0" />
						<rect x="214" y="100" width="96" height="144" rx="7" fill="url(#intro-lattice)" stroke="#7fa8f7" stroke-width="1.5" />
					</g>
					<g transform="rotate(-4 262 300)">
						<rect x="204" y="90" width="116" height="164" rx="12" fill="#fff" stroke="#e0d9cd" />
						<text x="217" y="118" font-family="system-ui, sans-serif" font-size="20" font-weight="700" fill="#26221d">K</text>
						<circle cx="262" cy="160" r="12" fill="#26221d" />
						<circle cx="250" cy="179" r="12" fill="#26221d" />
						<circle cx="274" cy="179" r="12" fill="#26221d" />
						<path d="M258 177 L254 201 H270 L266 177 Z" fill="#26221d" />
					</g>
					<g transform="rotate(13 262 300)">
						<rect x="204" y="90" width="116" height="164" rx="12" fill="#fff" stroke="#e0d9cd" />
						<text x="217" y="118" font-family="system-ui, sans-serif" font-size="20" font-weight="700" fill="#e5603f">A</text>
						<path d="M262 206 C238 189 232 169 245 162 C252 158 260 162 262 169 C264 162 272 158 279 162 C292 169 286 189 262 206 Z" fill="#e5603f" />
					</g>
				</g>
				<g filter="url(#intro-shadow)">
					<path d="M80 318 h84 a7 7 0 0 0 -7 -13 h-70 a7 7 0 0 0 -7 13z" fill="#26221d" />
					<path d="M93 305 C97 282 108 267 109 253 h22 C132 267 143 282 147 305 Z" fill="#26221d" />
					<rect x="100" y="242" width="40" height="12" rx="6" fill="#26221d" />
					<circle cx="120" cy="220" r="23" fill="#26221d" />
					<ellipse cx="112" cy="212" rx="7" ry="5" fill="#fff" opacity=".18" />
				</g>
				<g transform="rotate(-14 150 112)" filter="url(#intro-shadow)">
					<rect x="120" y="82" width="60" height="60" rx="14" fill="#fff" stroke="#e0d9cd" />
					<circle cx="136" cy="98" r="5" fill="#26221d" />
					<circle cx="150" cy="112" r="5" fill="#1a5ae0" />
					<circle cx="164" cy="126" r="5" fill="#26221d" />
				</g>
				<g transform="rotate(11 398 118)" filter="url(#intro-shadow)">
					<rect x="362" y="74" width="72" height="98" rx="11" fill="#3f9a6b" />
					<rect x="362" y="66" width="72" height="96" rx="11" fill="#fff" stroke="#e0d9cd" />
					<circle cx="382" cy="89" r="8.5" fill="none" stroke="#3f9a6b" stroke-width="4" />
					<circle cx="398" cy="114" r="8.5" fill="none" stroke="#e5603f" stroke-width="4" />
					<circle cx="398" cy="114" r="2.4" fill="#e5603f" />
					<circle cx="414" cy="139" r="8.5" fill="none" stroke="#1a5ae0" stroke-width="4" />
				</g>
				<g filter="url(#intro-shadow)">
					<circle cx="372" cy="318" r="23" fill="#fff" stroke="#d6cfc3" stroke-width="1.5" />
					<circle cx="414" cy="300" r="23" fill="#26221d" />
					<ellipse cx="407" cy="292" rx="7" ry="5" fill="#fff" opacity=".18" />
					<circle cx="430" cy="340" r="18" fill="#26221d" />
					<ellipse cx="425" cy="334" rx="5.5" ry="3.5" fill="#fff" opacity=".18" />
				</g>
			</svg>
		</Leather>
		<div class="flex max-w-[500px] flex-col items-center gap-2">
			<h1 class="m-0 text-[22px] font-bold tracking-[-0.015em]">Nightlight</h1>
			<p class="m-0 text-start text-[15px] leading-[1.6] text-pretty text-ink-soft">
				A place to play classic games in your browser — chess, checkers, hearts, dice and a few
				others. Play on your own, or start a game and send the link to a friend; they join straight
				from it. You don’t need an account to play, though one lets you add friends and keep slow
				games going. There are no ads.
			</p>
		</div>
		<div class="flex flex-col items-center gap-2.5">
			<div class="flex flex-wrap justify-center gap-2.5">
				<Button variant="primary" size="lg" href={resolve('/')} onclick={enter}>
					Go to the games<Icon name="arrow" />
				</Button>
				{#if !session.member}
					<Button size="lg" href={resolve('/signup')}>Create an account</Button>
				{/if}
			</div>
			{#if !session.member}
				<span class="text-[13px] text-muted">Have an account? <a href={resolve('/signin')}>Sign in</a></span>
			{/if}
		</div>
	</div>
</main>

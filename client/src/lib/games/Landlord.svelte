<!--
	Landlord: roll and go round the board, buying streets, stations and
	utilities, and charging rent to whoever lands on yours. Press a square
	to see its deed and, when the rules allow, build on it or mortgage it.
	The board sits on the page, without the felt, as the Round 3 design
	draws it; the side panel holds what to do now, the players, your
	deeds and trades.
-->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import Button from '../components/Button.svelte';
	import Dialog from '../components/Dialog.svelte';
	import { fieldSm, sideNote, sideSection } from '../ui.ts';
	import GameLayout from './table/GameLayout.svelte';
	import { diceLanded, flashChange, Roller, rollOf, travel, tumble, watch, type Point } from './motion.svelte.ts';
	import {
		board,
		deedColour,
		deedRows,
		groupColours,
		groupOf,
		money,
		ownableCount,
		tokenColours
	} from './landlord.ts';
	import { onPosition, sound } from './sound.svelte.ts';
	import { who, type BoardProps } from './types.ts';

	interface Player {
		pos: number;
		cash: number;
		inJail: boolean;
		jailTries: number;
		jailCards: string[] | null;
		bankrupt: boolean;
	}
	interface Offer {
		from: number;
		to: number;
		giveCash: number;
		give: number[] | null;
		getCash: number;
		get: number[] | null;
	}
	interface View {
		/** Laps before the richest wins, or 0. */
		limit: number;
		trading: boolean;
		players: Player[];
		worth: number[];
		/** Each square's owner, or -1. */
		owner: number[];
		/** Houses on each square; 5 is a hotel. */
		houses: number[];
		mortgaged: boolean[];
		turn: number;
		phase: string;
		dice: number[];
		again: boolean;
		lap: number;
		auction?: { square: number; high: number; bidder: number; turn: number; in: boolean[] } | null;
		debt?: { amount: number; to: number; thenMove: boolean } | null;
		offer?: Offer | null;
		drawn?: string;
		/** What happened, oldest first; seats are written "@2". */
		log: string[] | null;
		canOffer: boolean;
	}

	let { table, seats, me, canMove, onmove, frame }: BoardProps<View> = $props();

	const view = $derived(table.view);
	const players = $derived(view.players);
	const n = $derived(players.length);
	const name = (s: number) => (s < 0 ? 'the bank' : who(seats, s, me));
	const fullName = (s: number) => seats.find((x) => x.seat === s)?.name || name(s);
	const initials = (s: number) =>
		fullName(s)
			.split(/\s+/)
			.map((w) => w[0] ?? '')
			.join('')
			.slice(0, 2)
			.toUpperCase();
	const colour = (s: number) => tokenColours[s % tokenColours.length];
	const order = $derived(Array.from({ length: n }, (_, i) => (me + i) % n));

	// The board, as the design measures it: 520 across, corners of 70 and
	// nine squares of 380 / 9 along each side.
	const cw = 380 / 9;
	/** Where square i sits: its corner and how it is turned. Corners are their own. */
	function place(i: number): { x: number; y: number; rot: number } {
		if (i < 10) return { x: 450 - i * cw, y: 450, rot: 0 };
		if (i < 20) return { x: 70, y: 450 - (i - 10) * cw, rot: 90 };
		if (i < 30) return { x: 70 + (i - 20) * cw, y: 70, rot: 180 };
		return { x: 450, y: 70 + (i - 30) * cw, rot: 270 };
	}
	/** A point in a side square's own frame (42 across, 70 deep, the band at the top), on the board. */
	function onBoard(i: number, lx: number, ly: number): [number, number] {
		const { x, y, rot } = place(i);
		if (rot === 0) return [x + lx, y + ly];
		if (rot === 90) return [x - ly, y + lx];
		if (rot === 180) return [x - lx, y - ly];
		return [x + ly, y - lx];
	}
	const corners: Record<number, { x: number; y: number; rot: number }> = {
		0: { x: 450, y: 450, rot: -45 },
		10: { x: 0, y: 450, rot: 45 },
		20: { x: 0, y: 0, rot: 135 },
		30: { x: 450, y: 0, rot: 225 }
	};
	/** Square i's box on the board, for the button over it. */
	function box(i: number): { x: number; y: number; w: number; h: number } {
		const c = corners[i];
		if (c) return { x: c.x, y: c.y, w: 70, h: 70 };
		const [ax, ay] = onBoard(i, 0, 0);
		const [bx, by] = onBoard(i, cw, 70);
		return { x: Math.min(ax, bx), y: Math.min(ay, by), w: Math.abs(bx - ax), h: Math.abs(by - ay) };
	}

	/** A name split over two lines where it reads best. */
	function lines(text: string): string[] {
		const words = text.toUpperCase().split(' ');
		if (words.length === 1) return words;
		const cut = Math.ceil(words.length / 2);
		return [words.slice(0, cut).join(' '), words.slice(cut).join(' ')];
	}

	/** Where a token stands on a square, before others on it make room. */
	function spot(k: string): Point {
		if (k === 'jail') return [44, 482];
		if (k === '10') return [18, 500];
		if (k === '0') return [485, 485];
		if (k === '20') return [35, 35];
		if (k === '30') return [485, 35];
		return onBoard(Number(k), cw / 2, 44);
	}

	// Tokens: each player still in, on their square; a few on one square
	// stand side by side.
	const tokens = $derived.by(() => {
		const out: { s: number; x: number; y: number; pos: number; jail: boolean }[] = [];
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- rebuilt whole by $derived, never changed after
		const bySquare = new Map<string, number[]>();
		players.forEach((p, s) => {
			if (p.bankrupt) return;
			const k = p.pos === 10 && p.inJail ? 'jail' : String(p.pos);
			bySquare.set(k, [...(bySquare.get(k) ?? []), s]);
		});
		for (const [k, group] of bySquare) {
			group.forEach((s, j) => {
				const dx = (j % 2) * 16 - (group.length > 1 ? 8 : 0);
				const dy = Math.floor(j / 2) * 15 - (group.length > 2 ? 7 : 0);
				const [x, y] = spot(k);
				out.push({ s, x: x + dx, y: y + dy, pos: players[s].pos, jail: k === 'jail' });
			});
		}
		return out;
	});

	type At = { x: number; y: number; pos: number; jail: boolean };
	/**
	 * A token walks the squares it passes, one at a time, after the dice
	 * land. A long way round (a card that sends it across the board) or
	 * into jail is one glide; making room on a square is a short shuffle.
	 */
	function walk(el: Element, from: At, to: At) {
		const delay = rollOf(table) ? diceLanded : 0;
		if (from.pos === to.pos && from.jail === to.jail) {
			travel(el, [[from.x, from.y], [to.x, to.y]], { perStep: 160 });
			return;
		}
		const steps = stepsBetween(from, to);
		if (!steps) {
			travel(el, [[from.x, from.y], [to.x, to.y]], { perStep: glide, delay });
			return;
		}
		const path: Point[] = [[from.x, from.y]];
		for (let i = 1; i < Math.abs(steps); i++) path.push(spot(String((from.pos + Math.sign(steps) * i + 40) % 40)));
		path.push([to.x, to.y]);
		travel(el, path, { perStep: stepTime(steps), lift: 4, delay });
	}
	/** Squares walked, back if negative; 0 for a glide. */
	function stepsBetween(from: { pos: number; jail: boolean }, to: { pos: number; jail: boolean }): number {
		const ahead = (to.pos - from.pos + 40) % 40;
		const back = (from.pos - to.pos + 40) % 40;
		return to.jail || from.jail ? 0 : ahead <= 12 ? ahead : back <= 3 ? -back : 0;
	}
	const stepTime = (steps: number) => Math.min(90, Math.max(40, 450 / Math.abs(steps)));
	const glide = 320;

	// A token steps square by square after the dice land, and the jail door
	// clanks as it goes in or out. Then one sound for the rest of the move:
	// a card drawn, a house built, a bid, money changing hands.
	onPosition(
		() => table,
		(now, before) => {
			const kind = now.lastMove?.move.split(':')[0];
			const delay = rollOf(now) ? diceLanded : 0;
			let landed = 0;
			now.view.players.forEach((p, s) => {
				const was = before.view.players[s];
				if (!was || p.bankrupt || (was.pos === p.pos && was.inJail === p.inJail)) return;
				const from = { pos: was.pos, jail: was.pos === 10 && was.inJail };
				const to = { pos: p.pos, jail: p.pos === 10 && p.inJail };
				const steps = stepsBetween(from, to);
				const per = steps ? stepTime(steps) : glide;
				for (let i = 1; i <= Math.abs(steps); i++) sound.play('token', { delay: delay + i * per });
				const end = delay + (steps ? Math.abs(steps) * per : glide);
				// Into jail is heard as the door, not the token.
				if (p.inJail && !was.inJail) sound.play('latch', { delay: end });
				else if (!steps) sound.play('token', { delay: end });
				if (was.inJail && !p.inJail) sound.play('latch', { delay });
				landed = Math.max(landed, end);
			});
			// Drawn is cleared by each roll, so one there now was just drawn.
			const drew = kind === 'roll' && !!now.view.drawn;
			if (drew) sound.play('card-slide', { delay: landed });
			const paid = now.view.players.some((p, s) => p.cash !== before.view.players[s]?.cash);
			if (kind === 'build') sound.play('wood');
			else if (kind === 'bid') sound.play('chip');
			else if (paid || kind === 'accept') sound.play('coins', { delay: landed + (drew ? 200 : 0) });
		}
	);

	// The dice tumble on each roll, even one that comes up the same.
	const rollId = $derived(rollOf(table));
	const dice = new Roller();

	const moves = $derived(canMove ? table.legal : []);
	const can = (m: string) => moves.includes(m);
	const bids = $derived(
		moves.filter((m) => m.startsWith('bid:')).map((m) => Number(m.slice(4)))
	);

	let selected = $state<number | null>(null);
	let trading = $state(false);
	/** Asking whether to go bankrupt, which takes you out of the game. */
	let bankrupting = $state(false);
	let partner = $state<number | null>(null);
	let give = $state<number[]>([]);
	let get = $state<number[]>([]);
	let giveCash = $state(0);
	let getCash = $state(0);
	$effect(() => {
		void table.v;
		if (!view.canOffer) trading = false;
	});

	const myPos = $derived(players[me]?.pos ?? 0);
	const pending = $derived(table.phase === 'playing' && view.turn === me);

	/** Squares a player may trade: theirs, with no houses in the group. */
	const tradable = (s: number) =>
		board.flatMap((_, sq) =>
			view.owner[sq] === s && !groupOf(sq).some((g) => view.houses[g] > 0) ? [sq] : []
		);
	const partners = $derived(order.filter((s) => s !== me && !players[s].bankrupt));
	const offerMove = $derived(
		partner == null
			? null
			: `offer:${partner}:${giveCash || 0}:${give.join(',')}:${getCash || 0}:${get.join(',')}`
	);
	const offerOk = $derived(
		partner != null &&
			give.length + get.length + (giveCash || 0) + (getCash || 0) > 0 &&
			(giveCash || 0) >= 0 &&
			(getCash || 0) >= 0 &&
			(giveCash || 0) <= players[me].cash &&
			(getCash || 0) <= players[partner].cash
	);
	function sendOffer() {
		if (!offerOk || !offerMove) return;
		onmove(offerMove);
		trading = false;
		give = [];
		get = [];
		giveCash = 0;
		getCash = 0;
	}
	const toggle = (list: number[], sq: number) =>
		list.includes(sq) ? list.filter((x) => x !== sq) : [...list, sq];

	const where = (s: number) => {
		const p = players[s];
		if (p.bankrupt) return 'Bankrupt';
		if (p.inJail) return 'In jail';
		return board[p.pos].name;
	};
	const myDeeds = $derived(board.flatMap((_, sq) => (view.owner[sq] === me ? [sq] : [])));

	const say = (line: string) => line.replace(/@(\d+)/g, (_, s) => name(Number(s)));
	const recent = $derived((view.log ?? []).slice(-4).map(say));

	const rolled = $derived(view.dice[0] + view.dice[1]);
	const kindWord: Record<string, string> = { street: 'street', station: 'station', utility: 'utility' };

	const title = $derived.by(() => {
		if (table.phase !== 'playing') return undefined;
		const p = view.phase;
		if (p === 'auction' && view.auction) return `Auction: ${board[view.auction.square].name}`;
		if (p === 'trade' && view.offer)
			return view.offer.to === me ? `${name(view.offer.from)} offers a trade` : undefined;
		if (!pending) return undefined;
		if (p === 'buy') return `${board[myPos].name} is for sale`;
		if (p === 'debt' && view.debt) return `You owe ${money(view.debt.amount)}`;
		if (p === 'roll') return view.again ? 'Roll again' : 'Your turn';
		return undefined;
	});
	const hint = $derived.by(() => {
		if (table.phase !== 'playing' || !canMove) return undefined;
		const p = view.phase;
		if (p === 'auction') return 'Bid, or pass to drop out. The highest bid when everyone else passes wins.';
		if (p === 'trade') return 'Accept the trade or turn it down.';
		if (p === 'buy')
			return `You rolled ${rolled} and landed on an unowned ${kindWord[board[myPos].kind] ?? 'square'}. Buy it or put it up for auction.`;
		if (p === 'debt' && view.debt)
			return can('pay')
				? `Pay ${name(view.debt.to)} ${money(view.debt.amount)}.`
				: 'You can’t pay yet. Sell houses or mortgage deeds to raise the money, or go bankrupt.';
		if (players[me].inJail) return 'You’re in jail. Roll a double to get out, pay $50, or use a card.';
		if (view.again) return 'You rolled a double. Roll again.';
		return `You’re on ${board[myPos].name}. Roll the dice to move.`;
	});

	const rules = $derived<[string, string][]>([
		['Start', 'Collect $200'],
		['Ends', view.limit ? `Richest after ${view.limit} laps` : 'Last player solvent'],
		['Trading', view.trading ? 'On' : 'Off']
	]);

	// The deed in the side panel: the square for sale or at auction, else the one pressed.
	const deed = $derived.by(() => {
		if (view.phase === 'buy' && pending) return myPos;
		if (view.phase === 'auction' && view.auction) return view.auction.square;
		return selected;
	});
	const manage = $derived.by(() => {
		if (deed == null) return [];
		const s = board[deed];
		const half = s.price / 2;
		const out: [string, string][] = [];
		if (can(`build:${deed}`)) out.push([`build:${deed}`, view.houses[deed] === 4 ? `Build a hotel (${money(s.house)})` : `Build a house (${money(s.house)})`]);
		if (can(`sell:${deed}`)) out.push([`sell:${deed}`, `Sell a house (+${money(s.house / 2)})`]);
		if (can(`mortgage:${deed}`)) out.push([`mortgage:${deed}`, `Mortgage (+${money(half)})`]);
		if (can(`unmortgage:${deed}`)) out.push([`unmortgage:${deed}`, `Pay off (${money(Math.ceil(half * 1.1))})`]);
		return out;
	});

	const facePips: Record<number, [number, number][]> = {
		1: [[15, 15]],
		2: [
			[8, 8],
			[22, 22]
		],
		3: [
			[8, 8],
			[15, 15],
			[22, 22]
		],
		4: [
			[8, 8],
			[22, 8],
			[8, 22],
			[22, 22]
		],
		5: [
			[8, 8],
			[22, 8],
			[15, 15],
			[8, 22],
			[22, 22]
		],
		6: [
			[8, 7],
			[22, 7],
			[8, 15],
			[22, 15],
			[8, 23],
			[22, 23]
		]
	};
	const label = (sq: number) => {
		const o = view.owner[sq];
		const parts = [board[sq].name];
		if (o >= 0) parts.push(o === me ? 'yours' : `owned by ${name(o)}`);
		if (view.houses[sq] === 5) parts.push('a hotel');
		else if (view.houses[sq] > 0) parts.push(`${view.houses[sq]} ${view.houses[sq] === 1 ? 'house' : 'houses'}`);
		if (view.mortgaged[sq]) parts.push('mortgaged');
		return parts.join(', ');
	};
</script>

{#snippet nameText(text: string, y: number, size = 5.6)}
	<text
		x={cw / 2}
		{y}
		text-anchor="middle"
		style:font="700 {size}px system-ui, -apple-system, sans-serif"
		style:letter-spacing="0.02em"
		fill="#2b2620">{text}</text
	>
{/snippet}

{#snippet priceText(text: string)}
	<text
		x={cw / 2}
		y="62"
		text-anchor="middle"
		style:font="600 6.2px system-ui, -apple-system, sans-serif"
		style:letter-spacing="0.02em"
		fill="#5a5246">{text}</text
	>
{/snippet}

{#snippet side_square(i: number)}
	{@const s = board[i]}
	{@const { x, y, rot } = place(i)}
	<g transform="translate({x} {y}) rotate({rot})">
		<rect width={cw} height="70" fill="#f8f4e8" stroke="#2b2620" stroke-width=".9" />
		{#if s.kind === 'street'}
			<rect width={cw} height="14" fill={groupColours[s.group]} stroke="#2b2620" stroke-width=".9" />
			{#each lines(s.name) as line, k (k)}
				{@render nameText(line, 24 + k * 7.2)}
			{/each}
			{@render priceText(`$${s.price}`)}
			{#if view.houses[i] === 5}
				<rect x="12" y="3" width="18" height="8" rx="1" fill="#d0202b" stroke="#fff" stroke-width=".8" />
			{:else}
				{#each { length: view.houses[i] }, k (k)}
					<rect x={2 + k * 9} y="4" width="6" height="6" rx="1" fill="#2f8a5a" stroke="#fff" stroke-width=".8" />
				{/each}
			{/if}
		{:else if s.kind === 'post' || s.kind === 'luck'}
			{@render nameText(s.name.toUpperCase(), 14, 6.4)}
			{#if s.kind === 'post'}
				<g transform="translate(9.6 30)">
					<rect width="23" height="16" rx="2" fill="#f7e7b8" stroke="#b08a3a" />
					<path d="M1 1.5l10.5 8 10.5-8" fill="none" stroke="#b08a3a" />
					<circle cx="11.5" cy="11.5" r="2.4" fill="#d0202b" />
				</g>
			{:else}
				<g transform="translate(13 26)">
					<path
						d="M4 7a4.5 4.5 0 1 1 7.5 3.4c-1.6 1.3-2.5 2.2-2.5 4.4"
						fill="none"
						stroke="#ef8f2f"
						stroke-width="3"
						stroke-linecap="round"
					/>
					<circle cx="9" cy="20" r="2" fill="#ef8f2f" />
				</g>
			{/if}
		{:else}
			{#each lines(s.name) as line, k (k)}
				{@render nameText(line, 12 + k * 7.2)}
			{/each}
			{#if s.kind === 'station'}
				<g transform="translate(9.6 29)" fill="#2b2620">
					<rect x="3" y="4" width="17" height="11" rx="2" />
					<rect x="6" y="6.5" width="4.5" height="4" rx=".6" fill="#f4efe2" />
					<rect x="12.5" y="6.5" width="4.5" height="4" rx=".6" fill="#f4efe2" />
					<rect x="9" y="0" width="5" height="4.5" />
					<circle cx="7" cy="16.5" r="2.2" />
					<circle cx="16" cy="16.5" r="2.2" />
				</g>
				{@render priceText('$200')}
			{:else if s.kind === 'utility'}
				<g transform="translate(13 27)">
					<path d="M8 0c4 6 7 10 7 14a7 7 0 0 1-14 0C1 10 4 6 8 0z" fill="#1f4f9e" />
					<path d="M5 14a3 3 0 0 0 3 3" stroke="#fff" stroke-width="1.2" fill="none" />
				</g>
				{@render priceText('$150')}
			{:else if s.kind === 'tax'}
				<g transform="translate(12 27)" fill="#2b2620">
					<path d="M9 0l9 5H0z" />
					<rect x="1.5" y="6" width="2.6" height="9" />
					<rect x="7.7" y="6" width="2.6" height="9" />
					<rect x="13.9" y="6" width="2.6" height="9" />
					<rect x="0" y="16" width="18" height="2.6" />
				</g>
				{@render priceText(`PAY $${s.tax}`)}
			{/if}
		{/if}
		{#if view.mortgaged[i]}
			<rect width={cw} height="70" fill="rgba(43,38,32,.42)" />
			<text
				x={cw / 2}
				y="47"
				text-anchor="middle"
				style:font="800 5px system-ui, sans-serif"
				style:letter-spacing="0.06em"
				fill="#fff">MORTGAGED</text
			>
		{/if}
		{#if view.owner[i] >= 0}
			<rect x="4" y="65" width={cw - 8} height="5" fill={colour(view.owner[i])} stroke="#fff" stroke-width=".8" />
		{/if}
		{#if deed === i}
			<rect x="1" y="1" width={cw - 2} height="68" fill="none" stroke="#f3c12f" stroke-width="2.4" />
		{/if}
	</g>
{/snippet}

{#snippet boardView()}
	<div class="relative aspect-square w-full">
		<svg
			viewBox="0 0 520 520"
			class="absolute inset-0 block size-full overflow-hidden rounded-lg shadow-[0_0_0_1px_rgba(60,35,10,0.45),0_24px_36px_-16px_rgba(80,50,20,0.55),0_2px_4px_rgba(80,50,20,0.2)]"
			role="img"
			aria-label="Landlord board"
		>
			<rect width="520" height="520" fill="#f8f4e8" />
			<rect x="70" y="70" width="380" height="380" fill="#e7f0e4" />
			<g transform="translate(260 196)">
				<text
					text-anchor="middle"
					style:font="800 34px 'Bodoni Moda', 'Bodoni 72', Didot, serif"
					style:letter-spacing="0.08em"
					fill="#1f5c39">LANDLORD</text
				>
				<path d="M-92 12h184" stroke="#1f5c39" />
			</g>
			<g transform="translate(150 300) rotate(-12)">
				<rect width="74" height="46" rx="5" fill="#f7e7b8" stroke="#b08a3a" />
				<rect x="4" y="4" width="66" height="38" rx="3" fill="none" stroke="#b08a3a" stroke-dasharray="2 2" />
				<text x="37" y="28" text-anchor="middle" style:font="800 10px system-ui, sans-serif" style:letter-spacing="0.14em" fill="#8a6a24">POST</text>
			</g>
			<g transform="translate(296 286) rotate(12)">
				<rect width="74" height="46" rx="5" fill="#fde2c6" stroke="#ef8f2f" />
				<rect x="4" y="4" width="66" height="38" rx="3" fill="none" stroke="#ef8f2f" stroke-dasharray="2 2" />
				<text x="37" y="28" text-anchor="middle" style:font="800 10px system-ui, sans-serif" style:letter-spacing="0.14em" fill="#b5631a">LUCK</text>
			</g>
			{#if view.dice[0]}
				{#each view.dice as face, k (k)}
					<g
						class="[transform-box:fill-box] [transform-origin:center]"
						{@attach watch(
							() => rollId,
							(el, from, r) => {
								if (!r) return;
								if (k === 0) dice.roll(view.dice.length, undefined, { heard: from !== undefined });
								tumble(el, k);
							},
							{ initial: true }
						)}
					>
						<svg x={222 + k * 46} y="226" width="30" height="30" viewBox="0 0 30 30">
							<rect x="1" y="1" width="28" height="28" rx="6" fill="#fffdf7" stroke="#c9bfa8" />
							{#each facePips[dice.face(k, face)] ?? [] as [cx, cy], p (p)}
								<circle {cx} {cy} r="2.7" fill="#1a1a1a" />
							{/each}
						</svg>
					</g>
				{/each}
			{/if}

			{#each { length: 40 }, i (i)}
				{#if !(i in corners)}
					{@render side_square(i)}
				{/if}
			{/each}

			<!-- The corners. -->
			<g transform="translate(450 450) rotate(-45 35 35)">
				<rect width="70" height="70" fill="#f8f4e8" stroke="#2b2620" stroke-width=".9" />
				<text x="35" y="22" text-anchor="middle" style:font="700 5.6px system-ui, sans-serif" style:letter-spacing="0.04em" fill="#5a5246">COLLECT $200</text>
				<text x="35" y="38" text-anchor="middle" style:font="800 13px system-ui, sans-serif" style:letter-spacing="0.04em" fill="#d0202b">START</text>
				<path d="M50 50H20m0 0l6-5m-6 5l6 5" stroke="#d0202b" stroke-width="3" fill="none" stroke-linecap="round" stroke-linejoin="round" />
			</g>
			<g transform="translate(0 450) rotate(45 35 35)">
				<rect width="70" height="70" fill="#f8f4e8" stroke="#2b2620" stroke-width=".9" />
				<rect x="22" y="12" width="36" height="36" fill="#ef8f2f" stroke="#2b2620" stroke-width=".9" />
				<path d="M28 12v36M34 12v36M40 12v36M46 12v36M52 12v36" stroke="#2b2620" stroke-width="1.6" />
				<text x="35" y="60" text-anchor="middle" style:font="800 7px system-ui, sans-serif" style:letter-spacing="0.04em" fill="#2b2620">JAIL</text>
				<text x="35" y="8" text-anchor="middle" style:font="700 5px system-ui, sans-serif" style:letter-spacing="0.04em" fill="#5a5246">JUST VISITING</text>
			</g>
			<g transform="translate(0 0) rotate(135 35 35)">
				<rect width="70" height="70" fill="#f8f4e8" stroke="#2b2620" stroke-width=".9" />
				<path d="M35 18l4 10h11l-9 6 3 11-9-7-9 7 3-11-9-6h11z" fill="#d0202b" />
				<text x="35" y="56" text-anchor="middle" style:font="800 7.5px system-ui, sans-serif" style:letter-spacing="0.04em" fill="#2b2620">TOWN</text>
				<text x="35" y="64" text-anchor="middle" style:font="800 7.5px system-ui, sans-serif" style:letter-spacing="0.04em" fill="#2b2620">SQUARE</text>
			</g>
			<g transform="translate(450 0) rotate(225 35 35)">
				<rect width="70" height="70" fill="#f8f4e8" stroke="#2b2620" stroke-width=".9" />
				<circle cx="35" cy="30" r="12" fill="#1f4f9e" />
				<path d="M29 30h12M35 24v12" stroke="#fff" stroke-width="2.4" transform="rotate(45 35 30)" />
				<text x="35" y="54" text-anchor="middle" style:font="800 7.5px system-ui, sans-serif" style:letter-spacing="0.04em" fill="#2b2620">GO TO</text>
				<text x="35" y="63" text-anchor="middle" style:font="800 7.5px system-ui, sans-serif" style:letter-spacing="0.04em" fill="#2b2620">JAIL</text>
			</g>

			{#each tokens as t (t.s)}
				<g {@attach watch(() => ({ x: t.x, y: t.y, pos: t.pos, jail: t.jail }), walk)}>
					<circle cx={t.x} cy={t.y + 1} r="8" fill="rgba(0,0,0,.25)" />
					<circle cx={t.x} cy={t.y} r="7.5" fill={colour(t.s)} stroke="#fff" stroke-width="1.5" />
					<text
						x={t.x}
						y={t.y + 2}
						text-anchor="middle"
						style:font="800 5.5px system-ui, sans-serif"
						fill="#fff">{initials(t.s)}</text
					>
				</g>
			{/each}
		</svg>
		<!-- Each square can be pressed to see its deed. -->
		{#each board as s, i (i)}
			{@const b = box(i)}
			<button
				type="button"
				class="absolute cursor-pointer border-0 bg-transparent p-0 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ink focus-visible:shadow-[inset_0_0_0_4px_#fff]"
				style:left="{(b.x / 520) * 100}%"
				style:top="{(b.y / 520) * 100}%"
				style:width="{(b.w / 520) * 100}%"
				style:height="{(b.h / 520) * 100}%"
				aria-label={label(i)}
				aria-pressed={selected === i}
				disabled={s.price === 0}
				onclick={() => (selected = selected === i ? null : i)}
			></button>
		{/each}
	</div>
{/snippet}

{#snippet deedCard(sq: number)}
	<div class="flex flex-col overflow-hidden rounded-[4px] border border-[#2b2620] bg-white">
		<b
			class="block px-2 py-1.5 text-center text-xs tracking-[.06em] text-white uppercase"
			style:background={deedColour(sq)}>{board[sq].name}</b
		>
		<div class="flex flex-col py-[5px]">
			{#each deedRows(sq) as [k, v] (k)}
				<div class="flex justify-between px-2.5 py-0.5 text-[11.5px] text-[#4a443b]">
					<span>{k}</span><span>{v}</span>
				</div>
			{/each}
			{#if view.owner[sq] >= 0}
				<div class="flex justify-between px-2.5 py-0.5 text-[11.5px] text-[#4a443b]">
					<span>Owner</span><span>{view.owner[sq] === me ? 'You' : name(view.owner[sq])}{view.mortgaged[sq] ? ' · mortgaged' : ''}</span>
				</div>
			{:else}
				<div class="flex justify-between px-2.5 py-0.5 text-[11.5px] text-[#4a443b]">
					<span>Price</span><span>{money(board[sq].price)}</span>
				</div>
			{/if}
		</div>
	</div>
{/snippet}

{#snippet offerBox(children: Snippet)}
	<div
		class="flex flex-col gap-2.5 rounded-[10px] border border-[#e2d6b8] bg-linear-to-b from-[#fffdf6] to-[#f7f0de] p-3 shadow-[inset_0_1px_0_#fff]"
	>
		{@render children()}
	</div>
{/snippet}

{#snippet side()}
	<!-- What to do now. -->
	{#if canMove && view.phase === 'roll'}
		<div class={sideSection}>
			<Button variant="primary" class="w-full" onclick={() => onmove('roll')}>Roll dice</Button>
			{#if can('pay') || can('card')}
				<div class="flex gap-2">
					{#if can('pay')}<Button class="flex-1" onclick={() => onmove('pay')}>Pay $50</Button>{/if}
					{#if can('card')}<Button class="flex-1" onclick={() => onmove('card')}>Use a card</Button>{/if}
				</div>
			{/if}
		</div>
	{:else if canMove && view.phase === 'buy'}
		<div class={sideSection}>
			{#snippet buy()}
				{@render deedCard(myPos)}
				<div class="flex gap-2">
					<Button class="flex-1" variant="primary" disabled={!can('buy')} onclick={() => onmove('buy')}
						>Buy for {money(board[myPos].price)}</Button
					>
					<Button class="flex-1" onclick={() => onmove('auction')}>Auction</Button>
				</div>
			{/snippet}
			{@render offerBox(buy)}
		</div>
	{:else if view.phase === 'auction' && view.auction}
		{@const a = view.auction}
		<div class={sideSection}>
			{#snippet auction()}
				{@render deedCard(a.square)}
				<p class="m-0 text-[13px]">
					{#if a.bidder >= 0}
						High bid <b>{money(a.high)}</b> by {name(a.bidder)}
					{:else}
						No bids yet
					{/if}
				</p>
				{#if canMove}
					<div class="flex flex-wrap gap-2">
						{#each bids as bid (bid)}
							<Button size="sm" variant="primary" onclick={() => onmove(`bid:${bid}`)}>Bid {money(bid)}</Button>
						{/each}
						<Button size="sm" onclick={() => onmove('pass')}>Pass</Button>
					</div>
				{:else}
					<p class="m-0 text-xs text-muted">{name(a.turn)} to bid.</p>
				{/if}
			{/snippet}
			{@render offerBox(auction)}
		</div>
	{:else if canMove && view.phase === 'debt' && view.debt}
		{@const d = view.debt}
		<div class={sideSection}>
			<p class="m-0 text-[13px]">
				You owe <b>{money(d.amount)}</b> to {name(d.to)}. You have {money(players[me].cash)}.
			</p>
			<div class="flex gap-2">
				<Button class="flex-1" variant="primary" disabled={!can('pay')} onclick={() => onmove('pay')}>Pay {money(d.amount)}</Button>
				<Button class="flex-1" variant="dangerText" onclick={() => (bankrupting = true)}>Go bankrupt</Button>
			</div>
		</div>
	{:else if view.phase === 'trade' && view.offer}
		{@const o = view.offer}
		<div class={sideSection}>
			{#snippet trade()}
				<p class="m-0 text-[13px] font-semibold">
					{o.to === me ? `${name(o.from)} offers you` : `${name(o.from)} offers ${name(o.to)}`}
				</p>
				<div class="grid grid-cols-2 gap-2 text-xs">
					<div class="flex flex-col gap-1">
						<span class="text-muted">{o.to === me ? 'You get' : `${name(o.to)} gets`}</span>
						{#if o.giveCash}<span>{money(o.giveCash)}</span>{/if}
						{#each o.give ?? [] as sq (sq)}<span>{board[sq].name}</span>{/each}
					</div>
					<div class="flex flex-col gap-1">
						<span class="text-muted">{o.to === me ? 'You give' : `${name(o.from)} gets`}</span>
						{#if o.getCash}<span>{money(o.getCash)}</span>{/if}
						{#each o.get ?? [] as sq (sq)}<span>{board[sq].name}</span>{/each}
					</div>
				</div>
				{#if canMove}
					<div class="flex gap-2">
						<Button class="flex-1" variant="primary" onclick={() => onmove('accept')}>Accept</Button>
						<Button class="flex-1" onclick={() => onmove('reject')}>Turn down</Button>
					</div>
				{:else}
					<p class="m-0 text-xs text-muted">Waiting for {name(o.to)} to answer.</p>
				{/if}
			{/snippet}
			{@render offerBox(trade)}
		</div>
	{/if}

	<!-- The deed you pressed, and what you can do with it. -->
	{#if deed != null && deed === selected}
		<div class={sideSection}>
			<div class="flex items-baseline justify-between">
				<h2 class="eyebrow m-0">Deed</h2>
				<button type="button" class="cursor-pointer border-0 bg-transparent p-0 text-xs text-faint hover:text-ink" onclick={() => (selected = null)}>Close</button>
			</div>
			{@render deedCard(deed)}
			{#if manage.length}
				<div class="flex flex-wrap gap-2">
					{#each manage as [m, text] (m)}
						<Button size="sm" onclick={() => onmove(m)}>{text}</Button>
					{/each}
				</div>
			{/if}
		</div>
	{/if}

	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Players</h2>
			<span class={sideNote}>Cash</span>
		</div>
		<table class="w-full border-collapse text-[13px]">
			<tbody>
				{#each order as s (s)}
					<tr class={['border-t border-line-soft first:border-t-0', s === me && 'font-bold', players[s].bankrupt && 'text-muted line-through']}>
						<td class="py-[5px]">
							<span class="inline-flex items-center gap-[7px]">
								<span class="size-2 rounded-full" style:background={colour(s)}></span>
								{name(s)}
							</span>
						</td>
						<td class="py-[5px] font-normal text-faint">{where(s)}</td>
						<td
							class="py-[5px] text-right tabular-nums"
							{@attach watch(
								() => players[s].cash,
								(el, a, b) => flashChange(el, `${b > a ? '+' : '−'}${money(Math.abs(b - a))}`, b > a)
							)}
						>
							{money(players[s].cash)}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>

	<div class={sideSection}>
		<div class="flex items-baseline justify-between">
			<h2 class="eyebrow m-0">Your deeds</h2>
			<span class={sideNote}>{myDeeds.length} of {ownableCount}</span>
		</div>
		{#if myDeeds.length}
			<div class="flex flex-wrap gap-[5px]">
				{#each myDeeds as sq (sq)}
					<button
						type="button"
						class={[
							'inline-flex cursor-pointer items-center gap-[5px] rounded-md border border-[#f4ead8] bg-[#fcf8f0] py-[3px] pr-2 pl-1.5 text-xs hover:border-line-strong',
							view.mortgaged[sq] && 'text-faint',
							selected === sq && 'border-[#f3c12f]'
						]}
						onclick={() => (selected = sq)}
					>
						<i class="block size-[9px] rounded-[2px]" style:background={deedColour(sq)}></i>
						{board[sq].name}
					</button>
				{/each}
			</div>
		{:else}
			<p class="m-0 text-xs text-faint">None yet.</p>
		{/if}
	</div>

	{#if view.trading && canMove && view.canOffer}
		<div class={sideSection}>
			{#if !trading}
				<Button
					onclick={() => {
						trading = true;
						partner = partners[0] ?? null;
					}}>Propose a trade</Button
				>
			{:else}
				<div class="flex items-baseline justify-between">
					<h2 class="eyebrow m-0">Trade</h2>
					<button type="button" class="cursor-pointer border-0 bg-transparent p-0 text-xs text-faint hover:text-ink" onclick={() => (trading = false)}>Cancel</button>
				</div>
				<label class="flex items-center justify-between gap-2 text-[13px]">
					With
					<select
						class={fieldSm}
						bind:value={partner}
						onchange={() => {
							get = [];
							getCash = 0;
						}}
					>
						{#each partners as s (s)}
							<option value={s}>{name(s)}</option>
						{/each}
					</select>
				</label>
				<div class="grid grid-cols-2 gap-2 text-xs">
					<fieldset class="m-0 flex min-w-0 flex-col gap-1 border-0 p-0">
						<legend class="mb-1 text-muted">You give</legend>
						{#each tradable(me) as sq (sq)}
							<label class="flex items-center gap-1.5">
								<input type="checkbox" checked={give.includes(sq)} onchange={() => (give = toggle(give, sq))} />
								<span class="truncate">{board[sq].name}</span>
							</label>
						{/each}
						<input class="{fieldSm} w-full" type="number" min="0" max={players[me].cash} step="10" aria-label="Cash you give" bind:value={giveCash} />
					</fieldset>
					<fieldset class="m-0 flex min-w-0 flex-col gap-1 border-0 p-0">
						<legend class="mb-1 text-muted">You get</legend>
						{#if partner != null}
							{#each tradable(partner) as sq (sq)}
								<label class="flex items-center gap-1.5">
									<input type="checkbox" checked={get.includes(sq)} onchange={() => (get = toggle(get, sq))} />
									<span class="truncate">{board[sq].name}</span>
								</label>
							{/each}
						{/if}
						<input class="{fieldSm} w-full" type="number" min="0" step="10" aria-label="Cash you ask for" bind:value={getCash} />
					</fieldset>
				</div>
				<Button variant="primary" disabled={!offerOk} onclick={sendOffer}>Send offer</Button>
			{/if}
		</div>
	{/if}

	{#if recent.length}
		<div class={sideSection}>
			<h2 class="eyebrow m-0">Lately</h2>
			<ul class="m-0 flex list-none flex-col gap-1 p-0 text-xs text-ink-soft">
				{#each recent as line, i (i)}
					<li>{line}</li>
				{/each}
			</ul>
		</div>
	{/if}
{/snippet}

<GameLayout {frame} label="Landlord board" surface="page" {hint} {title} {rules} table={boardView} {side} />

{#if bankrupting && canMove && view.phase === 'debt' && view.debt}
	{@const to = view.debt.to}
	<Dialog title="Go bankrupt?" width={400} onclose={() => (bankrupting = false)}>
		<p class="m-0 px-[18px] py-3.5 text-[13px] text-ink-soft">
			{to < 0
				? 'Your houses and deeds go back to the bank, and you’re out of the game.'
				: `Your houses go back to the bank, ${name(to)} takes your cash and deeds, and you’re out of the game.`}
		</p>
		{#snippet footer()}
			<Button onclick={() => (bankrupting = false)}>Keep playing</Button>
			<Button
				variant="danger"
				data-autofocus
				onclick={() => {
					bankrupting = false;
					onmove('bankrupt');
				}}>Go bankrupt</Button
			>
		{/snippet}
	</Dialog>
{/if}

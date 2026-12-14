<!--
	Yacht: roll up to three times, keeping dice between rolls by pressing
	them, then score the dice in one of your open boxes.
-->
<script lang="ts">
	import Button from '../components/Button.svelte';
	import { who, type BoardProps } from './types.ts';

	interface CardView {
		boxes: Record<string, number>;
		upper: number;
		bonus: number;
		yachtBonus: number;
		total: number;
	}
	interface View {
		turn: number;
		dice: number[];
		rolls: number;
		cards: CardView[];
		scores?: Record<string, number>;
	}

	let { table, seats, me, canMove, onmove }: BoardProps<View> = $props();

	const view = $derived(table.view);
	let kept = $state<number[]>([]);

	// Kept dice last until the next roll or turn.
	const rollKey = $derived(`${view.turn}:${view.rolls}`);
	$effect(() => {
		void rollKey;
		kept = [];
	});

	const boxes = [
		['ones', 'Ones'],
		['twos', 'Twos'],
		['threes', 'Threes'],
		['fours', 'Fours'],
		['fives', 'Fives'],
		['sixes', 'Sixes'],
		['three-kind', 'Three of a kind'],
		['four-kind', 'Four of a kind'],
		['full-house', 'Full house'],
		['small-straight', 'Small straight'],
		['large-straight', 'Large straight'],
		['yacht', 'Yacht'],
		['chance', 'Chance']
	] as const;

	const rolled = $derived(view.rolls > 0);
	const rollMove = $derived(kept.length ? `roll:${[...kept].sort().join('')}` : 'roll');
	const canRoll = $derived(canMove && table.legal.includes(rollMove));
	const rollsLeft = $derived(3 - view.rolls);
	const mine = $derived(view.turn === me);
	// After resigning, a bot plays on in your seat.
	const botForMe = $derived(!!seats.find((s) => s.seat === me)?.botPlaying);

	function toggle(i: number) {
		if (!canMove || !rolled || rollsLeft === 0) return;
		kept = kept.includes(i) ? kept.filter((k) => k !== i) : [...kept, i];
	}

	// Pips on a 3×3 grid, by face.
	const pips: Record<number, number[]> = {
		1: [4],
		2: [0, 8],
		3: [0, 4, 8],
		4: [0, 2, 6, 8],
		5: [0, 2, 4, 6, 8],
		6: [0, 2, 3, 5, 6, 8]
	};
</script>

<div class="flex flex-col items-center gap-4">
	<div
		class="flex w-full max-w-[560px] flex-col items-center gap-3 rounded-2xl border border-leather-line bg-linear-to-b from-[#2f7d4c] to-leather p-4 text-leather-text-hi shadow-leather"
	>
		<span class="text-xs font-semibold">
			{mine ? (botForMe ? 'A bot’s turn, in your seat' : 'Your turn') : `${who(seats, view.turn, me)}’s turn`}
			· {rolled ? `${rollsLeft} ${rollsLeft === 1 ? 'roll' : 'rolls'} left` : 'roll to start'}
		</span>
		<div class="flex gap-2" role="group" aria-label="Dice">
			{#each view.dice as face, i (i)}
				{@const held = kept.includes(i)}
				<button
					type="button"
					class={[
						'grid size-12 grid-cols-3 grid-rows-3 place-items-center rounded-[10px] border p-1.5 transition-transform duration-150',
						face
							? 'border-line-strong bg-linear-to-b from-white to-cream shadow-[0_2px_3px_rgba(0,0,0,0.35)]'
							: 'border-white/30 bg-white/10',
						held && '-translate-y-1.5 ring-3 ring-[#f6d77a]',
						canMove && rolled && rollsLeft > 0 ? 'cursor-pointer' : 'cursor-default',
						'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white'
					]}
					aria-label={face ? `Die ${i + 1}: ${face}${held ? ', kept' : ''}` : `Die ${i + 1}, not rolled`}
					aria-pressed={held}
					disabled={!canMove || !rolled || rollsLeft === 0}
					onclick={() => toggle(i)}
				>
					{#each { length: 9 }, p (p)}
						<span class={['size-2 rounded-full', pips[face]?.includes(p) && 'bg-ink']}></span>
					{/each}
				</button>
			{/each}
		</div>
		{#if canMove && rollsLeft > 0}
			<div class="flex items-center gap-2">
				<Button variant="primary" disabled={!canRoll} onclick={() => onmove(rollMove)}>
					{!rolled ? 'Roll' : kept.length ? `Roll ${5 - kept.length}` : 'Roll all'}
				</Button>
				{#if rolled}
					<span class="text-xs text-leather-text">Press dice to keep them.</span>
				{/if}
			</div>
		{:else if canMove}
			<span class="text-xs text-leather-text">No rolls left: pick a box below.</span>
		{/if}
	</div>

	<div class="w-full max-w-[560px] overflow-x-auto">
		<table class="w-full border-collapse text-[13px]">
			<thead>
				<tr class="text-xs text-muted">
					<th class="py-1 text-left font-semibold">Box</th>
					{#each view.cards, s (s)}
						<th
							class={[
								'px-2 py-1 text-right font-semibold',
								s === view.turn && 'text-green-dark'
							]}>{who(seats, s, me)}</th
						>
					{/each}
				</tr>
			</thead>
			<tbody>
				{#each boxes as [key, label], bi (key)}
					<tr class={['border-t border-line-soft', bi === 6 && 'border-t-2 border-t-line-mid']}>
						<td class="py-1">{label}</td>
						{#each view.cards as card, s (s)}
							{@const done = key in card.boxes}
							{@const could = s === me && canMove && !done ? view.scores?.[key] : undefined}
							<td class="px-2 py-0.5 text-right tabular-nums">
								{#if done}
									{card.boxes[key]}
								{:else if could !== undefined && table.legal.includes(`score:${key}`)}
									<button
										type="button"
										class="min-w-9 cursor-pointer rounded-md border border-blue-line bg-blue-wash px-1.5 py-0.5 text-right font-semibold text-blue-dark tabular-nums hover:bg-blue-mist focus-visible:outline-2 focus-visible:outline-blue"
										aria-label="Score {could} in {label}"
										onclick={() => onmove(`score:${key}`)}>{could}</button
									>
								{:else}
									<span class="text-faint">–</span>
								{/if}
							</td>
						{/each}
					</tr>
				{/each}
				<tr class="border-t-2 border-line-mid text-muted">
					<td class="py-1">Upper bonus</td>
					{#each view.cards as card, s (s)}
						<td class="px-2 py-1 text-right tabular-nums">{card.bonus || `${card.upper}/63`}</td>
					{/each}
				</tr>
				<tr class="border-t border-line-soft text-muted">
					<td class="py-1">Yacht bonus</td>
					{#each view.cards as card, s (s)}
						<td class="px-2 py-1 text-right tabular-nums">{card.yachtBonus}</td>
					{/each}
				</tr>
				<tr class="border-t border-line-soft font-bold">
					<td class="py-1">Total</td>
					{#each view.cards as card, s (s)}
						<td class="px-2 py-1 text-right tabular-nums">{card.total}</td>
					{/each}
				</tr>
			</tbody>
		</table>
	</div>
</div>

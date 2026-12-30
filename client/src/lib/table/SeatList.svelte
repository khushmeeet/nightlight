<!--
	A table's seats as rows: who sits where, the host, who is ready, and
	the open seats, which say whether a bot will take them.
-->
<script lang="ts">
	import type { SeatInfo } from '../api.ts';
	import { seatName } from '../format.ts';
	import { row } from '../ui.ts';
	import Avatar from '../components/Avatar.svelte';
	import Button from '../components/Button.svelte';
	import Icon from '../components/Icon.svelte';

	let {
		seats,
		me,
		lobby = false,
		fillWithBots = false,
		onremove
	}: {
		seats: SeatInfo[];
		me?: number;
		/** Shows ready flags and connection, as in the waiting room. */
		lobby?: boolean;
		fillWithBots?: boolean;
		/** Asks to take a player's seat back; set for the host only. */
		onremove?: (seat: SeatInfo) => void;
	} = $props();

	const tag = 'rounded-full border px-1.5 py-px text-[11px] font-semibold';
</script>

<ul class="m-0 list-none p-0">
	{#each seats as s (s.seat)}
		<li class="{row} py-2 hover:bg-transparent">
			{#if s.kind === 'open'}
				<span
					aria-hidden="true"
					class="size-9 flex-none rounded-full border-2 border-dashed border-line-deep"
				></span>
				<span class="flex min-w-0 flex-1 flex-col gap-px">
					<span class="text-muted">Open seat</span>
					<span class="text-[12.5px] text-faint">
						{fillWithBots ? 'A bot sits here if nobody comes' : 'Waiting for someone to join'}
					</span>
				</span>
			{:else}
				<Avatar
					name={seatName(s)}
					colour={s.kind === 'bot' ? '#8a8276' : s.colour || '#7a6a58'}
					online={lobby && s.kind !== 'bot' ? s.connected : undefined}
				/>
				<span class="flex min-w-0 flex-1 flex-col gap-px">
					<span class="flex flex-wrap items-center gap-x-1.5">
						<span class="font-bold">{seatName(s)}</span>
						{#if s.handle}<span class="text-[13px] text-muted">@{s.handle}</span>{/if}
						{#if s.seat === me}<span class="{tag} border-blue-line bg-blue-wash text-blue-dark">You</span
							>{/if}
						{#if s.host}<span class="{tag} border-line bg-cream text-ink-soft">Host</span>{/if}
					</span>
					<span class="text-[12.5px] text-muted">
						{#if s.kind === 'bot'}
							Bot
						{:else if s.kind === 'guest'}
							Guest{lobby && !s.connected ? ' · not here right now' : ''}
						{:else if lobby && !s.connected}
							Not here right now
						{:else}
							Member
						{/if}
					</span>
				</span>
				{#if lobby && !s.host && s.kind !== 'bot'}
					<span
						class={[
							'inline-flex items-center gap-1 text-[12.5px] font-semibold',
							s.ready ? 'text-green-dark' : 'text-faint'
						]}
					>
						{#if s.ready}<Icon name="check" size={13} stroke={2.8} />Ready{:else}Not ready{/if}
					</span>
					{#if onremove}
						<Button size="sm" aria-label="Remove {seatName(s)}" onclick={() => onremove(s)}>Remove</Button>
					{/if}
				{/if}
			{/if}
		</li>
	{/each}
</ul>

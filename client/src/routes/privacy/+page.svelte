<!-- What Nightlight keeps, for how long, and when it goes. From the spec's "Data kept". -->
<script lang="ts">
	import { panel } from '#lib/ui.ts';

	const rows: [string, string, string][] = [
		[
			'Your account: email, password hash, handle, name and colour',
			'As long as you have an account',
			'You delete your account'
		],
		[
			'Sign-ins, one per device',
			'Until they run out',
			'You sign out, reset your password, or they expire'
		],
		['Password reset links', 'About an hour', 'Used once, or expired'],
		[
			'Friend requests, and whether they were accepted or declined',
			'As long as you have an account',
			'The sender cancels one still waiting, or either account is deleted'
		],
		[
			'Friends, groups and who is in them',
			'As long as you have an account',
			'You remove them, or delete your account'
		],
		[
			'A game with members in it: setup, seats, invites and its position',
			'While it runs, then 5 minutes after a live game or a week after a slow one',
			'That time is up, or the table is cancelled, expires or is abandoned'
		],
		['How many games of each kind you’ve played', 'As long as you have an account', 'You delete your account'],
		[
			'Guest names and games with only guests',
			'Only in the server’s memory',
			'The game ends or the server restarts'
		]
	];
</script>

<svelte:head><title>Privacy · Nightlight</title></svelte:head>

<main class="mx-auto flex w-full max-w-[852px] flex-col gap-4 px-4 pt-[18px] pb-9">
	<div class="flex flex-col gap-1.5">
		<h1 class="m-0 text-xl font-bold tracking-[-0.015em]">Privacy</h1>
		<p class="m-0 max-w-[640px] text-sm text-ink-soft">
			Nightlight keeps members’ accounts and friends, keeps a game only while it runs, and keeps
			nothing about guests.
		</p>
	</div>

	<section class="{panel} overflow-x-auto" aria-labelledby="pv-kept">
		<table class="w-full border-collapse text-[13px]">
			<caption id="pv-kept" class="eyebrow px-[18px] pt-3.5 pb-2 text-left">What we keep</caption>
			<thead>
				<tr class="border-b border-line-soft bg-cream text-left text-xs text-muted">
					<th class="px-[18px] py-2 font-semibold">Data</th>
					<th class="px-3 py-2 font-semibold">Kept for</th>
					<th class="px-[18px] py-2 font-semibold">Removed when</th>
				</tr>
			</thead>
			<tbody>
				{#each rows as [what, kept, removed] (what)}
					<tr class="border-t border-line-soft align-top first:border-t-0">
						<td class="px-[18px] py-2.5 font-semibold">{what}</td>
						<td class="px-3 py-2.5 text-ink-soft">{kept}</td>
						<td class="px-[18px] py-2.5 text-ink-soft">{removed}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</section>

	<div class="flex max-w-[640px] flex-col gap-2 text-sm text-ink-soft">
		<p class="m-0">
			No move history, replays or ratings are stored, and a result lasts only as long as its finished
			game. A guest at a member’s table appears only as a name on that table’s seat while the game
			runs.
		</p>
		<p class="m-0">
			Your email is used to sign in and to reset your password. Nobody can find you by it; friends
			find you by your handle.
		</p>
	</div>
</main>

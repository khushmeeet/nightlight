<!--
	The Add friend popover: send a request by handle, with matching members
	shown as you type, or copy your own friend link. People are found by
	handle only, never by email.
-->
<script lang="ts">
	import { onMount } from 'svelte';
	import { api, ApiError, type Profile } from '#lib/api.ts';
	import { bareLink } from '#lib/format.ts';
	import { friendRequests, friends, session } from '#lib/state.svelte.ts';
	import { fieldSm, linkBtn } from '#lib/ui.ts';
	import Avatar from './Avatar.svelte';
	import Button from './Button.svelte';
	import CopyButton from './CopyButton.svelte';

	let { id, onclose }: { id: string; onclose: () => void } = $props();

	let handle = $state('');
	let found = $state<Profile[]>([]);
	let message = $state<{ text: string; ok: boolean } | null>(null);
	let busy = $state(false);
	let box: HTMLDivElement;
	let timer: ReturnType<typeof setTimeout>;

	const link = $derived(session.me ? `${location.origin}/add/${session.me.handle}` : '');

	onMount(() => {
		// A click outside closes the popover, as Done does.
		const away = (e: PointerEvent) => {
			const t = e.target as HTMLElement;
			if (!box.contains(t) && !t.closest('[aria-controls="' + id + '"]')) onclose();
		};
		document.addEventListener('pointerdown', away);
		return () => document.removeEventListener('pointerdown', away);
	});

	function oninput() {
		message = null;
		clearTimeout(timer);
		const q = handle.trim().replace(/^@/, '');
		if (!q) {
			found = [];
			return;
		}
		timer = setTimeout(() => void search(q), 200);
	}

	async function search(q: string) {
		try {
			const res = await api.searchUsers(q);
			// A slow answer to an older search mustn't replace a newer one.
			if (handle.trim().replace(/^@/, '') === q)
				found = res.filter((p) => p.relation !== 'self').slice(0, 5);
		} catch {
			found = [];
		}
	}

	async function send(to = handle) {
		to = to.trim().replace(/^@/, '');
		if (!to) return;
		busy = true;
		message = null;
		try {
			const p = await api.sendFriendRequest(to);
			message =
				p.relation === 'friend'
					? { text: `You and ${p.name} are now friends.`, ok: true }
					: { text: `Request sent to ${p.name}.`, ok: true };
			handle = '';
			found = [];
			void friendRequests.refresh();
			if (p.relation === 'friend') {
				// They had asked first, so that was an accept.
				void friends.refresh();
				void session.refreshMe();
			}
		} catch (e) {
			message = { text: e instanceof ApiError ? e.message : 'Could not send that.', ok: false };
		} finally {
			busy = false;
		}
	}

	function onsubmit(e: SubmitEvent) {
		e.preventDefault();
		void send();
	}

	const relationText: Record<string, string> = {
		friend: 'Friends',
		sent: 'Request sent',
		received: 'Asked you'
	};
</script>

<div
	bind:this={box}
	{id}
	role="dialog"
	aria-labelledby="{id}-title"
	tabindex="-1"
	onkeydown={(e) => e.key === 'Escape' && onclose()}
	class="absolute top-[calc(100%+8px)] right-0 z-25 box-border flex w-[380px] max-w-full animate-drop flex-col rounded-xl border border-line bg-white shadow-lift"
>
	<div class="flex items-center justify-between gap-2 px-3.5 pt-3">
		<h2 id="{id}-title" class="m-0 text-sm font-bold">Add a friend</h2>
		<button type="button" class="{linkBtn} text-muted!" onclick={onclose}>Done</button>
	</div>
	<form class="flex flex-col gap-1.5 px-3.5 pt-2.5 pb-3" {onsubmit}>
		<label for="{id}-handle" class="sr-only">Their handle</label>
		<div class="flex gap-1.5">
			<!-- svelte-ignore a11y_autofocus -->
			<input
				id="{id}-handle"
				class="{fieldSm} min-w-0 flex-1"
				type="text"
				placeholder="Their handle, like @theo"
				autocomplete="off"
				autocapitalize="off"
				spellcheck="false"
				autofocus
				bind:value={handle}
				{oninput}
			/>
			<Button type="submit" variant="primary" disabled={busy || !handle.trim()}>Send</Button>
		</div>
		{#if found.length > 0}
			<ul class="m-0 flex list-none flex-col p-0">
				{#each found as p (p.id)}
					<li class="flex items-center gap-2.5 rounded-[7px] px-1 py-[5px]">
						<Avatar name={p.name} colour={p.avatarColour} size={28} />
						<span class="min-w-0 flex-1 text-[13px]">
							<span class="font-semibold">{p.name}</span>
							<span class="text-muted">@{p.handle}</span>
						</span>
						{#if p.relation === 'none' || p.relation === 'received'}
							<Button size="sm" variant="primary" disabled={busy} onclick={() => send(p.handle)}
								>{p.relation === 'received' ? 'Accept' : 'Add'}</Button
							>
						{:else}
							<span class="text-xs text-muted">{relationText[p.relation ?? ''] ?? ''}</span>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
		{#if message}
			<p role="status" class={['m-0 text-xs', message.ok ? 'text-green-dark' : 'text-danger']}>
				{message.text}
			</p>
		{/if}
	</form>
	<div
		class="flex items-center gap-2 rounded-b-xl border-t border-line-soft bg-cream px-3.5 pt-2.5 pb-3"
	>
		<span class="flex min-w-0 flex-1 flex-col">
			<span class="text-xs text-muted">Or share your friend link</span>
			<span class="truncate font-mono text-[12.5px] text-ink">{bareLink(link)}</span>
		</span>
		<CopyButton text={link} />
	</div>
</div>

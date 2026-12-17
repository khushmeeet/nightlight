<!--
	The "…" menu on a friend's row: tick the groups they're in, or remove
	them as a friend. Arrow keys move between items; Escape closes it.
-->
<script lang="ts">
	import { onMount, tick } from 'svelte';
	import type { Friend, Group } from '#lib/api.ts';
	import { btn } from '#lib/ui.ts';
	import Icon from './Icon.svelte';

	let {
		friend,
		groups,
		ontoggle,
		onremove
	}: {
		friend: Friend;
		groups: Group[];
		ontoggle: (g: Group, member: boolean) => void;
		onremove: () => void;
	} = $props();

	const id = $props.id();
	let open = $state(false);
	/** Opens upward when there is no room below. */
	let up = $state(false);
	let wrap: HTMLDivElement;
	let menu = $state<HTMLDivElement>();
	let trigger: HTMLButtonElement;

	onMount(() => {
		const away = (e: PointerEvent) => {
			if (open && !wrap.contains(e.target as Node)) open = false;
		};
		document.addEventListener('pointerdown', away);
		return () => document.removeEventListener('pointerdown', away);
	});

	async function toggle() {
		open = !open;
		if (open) {
			up = false;
			await tick();
			if (menu) {
				const below = window.innerHeight - trigger.getBoundingClientRect().bottom;
				up = below < menu.offsetHeight + 12 && trigger.getBoundingClientRect().top > below;
			}
			items()[0]?.focus({ preventScroll: true });
		}
	}

	const items = () => [...(menu?.querySelectorAll<HTMLElement>('[role^="menuitem"]') ?? [])];

	function onkeydown(e: KeyboardEvent) {
		const all = items();
		const i = all.indexOf(document.activeElement as HTMLElement);
		if (e.key === 'Escape') {
			e.preventDefault();
			open = false;
			trigger.focus();
		} else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			const d = e.key === 'ArrowDown' ? 1 : -1;
			all[(i + d + all.length) % all.length]?.focus();
		} else if (e.key === 'Tab') {
			open = false;
		}
	}

	const item =
		'flex w-full cursor-pointer items-center gap-2 rounded-[5px] border-0 bg-transparent px-2 py-1.5 text-left text-[13px] text-ink hover:bg-sand-soft focus-visible:bg-sand-soft focus-visible:outline-none';
</script>

<div class="relative" bind:this={wrap}>
	<button
		bind:this={trigger}
		type="button"
		class={btn('default', 'sm')}
		aria-haspopup="menu"
		aria-expanded={open}
		aria-controls={id}
		aria-label="More for {friend.name}"
		onclick={toggle}
	>
		<Icon name="more" size={14} />
	</button>
	{#if open}
		<div
			bind:this={menu}
			{id}
			role="menu"
			tabindex="-1"
			aria-label="{friend.name}"
			{onkeydown}
			class={[
				'absolute right-0 z-20 flex w-56 flex-col rounded-[10px] border border-line bg-white p-1 shadow-lift',
				up ? 'bottom-[calc(100%+6px)]' : 'top-[calc(100%+6px)] animate-drop'
			]}
		>
			{#if groups.length > 0}
				<span class="px-2 pt-1 pb-0.5 text-[11px] font-bold tracking-widest text-muted uppercase"
					>Groups</span
				>
				{#each groups as g (g.id)}
					{@const member = g.memberIds.includes(friend.id)}
					<button
						type="button"
						role="menuitemcheckbox"
						aria-checked={member}
						class={item}
						onclick={() => ontoggle(g, member)}
					>
						<span class="size-2 flex-none rounded-full" style:background={g.colour}></span>
						<span class="min-w-0 flex-1 truncate">{g.name}</span>
						{#if member}<Icon name="check" size={13} class="text-blue" />{/if}
					</button>
				{/each}
				<span class="mx-1 my-1 border-t border-line-soft"></span>
			{/if}
			<button
				type="button"
				role="menuitem"
				class="{item} text-danger!"
				onclick={() => {
					open = false;
					onremove();
				}}>Remove friend</button
			>
		</div>
	{/if}
</div>

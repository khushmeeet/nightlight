<!-- A friend in the invite dialog's list, ticked to invite them. -->
<script lang="ts">
	import type { Friend } from '#lib/api.ts';
	import { friendStatus } from '#lib/format.ts';
	import Avatar from './Avatar.svelte';
	import Icon from './Icon.svelte';

	let {
		friend,
		checked,
		ontoggle
	}: { friend: Friend; checked: boolean; ontoggle: () => void } = $props();
</script>

<button
	type="button"
	role="checkbox"
	aria-checked={checked}
	onclick={ontoggle}
	class="group flex min-h-10 w-full cursor-pointer items-center gap-2.5 rounded-[7px] border-0 bg-transparent px-2 py-[5px] text-left transition-colors duration-100 hover:bg-sand focus-visible:-outline-offset-2"
>
	<Avatar
		name={friend.name}
		colour={friend.avatarColour}
		size={28}
		online={friend.online ? true : undefined}
	/>
	<span class="flex min-w-0 flex-1 flex-col">
		<span class="text-[13px] font-semibold">{friend.name}</span>
		<span class={['text-[11.5px]', friend.online ? 'text-green-dark' : 'text-muted']}
			>{friendStatus(friend)}</span
		>
	</span>
	<span
		aria-hidden="true"
		class={[
			'box-border inline-flex size-4 flex-none items-center justify-center rounded-[5px] border transition-colors duration-100',
			checked
				? 'border-blue-dark bg-blue shadow-[inset_0_1px_0_rgba(255,255,255,0.2)]'
				: 'border-line-deep bg-white shadow-[inset_0_1px_1px_rgba(97,45,0,0.12)]'
		]}
	>
		<Icon name="check" size={10} stroke={3.4} class={['text-white', !checked && 'opacity-0']} />
	</span>
</button>

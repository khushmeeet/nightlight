<!-- A group in the invite dialog: pressing it ticks every friend in it. -->
<script lang="ts">
	let {
		name,
		colour,
		pressed,
		onclick
	}: { name: string; colour: string; pressed: boolean; onclick: () => void } = $props();
</script>

<button
	type="button"
	aria-pressed={pressed}
	{onclick}
	class={[
		'inline-flex h-[26px] cursor-pointer items-center gap-1.5 rounded-full border px-2.5 text-xs font-semibold shadow-[0_1px_0_#f4ead8] transition-colors duration-100',
		pressed
			? 'border-blue-line bg-blue-wash text-blue-dark'
			: 'border-line bg-white text-ink-soft hover:border-line-mid hover:text-ink'
	]}
>
	<span aria-hidden="true" class="size-[7px] rounded-full" style:background={colour}></span>
	{name}
</button>

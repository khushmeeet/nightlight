<!-- A player's initials on a disc with a white rim, as players show at the table. -->
<script lang="ts">
	import { initials } from '../../format.ts';

	let { name, colour, size = 32 }: { name: string; colour: string; size?: 28 | 32 } = $props();
</script>

<span
	aria-hidden="true"
	class={[
		'box-border inline-flex flex-none items-center justify-center rounded-full border-2 border-white/92 font-bold text-white shadow-[0_1px_2px_rgba(0,0,0,0.3)]',
		size === 28 ? 'size-7 text-[10.5px]' : 'size-8 text-[11.5px]'
	]}
	style:background={colour}>{initials(name)}</span
>

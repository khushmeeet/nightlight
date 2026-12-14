<!-- A one-line message: an error in red, or a quiet note. -->
<script lang="ts">
	import type { Snippet } from 'svelte';
	let { tone = 'error', children }: { tone?: 'error' | 'warn' | 'note'; children: Snippet } =
		$props();
</script>

<p
	role={tone === 'error' ? 'alert' : 'status'}
	class={[
		'm-0 text-[12.5px]',
		tone === 'error' && 'text-danger',
		tone === 'warn' && 'text-amber',
		tone === 'note' && 'text-muted'
	]}
>
	{@render children()}
</p>

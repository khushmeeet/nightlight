<!-- Copies text to the clipboard and says so for a moment. -->
<script lang="ts">
	import type { BtnSize } from '#lib/ui.ts';
	import Button from './Button.svelte';

	let {
		text,
		label = 'Copy',
		size = 'sm',
		class: extra = ''
	}: { text: string; label?: string; size?: BtnSize; class?: string } = $props();
	let copied = $state(false);
	let timer: ReturnType<typeof setTimeout>;

	async function copy() {
		try {
			await navigator.clipboard.writeText(text);
		} catch {
			// No clipboard (an insecure page, say): select the text instead.
			const area = document.createElement('textarea');
			area.value = text;
			document.body.append(area);
			area.select();
			document.execCommand('copy');
			area.remove();
		}
		copied = true;
		clearTimeout(timer);
		timer = setTimeout(() => (copied = false), 1600);
	}
</script>

<Button {size} class={extra} onclick={copy} aria-live="polite">{copied ? 'Copied' : label}</Button>

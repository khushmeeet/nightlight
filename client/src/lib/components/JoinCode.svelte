<!--
	"Join with code" on the profile panel. It opens into a field for a table
	code such as amber-otter-42, or a whole table link, and goes there.
-->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { parseTableCode } from '#lib/format.ts';
	import { fieldSm } from '#lib/ui.ts';
	import Button from './Button.svelte';
	import Icon from './Icon.svelte';

	let open = $state(false);
	let code = $state('');
	let invalid = $state(false);

	function submit(e: SubmitEvent) {
		e.preventDefault();
		const slug = parseTableCode(code);
		if (!slug) {
			invalid = true;
			return;
		}
		void goto(resolve('/t/[slug]', { slug }));
	}

	function close() {
		open = false;
		code = '';
		invalid = false;
	}
</script>

<div class="flex items-center gap-1.5">
	{#if open}
		<form class="flex animate-drop items-center gap-1.5" onsubmit={submit}>
			<label for="join-code" class="sr-only">Table code or link</label>
			<!-- svelte-ignore a11y_autofocus -->
			<input
				id="join-code"
				class="{fieldSm} w-[180px] aria-invalid:border-danger"
				type="text"
				placeholder="amber-otter-42"
				autocomplete="off"
				autocapitalize="off"
				spellcheck="false"
				aria-invalid={invalid}
				title={invalid ? 'Enter a table code like amber-otter-42, or paste its link.' : undefined}
				bind:value={code}
				oninput={() => (invalid = false)}
				onkeydown={(e) => e.key === 'Escape' && close()}
				autofocus
			/>
			<Button type="submit">Join</Button>
			<Button size="icon" aria-label="Close" onclick={close}>
				<Icon name="close" size={12} />
			</Button>
		</form>
	{:else}
		<Button aria-expanded="false" onclick={() => (open = true)}>
			<Icon name="ticket" stroke={2} />Join with code
		</Button>
	{/if}
</div>

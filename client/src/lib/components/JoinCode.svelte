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

<div class="flex min-w-0 items-center gap-1.5">
	{#if open}
		<form class="flex min-w-0 animate-drop flex-col gap-1" onsubmit={submit}>
			<label for="join-code" class="text-xs font-semibold text-leather-text">Table code or link</label>
			<div class="flex flex-wrap items-center gap-1.5">
				<!-- svelte-ignore a11y_autofocus -->
				<input
					id="join-code"
					class="{fieldSm} w-[180px] max-w-full min-w-0 flex-[1_1_180px] aria-invalid:border-danger"
					type="text"
					placeholder="amber-otter-42"
					autocomplete="off"
					autocapitalize="off"
					spellcheck="false"
					aria-invalid={invalid}
					aria-describedby={invalid ? 'join-code-error' : undefined}
					bind:value={code}
					oninput={() => (invalid = false)}
					onkeydown={(e) => e.key === 'Escape' && close()}
					autofocus
				/>
				<span class="flex gap-1.5">
					<Button type="submit">Join</Button>
					<Button size="icon" aria-label="Close" onclick={close}>
						<Icon name="close" size={12} />
					</Button>
				</span>
			</div>
			{#if invalid}
				<span id="join-code-error" role="alert" class="text-xs font-semibold text-leather-text-hi">
					Enter a table code like amber-otter-42, or paste its link.
				</span>
			{/if}
		</form>
	{:else}
		<Button aria-expanded="false" onclick={() => (open = true)}>
			<Icon name="ticket" stroke={2} />Join with code
		</Button>
	{/if}
</div>

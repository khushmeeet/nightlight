<!-- Set a new password from the link in a reset email (?code=…). -->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api } from '#lib/api.ts';
	import { formErrors, type FormErrors } from '#lib/forms.ts';
	import { session } from '#lib/state.svelte.ts';
	import { field } from '#lib/ui.ts';
	import Button from '#lib/components/Button.svelte';
	import Card from '#lib/components/Card.svelte';
	import FormField from '#lib/components/FormField.svelte';
	import Notice from '#lib/components/Notice.svelte';

	const code = $derived(page.url.searchParams.get('code') ?? '');
	let password = $state('');
	let errors = $state<FormErrors>({});
	let busy = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		errors = {};
		try {
			await api.resetPassword(code, password);
			session.markWelcomed();
			await session.refreshMe();
			await goto(resolve('/'), { replace: true });
		} catch (err) {
			errors = formErrors(err);
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Choose a new password · Nightlight</title></svelte:head>

<main class="flex flex-1 items-start justify-center px-4 pt-10 pb-12">
	<form class="contents" onsubmit={submit}>
		<Card
			title="Choose a new password"
			subtitle="This signs you out everywhere else."
		>
			{#if !code}
				<Notice>This link is missing its code. Open the link from the email again.</Notice>
			{:else}
				<FormField id="password" label="New password" error={errors.password} hint="At least 8 characters.">
					<!-- svelte-ignore a11y_autofocus -->
					<input
						id="password"
						class={field}
						type="password"
						autocomplete="new-password"
						minlength="8"
						required
						autofocus
						bind:value={password}
					/>
				</FormField>
			{/if}
			{#if errors.form}
				<Notice>{errors.form} <a href={resolve('/forgot-password')}>Ask for a new link</a></Notice>
			{/if}
			{#snippet footer()}
				<Button type="submit" variant="primary" disabled={busy || !code}
					>{busy ? 'Saving…' : 'Save and sign in'}</Button
				>
			{/snippet}
		</Card>
	</form>
</main>

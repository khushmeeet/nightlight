<!-- Ask for a link to reset a forgotten password. -->
<script lang="ts">
	import { resolve } from '$app/paths';
	import { api } from '#lib/api.ts';
	import { formErrors, type FormErrors } from '#lib/forms.ts';
	import { field } from '#lib/ui.ts';
	import Button from '#lib/components/Button.svelte';
	import Card from '#lib/components/Card.svelte';
	import FormField from '#lib/components/FormField.svelte';
	import Notice from '#lib/components/Notice.svelte';

	let email = $state('');
	let errors = $state<FormErrors>({});
	let busy = $state(false);
	let sent = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		errors = {};
		try {
			await api.forgotPassword(email);
			sent = true;
		} catch (err) {
			errors = formErrors(err);
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Reset your password · Nightlight</title></svelte:head>

<main class="flex flex-1 items-start justify-center px-4 pt-10 pb-12">
	<form class="contents" onsubmit={submit}>
		<Card
			title="Reset your password"
			subtitle={sent ? undefined : "We'll email a link to set a new one."}
		>
			{#if sent}
				<p class="m-0 text-sm leading-normal text-ink-soft">
					If an account uses <strong class="text-ink">{email}</strong>, a link to reset its password
					is on its way. It works for an hour. If it doesn't arrive, check your spam folder.
				</p>
			{:else}
				<FormField id="email" label="Email" error={errors.email}>
					<!-- svelte-ignore a11y_autofocus -->
					<input id="email" class={field} type="email" autocomplete="email" required autofocus bind:value={email} />
				</FormField>
				{#if errors.form}<Notice>{errors.form}</Notice>{/if}
			{/if}
			{#snippet footer()}
				<a href={resolve('/signin')} class="mr-auto text-[12.5px]">Back to sign in</a>
				{#if !sent}
					<Button type="submit" variant="primary" disabled={busy}>{busy ? 'Sending…' : 'Send link'}</Button>
				{/if}
			{/snippet}
		</Card>
	</form>
</main>

<!-- Sign in with a handle or an email, and a password. -->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api } from '#lib/api.ts';
	import { formErrors, type FormErrors } from '#lib/forms.ts';
	import { session } from '#lib/state.svelte.ts';
	import { field } from '#lib/ui.ts';
	import Button from '#lib/components/Button.svelte';
	import Card from '#lib/components/Card.svelte';
	import FormField from '#lib/components/FormField.svelte';
	import Notice from '#lib/components/Notice.svelte';

	let login = $state('');
	let password = $state('');
	let errors = $state<FormErrors>({});
	let busy = $state(false);

	const next = $derived(safeNext(page.url.searchParams.get('next')));

	/** Only paths on this site, so a link can't send people elsewhere. */
	function safeNext(n: string | null): string {
		return n && n.startsWith('/') && !n.startsWith('//') ? n : '/';
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		errors = {};
		try {
			await api.login({ login, password });
			session.markWelcomed();
			await session.refreshMe();
			await goto(next, { replace: true });
		} catch (err) {
			errors = formErrors(err);
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Sign in · Nightlight</title></svelte:head>

<main class="flex flex-1 items-start justify-center px-4 pt-10 pb-12">
	<form class="contents" onsubmit={submit}>
		<Card title="Sign in" subtitle="Welcome back. Use your handle or your email.">
			<FormField id="login" label="Handle or email" error={errors.login}>
				<!-- svelte-ignore a11y_autofocus -->
				<input
					id="login"
					class={field}
					type="text"
					autocomplete="username"
					autocapitalize="off"
					spellcheck="false"
					required
					autofocus
					bind:value={login}
				/>
			</FormField>
			<FormField id="password" label="Password" error={errors.password}>
				<input
					id="password"
					class={field}
					type="password"
					autocomplete="current-password"
					required
					bind:value={password}
				/>
			</FormField>
			{#if errors.form}<Notice>{errors.form}</Notice>{/if}
			<a href="/forgot-password" class="self-start text-xs font-semibold no-underline hover:underline"
				>Forgot your password?</a
			>
			{#snippet footer()}
				<span class="mr-auto text-[12.5px] text-muted"
					>New here? <a href="/signup{next === '/' ? '' : `?next=${encodeURIComponent(next)}`}"
						>Create an account</a
					></span
				>
				<Button type="submit" variant="primary" disabled={busy}>{busy ? 'Signing in…' : 'Sign in'}</Button>
			{/snippet}
		</Card>
	</form>
</main>

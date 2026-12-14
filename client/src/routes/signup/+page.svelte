<!-- Create an account: a name, a handle, an email and a password. -->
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

	// A guest who chose a name of their own likely wants to keep it.
	let name = $state(session.guestName.startsWith('Guest ') ? '' : session.guestName);
	let handle = $state('');
	let email = $state('');
	let password = $state('');
	let errors = $state<FormErrors>({});
	let busy = $state(false);

	const next = $derived.by(() => {
		const n = page.url.searchParams.get('next');
		return n && n.startsWith('/') && !n.startsWith('//') ? n : '/';
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		errors = {};
		try {
			await api.signup({ name, handle, email, password });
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

<svelte:head><title>Create an account · Nightlight</title></svelte:head>

<main class="flex flex-1 items-start justify-center px-4 pt-10 pb-12">
	<form class="contents" onsubmit={submit}>
		<Card
			title="Create an account"
			subtitle="Keep friends and groups, invite people directly and play slow games."
		>
			<FormField id="name" label="Your name" error={errors.name} hint="Shown to the people you play with.">
				<!-- svelte-ignore a11y_autofocus -->
				<input id="name" class={field} type="text" autocomplete="name" maxlength="40" required autofocus bind:value={name} />
			</FormField>
			<FormField
				id="handle"
				label="Handle"
				error={errors.handle}
				hint="How friends find you: 3 to 20 letters, digits or underscores."
			>
				<div class="relative flex">
					<span aria-hidden="true" class="pointer-events-none absolute top-1/2 left-[9px] -translate-y-1/2 text-sm text-faint">@</span>
					<input
						id="handle"
						class="{field} w-full pl-[22px]"
						type="text"
						autocomplete="username"
						autocapitalize="off"
						spellcheck="false"
						maxlength="20"
						required
						bind:value={handle}
					/>
				</div>
			</FormField>
			<FormField
				id="email"
				label="Email"
				error={errors.email}
				hint="Only for resetting your password. Nobody can find you by it."
			>
				<input id="email" class={field} type="email" autocomplete="email" required bind:value={email} />
			</FormField>
			<FormField id="password" label="Password" error={errors.password} hint="At least 8 characters.">
				<input
					id="password"
					class={field}
					type="password"
					autocomplete="new-password"
					minlength="8"
					required
					bind:value={password}
				/>
			</FormField>
			{#if errors.form}<Notice>{errors.form}</Notice>{/if}
			{#snippet footer()}
				<span class="mr-auto text-[12.5px] text-muted"
					>Have an account? <a href="/signin{next === '/' ? '' : `?next=${encodeURIComponent(next)}`}">Sign in</a></span
				>
				<Button type="submit" variant="primary" disabled={busy}
					>{busy ? 'Creating…' : 'Create account'}</Button
				>
			{/snippet}
		</Card>
	</form>
</main>

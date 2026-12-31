<!--
	Account settings. Members change their name, handle and colour, their
	password, see the devices they're signed in on, and can delete the
	account. Guests can change the name they play under.
-->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { untrack } from 'svelte';
	import { api, ApiError, type SessionInfo } from '#lib/api.ts';
	import { ago } from '#lib/format.ts';
	import { formErrors, type FormErrors } from '#lib/forms.ts';
	import { withNext } from '#lib/paths.ts';
	import { session } from '#lib/state.svelte.ts';
	import { avatarColours, field, panel, panelHead, row } from '#lib/ui.ts';
	import Avatar from '#lib/components/Avatar.svelte';
	import Button from '#lib/components/Button.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import FormField from '#lib/components/FormField.svelte';
	import Notice from '#lib/components/Notice.svelte';

	// Profile
	let name = $state('');
	let handle = $state('');
	let colour = $state('');
	let profileErrors = $state<FormErrors>({});
	let profileSaved = $state(false);
	let savingProfile = $state(false);

	// Password
	let current = $state('');
	let next = $state('');
	let passwordErrors = $state<FormErrors>({});
	let passwordSaved = $state(false);
	let savingPassword = $state(false);

	// Devices
	let devices = $state<SessionInfo[] | null>(null);
	let devicesError = $state('');

	// Delete
	let deleting = $state(false);
	let deletePassword = $state('');
	let deleteErrors = $state<FormErrors>({});

	// Guest name
	let guestName = $state('');
	let guestSaved = $state(false);

	$effect(() => {
		if (!session.ready) return;
		const me = session.me;
		untrack(() => {
			if (me) {
				name = me.name;
				handle = me.handle;
				colour = me.avatarColour;
				void loadDevices();
			} else {
				guestName = session.guestName;
			}
		});
	});

	const changed = $derived(
		!!session.me &&
			(name.trim() !== session.me.name ||
				handle.trim().toLowerCase() !== session.me.handle ||
				colour !== session.me.avatarColour)
	);
	const colours = $derived(
		session.me && !avatarColours.includes(session.me.avatarColour)
			? [session.me.avatarColour, ...avatarColours]
			: avatarColours
	);

	async function saveProfile(e: SubmitEvent) {
		e.preventDefault();
		if (!session.me) return;
		profileErrors = {};
		profileSaved = false;
		savingProfile = true;
		const body: { name?: string; handle?: string; avatarColour?: string } = {};
		if (name.trim() !== session.me.name) body.name = name.trim();
		if (handle.trim().toLowerCase() !== session.me.handle) body.handle = handle.trim().toLowerCase();
		if (colour !== session.me.avatarColour) body.avatarColour = colour;
		try {
			await api.updateMe(body);
			await session.refreshMe();
			profileSaved = true;
		} catch (err) {
			profileErrors = formErrors(err);
		} finally {
			savingProfile = false;
		}
	}

	async function changePassword(e: SubmitEvent) {
		e.preventDefault();
		passwordErrors = {};
		passwordSaved = false;
		savingPassword = true;
		try {
			await api.changePassword(current, next);
			current = next = '';
			passwordSaved = true;
			void loadDevices();
		} catch (err) {
			// The server names its fields currentPassword and newPassword.
			const { currentPassword, newPassword, password, ...rest } = formErrors(err);
			passwordErrors = { ...rest };
			if (currentPassword) passwordErrors.current = currentPassword;
			if (newPassword ?? password) passwordErrors.next = newPassword ?? password;
		} finally {
			savingPassword = false;
		}
	}

	async function loadDevices() {
		devicesError = '';
		try {
			devices = await api.sessions();
		} catch (err) {
			devicesError = err instanceof ApiError ? err.message : 'Could not load your devices.';
		}
	}

	async function endSession(d: SessionInfo) {
		try {
			await api.endSession(d.id);
			devices = devices?.filter((x) => x.id !== d.id) ?? null;
		} catch (err) {
			devicesError = err instanceof ApiError ? err.message : 'Could not sign that device out.';
		}
	}

	async function signOutHere() {
		await session.signOut();
		await goto(resolve('/'));
	}

	async function deleteAccount(e: SubmitEvent) {
		e.preventDefault();
		deleteErrors = {};
		try {
			await api.deleteMe(deletePassword);
			deleting = false;
			session.signedOut();
			await goto(resolve('/'));
		} catch (err) {
			deleteErrors = formErrors(err);
		}
	}

	function saveGuestName(e: SubmitEvent) {
		e.preventDefault();
		session.setGuestName(guestName);
		guestName = session.guestName;
		guestSaved = true;
	}

	const section = `${panel} flex flex-col`;
	const head = `${panelHead} flex flex-col gap-px rounded-t-[11px] px-[18px] py-3`;
	const body = 'flex flex-col gap-3.5 px-[18px] pt-4 pb-[18px]';
	const foot =
		'flex flex-wrap items-center justify-end gap-2 rounded-b-[11px] border-t border-line-soft bg-cream px-[18px] py-3';
</script>

<svelte:head><title>Settings · Nightlight</title></svelte:head>

<main class="mx-auto flex w-full max-w-[752px] flex-col gap-4 px-4 pt-[18px] pb-9">
	<h1 class="m-0 text-xl font-bold tracking-[-0.015em]">Settings</h1>

	{#if !session.ready}
		<p class="m-0 text-[13px] text-muted">Loading…</p>
	{:else if session.me}
		<form class={section} aria-labelledby="st-profile" onsubmit={saveProfile}>
			<div class={head}>
				<h2 id="st-profile" class="m-0 text-base font-bold">Profile</h2>
				<span class="text-[12.5px] text-muted">How friends see you at tables and in their lists.</span>
			</div>
			<div class={body}>
				<div class="flex items-center gap-3">
					<Avatar name={name || session.me.name} {colour} size={44} />
					<span class="flex flex-col gap-px">
						<span class="font-bold">{name || session.me.name}</span>
						<span class="text-[13px] text-muted">@{handle || session.me.handle}</span>
					</span>
				</div>
				<FormField id="st-name" label="Name" error={profileErrors.name}>
					<input id="st-name" class={field} type="text" maxlength="40" required bind:value={name} />
				</FormField>
				<FormField
					id="st-handle"
					label="Handle"
					error={profileErrors.handle}
					hint="How friends find you: 3 to 20 letters, digits or underscores. Your friend link changes with it."
				>
					<div class="relative flex">
						<span
							aria-hidden="true"
							class="pointer-events-none absolute top-1/2 left-[9px] -translate-y-1/2 text-base text-muted sm:text-sm"
							>@</span
						>
						<input
							id="st-handle"
							class="{field} w-full pl-[25px] sm:pl-[22px]"
							type="text"
							autocapitalize="off"
							spellcheck="false"
							maxlength="20"
							required
							bind:value={handle}
						/>
					</div>
				</FormField>
				<fieldset class="m-0 flex flex-col gap-1.5 border-0 p-0">
					<legend class="mb-1.5 p-0 text-[12.5px] font-semibold text-ink-soft">Colour</legend>
					<div class="flex flex-wrap gap-1.5">
						{#each colours as c (c)}
							<label
								class={[
									'inline-flex size-[30px] cursor-pointer items-center justify-center rounded-full border-2 has-focus-visible:outline-2 has-focus-visible:outline-offset-1 has-focus-visible:outline-blue',
									colour === c ? 'border-ink' : 'border-transparent'
								]}
							>
								<input type="radio" name="st-colour" value={c} class="sr-only" bind:group={colour} />
								<span class="size-[22px] rounded-full" style:background={c}></span>
								<span class="sr-only">{c}</span>
							</label>
						{/each}
					</div>
					{#if profileErrors.avatarColour}<Notice>{profileErrors.avatarColour}</Notice>{/if}
				</fieldset>
				{#if profileErrors.form}<Notice>{profileErrors.form}</Notice>{/if}
			</div>
			<div class={foot}>
				{#if profileSaved && !changed}<span class="mr-auto text-[13px] text-green-dark" role="status"
						>Saved.</span
					>{/if}
				<Button type="submit" variant="primary" disabled={!changed || savingProfile}>Save profile</Button>
			</div>
		</form>

		<section class={section} aria-labelledby="st-email">
			<div class={head}>
				<h2 id="st-email" class="m-0 text-base font-bold">Email</h2>
				<span class="text-[12.5px] text-muted">For signing in and resetting your password. Nobody can find you by it.</span>
			</div>
			<div class={body}>
				<span class="font-mono text-[13px]">{session.me.email}</span>
			</div>
		</section>

		<form class={section} aria-labelledby="st-password" onsubmit={changePassword}>
			<div class={head}>
				<h2 id="st-password" class="m-0 text-base font-bold">Password</h2>
				<span class="text-[12.5px] text-muted">Changing it signs you out everywhere else.</span>
			</div>
			<div class={body}>
				<FormField id="st-current" label="Current password" error={passwordErrors.current}>
					<input
						id="st-current"
						class={field}
						type="password"
						autocomplete="current-password"
						required
						bind:value={current}
					/>
				</FormField>
				<FormField id="st-new" label="New password" error={passwordErrors.next} hint="At least 8 characters.">
					<input
						id="st-new"
						class={field}
						type="password"
						autocomplete="new-password"
						minlength="8"
						required
						bind:value={next}
					/>
				</FormField>
				{#if passwordErrors.form}<Notice>{passwordErrors.form}</Notice>{/if}
			</div>
			<div class={foot}>
				{#if passwordSaved}<span class="mr-auto text-[13px] text-green-dark" role="status"
						>Password changed.</span
					>{/if}
				<Button type="submit" variant="primary" disabled={!current || !next || savingPassword}>Change password</Button>
			</div>
		</form>

		<section class={section} aria-labelledby="st-devices">
			<div class={head}>
				<h2 id="st-devices" class="m-0 text-base font-bold">Devices</h2>
				<span class="text-[12.5px] text-muted">Where you’re signed in.</span>
			</div>
			{#if devicesError}
				<div class="px-[18px] py-3"><Notice>{devicesError}</Notice></div>
			{/if}
			{#if devices}
				<ul class="m-0 list-none p-0">
					{#each devices as d (d.id)}
						<li class="{row} px-[18px] last:rounded-b-[11px]">
							<span class="flex min-w-0 flex-1 flex-col gap-px">
								<span class="flex items-center gap-1.5">
									<span class="font-semibold">{d.device}</span>
									{#if d.current}
										<span
											class="rounded-full border border-blue-line bg-blue-wash px-1.5 py-px text-[11px] font-semibold text-blue-dark"
											>This device</span
										>
									{/if}
								</span>
								<span class="text-[12.5px] text-muted">
									Signed in {ago(d.createdAt)} · last used {ago(d.lastUsedAt)}
								</span>
							</span>
							{#if d.current}
								<Button size="sm" onclick={signOutHere}>Sign out</Button>
							{:else}
								<Button size="sm" onclick={() => endSession(d)}>Sign out</Button>
							{/if}
						</li>
					{/each}
				</ul>
			{/if}
		</section>

		<section class="{section} border-[#efc9c1]" aria-labelledby="st-delete">
			<div class="flex flex-wrap items-center gap-3 px-[18px] py-3.5">
				<span class="mr-auto flex flex-col gap-px">
					<h2 id="st-delete" class="m-0 text-base font-bold">Delete account</h2>
					<span class="text-[12.5px] text-muted"
						>Removes your account, friends, groups and play counts for good.</span
					>
				</span>
				<Button variant="danger" onclick={() => (deleting = true)}>Delete account</Button>
			</div>
		</section>
	{:else}
		<form class={section} aria-labelledby="st-guest" onsubmit={saveGuestName}>
			<div class={head}>
				<h2 id="st-guest" class="m-0 text-base font-bold">Your name</h2>
				<span class="text-[12.5px] text-muted">Shown to the others at tables you join from this device.</span>
			</div>
			<div class={body}>
				<FormField id="st-guestname" label="Name">
					<input
						id="st-guestname"
						class={field}
						type="text"
						maxlength="40"
						required
						bind:value={guestName}
						oninput={() => (guestSaved = false)}
					/>
				</FormField>
			</div>
			<div class={foot}>
				{#if guestSaved}<span class="mr-auto text-[13px] text-green-dark" role="status">Saved.</span>{/if}
				<Button type="submit" variant="primary" disabled={!guestName.trim()}>Save name</Button>
			</div>
		</form>
		<section class={section} aria-labelledby="st-join">
			<div class="flex flex-wrap items-center gap-3 px-[18px] py-3.5">
				<span class="mr-auto flex flex-col gap-px">
					<h2 id="st-join" class="m-0 text-base font-bold">Keep friends and games</h2>
					<span class="text-[12.5px] text-muted"
						>With an account you can add friends, play slow games and pick up on any device.</span
					>
				</span>
				<Button href={withNext('/signin', resolve('/settings'))}>Sign in</Button>
				<Button href={withNext('/signup', resolve('/settings'))} variant="primary">Create an account</Button>
			</div>
		</section>
	{/if}
</main>

{#if deleting}
	<Dialog title="Delete your account?" width={420} onclose={() => (deleting = false)}>
		<form class="contents" onsubmit={deleteAccount}>
			<div class="flex flex-col gap-3 px-[18px] py-3.5">
				<p class="m-0 text-[13px] text-ink-soft">
					Your friends, groups and play counts go with it, and you leave any tables you’re at. This
					can’t be undone.
				</p>
				<FormField id="st-delpw" label="Your password" error={deleteErrors.password ?? deleteErrors.form}>
					<input
						id="st-delpw"
						class={field}
						type="password"
						autocomplete="current-password"
						required
						data-autofocus
						bind:value={deletePassword}
					/>
				</FormField>
			</div>
			<div
				class="flex justify-end gap-2 rounded-b-[14px] border-t border-line-soft bg-cream px-[18px] pt-3 pb-3.5"
			>
				<Button onclick={() => (deleting = false)}>Keep my account</Button>
				<Button type="submit" variant="danger" disabled={!deletePassword}>Delete account</Button>
			</div>
		</form>
	</Dialog>
{/if}

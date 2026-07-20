<script lang="ts">
	import { api } from '$lib/api';
	import { authState } from '$lib/api/auth.svelte';
	import Heading from '$lib/components/UI/Heading/Heading.svelte';
	import { Button, ButtonKind } from '$lib/components';
	import { goto } from '$app/navigation';

	// ---------------------
	// State
	// ---------------------
	type Tab = 'overview' | 'edit-name' | 'edit-email';
	let active_tab = $state<Tab>('overview');

	let profile = $state<any>(null);
	let loading = $state(true);
	let error_message = $state('');

	// Edit name form
	let full_name = $state('');
	let name_loading = $state(false);
	let name_success = $state('');
	let name_error = $state('');

	// Change email - step 1
	let new_email = $state('');
	let email_password = $state('');
	let otp_sent = $state(false);
	let otp_step_loading = $state(false);
	let otp_step_error = $state('');

	// Change email - step 2
	let otp_code = $state('');
	let revoke_sessions = $state(false);
	let otp_confirm_loading = $state(false);
	let otp_confirm_error = $state('');
	let email_success = $state('');

	// ---------------------
	// Load profile
	// ---------------------
	async function loadProfile() {
		loading = true;
		error_message = '';
		try {
			const { data, error } = await api.GET('/v1/users/me');
			if (error || !data?.success || !data.data) {
				error_message = error?.error?.message || 'Failed to load profile.';
			} else {
				profile = data.data;
				full_name = profile.full_name || '';
			}
		} catch (e: any) {
			error_message = e.message || 'An unexpected error occurred.';
		} finally {
			loading = false;
		}
	}

	$effect(() => {
		if (authState.initialized) {
			if (!authState.user) {
				goto('/login');
			} else {
				loadProfile();
			}
		}
	});

	// ---------------------
	// Edit name handler
	// ---------------------
	async function handleUpdateName() {
		name_loading = true;
		name_success = '';
		name_error = '';
		try {
			const { data, error } = await api.PUT('/v1/users/me', {
				body: { full_name }
			});
			if (error || !data?.success) {
				name_error = error?.error?.message || 'Failed to update name.';
			} else {
				name_success = 'Display name updated successfully!';
				profile = data.data;
				if (authState.user) {
					authState.user = { ...authState.user, full_name: data.data?.full_name };
				}
			}
		} catch (e: any) {
			name_error = e.message || 'An unexpected error occurred.';
		} finally {
			name_loading = false;
		}
	}

	// ---------------------
	// Email change – step 1: request OTP
	// ---------------------
	async function handleRequestOTP() {
		otp_step_loading = true;
		otp_step_error = '';
		try {
			const { data, error } = await api.POST('/v1/users/me/email/otp', {
				body: { email: new_email, password: email_password }
			});
			if (error || !data?.success) {
				otp_step_error = error?.error?.message || 'Failed to send OTP.';
			} else {
				otp_sent = true;
			}
		} catch (e: any) {
			otp_step_error = e.message || 'An unexpected error occurred.';
		} finally {
			otp_step_loading = false;
		}
	}

	// ---------------------
	// Email change – step 2: confirm OTP
	// ---------------------
	async function handleConfirmEmail() {
		otp_confirm_loading = true;
		otp_confirm_error = '';
		email_success = '';
		try {
			const { data, error } = await api.PUT('/v1/users/me/email', {
				body: {
					email: new_email,
					password: email_password,
					otp: otp_code,
					revoke_other_sessions: revoke_sessions
				}
			});
			if (error || !data?.success) {
				otp_confirm_error = error?.error?.message || 'Failed to change email.';
			} else {
				email_success = 'Email changed successfully!';
				profile = data.data;
				if (authState.user) {
					authState.user = { ...authState.user, email: data.data?.email };
				}
				// Reset state
				new_email = '';
				email_password = '';
				otp_code = '';
				otp_sent = false;
				revoke_sessions = false;
			}
		} catch (e: any) {
			otp_confirm_error = e.message || 'An unexpected error occurred.';
		} finally {
			otp_confirm_loading = false;
		}
	}

	// ---------------------
	// Helpers
	// ---------------------
	function formatDate(isoStr?: string) {
		if (!isoStr) return '—';
		return new Date(isoStr).toLocaleDateString(undefined, {
			year: 'numeric',
			month: 'long',
			day: 'numeric'
		});
	}

	function resetEmailForm() {
		new_email = '';
		email_password = '';
		otp_code = '';
		otp_sent = false;
		otp_step_error = '';
		otp_confirm_error = '';
		email_success = '';
		revoke_sessions = false;
	}

	function getInitials(name?: string, username?: string) {
		if (name && name.trim()) {
			return name
				.trim()
				.split(' ')
				.map((w) => w[0])
				.join('')
				.toUpperCase()
				.slice(0, 2);
		}
		if (username) return username.slice(0, 2).toUpperCase();
		return '??';
	}

	const USER_TYPE_LABELS: Record<string, string> = {
		student: 'Student',
		admin: 'Admin',
		problem_setter: 'Problem Setter'
	};
</script>

<svelte:head>
	<title>Profile | SUST Online Judge</title>
	<meta name="description" content="View and edit your SUST Online Judge profile." />
</svelte:head>

{#if loading}
	<div class="flex min-h-64 items-center justify-center py-20">
		<svg
			class="text-primary h-10 w-10 animate-spin"
			xmlns="http://www.w3.org/2000/svg"
			fill="none"
			viewBox="0 0 24 24"
		>
			<circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"
			></circle>
			<path
				class="opacity-75"
				fill="currentColor"
				d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
			></path>
		</svg>
	</div>
{:else if error_message}
	<div class="my-16 flex flex-col items-center gap-4 text-center">
		<p class="text-red-400">{error_message}</p>
		<Button kind={ButtonKind.SECONDARY} onclick={() => goto('/')}>Back to Home</Button>
	</div>
{:else if profile}
	<div class="my-8 flex flex-col gap-8">
		<!-- Profile Header Banner -->
		<div
			class="relative overflow-hidden rounded-2xl border border-[#333334] bg-[#1b1b1c] px-6 py-8 md:px-10"
		>
			<!-- Decorative background glow -->
			<div class="bg-primary/8 absolute -top-20 -right-20 h-72 w-72 rounded-full blur-3xl"></div>
			<div
				class="absolute -bottom-16 -left-16 h-56 w-56 rounded-full bg-orange-600/5 blur-3xl"
			></div>

			<div class="relative flex flex-col gap-6 md:flex-row md:items-center md:gap-8">
				<!-- Avatar -->
				<div
					class="from-primary to-secondary flex h-20 w-20 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br text-2xl font-bold text-black shadow-lg"
				>
					{getInitials(profile.full_name, profile.username)}
				</div>

				<!-- User info -->
				<div class="flex flex-1 flex-col gap-2">
					<div class="flex flex-wrap items-center gap-3">
						<Heading level="1" class="text-2xl font-bold text-white">
							{profile.full_name || profile.username}
						</Heading>
						<!-- Role badge -->
						<span
							class="text-primary border-primary/40 bg-primary/10 rounded-full border px-2.5 py-0.5 text-[11px] font-semibold"
						>
							{USER_TYPE_LABELS[profile.type] ?? profile.type}
						</span>
						<!-- Verification badge -->
						{#if profile.verified}
							<span
								class="rounded-full border border-emerald-500/30 bg-emerald-950/30 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-400"
							>
								✓ Verified
							</span>
						{:else}
							<span
								class="rounded-full border border-yellow-500/30 bg-yellow-950/30 px-2.5 py-0.5 text-[11px] font-semibold text-yellow-400"
							>
								Unverified
							</span>
						{/if}
					</div>

					<p class="text-sm font-medium text-[#89898b]">@{profile.username}</p>

					<div class="mt-1 flex flex-wrap gap-4 text-xs text-[#89898b]">
						<span class="flex items-center gap-1.5">
							<svg class="h-3.5 w-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
								<path
									stroke-linecap="round"
									stroke-linejoin="round"
									stroke-width="2"
									d="M3 8l7.89 5.26a2 2 0 002.22 0L21 8M5 19h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z"
								></path>
							</svg>
							{profile.email}
						</span>
						{#if profile.student_email}
							<span class="flex items-center gap-1.5">
								<svg class="h-3.5 w-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
									<path
										stroke-linecap="round"
										stroke-linejoin="round"
										stroke-width="2"
										d="M12 14l9-5-9-5-9 5 9 5zm0 0l6.16-3.422a12.083 12.083 0 01.665 6.479A11.952 11.952 0 0012 20.055a11.952 11.952 0 00-6.824-2.998 12.078 12.078 0 01.665-6.479L12 14z"
									></path>
								</svg>
								{profile.student_email}
							</span>
						{/if}
						<span class="flex items-center gap-1.5">
							<svg class="h-3.5 w-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
								<path
									stroke-linecap="round"
									stroke-linejoin="round"
									stroke-width="2"
									d="M8 7V3m8 4V3m-9 8h10M5 21h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v12a2 2 0 002 2z"
								></path>
							</svg>
							Joined {formatDate(profile.created_at)}
						</span>
					</div>
				</div>

				<!-- Edit button -->
				<Button
					kind={ButtonKind.SECONDARY}
					class="shrink-0 px-4 py-2 text-sm font-semibold"
					onclick={() => (active_tab = 'edit-name')}
				>
					Edit Profile
				</Button>
			</div>
		</div>

		<!-- Tabs + Content -->
		<div class="grid grid-cols-1 gap-6 lg:grid-cols-12">
			<!-- Sidebar nav -->
			<nav class="flex flex-row gap-2 lg:col-span-3 lg:flex-col">
				{#each [{ id: 'overview', label: 'Overview', icon: 'M16 7a4 4 0 11-8 0 4 4 0 018 0zM12 14a7 7 0 00-7 7h14a7 7 0 00-7-7z' }, { id: 'edit-name', label: 'Edit Display Name', icon: 'M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z' }, { id: 'edit-email', label: 'Change Email', icon: 'M3 8l7.89 5.26a2 2 0 002.22 0L21 8M5 19h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z' }] as tab}
					<button
						type="button"
						onclick={() => {
							active_tab = tab.id as Tab;
							if (tab.id !== 'edit-email') resetEmailForm();
							if (tab.id === 'edit-name') {
								name_success = '';
								name_error = '';
							}
						}}
						class="flex items-center gap-2.5 rounded-xl px-4 py-3 text-sm font-semibold transition-all duration-200
							{active_tab === tab.id
							? 'text-primary bg-primary/10 border-primary/20 border'
							: 'border border-transparent text-[#89898b] hover:bg-[#1b1b1c] hover:text-white'}"
					>
						<svg class="h-4 w-4 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d={tab.icon}
							></path>
						</svg>
						{tab.label}
					</button>
				{/each}
			</nav>

			<!-- Main content -->
			<div class="lg:col-span-9">
				<!-- ─── OVERVIEW TAB ─── -->
				{#if active_tab === 'overview'}
					<div class="flex flex-col gap-5 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6">
						<Heading level="2" class="text-lg font-bold text-white">Account Details</Heading>

						<div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
							{#each [{ label: 'Full Name', value: profile.full_name || '—' }, { label: 'Username', value: '@' + profile.username }, { label: 'Personal Email', value: profile.email }, { label: 'Student Email', value: profile.student_email || 'Not linked' }, { label: 'Account Type', value: USER_TYPE_LABELS[profile.type] ?? profile.type }, { label: 'Verified', value: profile.verified ? 'Yes' : 'No' }, { label: 'Member Since', value: formatDate(profile.created_at) }, { label: 'Last Updated', value: formatDate(profile.updated_at) }] as item}
								<div
									class="flex flex-col gap-1.5 rounded-xl border border-[#232324] bg-[#101010] px-4 py-3"
								>
									<span class="text-[10px] font-bold tracking-wider text-[#89898b] uppercase"
										>{item.label}</span
									>
									<span class="text-sm font-semibold break-all text-white">{item.value}</span>
								</div>
							{/each}
						</div>

						<div class="flex flex-col gap-3 border-t border-[#232324] pt-4">
							<p class="text-xs text-[#89898b]">
								Use the tabs on the left to update your display name or change your email address.
							</p>
							<div class="flex flex-wrap gap-3">
								<Button
									kind={ButtonKind.PRIMARY}
									class="px-4 py-2 text-sm font-semibold"
									onclick={() => (active_tab = 'edit-name')}
								>
									Edit Display Name
								</Button>
								<Button
									kind={ButtonKind.SECONDARY}
									class="px-4 py-2 text-sm font-semibold"
									onclick={() => (active_tab = 'edit-email')}
								>
									Change Email
								</Button>
							</div>
						</div>
					</div>

					<!-- ─── EDIT NAME TAB ─── -->
				{:else if active_tab === 'edit-name'}
					<div class="flex flex-col gap-6 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6">
						<div class="flex flex-col gap-1">
							<Heading level="2" class="text-lg font-bold text-white">Edit Display Name</Heading>
							<p class="text-xs text-[#89898b]">
								Your display name (full name) is shown alongside your username across the platform.
							</p>
						</div>

						{#if name_success}
							<div
								class="rounded-lg border border-emerald-500/30 bg-emerald-950/40 px-4 py-3 text-sm text-emerald-300"
							>
								{name_success}
							</div>
						{/if}
						{#if name_error}
							<div
								class="rounded-lg border border-red-500/30 bg-red-950/40 px-4 py-3 text-sm text-red-300"
							>
								{name_error}
							</div>
						{/if}

						<form
							class="flex flex-col gap-5"
							onsubmit={(e) => {
								e.preventDefault();
								handleUpdateName();
							}}
						>
							<div class="flex flex-col gap-2">
								<label for="full_name_input" class="text-sm font-semibold text-[#aaaaad]">
									Full Name <span class="text-red-400">*</span>
								</label>
								<input
									id="full_name_input"
									type="text"
									bind:value={full_name}
									placeholder="Your display name"
									minlength={2}
									maxlength={100}
									required
									class="focus:border-primary rounded-lg border border-[#333334] bg-[#232324] px-4 py-2.5 text-sm text-white placeholder-[#89898b] transition-colors outline-none focus:border-2"
								/>
								<p class="text-xs text-[#89898b]">Between 2 and 100 characters.</p>
							</div>

							<div class="flex items-center gap-3">
								<Button
									kind={ButtonKind.PRIMARY}
									class="px-6 py-2.5 text-sm font-bold"
									disabled={name_loading || full_name.trim().length < 2}
								>
									{name_loading ? 'Saving…' : 'Save Name'}
								</Button>
								<Button
									type="button"
									kind={ButtonKind.SECONDARY}
									class="px-4 py-2.5 text-sm font-semibold"
									onclick={() => {
										full_name = profile?.full_name || '';
										name_success = '';
										name_error = '';
									}}
								>
									Reset
								</Button>
							</div>
						</form>
					</div>

					<!-- ─── CHANGE EMAIL TAB ─── -->
				{:else if active_tab === 'edit-email'}
					<div class="flex flex-col gap-6 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6">
						<div class="flex flex-col gap-1">
							<Heading level="2" class="text-lg font-bold text-white">Change Email Address</Heading>
							<p class="text-xs text-[#89898b]">
								Changing your email requires verifying your current password and confirming a
								6-digit OTP sent to your new email address.
							</p>
						</div>

						<!-- Current email info -->
						<div
							class="flex items-center gap-3 rounded-xl border border-[#232324] bg-[#101010] px-4 py-3"
						>
							<svg
								class="h-4 w-4 shrink-0 text-[#89898b]"
								fill="none"
								stroke="currentColor"
								viewBox="0 0 24 24"
							>
								<path
									stroke-linecap="round"
									stroke-linejoin="round"
									stroke-width="2"
									d="M3 8l7.89 5.26a2 2 0 002.22 0L21 8M5 19h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z"
								></path>
							</svg>
							<div class="flex flex-col gap-0.5">
								<span class="text-[10px] font-bold tracking-wider text-[#89898b] uppercase"
									>Current Email</span
								>
								<span class="text-sm font-semibold text-white">{profile.email}</span>
							</div>
						</div>

						{#if email_success}
							<div
								class="rounded-lg border border-emerald-500/30 bg-emerald-950/40 px-4 py-3 text-sm text-emerald-300"
							>
								{email_success}
							</div>
						{/if}

						{#if !otp_sent}
							<!-- Step 1: Enter new email + current password -->
							<div class="flex flex-col gap-1">
								<span class="text-xs font-bold tracking-wider text-[#89898b] uppercase">
									Step 1 of 2 — Request verification code
								</span>
							</div>

							{#if otp_step_error}
								<div
									class="rounded-lg border border-red-500/30 bg-red-950/40 px-4 py-3 text-sm text-red-300"
								>
									{otp_step_error}
								</div>
							{/if}

							<form
								class="flex flex-col gap-4"
								onsubmit={(e) => {
									e.preventDefault();
									handleRequestOTP();
								}}
							>
								<div class="flex flex-col gap-2">
									<label for="new_email_input" class="text-sm font-semibold text-[#aaaaad]">
										New Email Address <span class="text-red-400">*</span>
									</label>
									<input
										id="new_email_input"
										type="email"
										bind:value={new_email}
										placeholder="your.new@email.com"
										required
										class="focus:border-primary rounded-lg border border-[#333334] bg-[#232324] px-4 py-2.5 text-sm text-white placeholder-[#89898b] transition-colors outline-none focus:border-2"
									/>
								</div>

								<div class="flex flex-col gap-2">
									<label for="email_password_input" class="text-sm font-semibold text-[#aaaaad]">
										Current Password <span class="text-red-400">*</span>
									</label>
									<input
										id="email_password_input"
										type="password"
										bind:value={email_password}
										placeholder="Enter your current password"
										required
										class="focus:border-primary rounded-lg border border-[#333334] bg-[#232324] px-4 py-2.5 text-sm text-white placeholder-[#89898b] transition-colors outline-none focus:border-2"
									/>
								</div>

								<Button
									kind={ButtonKind.PRIMARY}
									class="mt-1 w-fit px-6 py-2.5 text-sm font-bold"
									disabled={otp_step_loading || !new_email || !email_password}
								>
									{otp_step_loading ? 'Sending…' : 'Send Verification Code'}
								</Button>
							</form>
						{:else}
							<!-- Step 2: Enter OTP -->
							<div class="flex flex-col gap-1">
								<span class="text-xs font-bold tracking-wider text-[#89898b] uppercase">
									Step 2 of 2 — Enter verification code
								</span>
								<p class="text-xs text-[#89898b]">
									A 6-digit code was sent to <strong class="text-white">{new_email}</strong>. It
									expires in 15 minutes.
								</p>
							</div>

							{#if otp_confirm_error}
								<div
									class="rounded-lg border border-red-500/30 bg-red-950/40 px-4 py-3 text-sm text-red-300"
								>
									{otp_confirm_error}
								</div>
							{/if}

							<form
								class="flex flex-col gap-4"
								onsubmit={(e) => {
									e.preventDefault();
									handleConfirmEmail();
								}}
							>
								<div class="flex flex-col gap-2">
									<label for="otp_input" class="text-sm font-semibold text-[#aaaaad]">
										6-Digit Code <span class="text-red-400">*</span>
									</label>
									<input
										id="otp_input"
										type="text"
										bind:value={otp_code}
										placeholder="000000"
										maxlength={6}
										pattern="[0-9]*"
										inputmode="numeric"
										required
										class="focus:border-primary w-40 rounded-lg border border-[#333334] bg-[#232324] px-4 py-2.5 text-center font-mono text-lg font-bold tracking-[0.3em] text-white placeholder-[#89898b] transition-colors outline-none focus:border-2"
									/>
								</div>

								<label class="flex cursor-pointer items-center gap-2.5 text-sm text-[#aaaaad]">
									<input
										type="checkbox"
										bind:checked={revoke_sessions}
										class="accent-primary h-4 w-4 rounded"
									/>
									Sign out all other sessions after email change
								</label>

								<div class="flex flex-wrap items-center gap-3">
									<Button
										kind={ButtonKind.PRIMARY}
										class="px-6 py-2.5 text-sm font-bold"
										disabled={otp_confirm_loading || otp_code.length !== 6}
									>
										{otp_confirm_loading ? 'Confirming…' : 'Confirm Email Change'}
									</Button>
									<Button
										type="button"
										kind={ButtonKind.SECONDARY}
										class="px-4 py-2.5 text-sm font-semibold"
										onclick={() => {
											otp_sent = false;
											otp_code = '';
											otp_confirm_error = '';
										}}
									>
										← Back
									</Button>
									<button
										type="button"
										onclick={handleRequestOTP}
										disabled={otp_step_loading}
										class="text-xs text-[#89898b] underline transition-colors hover:text-white"
									>
										{otp_step_loading ? 'Resending…' : 'Resend code'}
									</button>
								</div>
							</form>
						{/if}
					</div>
				{/if}
			</div>
		</div>
	</div>
{/if}

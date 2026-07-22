<script lang="ts">
	import { api, formatS3Url } from '$lib/api';
	import { authState } from '$lib/api/auth.svelte';
	import Heading from '$lib/components/UI/Heading/Heading.svelte';
	import { goto } from '$app/navigation';
	import { toast } from 'svelte-sonner';

	// ---------------------
	// State
	// ---------------------
	type Tab = 'overview' | 'sessions' | 'edit-name' | 'edit-email' | 'edit-student-email' | 'verify-manual';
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
	// Student Email verify
	// ---------------------
	let new_student_email = $state('');
	let student_otp_sent = $state(false);
	let student_otp_step_loading = $state(false);
	let student_otp_step_error = $state('');
	let student_otp_code = $state('');
	let student_otp_confirm_loading = $state(false);
	let student_otp_confirm_error = $state('');
	let student_email_success = $state('');

	// Manual Verification State
	let manual_student_id = $state('');
	let manual_id_card_photo = $state<File | null>(null);
	let manual_loading = $state(false);
	let manual_success = $state('');
	let manual_error = $state('');
	let verifications = $state<any[]>([]);
	let loading_verifications = $state(false);
	let last_verification = $derived(verifications[0] || null);

	// ---------------------
	// Sessions State
	// ---------------------
	let sessions = $state<any[]>([]);
	let loading_sessions = $state(false);
	let revoking_id = $state<string | null>(null);
	let revoking_all_others = $state(false);

	async function loadSessions() {
		loading_sessions = true;
		try {
			const { data, error } = await api.GET('/v1/users/me/sessions');
			if (data?.success && data.data) {
				sessions = (data.data as any[]) || [];
			}
		} catch (err) {
			console.error('Failed to load active sessions', err);
		} finally {
			loading_sessions = false;
		}
	}

	async function handleRevokeSession(id: string) {
		revoking_id = id;
		try {
			const { data, error } = await api.DELETE('/v1/users/me/sessions/{id}', {
				params: { path: { id } }
			});
			if (error) {
				toast.error((error as any)?.error?.message || 'Failed to revoke session.');
			} else if (data?.success) {
				toast.success('Session revoked successfully.');
				await loadSessions();
			}
		} catch (err) {
			console.error(err);
			toast.error('Error revoking session.');
		} finally {
			revoking_id = null;
		}
	}

	async function handleRevokeOtherSessions() {
		if (!confirm('Are you sure you want to log out of all other devices?')) return;
		revoking_all_others = true;
		try {
			const { data, error } = await api.DELETE('/v1/users/me/sessions');
			if (error) {
				toast.error((error as any)?.error?.message || 'Failed to revoke other sessions.');
			} else if (data?.success) {
				toast.success('All other sessions revoked successfully.');
				await loadSessions();
			}
		} catch (err) {
			console.error(err);
			toast.error('Error revoking other sessions.');
		} finally {
			revoking_all_others = false;
		}
	}

	function parseUserAgent(ua?: string): { name: string; isMobile: boolean } {
		if (!ua) return { name: 'Unknown Device', isMobile: false };
		const lower = ua.toLowerCase();

		let browser = 'Browser';
		if (lower.includes('firefox')) browser = 'Firefox';
		else if (lower.includes('edg')) browser = 'Microsoft Edge';
		else if (lower.includes('chrome')) browser = 'Chrome';
		else if (lower.includes('safari')) browser = 'Safari';
		else if (lower.includes('opera') || lower.includes('opr')) browser = 'Opera';

		let os = 'Desktop';
		if (lower.includes('macintosh') || lower.includes('mac os')) os = 'macOS';
		else if (lower.includes('windows')) os = 'Windows';
		else if (lower.includes('android')) os = 'Android';
		else if (lower.includes('iphone') || lower.includes('ipad')) os = 'iOS';
		else if (lower.includes('linux')) os = 'Linux';

		return {
			name: `${browser} on ${os}`,
			isMobile: lower.includes('mobile') || lower.includes('android') || lower.includes('iphone')
		};
	}

	function formatDateTime(dateStr?: string): string {
		if (!dateStr) return 'N/A';
		try {
			return new Date(dateStr).toLocaleString(undefined, {
				month: 'short',
				day: 'numeric',
				year: 'numeric',
				hour: '2-digit',
				minute: '2-digit'
			});
		} catch {
			return dateStr;
		}
	}

	let current_session = $derived(sessions.find((s) => s.is_current));
	let other_sessions_count = $derived(sessions.filter((s) => !s.is_current).length);

	async function loadVerificationStatus() {
		if (!profile || profile.type !== 'student' || profile.verified) return;
		loading_verifications = true;
		try {
			const { data } = await api.GET('/v1/users/verify-manual');
			if (data?.success && data.data) {
				verifications = data.data;
			}
		} catch (err) {
			console.error('Failed to load manual verifications', err);
		} finally {
			loading_verifications = false;
		}
	}

	$effect(() => {
		if (profile && profile.type === 'student' && !profile.verified) {
			loadVerificationStatus();
		}
	});

	async function handleSubmitVerification(e: SubmitEvent) {
		e.preventDefault();
		if (!manual_student_id.trim()) {
			manual_error = 'Please enter your Student ID.';
			return;
		}
		if (!manual_id_card_photo) {
			manual_error = 'Please upload a photo of your Student ID card.';
			return;
		}

		manual_loading = true;
		manual_error = '';
		manual_success = '';

		const formData = new FormData();
		formData.append('student_id', manual_student_id);
		formData.append('id_card_photo', manual_id_card_photo);

		try {
			const { data, error } = await api.POST('/v1/users/verify-manual', {
				body: formData as any
			});

			if (error) {
				manual_error = error.error?.message || 'Failed to submit verification request.';
			} else if (data?.success) {
				manual_success = 'Verification request submitted successfully!';
				manual_student_id = '';
				manual_id_card_photo = null;
				await loadVerificationStatus();
			}
		} catch (err) {
			console.error(err);
			manual_error = 'An error occurred while submitting request.';
		} finally {
			manual_loading = false;
		}
	}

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
	// Student Email change – step 1: request OTP
	// ---------------------
	async function handleRequestStudentOTP() {
		student_otp_step_loading = true;
		student_otp_step_error = '';
		try {
			const { data, error } = await api.POST('/v1/auth/verify-student/otp', {
				body: { student_email: new_student_email }
			});
			if (error || !data?.success) {
				student_otp_step_error = error?.error?.message || 'Failed to send OTP.';
			} else {
				student_otp_sent = true;
			}
		} catch (e: any) {
			student_otp_step_error = e.message || 'An unexpected error occurred.';
		} finally {
			student_otp_step_loading = false;
		}
	}

	// ---------------------
	// Student Email change – step 2: confirm OTP
	// ---------------------
	async function handleConfirmStudentEmail() {
		student_otp_confirm_loading = true;
		student_otp_confirm_error = '';
		student_email_success = '';
		try {
			const { data, error } = await api.POST('/v1/auth/verify-student/verify', {
				body: {
					student_email: new_student_email,
					otp: student_otp_code
				}
			});
			if (error || !data?.success) {
				student_otp_confirm_error = error?.error?.message || 'Failed to confirm student email.';
			} else {
				student_email_success = 'Student email updated successfully!';
				profile.student_email = new_student_email;
				if (authState.user) {
					authState.user = { ...authState.user, student_email: new_student_email };
				}
			}
		} catch (e: any) {
			student_otp_confirm_error = e.message || 'An unexpected error occurred.';
		} finally {
			student_otp_confirm_loading = false;
		}
	}

	function resetStudentEmailForm() {
		new_student_email = '';
		student_otp_sent = false;
		student_otp_code = '';
		student_otp_step_error = '';
		student_otp_confirm_error = '';
		student_email_success = '';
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
	<title>Settings | SUST Online Judge</title>
	<meta name="description" content="View and edit your SUST Online Judge settings." />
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
		<button type="button" class="rounded-lg bg-[#232324] border border-[#333334] px-5 py-2 text-sm font-semibold text-white transition-colors hover:bg-[#2a2a2b]" onclick={() => goto('/')}>Back to Home</button>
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
			</div>
		</div>

		<!-- Tabs + Content -->
		<div class="grid grid-cols-1 gap-6 lg:grid-cols-12">
			<!-- Sidebar nav -->
			<nav class="flex flex-row gap-2 lg:col-span-3 lg:flex-col overflow-x-auto pb-2 lg:pb-0">
				{#each [
					{ id: 'overview', label: 'Overview', icon: 'M16 7a4 4 0 11-8 0 4 4 0 018 0zM12 14a7 7 0 00-7 7h14a7 7 0 00-7-7z' },
					{ id: 'sessions', label: 'Active Sessions', icon: 'M9.75 17L9 20l-1 1h8l-1-1-.75-3M3 13h18M5 17h14a2 2 0 002-2V5a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z' },
					{ id: 'edit-name', label: 'Edit Display Name', icon: 'M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z' },
					{ id: 'edit-email', label: 'Change Email', icon: 'M3 8l7.89 5.26a2 2 0 002.22 0L21 8M5 19h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z' },
					{ id: 'edit-student-email', label: 'Update Student Email', icon: 'M12 14l9-5-9-5-9 5 9 5zm0 0l6.16-3.422a12.083 12.083 0 01.665 6.479A11.952 11.952 0 0012 20.055a11.952 11.952 0 00-6.824-2.998 12.078 12.078 0 01.665-6.479L12 14z' }
				] as tab}
					<button
						type="button"
						onclick={() => {
							active_tab = tab.id as Tab;
							if (tab.id === 'sessions') loadSessions();
							if (tab.id !== 'edit-email') resetEmailForm();
							if (tab.id !== 'edit-student-email') resetStudentEmailForm();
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

				{#if profile.type === 'student' && !profile.verified}
					<button
						type="button"
						onclick={() => {
							active_tab = 'verify-manual' as Tab;
							loadVerificationStatus();
						}}
						class="flex items-center gap-2.5 rounded-xl px-4 py-3 text-sm font-semibold transition-all duration-200
							{active_tab === 'verify-manual'
							? 'text-primary bg-primary/10 border-primary/20 border'
							: 'border border-transparent text-[#89898b] hover:bg-[#1b1b1c] hover:text-white'}"
					>
						<svg class="h-4 w-4 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z"
							></path>
						</svg>
						Request Verification
					</button>
				{/if}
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

						{#if profile.type === 'student' && !profile.verified}
							<div class="rounded-xl border border-yellow-500/20 bg-yellow-950/20 p-4.5 flex flex-col gap-2.5">
								<div class="flex items-center gap-2 text-yellow-500 font-bold text-xs">
									<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
										<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z"></path>
									</svg>
									Unverified Student Account
								</div>
								<p class="text-[11px] text-[#b8b8bc] leading-relaxed">
									You have not verified your student status yet. Verification is required to solve problems and participate in contests.
								</p>
								<button
									type="button"
									onclick={() => {
										active_tab = 'verify-manual' as Tab;
										loadVerificationStatus();
									}}
									class="w-fit text-[11px] font-bold text-orange-400 hover:text-orange-300 underline cursor-pointer mt-0.5"
								>
									Request manual verification by ID card upload &rarr;
								</button>
							</div>
						{/if}
					</div>

				<!-- ─── SESSIONS TAB ─── -->
				{:else if active_tab === 'sessions'}
					<div class="flex flex-col gap-6 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6">
						<div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between border-b border-[#232324] pb-4">
							<div class="flex flex-col gap-1">
								<Heading level="2" class="text-lg font-bold text-white">Active Sessions & Devices</Heading>
								<p class="text-xs text-[#89898b]">
									Manage signed-in devices and revoke unauthorized access to your account.
								</p>
							</div>

							{#if other_sessions_count > 0}
								<button
									type="button"
									onclick={handleRevokeOtherSessions}
									disabled={revoking_all_others}
									class="flex items-center gap-2 rounded-xl border border-red-500/20 bg-red-950/20 px-3.5 py-2 text-xs font-bold text-red-400 transition-colors hover:bg-red-900/40 hover:text-white cursor-pointer disabled:opacity-50"
								>
									<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
										<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M17 16l4-4m0 0l-4-4m4 4H7m6 4v1a3 3 0 01-3 3H6a3 3 0 01-3-3V7a3 3 0 013-3h4a3 3 0 013 3v1" />
									</svg>
									{revoking_all_others ? 'Revoking...' : 'Log Out Other Devices'}
								</button>
							{/if}
						</div>

						{#if loading_sessions}
							<div class="flex h-36 flex-col items-center justify-center gap-2">
								<svg class="h-6 w-6 animate-spin text-orange-400" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24">
									<circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
									<path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
								</svg>
								<span class="text-xs text-[#89898b]">Loading active sessions...</span>
							</div>
						{:else if sessions.length === 0}
							<div class="rounded-xl border border-[#232324] bg-[#101010] py-6 text-center text-xs text-[#89898b]">
								No active sessions found.
							</div>
						{:else}
							<div class="flex flex-col gap-3">
								{#each sessions as session}
									{@const device = parseUserAgent(session.user_agent)}
									<div class="flex flex-col gap-3 rounded-xl border border-[#232324] bg-[#101010] p-4 sm:flex-row sm:items-center sm:justify-between">
										<div class="flex items-start gap-3.5">
											<div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-[#1f1f20] text-orange-400">
												{#if device.isMobile}
													<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
														<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 18h.01M8 21h8a2 2 0 002-2V5a2 2 0 00-2-2H8a2 2 0 00-2 2v14a2 2 0 002 2z" />
													</svg>
												{:else}
													<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
														<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9.75 17L9 20l-1 1h8l-1-1-.75-3M3 13h18M5 17h14a2 2 0 002-2V5a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z" />
													</svg>
												{/if}
											</div>

											<div class="flex flex-col gap-1">
												<div class="flex flex-wrap items-center gap-2">
													<span class="text-sm font-bold text-white">{device.name}</span>
													{#if session.is_current}
														<span class="rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 text-[10px] font-bold text-emerald-400 uppercase tracking-wider">
															This Device
														</span>
													{/if}
												</div>

												<div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-[#89898b]">
													<span class="font-mono">IP: {session.ip_address || '127.0.0.1'}</span>
													<span>•</span>
													<span>Last active: {formatDateTime(session.last_active_at)}</span>
												</div>
											</div>
										</div>

										<div class="flex items-center justify-end sm:shrink-0">
											{#if session.is_current}
												<span class="text-xs font-semibold text-emerald-500/80">Active now</span>
											{:else}
												<button
													type="button"
													onclick={() => handleRevokeSession(session.id)}
													disabled={revoking_id === session.id}
													class="rounded-lg border border-red-500/20 bg-red-950/20 px-3 py-1.5 text-xs font-bold text-red-400 transition-colors hover:bg-red-900/40 hover:text-white cursor-pointer disabled:opacity-50"
												>
													{revoking_id === session.id ? 'Revoking...' : 'Revoke'}
												</button>
											{/if}
										</div>
									</div>
								{/each}
							</div>
						{/if}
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
								<button
									type="submit"
									class="rounded-lg bg-[#e08e45] px-6 py-2.5 text-sm font-bold text-black shadow-lg shadow-orange-500/10 transition-colors hover:bg-[#EE964B] disabled:opacity-50 disabled:cursor-not-allowed"
									disabled={name_loading || full_name.trim().length < 2}
								>
									{name_loading ? 'Saving…' : 'Save Name'}
								</button>
								<button
									type="button"
									class="rounded-lg bg-[#232324] border border-[#333334] px-4 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-[#2a2a2b]"
									onclick={() => {
										full_name = profile?.full_name || '';
										name_success = '';
										name_error = '';
									}}
								>
									Reset
								</button>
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

								<button
									type="submit"
									class="mt-1 w-fit rounded-lg bg-[#e08e45] px-6 py-2.5 text-sm font-bold text-black shadow-lg shadow-orange-500/10 transition-colors hover:bg-[#EE964B] disabled:opacity-50 disabled:cursor-not-allowed"
									disabled={otp_step_loading || !new_email || !email_password}
								>
									{otp_step_loading ? 'Sending…' : 'Send Verification Code'}
								</button>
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
									<button
										type="submit"
										class="rounded-lg bg-[#e08e45] px-6 py-2.5 text-sm font-bold text-black shadow-lg shadow-orange-500/10 transition-colors hover:bg-[#EE964B] disabled:opacity-50 disabled:cursor-not-allowed"
										disabled={otp_confirm_loading || otp_code.length !== 6}
									>
										{otp_confirm_loading ? 'Confirming…' : 'Confirm Email Change'}
									</button>
									<button
										type="button"
										class="rounded-lg bg-[#232324] border border-[#333334] px-4 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-[#2a2a2b]"
										onclick={() => {
											otp_sent = false;
											otp_code = '';
											otp_confirm_error = '';
										}}
									>
										← Back
									</button>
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

				<!-- ─── STUDENT EMAIL TAB ─── -->
				{#if active_tab === 'edit-student-email'}
					<div class="flex flex-col gap-6 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-8">
						<div class="flex flex-col gap-1.5">
							<h2 class="text-xl font-bold tracking-tight text-white">Update Student Email</h2>
							<p class="text-sm text-[#89898b]">
								Link your university student email account.
							</p>
						</div>

						{#if student_email_success}
							<div class="rounded-xl border border-emerald-500/30 bg-emerald-950/40 p-6 text-center">
								<svg
									class="mx-auto mb-3 h-10 w-10 text-emerald-400"
									fill="none"
									stroke="currentColor"
									viewBox="0 0 24 24"
								>
									<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 13l4 4L19 7"
									></path>
								</svg>
								<h3 class="text-lg font-bold text-white">Success</h3>
								<p class="mt-2 text-sm text-emerald-200">{student_email_success}</p>
								<button
									type="button"
									class="mt-4 rounded-lg bg-[#232324] border border-[#333334] px-4 py-2 text-sm font-semibold text-white transition-colors hover:bg-[#2a2a2b]"
									onclick={() => (active_tab = 'overview')}
								>
									Back to Overview
								</button>
							</div>
						{:else if !student_otp_sent}
							<!-- Step 1: Request OTP -->
							<div class="flex flex-col gap-1">
								<span class="text-xs font-bold tracking-wider text-[#89898b] uppercase">
									Step 1 of 2 — Enter new student email
								</span>
							</div>

							{#if student_otp_step_error}
								<div
									class="rounded-lg border border-red-500/30 bg-red-950/40 px-4 py-3 text-sm text-red-300"
								>
									{student_otp_step_error}
								</div>
							{/if}

							<form
								class="flex flex-col gap-4"
								onsubmit={(e) => {
									e.preventDefault();
									handleRequestStudentOTP();
								}}
							>
								<div class="flex flex-col gap-2">
									<label for="new_student_email" class="text-sm font-semibold text-[#aaaaad]">
										New Student Email <span class="text-red-400">*</span>
									</label>
									<input
										id="new_student_email"
										type="email"
										bind:value={new_student_email}
										placeholder="e.g. 2021331xxx@student.sust.edu"
										required
										class="focus:border-primary rounded-lg border border-[#333334] bg-[#232324] px-4 py-2.5 text-sm text-white placeholder-[#89898b] transition-colors outline-none focus:border-2"
									/>
								</div>

								<button
									type="submit"
									class="mt-1 w-fit rounded-lg bg-[#e08e45] px-6 py-2.5 text-sm font-bold text-black shadow-lg shadow-orange-500/10 transition-colors hover:bg-[#EE964B] disabled:opacity-50 disabled:cursor-not-allowed"
									disabled={student_otp_step_loading || !new_student_email}
								>
									{student_otp_step_loading ? 'Sending…' : 'Send Verification Code'}
								</button>
							</form>
						{:else}
							<!-- Step 2: Enter OTP -->
							<div class="flex flex-col gap-1">
								<span class="text-xs font-bold tracking-wider text-[#89898b] uppercase">
									Step 2 of 2 — Enter verification code
								</span>
								<p class="text-xs text-[#89898b]">
									A 6-digit code was sent to <strong class="text-white">{new_student_email}</strong>. It
									expires in 15 minutes.
								</p>
							</div>

							{#if student_otp_confirm_error}
								<div
									class="rounded-lg border border-red-500/30 bg-red-950/40 px-4 py-3 text-sm text-red-300"
								>
									{student_otp_confirm_error}
								</div>
							{/if}

							<form
								class="flex flex-col gap-4"
								onsubmit={(e) => {
									e.preventDefault();
									handleConfirmStudentEmail();
								}}
							>
								<div class="flex flex-col gap-2">
									<label for="student_otp_input" class="text-sm font-semibold text-[#aaaaad]">
										6-Digit Code <span class="text-red-400">*</span>
									</label>
									<input
										id="student_otp_input"
										type="text"
										bind:value={student_otp_code}
										placeholder="000000"
										maxlength={6}
										pattern="[0-9]*"
										inputmode="numeric"
										required
										class="focus:border-primary w-40 rounded-lg border border-[#333334] bg-[#232324] px-4 py-2.5 text-center font-mono text-lg font-bold tracking-[0.3em] text-white placeholder-[#89898b] transition-colors outline-none focus:border-2"
									/>
								</div>

								<div class="flex flex-wrap items-center gap-3">
									<button
										type="submit"
										class="rounded-lg bg-[#e08e45] px-6 py-2.5 text-sm font-bold text-black shadow-lg shadow-orange-500/10 transition-colors hover:bg-[#EE964B] disabled:opacity-50 disabled:cursor-not-allowed"
										disabled={student_otp_confirm_loading || student_otp_code.length !== 6}
									>
										{student_otp_confirm_loading ? 'Confirming…' : 'Verify Student Email'}
									</button>
									<button
										type="button"
										class="rounded-lg bg-[#232324] border border-[#333334] px-4 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-[#2a2a2b]"
										onclick={() => {
											student_otp_sent = false;
											student_otp_code = '';
											student_otp_confirm_error = '';
										}}
									>
										← Back
									</button>
									<button
										type="button"
										onclick={handleRequestStudentOTP}
										disabled={student_otp_step_loading}
										class="text-xs text-[#89898b] underline transition-colors hover:text-white"
									>
										{student_otp_step_loading ? 'Resending…' : 'Resend code'}
									</button>
								</div>
							</form>
						{/if}
					</div>
				{/if}

				{#if active_tab === ('verify-manual' as any) && profile.type === 'student' && !profile.verified}
					<div class="flex flex-col gap-5 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6">
						<Heading level="2" class="text-lg font-bold text-white">Manual Verification Request</Heading>

						{#if manual_success}
							<div class="rounded-lg border border-emerald-500/30 bg-emerald-950/40 px-4 py-3 text-sm text-emerald-300">
								{manual_success}
							</div>
						{/if}

						{#if manual_error}
							<div class="rounded-lg border border-red-500/30 bg-red-950/40 px-4 py-3 text-sm text-red-300">
								{manual_error}
							</div>
						{/if}

						{#if loading_verifications}
							<div class="flex h-32 flex-col items-center justify-center gap-2">
								<svg class="h-6 w-6 animate-spin text-orange-500" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24">
									<circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
									<path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
								</svg>
								<span class="text-xs text-[#89898b]">Loading verification history...</span>
							</div>
						{:else if last_verification && last_verification.status === 'pending'}
							<div class="rounded-xl border border-yellow-500/20 bg-yellow-950/20 p-5 flex flex-col gap-3">
								<div class="flex items-center gap-2 text-yellow-500">
									<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
										<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 8v4l3 3m6-3a9 9 0 11-18 0 9 9 0 0118 0z"></path>
									</svg>
									<span class="font-bold text-sm">Verification Pending Review</span>
								</div>
								<p class="text-xs text-[#b8b8bc] leading-relaxed">
									We received your manual verification request for Student ID <strong class="text-white">{last_verification.student_id}</strong> on {formatDate(last_verification.created_at)}. 
									An administrator is currently reviewing your uploaded ID card photo. You will be automatically verified once the review is completed.
								</p>
								{#if last_verification.id_card_photo_url}
									<div class="mt-2 flex flex-col gap-1.5">
										<span class="text-[10px] font-bold text-[#89898b] uppercase tracking-wider">Uploaded Photo</span>
										<a href={formatS3Url(last_verification.id_card_photo_url)} target="_blank" class="text-xs text-orange-400 hover:underline flex items-center gap-1">
											View Uploaded ID Photo
											<svg class="h-3 w-3" fill="none" stroke="currentColor" viewBox="0 0 24 24">
												<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M10 6H6a2 2 0 00-2 2v10a2 2 0 002 2h10a2 2 0 002-2v-4M14 4h6m0 0v6m0-6L10 14"></path>
											</svg>
										</a>
									</div>
								{/if}
							</div>
						{:else}
							{#if last_verification && last_verification.status === 'rejected'}
								<div class="rounded-xl border border-red-500/20 bg-red-950/20 p-5 flex flex-col gap-3">
									<div class="flex items-center gap-2 text-red-400">
										<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
											<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M10 14l2-2m0 0l2-2m-2 2l-2-2m2 2l2 2m7-2a9 9 0 11-18 0 9 9 0 0118 0z"></path>
										</svg>
										<span class="font-bold text-sm">Verification Request Rejected</span>
									</div>
									<p class="text-xs text-[#b8b8bc] leading-relaxed">
										Your previous manual verification request was rejected. This is usually due to an unclear photo or mismatched Student ID. Please submit a new request below with a clear photo of your student ID card.
									</p>
								</div>
							{/if}

							<form onsubmit={handleSubmitVerification} class="flex flex-col gap-4">
								<div class="flex flex-col gap-2">
									<label for="student_id_input" class="text-sm font-semibold text-[#aaaaad]">
										Student ID <span class="text-red-400">*</span>
									</label>
									<input
										id="student_id_input"
										type="text"
										bind:value={manual_student_id}
										placeholder="e.g. 2018331045"
										required
										class="focus:border-primary rounded-lg border border-[#333334] bg-[#232324] px-4 py-2.5 text-sm text-white placeholder-[#89898b] transition-colors outline-none focus:border-2"
									/>
								</div>

								<div class="flex flex-col gap-2">
									<span class="text-sm font-semibold text-[#aaaaad]">
										Student ID Card Photo <span class="text-red-400">*</span>
									</span>
									
									<div class="flex flex-col gap-3">
										{#if manual_id_card_photo}
											<!-- Image preview -->
											<div class="relative w-full max-w-sm rounded-xl overflow-hidden border border-[#333334] bg-[#101010]">
												<img
													src={URL.createObjectURL(manual_id_card_photo)}
													alt="Student ID Card Preview"
													class="max-h-48 w-full object-contain p-2"
												/>
												<button
													type="button"
													onclick={() => manual_id_card_photo = null}
													class="absolute top-2.5 right-2.5 rounded-xl bg-red-950/80 border border-red-500/20 p-1.5 text-red-400 hover:bg-red-500 hover:text-white transition-colors cursor-pointer"
													aria-label="Remove photo"
												>
													<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
														<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"></path>
													</svg>
												</button>
											</div>
										{:else}
											<!-- File upload zone -->
											<label class="flex flex-col items-center justify-center border-2 border-dashed border-[#333334] bg-[#232324]/50 rounded-xl px-6 py-10 text-center cursor-pointer transition-all hover:bg-[#232324] hover:border-orange-500/40">
												<svg class="h-8 w-8 text-[#89898b] mb-3" fill="none" stroke="currentColor" viewBox="0 0 24 24">
													<path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z"></path>
												</svg>
												<span class="text-xs font-semibold text-white">Upload ID Card Photo</span>
												<span class="text-[10px] text-[#89898b] mt-1">Accepts PNG, JPG, JPEG (Max 5MB)</span>
												<input
													type="file"
													accept="image/*"
													required
													class="hidden"
													onchange={(e) => {
														const files = (e.target as HTMLInputElement).files;
														if (files && files.length > 0) {
															manual_id_card_photo = files[0];
															manual_error = '';
														}
													}}
												/>
											</label>
										{/if}
									</div>
								</div>

								<button
									type="submit"
									class="mt-2 w-fit rounded-lg bg-[#e08e45] px-6 py-2.5 text-sm font-bold text-black shadow-lg shadow-orange-500/10 transition-colors hover:bg-[#EE964B] disabled:opacity-50 disabled:cursor-not-allowed"
									disabled={manual_loading}
								>
									{manual_loading ? 'Submitting…' : 'Submit Request'}
								</button>
							</form>
						{/if}
					</div>
				{/if}
			</div>
		</div>
	</div>
{/if}

<script lang="ts">
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { api } from '$lib/api';
	import { Heading, Button, ButtonKind } from '$lib/components';
	import { goto } from '$app/navigation';
	import { authState } from '$lib/api/auth.svelte';

	// Redirect unauthorized users
	$effect(() => {
		if (authState.initialized && !authState.user) {
			goto('/login');
		}
	});

	let sessions = $state<any[]>([]);
	let loading = $state(true);
	let revokingId = $state<string | null>(null);
	let revokingAllOthers = $state(false);

	async function fetchSessions() {
		loading = true;
		try {
			const { data, error } = await api.GET('/v1/users/me/sessions');
			if (error) {
				toast.error('Failed to load active sessions.');
			} else if (data?.success && data.data) {
				sessions = (data.data as any[]) || [];
			}
		} catch (err) {
			console.error(err);
			toast.error('An unexpected error occurred while fetching sessions.');
		} finally {
			loading = false;
		}
	}

	onMount(() => {
		fetchSessions();
	});

	async function revokeSession(id: string) {
		revokingId = id;
		try {
			const { data, error } = await api.DELETE('/v1/users/me/sessions/{id}', {
				params: { path: { id } }
			});

			if (error) {
				toast.error((error as any)?.error?.message || 'Failed to revoke session.');
			} else if (data?.success) {
				toast.success('Session revoked successfully.');
				await fetchSessions();
			}
		} catch (err) {
			console.error(err);
			toast.error('Error revoking session.');
		} finally {
			revokingId = null;
		}
	}

	async function revokeOtherSessions() {
		if (!confirm('Are you sure you want to log out of all other devices?')) return;
		revokingAllOthers = true;
		try {
			const { data, error } = await api.DELETE('/v1/users/me/sessions');

			if (error) {
				toast.error((error as any)?.error?.message || 'Failed to revoke other sessions.');
			} else if (data?.success) {
				toast.success('All other sessions revoked successfully.');
				await fetchSessions();
			}
		} catch (err) {
			console.error(err);
			toast.error('Error revoking other sessions.');
		} finally {
			revokingAllOthers = false;
		}
	}

	function parseUserAgent(ua?: string): { name: string; icon: string } {
		if (!ua) return { name: 'Unknown Device', icon: 'desktop' };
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

		return { name: `${browser} on ${os}`, icon: lower.includes('mobile') || lower.includes('android') || lower.includes('iphone') ? 'mobile' : 'desktop' };
	}

	function formatDate(dateStr?: string): string {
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

	let currentSession = $derived(sessions.find((s) => s.is_current));
	let otherSessionsCount = $derived(sessions.filter((s) => !s.is_current).length);
</script>

<svelte:head>
	<title>Session Management | SUST Online Judge</title>
</svelte:head>

<div class="flex flex-col gap-8 font-sans">
	<!-- Page Header -->
	<div class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between border-b border-[#2a2a2b] pb-6">
		<div class="flex flex-col gap-1.5">
			<Heading level="1" class="text-3xl font-extrabold tracking-tight text-white bg-gradient-to-r from-white to-[#aaaaad] bg-clip-text text-transparent">
				Session Management
			</Heading>
			<p class="text-sm text-[#89898b]">
				Review active devices, monitor IP locations, and terminate unauthorized sessions.
			</p>
		</div>

		{#if otherSessionsCount > 0}
			<button
				type="button"
				onclick={revokeOtherSessions}
				disabled={revokingAllOthers}
				class="flex items-center gap-2 rounded-xl border border-red-500/20 bg-red-950/20 px-4 py-2.5 text-xs font-bold text-red-400 transition-all hover:bg-red-900/40 hover:text-white cursor-pointer disabled:opacity-50"
			>
				<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
					<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M17 16l4-4m0 0l-4-4m4 4H7m6 4v1a3 3 0 01-3 3H6a3 3 0 01-3-3V7a3 3 0 013-3h4a3 3 0 013 3v1" />
				</svg>
				{revokingAllOthers ? 'Revoking Sessions...' : 'Log Out Other Devices'}
			</button>
		{/if}
	</div>

	<!-- Summary Stats -->
	<div class="grid grid-cols-1 gap-6 sm:grid-cols-3">
		<div class="flex flex-col gap-3 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md transition-all hover:border-orange-500/20">
			<span class="text-xs font-bold text-[#89898b] uppercase tracking-wider">Active Sessions</span>
			<div class="flex items-baseline gap-2">
				<span class="text-3xl font-extrabold text-white">{sessions.length}</span>
				<span class="text-xs text-[#89898b]">connected devices</span>
			</div>
		</div>

		<div class="flex flex-col gap-3 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md transition-all hover:border-emerald-500/20">
			<span class="text-xs font-bold text-[#89898b] uppercase tracking-wider">Current Device</span>
			<div class="flex flex-col gap-0.5">
				<span class="text-base font-bold text-emerald-400 truncate">
					{currentSession ? parseUserAgent(currentSession.user_agent).name : 'Active Browser'}
				</span>
				<span class="text-xs text-[#89898b] font-mono">
					{currentSession?.ip_address || '127.0.0.1'}
				</span>
			</div>
		</div>

		<div class="flex flex-col gap-3 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md transition-all hover:border-blue-500/20">
			<span class="text-xs font-bold text-[#89898b] uppercase tracking-wider">Security Status</span>
			<div class="flex items-center gap-2">
				<div class="h-2.5 w-2.5 rounded-full bg-emerald-500 animate-pulse"></div>
				<span class="text-sm font-bold text-white">Stateful Session Tokens Active</span>
			</div>
		</div>
	</div>

	<!-- Active Sessions List -->
	<div class="flex flex-col gap-5 rounded-2xl border border-[#333334] bg-[#161617]/40 p-6 backdrop-blur-md">
		<div class="flex items-center justify-between border-b border-[#2a2a2b] pb-4">
			<h2 class="text-base font-bold text-white">Connected Devices</h2>
			<span class="text-xs font-semibold text-[#89898b]">{sessions.length} active</span>
		</div>

		{#if loading}
			<div class="flex h-40 flex-col items-center justify-center gap-3">
				<svg class="h-7 w-7 animate-spin text-[#f97738]" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24">
					<circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
					<path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
				</svg>
				<span class="text-xs text-[#89898b]">Loading session details...</span>
			</div>
		{:else if sessions.length === 0}
			<div class="rounded-xl border border-[#2a2a2b] bg-[#101010]/40 py-8 text-center text-xs text-[#89898b]">
				No active sessions found.
			</div>
		{:else}
			<div class="flex flex-col gap-4">
				{#each sessions as session}
					{@const deviceInfo = parseUserAgent(session.user_agent)}
					<div class="flex flex-col gap-4 rounded-xl border border-[#2a2a2b] bg-[#1b1b1c] p-5 transition-all hover:border-[#333334] sm:flex-row sm:items-center sm:justify-between">
						<div class="flex items-start gap-4">
							<div class="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-[#232324] text-white">
								{#if deviceInfo.icon === 'mobile'}
									<svg class="h-6 w-6 text-orange-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
										<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 18h.01M8 21h8a2 2 0 002-2V5a2 2 0 00-2-2H8a2 2 0 00-2 2v14a2 2 0 002 2z" />
									</svg>
								{:else}
									<svg class="h-6 w-6 text-orange-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
										<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9.75 17L9 20l-1 1h8l-1-1-.75-3M3 13h18M5 17h14a2 2 0 002-2V5a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z" />
									</svg>
								{/if}
							</div>

							<div class="flex flex-col gap-1">
								<div class="flex flex-wrap items-center gap-2">
									<span class="text-sm font-bold text-white">{deviceInfo.name}</span>
									{#if session.is_current}
										<span class="rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-0.5 text-[10px] font-extrabold text-emerald-400 uppercase tracking-wide">
											This Device
										</span>
									{/if}
								</div>

								<div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-[#89898b]">
									<span class="font-mono">IP: {session.ip_address || '127.0.0.1'}</span>
									<span>•</span>
									<span>Last active: {formatDate(session.last_active_at)}</span>
									<span>•</span>
									<span>Signed in: {formatDate(session.created_at)}</span>
								</div>

								{#if session.user_agent}
									<span class="mt-1 text-[11px] font-mono text-[#555556] truncate max-w-lg">
										{session.user_agent}
									</span>
								{/if}
							</div>
						</div>

						<div class="flex items-center justify-end sm:shrink-0">
							{#if session.is_current}
								<span class="text-xs font-semibold text-emerald-500/80">Active now</span>
							{:else}
								<button
									type="button"
									onclick={() => revokeSession(session.id)}
									disabled={revokingId === session.id}
									class="rounded-lg border border-red-500/20 bg-red-950/20 px-3.5 py-2 text-xs font-bold text-red-400 transition-colors hover:bg-red-900/40 hover:text-white cursor-pointer disabled:opacity-50"
								>
									{revokingId === session.id ? 'Revoking...' : 'Revoke'}
								</button>
							{/if}
						</div>
					</div>
				{/each}
			</div>
		{/if}
	</div>
</div>

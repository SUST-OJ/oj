<script lang="ts">
	import { page } from '$app/stores';
	import { api } from '$lib/api';
	import { onMount } from 'svelte';
	import Heading from '$lib/components/UI/Heading/Heading.svelte';
	import { Button, ButtonKind } from '$lib/components';
	import { goto } from '$app/navigation';
	import { authState } from '$lib/api/auth.svelte';

	let username = $derived($page.params.username);
	let data = $state<any>(null);
	let loading = $state(true);
	let error_message = $state('');

	$effect(() => {
		if (username) {
			fetchProfile(username);
		}
	});

	async function fetchProfile(u: string) {
		loading = true;
		error_message = '';
		try {
			const { data: res, error } = (await api.GET('/v1/users/profile/{username}' as any, {
				params: { path: { username: u } }
			})) as any;
			if (error || !res?.success) {
				error_message = error?.error?.message || 'Failed to load profile.';
			} else {
				data = res.data;
			}
		} catch (e: any) {
			error_message = e.message || 'An unexpected error occurred.';
		} finally {
			loading = false;
		}
	}

	function formatDate(isoStr?: string) {
		if (!isoStr) return '—';
		return new Date(isoStr).toLocaleDateString(undefined, {
			year: 'numeric',
			month: 'long',
			day: 'numeric'
		});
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

	let accuracy = $derived(
		data?.stats.total_submissions > 0
			? Math.round((data.stats.accepted_submissions / data.stats.total_submissions) * 100)
			: 0
	);
</script>

<svelte:head>
	<title>{username}'s Profile | SUST Online Judge</title>
</svelte:head>

{#if loading}
	<div class="flex min-h-[50vh] items-center justify-center py-20">
		<svg
			class="text-orange-500 h-10 w-10 animate-spin"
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
{:else if data}
	<div class="my-8 flex flex-col gap-8 font-sans">
		<!-- Header Profile Card -->
		<div class="relative overflow-hidden rounded-2xl border border-[#333334] bg-[#1b1b1c] p-8 shadow-xl">
			<!-- Background subtle gradient -->
			<div
				class="pointer-events-none absolute -right-20 -top-20 h-64 w-64 rounded-full bg-orange-500/10 blur-[80px]"
			></div>

			<div class="flex flex-col gap-6 sm:flex-row sm:items-center sm:justify-between">
				<div class="flex items-center gap-6">
					<!-- Avatar -->
					<div
						class="flex h-24 w-24 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br from-[#2a2a2b] to-[#161617] text-3xl font-bold tracking-widest text-white shadow-inner ring-1 ring-white/10"
					>
						{getInitials(data.profile.full_name, data.profile.username)}
					</div>
					<!-- Info -->
					<div class="flex flex-col gap-2">
						<Heading level="1" class="text-3xl font-extrabold tracking-tight text-white m-0">
							{data.profile.full_name}
						</Heading>
						
						<div class="flex flex-wrap items-center gap-4 text-sm">
							<span class="font-medium text-orange-400">@{data.profile.username}</span>
							<span class="h-4 w-[1px] bg-[#333334]"></span>
							<span
								class="rounded-full border border-white/10 bg-white/5 px-2.5 py-0.5 text-xs font-semibold text-[#aaaaad]"
							>
								{USER_TYPE_LABELS[data.profile.type] || 'User'}
							</span>
							<span class="h-4 w-[1px] bg-[#333334]"></span>
							<span class="flex items-center gap-1.5 text-[#89898b]">
								<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
									<path
										stroke-linecap="round"
										stroke-linejoin="round"
										stroke-width="2"
										d="M8 7V3m8 4V3m-9 8h10M5 21h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v12a2 2 0 002 2z"
									></path>
								</svg>
								Joined {formatDate(data.profile.joined_at)}
							</span>
						</div>
					</div>
				</div>

				{#if authState.user?.username === data.profile.username}
					<a
						href="/settings"
						class="flex items-center gap-2 rounded-xl bg-[#232324] hover:bg-[#2e2e2f] border border-[#2a2a2b] px-4 py-2.5 transition-all text-sm font-bold text-white shadow-sm hover:shadow-md shrink-0 sm:self-start"
					>
						<svg class="h-4 w-4 text-[#89898b]" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M10.325 4.317c.426-1.756 2.924-1.756 3.35 0a1.724 1.724 0 002.573 1.066c1.543-.94 3.31.826 2.37 2.37a1.724 1.724 0 001.065 2.572c1.756.426 1.756 2.924 0 3.35a1.724 1.724 0 00-1.066 2.573c.94 1.543-.826 3.31-2.37 2.37a1.724 1.724 0 00-2.572 1.065c-.426 1.756-2.924 1.756-3.35 0a1.724 1.724 0 00-2.573-1.066c-1.543.94-3.31-.826-2.37-2.37a1.724 1.724 0 00-1.065-2.572c-1.756-.426-1.756-2.924 0-3.35a1.724 1.724 0 001.066-2.573c-.94-1.543.826-3.31 2.37-2.37.996.608 2.296.07 2.572-1.065z"></path>
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 12a3 3 0 11-6 0 3 3 0 016 0z"></path>
						</svg>
						Settings
					</a>
				{/if}
			</div>
		</div>

		<!-- Stats Grid -->
		<div class="grid grid-cols-1 gap-6 sm:grid-cols-3">
			<div class="group flex flex-col gap-3 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md transition-all duration-300 hover:border-orange-500/30 hover:shadow-xl hover:shadow-orange-500/5">
				<div class="flex items-center justify-between">
					<span class="text-xs font-bold tracking-wider text-[#89898b] uppercase">Solved</span>
					<div class="flex h-9 w-9 items-center justify-center rounded-xl bg-orange-600/10 text-orange-500">
						<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2"></path>
						</svg>
					</div>
				</div>
				<div class="flex items-baseline gap-2">
					<span class="text-3xl font-extrabold tracking-tight text-white">{data.solved_problems.length}</span>
					<span class="text-xs font-semibold text-[#89898b]">problems</span>
				</div>
			</div>

			<div class="group flex flex-col gap-3 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md transition-all duration-300 hover:border-emerald-500/30 hover:shadow-xl hover:shadow-emerald-500/5">
				<div class="flex items-center justify-between">
					<span class="text-xs font-bold tracking-wider text-[#89898b] uppercase">Submissions</span>
					<div class="flex h-9 w-9 items-center justify-center rounded-xl bg-emerald-600/10 text-emerald-400">
						<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z"></path>
						</svg>
					</div>
				</div>
				<div class="flex items-baseline gap-2">
					<span class="text-3xl font-extrabold tracking-tight text-white">{data.stats.total_submissions}</span>
					<span class="text-xs font-semibold text-[#89898b]">total</span>
				</div>
			</div>

			<div class="group flex flex-col gap-3 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md transition-all duration-300 hover:border-blue-500/30 hover:shadow-xl hover:shadow-blue-500/5">
				<div class="flex items-center justify-between">
					<span class="text-xs font-bold tracking-wider text-[#89898b] uppercase">Accuracy</span>
					<div class="flex h-9 w-9 items-center justify-center rounded-xl bg-blue-600/10 text-blue-400">
						<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M13 7h8m0 0v8m0-8l-8 8-4-4-6 6"></path>
						</svg>
					</div>
				</div>
				<div class="flex items-baseline gap-2">
					<span class="text-3xl font-extrabold tracking-tight text-white">{accuracy}%</span>
					<span class="text-xs font-semibold text-[#89898b]">acceptance rate</span>
				</div>
			</div>
		</div>

		<!-- Solved Problems -->
		<div class="flex flex-col gap-4 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md">
			<Heading level="2" class="text-lg font-bold tracking-tight text-white m-0">Solved Problems</Heading>
			
			{#if data.solved_problems.length === 0}
				<div class="rounded-xl border border-dashed border-[#333334] p-8 text-center">
					<p class="text-sm text-[#89898b]">This user hasn't solved any problems yet.</p>
				</div>
			{:else}
				<div class="flex flex-wrap gap-3">
					{#each data.solved_problems as problem}
						<a
							href="/problems/{problem.id}"
							class="group flex items-center gap-2 rounded-lg border border-[#333334] bg-[#232324] px-4 py-2 transition-colors hover:border-emerald-500/50 hover:bg-[#2a2a2b]"
						>
							<svg class="h-4 w-4 text-emerald-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
								<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2.5" d="M5 13l4 4L19 7"></path>
							</svg>
							<span class="text-sm font-semibold text-white group-hover:text-emerald-400 transition-colors">
								{problem.title}
							</span>
						</a>
					{/each}
				</div>
			{/if}
		</div>
	</div>
{/if}

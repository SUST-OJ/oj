<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api';
	import { authState } from '$lib/api/auth.svelte';
	import { Heading } from '$lib/components';

	let stats = $state({
		totalUsers: 0,
		students: 0,
		problemSetters: 0,
		admins: 0,
		publishedProblems: 0,
		pendingProblems: 0,
		draftProblems: 0,
		pendingVerifications: 0,
		loading: true,
		error: ''
	});

	async function loadStats() {
		stats.loading = true;
		stats.error = '';
		try {
			const fetchPromises = [
				api.GET('/v1/problems', { params: { query: { status: 'published', limit: 1 } } }),
				api.GET('/v1/problems', { params: { query: { status: 'pending', limit: 1 } } }),
				api.GET('/v1/problems', { params: { query: { status: 'draft', limit: 1 } } })
			];

			let usersRes: any, verifRes: any;
			if (authState.user?.type === 'admin') {
				const adminPromises = await Promise.all([
					api.GET('/v1/users', { params: { query: { limit: 100 } } }),
					api.GET('/v1/users/admin/verify-manual')
				]);
				usersRes = adminPromises[0];
				verifRes = adminPromises[1];
			}

			const [pubRes, pendRes, draftRes] = await Promise.all(fetchPromises);

			if (usersRes && usersRes.data?.success) {
				const users = usersRes.data.data?.users || [];
				stats.totalUsers = usersRes.data.data?.total || users.length;
				stats.admins = users.filter((u: any) => u.type === 'admin').length;
				stats.problemSetters = users.filter((u: any) => u.type === 'problem_setter').length;
				stats.students = users.filter((u: any) => u.type === 'student').length;
			}
			if (pubRes.data?.success) {
				stats.publishedProblems = pubRes.data.data?.total || 0;
			}
			if (pendRes.data?.success) {
				stats.pendingProblems = pendRes.data.data?.total || 0;
			}
			if (draftRes.data?.success) {
				stats.draftProblems = draftRes.data.data?.total || 0;
			}
			if (verifRes && verifRes.data?.success) {
				stats.pendingVerifications = verifRes.data.data?.length || 0;
			}
		} catch (err) {
			console.error(err);
			stats.error = 'Failed to fetch dashboard metrics.';
		} finally {
			stats.loading = false;
		}
	}

	onMount(() => {
		loadStats();
	});
</script>

<svelte:head>
	<title>Admin Summary | SUST Online Judge</title>
</svelte:head>

<div class="flex flex-col gap-8 font-sans">
	<!-- Top Title Area -->
	<div class="flex flex-col gap-2">
		<Heading level="1" class="text-3xl font-extrabold tracking-tight text-white">Summary</Heading>
		<p class="text-sm text-[#89898b]">Overview of the SUST Online Judge system and recent activity.</p>
	</div>

	{#if stats.loading}
		<!-- Loading state -->
		<div class="flex h-64 items-center justify-center">
			<svg
				class="h-10 w-10 animate-spin text-orange-500"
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
	{:else}
		{#if stats.error}
			<div
				class="rounded-xl border border-red-500/20 bg-red-950/20 px-4 py-3 text-sm text-red-400"
			>
				{stats.error}
			</div>
		{/if}

		<!-- Stats Grid -->
		<div class="grid grid-cols-1 gap-6 md:grid-cols-2 lg:grid-cols-3">
			{#if authState.user?.type === 'admin'}
			<!-- User stats card -->
			<div
				class="group flex flex-col justify-between rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md transition-all duration-300 hover:border-orange-500/30 hover:shadow-xl hover:shadow-orange-500/5"
			>
				<div class="flex flex-col gap-4">
					<div class="flex items-center justify-between">
						<span class="text-xs font-bold tracking-wider text-[#89898b] uppercase"
							>User Population</span
						>
						<div
							class="flex h-10 w-10 items-center justify-center rounded-xl bg-orange-600/10 text-orange-500 transition-transform duration-300 group-hover:scale-110"
						>
							<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
								<path
									stroke-linecap="round"
									stroke-linejoin="round"
									stroke-width="2"
									d="M12 4.354a4 4 0 110 5.292M15 21H3v-1a6 6 0 0112 0v1zm0 0h6v-1a6 6 0 00-9-5.197M13 7a4 4 0 11-8 0 4 4 0 018 0z"
								></path>
							</svg>
						</div>
					</div>
					<div class="flex items-baseline gap-2">
						<span class="text-4xl font-extrabold tracking-tight text-white">{stats.totalUsers}</span
						>
						<span class="text-xs text-[#89898b] font-medium">total registered</span>
					</div>
				</div>

				<!-- Split stats -->
				<div class="mt-6 flex flex-col gap-3.5 border-t border-[#333334] pt-4 text-xs font-semibold">
					<div class="flex flex-col gap-1.5">
						<div class="flex justify-between text-[#89898b]">
							<span>Students</span>
							<span class="text-white">{stats.students}</span>
						</div>
						<div class="h-1.5 w-full overflow-hidden rounded-full bg-[#2a2a2b]">
							<div
								class="h-full bg-orange-500 transition-all duration-500"
								style="width: {stats.totalUsers ? (stats.students / stats.totalUsers) * 100 : 0}%"
							></div>
						</div>
					</div>

					<div class="flex flex-col gap-1.5">
						<div class="flex justify-between text-[#89898b]">
							<span>Problem Setters</span>
							<span class="text-white">{stats.problemSetters}</span>
						</div>
						<div class="h-1.5 w-full overflow-hidden rounded-full bg-[#2a2a2b]">
							<div
								class="h-full bg-blue-500 transition-all duration-500"
								style="width: {stats.totalUsers ? (stats.problemSetters / stats.totalUsers) * 100 : 0}%"
							></div>
						</div>
					</div>

					<div class="flex flex-col gap-1.5">
						<div class="flex justify-between text-[#89898b]">
							<span>Admins</span>
							<span class="text-white">{stats.admins}</span>
						</div>
						<div class="h-1.5 w-full overflow-hidden rounded-full bg-[#2a2a2b]">
							<div
								class="h-full bg-red-500 transition-all duration-500"
								style="width: {stats.totalUsers ? (stats.admins / stats.totalUsers) * 100 : 0}%"
							></div>
						</div>
					</div>
				</div>
			</div>
			{/if}

			<!-- Problem stats card -->
			<div
				class="group flex flex-col justify-between rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md transition-all duration-300 hover:border-orange-500/30 hover:shadow-xl hover:shadow-orange-500/5"
			>
				<div class="flex flex-col gap-4">
					<div class="flex items-center justify-between">
						<span class="text-xs font-bold tracking-wider text-[#89898b] uppercase"
							>Problem Repository</span
						>
						<div
							class="flex h-10 w-10 items-center justify-center rounded-xl bg-orange-600/10 text-orange-500 transition-transform duration-300 group-hover:scale-110"
						>
							<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
								<path
									stroke-linecap="round"
									stroke-linejoin="round"
									stroke-width="2"
									d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2m-3 7h3m-3 4h3m-6-4h.01M9 16h.01"
								></path>
							</svg>
						</div>
					</div>
					<div class="flex items-baseline gap-2">
						<span class="text-4xl font-extrabold tracking-tight text-white"
							>{stats.publishedProblems + stats.pendingProblems + stats.draftProblems}</span
						>
						<span class="text-xs text-[#89898b] font-medium">total problems</span>
					</div>
				</div>

				<!-- Split stats -->
				<div class="mt-6 flex flex-col gap-3.5 border-t border-[#333334] pt-4 text-xs font-semibold">
					<div class="flex flex-col gap-1.5">
						<div class="flex justify-between text-[#89898b]">
							<span>Published</span>
							<span class="text-emerald-400">{stats.publishedProblems}</span>
						</div>
						<div class="h-1.5 w-full overflow-hidden rounded-full bg-[#2a2a2b]">
							<div
								class="h-full bg-emerald-500 transition-all duration-500"
								style="width: {(stats.publishedProblems + stats.pendingProblems + stats.draftProblems) ? (stats.publishedProblems / (stats.publishedProblems + stats.pendingProblems + stats.draftProblems)) * 100 : 0}%"
							></div>
						</div>
					</div>

					<div class="flex flex-col gap-1.5">
						<div class="flex justify-between text-[#89898b]">
							<span>Pending Approval</span>
							<span class="text-yellow-500">{stats.pendingProblems}</span>
						</div>
						<div class="h-1.5 w-full overflow-hidden rounded-full bg-[#2a2a2b]">
							<div
								class="h-full bg-yellow-500 transition-all duration-500"
								style="width: {(stats.publishedProblems + stats.pendingProblems + stats.draftProblems) ? (stats.pendingProblems / (stats.publishedProblems + stats.pendingProblems + stats.draftProblems)) * 100 : 0}%"
							></div>
						</div>
					</div>

					<div class="flex flex-col gap-1.5">
						<div class="flex justify-between text-[#89898b]">
							<span>Drafts</span>
							<span class="text-[#89898b]">{stats.draftProblems}</span>
						</div>
						<div class="h-1.5 w-full overflow-hidden rounded-full bg-[#2a2a2b]">
							<div
								class="h-full bg-[#5f5f61] transition-all duration-500"
								style="width: {(stats.publishedProblems + stats.pendingProblems + stats.draftProblems) ? (stats.draftProblems / (stats.publishedProblems + stats.pendingProblems + stats.draftProblems)) * 100 : 0}%"
							></div>
						</div>
					</div>
				</div>
			</div>

			<!-- Verification stats card -->
			<div
				class="group flex flex-col justify-between rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md transition-all duration-300 hover:border-orange-500/30 hover:shadow-xl hover:shadow-orange-500/5"
			>
				<div class="flex flex-col gap-4">
					<div class="flex items-center justify-between">
						<span class="text-xs font-bold tracking-wider text-[#89898b] uppercase"
							>Action Center</span
						>
						<div
							class="flex h-10 w-10 items-center justify-center rounded-xl bg-orange-600/10 text-orange-500 transition-transform duration-300 group-hover:scale-110"
						>
							<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
								<path
									stroke-linecap="round"
									stroke-linejoin="round"
									stroke-width="2"
									d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z"
								></path>
							</svg>
						</div>
					</div>
					<div class="flex items-baseline gap-2">
						<span class="text-4xl font-extrabold tracking-tight text-white"
							>{stats.pendingVerifications}</span
						>
						<span class="text-xs text-[#89898b] font-medium">pending manual verifications</span>
					</div>
				</div>

				<!-- Review Action shortcut -->
				<div class="mt-6 border-t border-[#333334] pt-4">
					<a
						href="/dashboard/users?tab=verifications"
						class="flex items-center justify-center gap-2 rounded-xl bg-[#f97738]/10 py-2.5 text-xs font-bold text-[#f97738] transition-all duration-200 hover:bg-[#f97738] hover:text-white"
					>
						Review Verifications
						<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path
								stroke-linecap="round"
								stroke-linejoin="round"
								stroke-width="2.5"
								d="M9 5l7 7-7 7"
							></path>
						</svg>
					</a>
				</div>
			</div>
		</div>
	{/if}
</div>

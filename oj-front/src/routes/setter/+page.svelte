<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api';
	import { authState } from '$lib/api/auth.svelte';
	import { Heading, Button, ButtonKind, TextInput, Paginator, StateMessageBox } from '$lib/components';
	import { goto } from '$app/navigation';

	// Stats
	let stats = $state({
		published: 0,
		pending: 0,
		draft: 0,
		loading: true
	});

	// Problem List State
	type ProblemStatus = 'draft' | 'pending' | 'published';
	let activeTab = $state<ProblemStatus>('draft');
	let problems = $state<any[]>([]);
	let totalProblems = $state(0);
	let currentPage = $state(1);
	const limit = 10;
	let loadingProblems = $state(false);
	let listError = $state('');

	// Client-side search within the loaded table
	let searchQuery = $state('');

	// Collaborator Modal State
	let showCollabModal = $state(false);
	let selectedProblem = $state<any | null>(null);
	let loadingCollabs = $state(false);
	let problemCollaborators = $state<any[]>([]);
	let userSearchQuery = $state('');
	let searchedUsers = $state<any[]>([]);
	let searchingUsers = $state(false);
	let isCurrentUserLead = $derived.by(() => {
		if (!selectedProblem || !authState.user) return false;
		if (authState.user.type === 'admin') return true; // Admins always have lead privileges
		const match = problemCollaborators.find((c) => c.user_id === authState.user?.id);
		return match ? match.lead : false;
	});
	let modalError = $state('');

	// Toast State
	let toastMessage = $state('');
	let toastType = $state<'success' | 'error'>('success');
	function showToast(msg: string, type: 'success' | 'error' = 'success') {
		toastMessage = msg;
		toastType = type;
		setTimeout(() => {
			if (toastMessage === msg) toastMessage = '';
		}, 4000);
	}

	async function loadStats() {
		try {
			const [pubRes, pendRes, draftRes] = await Promise.all([
				api.GET('/v1/problems', { params: { query: { status: 'published', limit: 1 } } }),
				api.GET('/v1/problems', { params: { query: { status: 'pending', limit: 1 } } }),
				api.GET('/v1/problems', { params: { query: { status: 'draft', limit: 1 } } })
			]);

			if (pubRes.data?.success) stats.published = pubRes.data.data?.total || 0;
			if (pendRes.data?.success) stats.pending = pendRes.data.data?.total || 0;
			if (draftRes.data?.success) stats.draft = draftRes.data.data?.total || 0;
		} catch (err) {
			console.error('Failed to load stats', err);
		} finally {
			stats.loading = false;
		}
	}

	async function loadProblems() {
		loadingProblems = true;
		listError = '';
		try {
			const res = await api.GET('/v1/problems', {
				params: {
					query: {
						status: activeTab,
						page: currentPage,
						limit: limit
					}
				}
			});

			if (res.error) {
				listError = res.error.error?.message || 'Failed to fetch problems.';
			} else if (res.data?.success && res.data.data) {
				problems = res.data.data.problems || [];
				totalProblems = res.data.data.total || 0;
			}
		} catch (err) {
			console.error(err);
			listError = 'Could not establish connection to the backend server.';
		} finally {
			loadingProblems = false;
		}
	}

	// Trigger load when tab or page changes
	$effect(() => {
		loadProblems();
	});

	// Handle Tab click
	function setTab(tab: ProblemStatus) {
		activeTab = tab;
		currentPage = 1;
	}

	// Dynamic calculation of pages
	let totalPages = $derived(Math.max(1, Math.ceil(totalProblems / limit)));

	// Filtered problems list (client-side matching by title or tags)
	let filteredProblems = $derived(
		problems.filter((p) => {
			const term = searchQuery.toLowerCase().trim();
			if (!term) return true;
			return (
				p.title.toLowerCase().includes(term) ||
				(p.tags && p.tags.some((t: string) => t.toLowerCase().includes(term)))
			);
		})
	);

	// Collaborators logic
	async function openCollaborators(problem: any) {
		selectedProblem = problem;
		showCollabModal = true;
		loadingCollabs = true;
		modalError = '';
		problemCollaborators = [];
		userSearchQuery = '';
		searchedUsers = [];

		try {
			const res = await api.GET('/v1/problems/{id}', {
				params: {
					path: { id: problem.id }
				}
			});

			if (res.data?.success && res.data.data) {
				problemCollaborators = res.data.data.collaborators || [];
			} else {
				modalError = res.error?.error?.message || 'Failed to load collaborators.';
			}
		} catch (err) {
			console.error(err);
			modalError = 'Error fetching collaborators.';
		} finally {
			loadingCollabs = false;
		}
	}

	async function searchUsers(q: string) {
		if (!q.trim()) {
			searchedUsers = [];
			return;
		}
		searchingUsers = true;
		try {
			const res = await api.GET('/v1/users', {
				params: {
					query: {
						q: q,
						limit: 10
					}
				}
			});
			if (res.data?.success && res.data.data) {
				// Filter out users who are already collaborators and student users
				const currentIds = new Set(problemCollaborators.map((c) => c.user_id));
				searchedUsers = (res.data.data.users || []).filter(
					(u) => !currentIds.has(u.id) && u.type !== 'student'
				);
			}
		} catch (err) {
			console.error(err);
		} finally {
			searchingUsers = false;
		}
	}

	// Trigger search reactively
	$effect(() => {
		searchUsers(userSearchQuery);
	});

	async function addCollaborator(userId: string, username: string) {
		if (!selectedProblem) return;
		modalError = '';
		try {
			const res = await api.POST('/v1/problems/{id}/collaborators', {
				params: {
					path: { id: selectedProblem.id }
				},
				body: {
					user_id: userId
				}
			});

			if (res.data?.success) {
				showToast(`Added @${username} as collaborator!`, 'success');
				userSearchQuery = '';
				searchedUsers = [];
				// Reload collaborators list
				openCollaborators(selectedProblem);
			} else {
				modalError = res.error?.error?.message || 'Failed to add collaborator.';
			}
		} catch (err) {
			console.error(err);
			modalError = 'Network error adding collaborator.';
		}
	}

	async function removeCollaborator(userId: string, username: string) {
		if (!selectedProblem) return;
		if (!confirm(`Are you sure you want to remove @${username} from collaborators?`)) return;
		modalError = '';
		try {
			const res = await api.DELETE('/v1/problems/{id}/collaborators/{user_id}', {
				params: {
					path: { id: selectedProblem.id, user_id: userId }
				}
			});

			if (res.data?.success) {
				showToast(`Removed @${username} from collaborators.`, 'success');
				// Reload collaborators list
				openCollaborators(selectedProblem);
			} else {
				modalError = res.error?.error?.message || 'Failed to remove collaborator.';
			}
		} catch (err) {
			console.error(err);
			modalError = 'Network error removing collaborator.';
		}
	}

	async function transferLead(userId: string, username: string) {
		if (!selectedProblem) return;
		if (!confirm(`Are you sure you want to transfer Lead ownership to @${username}? This action will demote your status on this problem.`)) return;
		modalError = '';
		try {
			const res = await api.PUT('/v1/problems/{id}/lead', {
				params: {
					path: { id: selectedProblem.id }
				},
				body: {
					user_id: userId
				}
			});

			if (res.data?.success) {
				showToast(`Transferred Lead ownership to @${username}.`, 'success');
				// Reload collaborators list
				openCollaborators(selectedProblem);
			} else {
				modalError = res.error?.error?.message || 'Failed to transfer Lead.';
			}
		} catch (err) {
			console.error(err);
			modalError = 'Network error transferring Lead.';
		}
	}

	async function deleteProblem(problemId: string, title: string) {
		if (!confirm(`Are you sure you want to delete problem "${title}"? This action cannot be undone.`)) return;
		try {
			const res = await api.DELETE('/v1/problems/{id}', {
				params: {
					path: { id: problemId }
				}
			});

			if (res.data?.success) {
				showToast(`Successfully deleted "${title}".`, 'success');
				loadStats();
				loadProblems();
			} else {
				showToast(res.error?.error?.message || 'Failed to delete problem.', 'error');
			}
		} catch (err) {
			console.error(err);
			showToast('Network error deleting problem.', 'error');
		}
	}

	onMount(() => {
		loadStats();
	});
</script>

<svelte:head>
	<title>Setter Workspace | SUST Online Judge</title>
</svelte:head>

<!-- Toast notification overlay -->
{#if toastMessage}
	<div
		class="fixed top-6 right-6 z-[99999] flex items-center gap-3 rounded-xl border px-5 py-3.5 shadow-2xl backdrop-blur-md transition-all duration-300 animate-slide-in
		{toastType === 'success'
			? 'border-emerald-500/20 bg-emerald-950/70 text-emerald-300'
			: 'border-red-500/20 bg-red-950/70 text-red-300'}"
	>
		{#if toastType === 'success'}
			<svg class="h-5 w-5 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24">
				<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z"></path>
			</svg>
		{:else}
			<svg class="h-5 w-5 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24">
				<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M10 14l2-2m0 0l2-2m-2 2l-2-2m2 2l2 2m7-2a9 9 0 11-18 0 9 9 0 0118 0z"></path>
			</svg>
		{/if}
		<span class="text-sm font-semibold tracking-tight">{toastMessage}</span>
	</div>
{/if}

<div class="flex flex-col gap-8 font-sans">
	<!-- Top Title Area -->
	<div class="flex items-center justify-between border-b border-[#2a2a2b] pb-6">
		<div class="flex flex-col gap-1.5">
			<Heading level="1" class="text-3xl font-extrabold tracking-tight text-white bg-gradient-to-r from-white to-[#aaaaad] bg-clip-text text-transparent">Problem Setter Dashboard</Heading>
			<p class="text-sm text-[#89898b]">Compose and refine tasks. Form teams to co-author competitive programming problems.</p>
		</div>
		<Button
			type="button"
			kind={ButtonKind.PRIMARY}
			onclick={() => goto('/draft')}
			class="shadow-lg shadow-orange-500/10"
		>
			<span class="flex items-center gap-2">
				<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
					<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2.5" d="M12 4v16m8-8H4"></path>
				</svg>
				Create Problem
			</span>
		</Button>
	</div>

	<!-- Stats Grid -->
	{#if stats.loading}
		<div class="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3">
			{#each Array(3) as _}
				<div class="h-32 animate-pulse rounded-2xl border border-[#333334] bg-[#161617]/50"></div>
			{/each}
		</div>
	{:else}
		<div class="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3">
			<div class="group flex flex-col gap-3 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md transition-all duration-300 hover:border-orange-500/30 hover:shadow-xl hover:shadow-orange-500/5">
				<div class="flex items-center justify-between">
					<span class="text-xs font-bold tracking-wider text-[#89898b] uppercase">Total Authored</span>
					<div class="flex h-9 w-9 items-center justify-center rounded-xl bg-orange-600/10 text-orange-500">
						<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2"></path>
						</svg>
					</div>
				</div>
				<div class="flex items-baseline gap-2">
					<span class="text-3xl font-extrabold tracking-tight text-white">{stats.published + stats.pending + stats.draft}</span>
					<span class="text-xs font-semibold text-[#89898b]">problems</span>
				</div>
			</div>

			<div class="group flex flex-col gap-3 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md transition-all duration-300 hover:border-emerald-500/30 hover:shadow-xl hover:shadow-emerald-500/5">
				<div class="flex items-center justify-between">
					<span class="text-xs font-bold tracking-wider text-[#89898b] uppercase">Published</span>
					<div class="flex h-9 w-9 items-center justify-center rounded-xl bg-emerald-600/10 text-emerald-400">
						<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z"></path>
						</svg>
					</div>
				</div>
				<div class="flex items-baseline gap-2">
					<span class="text-3xl font-extrabold tracking-tight text-white">{stats.published}</span>
					<span class="text-xs font-semibold text-[#89898b]">live in list</span>
				</div>
			</div>

			<div class="group flex flex-col gap-3 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md transition-all duration-300 hover:border-yellow-500/30 hover:shadow-xl hover:shadow-yellow-500/5">
				<div class="flex items-center justify-between">
					<span class="text-xs font-bold tracking-wider text-[#89898b] uppercase">Work In Progress</span>
					<div class="flex h-9 w-9 items-center justify-center rounded-xl bg-yellow-600/10 text-yellow-500">
						<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 6.253v13m0-13C10.832 5.477 9.246 5 7.5 5S4.168 5.477 3 6.253v13C4.168 18.477 5.754 18 7.5 18s3.332.477 4.5 1.253m0-13C13.168 5.477 14.754 5 16.5 5c1.747 0 3.332.477 4.5 1.253v13C19.832 18.477 18.247 18 16.5 18c-1.746 0-3.332.477-4.5 1.253"></path>
						</svg>
					</div>
				</div>
				<div class="flex items-baseline gap-2.5">
					<span class="text-3xl font-extrabold tracking-tight text-white">{stats.pending + stats.draft}</span>
					<span class="text-xs font-semibold text-[#89898b]">({stats.pending} pending, {stats.draft} drafts)</span>
				</div>
			</div>
		</div>
	{/if}

	<!-- Problem Repository Area -->
	<div class="flex flex-col gap-5 rounded-2xl border border-[#333334] bg-[#161617]/40 p-6 backdrop-blur-md">
		<!-- Filter + Search Bar -->
		<div class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
			<!-- Status Tabs -->
			<div class="flex overflow-hidden rounded-xl border border-[#2a2a2b] bg-[#1b1b1c] p-1 font-semibold text-xs text-[#89898b]">
				<button
					type="button"
					onclick={() => setTab('draft')}
					class="rounded-lg px-4.5 py-2 transition-all duration-200 cursor-pointer {activeTab === 'draft' ? 'bg-[#f97738] text-white shadow-sm' : 'hover:text-white hover:bg-[#232324]'}"
				>
					Drafts
				</button>
				<button
					type="button"
					onclick={() => setTab('pending')}
					class="rounded-lg px-4.5 py-2 transition-all duration-200 cursor-pointer {activeTab === 'pending' ? 'bg-[#f97738] text-white shadow-sm' : 'hover:text-white hover:bg-[#232324]'}"
				>
					Pending Approval
				</button>
				<button
					type="button"
					onclick={() => setTab('published')}
					class="rounded-lg px-4.5 py-2 transition-all duration-200 cursor-pointer {activeTab === 'published' ? 'bg-[#f97738] text-white shadow-sm' : 'hover:text-white hover:bg-[#232324]'}"
				>
					Published
				</button>
			</div>

			<!-- Search -->
			<div class="w-full max-w-xs">
				<TextInput
					name="search_query"
					placeholder="Search by title or tag..."
					bind:value={searchQuery}
					class="py-2 text-xs"
				/>
			</div>
		</div>

		<!-- Table -->
		<div class="relative overflow-x-auto rounded-xl border border-[#2a2a2b] bg-[#101010]/55">
			{#if loadingProblems}
				<div class="flex h-64 flex-col items-center justify-center gap-3">
					<svg class="h-8 w-8 animate-spin text-orange-500" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24">
						<circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
						<path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
					</svg>
					<span class="text-xs text-[#89898b] font-medium">Fetching problems list...</span>
				</div>
			{:else if listError}
				<div class="p-6">
					<StateMessageBox class="py-12 rounded-xl bg-[#1b1b1c]/40 border border-dashed border-[#333334]">
						<span>{listError}</span>
					</StateMessageBox>
				</div>
			{:else if filteredProblems.length === 0}
				<div class="flex h-64 flex-col items-center justify-center text-center p-6">
					<svg class="mb-3 h-10 w-10 text-[#444]" fill="none" stroke="currentColor" viewBox="0 0 24 24">
						<path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M9.172 16.172a4 4 0 015.656 0M9 10h.01M15 10h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"></path>
					</svg>
					<p class="text-sm font-semibold text-[#89898b]">No problems found</p>
					<p class="mt-1 text-xs text-[#5f5f61]">Try adjusting your search filters or write a new task.</p>
				</div>
			{:else}
				<table class="w-full text-left text-xs font-medium text-white border-collapse">
					<thead class="border-b border-[#2a2a2b] bg-[#1b1b1c]/30 text-[#89898b] uppercase tracking-wider text-[10px]">
						<tr>
							<th class="px-6 py-4">Title</th>
							<th class="px-6 py-4">Constraints</th>
							<th class="px-6 py-4">Tags</th>
							<th class="px-6 py-4">Last Updated</th>
							<th class="px-6 py-4 text-right">Actions</th>
						</tr>
					</thead>
					<tbody class="divide-y divide-[#2a2a2b]">
						{#each filteredProblems as problem}
							<tr class="hover:bg-[#1b1b1c]/20 transition-colors">
								<td class="px-6 py-4 font-bold text-white max-w-[240px] truncate">
									{problem.title}
								</td>
								<td class="px-6 py-4 text-[#89898b]">
									<div class="flex flex-col gap-0.5">
										<span>Time: {problem.time_limit}s</span>
										<span>Memory: {problem.memory_limit}MB</span>
									</div>
								</td>
								<td class="px-6 py-4">
									<div class="flex flex-wrap gap-1.5 max-w-[200px]">
										{#if problem.tags && problem.tags.length > 0}
											{#each problem.tags as tag}
												<span class="rounded bg-[#232324] border border-[#2a2a2b] px-2 py-0.5 text-[10px] text-[#aaaaad]">
													{tag}
												</span>
											{/each}
										{:else}
											<span class="text-[#5f5f61] font-normal italic">None</span>
										{/if}
									</div>
								</td>
								<td class="px-6 py-4 text-[#89898b]">
									{new Date(problem.updated_at).toLocaleDateString(undefined, {
										month: 'short',
										day: 'numeric',
										year: 'numeric'
									})}
								</td>
								<td class="px-6 py-4 text-right">
									<div class="flex items-center justify-end gap-3.5">
										<button
											type="button"
											onclick={() => openCollaborators(problem)}
											class="flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-xs text-[#f97738] bg-[#f97738]/5 border border-[#f97738]/10 transition-colors hover:bg-[#f97738] hover:text-white cursor-pointer font-bold"
										>
											<svg class="h-3.5 w-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
												<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 4.354a4 4 0 110 5.292M15 21H3v-1a6 6 0 0112 0v1zm0 0h6v-1a6 6 0 00-9-5.197M13 7a4 4 0 11-8 0 4 4 0 018 0z"></path>
											</svg>
											Collaborators
										</button>
										<a
											href="/draft?id={problem.id}"
											class="flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-xs text-[#aaaaad] bg-[#232324] border border-[#2a2a2b] transition-all hover:text-white hover:bg-[#2e2e2f]"
										>
											<svg class="h-3.5 w-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
												<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z"></path>
											</svg>
											Edit
										</a>
										{#if activeTab === 'draft'}
											<button
												type="button"
												onclick={() => deleteProblem(problem.id, problem.title)}
												class="rounded-lg p-1.5 text-red-400 bg-red-950/10 border border-red-500/10 hover:bg-red-500 hover:text-white transition-colors cursor-pointer"
												aria-label="Delete Problem"
											>
												<svg class="h-3.5 w-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
													<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16"></path>
												</svg>
											</button>
										{/if}
									</div>
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			{/if}
		</div>

		<!-- Pagination -->
		{#if totalPages > 1}
			<div class="mt-4 flex justify-center">
				<Paginator bind:current={currentPage} end={totalPages} />
			</div>
		{/if}
	</div>
</div>

<!-- Collaborator Management Modal -->
{#if showCollabModal}
	<div class="fixed inset-0 z-[10000] flex items-center justify-center bg-black/60 backdrop-blur-sm">
		<div class="relative flex w-full max-w-lg flex-col rounded-2xl border border-[#333334] bg-[#1b1b1c] shadow-2xl p-6 transition-all duration-300 font-sans">
			<!-- Header -->
			<div class="flex items-center justify-between border-b border-[#2a2a2b] pb-4">
				<div class="flex flex-col gap-1">
					<span class="text-xs font-bold text-orange-500 uppercase tracking-wide">Collaborators</span>
					<span class="text-sm font-bold text-white max-w-[340px] truncate">{selectedProblem?.title}</span>
				</div>
				<button
					type="button"
					onclick={() => (showCollabModal = false)}
					class="rounded-lg p-1.5 text-[#89898b] hover:bg-[#2a2a2b] hover:text-white transition-colors cursor-pointer"
					aria-label="Close modal"
				>
					<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
						<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"></path>
					</svg>
				</button>
			</div>

			<!-- Error message inside modal -->
			{#if modalError}
				<div class="mt-4 rounded-lg border border-red-500/20 bg-red-950/30 px-3 py-2 text-xs font-medium text-red-400">
					{modalError}
				</div>
			{/if}

			<!-- Modal Body -->
			<div class="my-5 flex flex-col gap-4 overflow-y-auto max-h-[360px]">
				{#if loadingCollabs}
					<div class="flex h-32 flex-col items-center justify-center gap-2">
						<svg class="h-6 w-6 animate-spin text-orange-500" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24">
							<circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
							<path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
						</svg>
						<span class="text-xs text-[#89898b]">Loading collaborators...</span>
					</div>
				{:else}
					<!-- Collaborators List -->
					<div class="flex flex-col gap-2">
						<span class="text-[11px] font-bold text-[#89898b] uppercase tracking-wider">Current Team</span>
						<div class="flex flex-col gap-2">
							{#each problemCollaborators as collab}
								<div class="flex items-center justify-between rounded-xl border border-[#2a2a2b] bg-[#101010]/40 px-3.5 py-2.5">
									<div class="flex items-center gap-3">
										<div class="flex h-8 w-8 items-center justify-center rounded-lg bg-gradient-to-br from-orange-400 to-orange-600 text-xs font-bold text-black">
											{collab.username.slice(0, 2).toUpperCase()}
										</div>
										<div class="flex flex-col">
											<div class="flex items-center gap-2">
												<span class="text-xs font-bold text-white">{collab.full_name || collab.username}</span>
												{#if collab.lead}
													<span class="rounded-full bg-orange-500/10 border border-orange-500/25 px-2 py-0.5 text-[8px] font-extrabold text-orange-500 uppercase tracking-widest">Lead</span>
												{/if}
											</div>
											<span class="text-[10px] text-[#89898b]">@{collab.username}</span>
										</div>
									</div>

									<!-- Actions if Lead -->
									{#if isCurrentUserLead && !collab.lead}
										<div class="flex items-center gap-2">
											<button
												type="button"
												onclick={() => transferLead(collab.user_id, collab.username)}
												class="rounded bg-orange-600/10 px-2 py-1 text-[10px] font-bold text-orange-400 hover:bg-[#f97738] hover:text-white transition-colors cursor-pointer"
											>
												Transfer Lead
											</button>
											<button
												type="button"
												onclick={() => removeCollaborator(collab.user_id, collab.username)}
												class="rounded bg-red-950/20 p-1 text-red-400 hover:bg-red-500 hover:text-white transition-colors cursor-pointer"
												aria-label="Remove collaborator"
											>
												<svg class="h-3.5 w-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
													<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7"></path>
												</svg>
											</button>
										</div>
									{/if}
								</div>
							{/each}
						</div>
					</div>

					<!-- Add Collaborators section (Lead only) -->
					{#if isCurrentUserLead}
						<div class="mt-4 flex flex-col gap-2">
							<span class="text-[11px] font-bold text-[#89898b] uppercase tracking-wider">Add Collaborator</span>
							<TextInput
								name="user_search"
								placeholder="Search user by username or full name..."
								bind:value={userSearchQuery}
								class="py-2 text-xs"
							/>

							{#if searchingUsers}
								<div class="flex items-center justify-center py-2">
									<svg class="h-4 w-4 animate-spin text-orange-500" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24">
										<circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
										<path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
									</svg>
								</div>
							{:else if userSearchQuery.trim() && searchedUsers.length === 0}
								<span class="py-2 text-center text-[11px] text-[#5f5f61] italic">No potential team members found.</span>
							{:else if searchedUsers.length > 0}
								<div class="mt-1 flex flex-col gap-1.5 rounded-xl border border-[#2a2a2b] bg-[#101010]/35 p-2 max-h-[160px] overflow-y-auto">
									{#each searchedUsers as user}
										<div class="flex items-center justify-between rounded-lg px-2.5 py-1.5 hover:bg-[#1b1b1c]">
											<div class="flex flex-col">
												<span class="text-xs font-bold text-white">{user.full_name}</span>
												<span class="text-[10px] text-[#89898b]">@{user.username} ({user.type})</span>
											</div>
											<button
												type="button"
												onclick={() => addCollaborator(user.id, user.username)}
												class="rounded bg-[#f97738] px-2.5 py-1 text-[10px] font-extrabold text-white hover:bg-orange-600 transition-colors cursor-pointer"
											>
												Add
											</button>
										</div>
									{/each}
								</div>
							{/if}
						</div>
					{/if}
				{/if}
			</div>

			<!-- Footer close -->
			<div class="flex justify-end border-t border-[#2a2a2b] pt-4">
				<Button
					type="button"
					kind={ButtonKind.PRIMARY}
					onclick={() => (showCollabModal = false)}
					class="px-5 py-1.5 text-xs font-bold"
				>
					Close
				</Button>
			</div>
		</div>
	</div>
{/if}

<style>
	/* Custom toast animation */
	@keyframes slideIn {
		from {
			transform: translateY(-20px);
			opacity: 0;
		}
		to {
			transform: translateY(0);
			opacity: 1;
		}
	}
	:global(.animate-slide-in) {
		animation: slideIn 0.3s cubic-bezier(0.16, 1, 0.3, 1) forwards;
	}
</style>

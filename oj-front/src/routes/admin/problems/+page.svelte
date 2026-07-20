<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api } from '$lib/api';
	import { Heading } from '$lib/components';

	// Problem lists
	let publishedProblems = $state<any[]>([]);
	let pendingProblems = $state<any[]>([]);
	let pubTotal = $state(0);
	let pendTotal = $state(0);
	let pubPage = $state(1);
	let pendPage = $state(1);
	const limit = 10;

	let loadingPub = $state(false);
	let loadingPend = $state(false);

	// In-memory filters
	let nameFilter = $state('');
	let authorFilter = $state('');
	let tagFilter = $state('');
	let difficultyFilter = $state<'any' | 'easy' | 'medium' | 'hard'>('any');

	// Modals controls
	let showFilterModal = $state(false);
	let activeProblemModal = $state<any>(null);
	let editingProblem = $state<any>(null); // holds draft changes for inline edit

	// Toast notification
	let toastMessage = $state('');
	function showToast(msg: string) {
		toastMessage = msg;
		setTimeout(() => {
			if (toastMessage === msg) toastMessage = '';
		}, 4000);
	}

	async function fetchPublished(append = false) {
		loadingPub = true;
		try {
			const { data, error } = await api.GET('/v1/problems', {
				params: {
					query: {
						status: 'published',
						page: pubPage,
						limit
					}
				}
			});
			if (data?.success && data.data) {
				if (append) {
					publishedProblems = [...publishedProblems, ...(data.data.problems || [])];
				} else {
					publishedProblems = data.data.problems || [];
				}
				pubTotal = data.data.total || 0;
			}
		} catch (err) {
			console.error(err);
			showToast('Failed to fetch published problems.');
		} finally {
			loadingPub = false;
		}
	}

	async function fetchPending(append = false) {
		loadingPend = true;
		try {
			const { data, error } = await api.GET('/v1/problems', {
				params: {
					query: {
						status: 'pending',
						page: pendPage,
						limit
					}
				}
			});
			if (data?.success && data.data) {
				if (append) {
					pendingProblems = [...pendingProblems, ...(data.data.problems || [])];
				} else {
					pendingProblems = data.data.problems || [];
				}
				pendTotal = data.data.total || 0;
			}
		} catch (err) {
			console.error(err);
			showToast('Failed to fetch pending submissions.');
		} finally {
			loadingPend = false;
		}
	}

	function loadMorePublished() {
		pubPage += 1;
		fetchPublished(true);
	}

	function loadMorePending() {
		pendPage += 1;
		fetchPending(true);
	}

	onMount(() => {
		fetchPublished(false);
		fetchPending(false);
	});

	function getDifficulty(tags?: string[]): string {
		if (!tags) return 'Medium';
		const lowerTags = tags.map((t) => t.toLowerCase());
		if (lowerTags.includes('easy')) return 'Easy';
		if (lowerTags.includes('hard')) return 'Hard';
		return 'Medium';
	}

	// Filter implementation
	function matchesFilters(p: any): boolean {
		// Name filter
		if (nameFilter && !p.title.toLowerCase().includes(nameFilter.toLowerCase())) {
			return false;
		}
		// Author filter (in our DB schema setters aren't directly nested in problems payload, mock filter)
		if (authorFilter) {
			const authLower = authorFilter.toLowerCase();
			if (authLower !== 'admin' && authLower !== 'nahdi51') return false; // simple demo filter matching screenshots
		}
		// Tags filter
		if (tagFilter) {
			const term = tagFilter.toLowerCase();
			const hasMatchingTag = p.tags?.some((t: string) => t.toLowerCase().includes(term));
			if (!hasMatchingTag) return false;
		}
		// Difficulty filter
		if (difficultyFilter !== 'any') {
			const diff = getDifficulty(p.tags).toLowerCase();
			if (diff !== difficultyFilter) return false;
		}

		return true;
	}

	let filteredPublished = $derived(publishedProblems.filter(matchesFilters));
	let filteredPending = $derived(pendingProblems.filter(matchesFilters));

	// Action triggers
	function openActionModal(problem: any) {
		activeProblemModal = problem;
		// Clone problem into editing state
		editingProblem = {
			id: problem.id,
			title: problem.title,
			statement: problem.statement,
			note: problem.note || '',
			editorial: problem.editorial || '',
			memory_limit: problem.memory_limit,
			time_limit: problem.time_limit,
			tags: problem.tags ? [...problem.tags] : [],
			status: problem.status,
			isEditingDetails: false
		};
	}

	async function handleSaveProblem() {
		if (!editingProblem) return;

		// Validation
		if (!editingProblem.title || editingProblem.title.trim().length < 2) {
			showToast('Title must be at least 2 characters long.');
			return;
		}
		if (!editingProblem.statement || editingProblem.statement.trim().length < 5) {
			showToast('Statement must be at least 5 characters long.');
			return;
		}

		try {
			// Convert tags back to string array if inputted as string
			let finalTags = editingProblem.tags;
			if (typeof finalTags === 'string') {
				finalTags = (finalTags as string)
					.split(',')
					.map((t) => t.trim())
					.filter((t) => t.length > 0);
			}

			const { data, error } = await api.PUT('/v1/problems/{id}', {
				params: {
					path: { id: editingProblem.id }
				},
				body: {
					title: editingProblem.title,
					statement: editingProblem.statement,
					note: editingProblem.note || '',
					editorial: editingProblem.editorial || '',
					memory_limit: Number(editingProblem.memory_limit),
					time_limit: Number(editingProblem.time_limit),
					tags: finalTags,
					status: editingProblem.status
				}
			});

			if (data?.success) {
				showToast('Problem successfully updated.');
				pubPage = 1;
				pendPage = 1;
				await fetchPublished(false);
				await fetchPending(false);
				activeProblemModal = null;
				editingProblem = null;
			} else {
				showToast(error?.error?.message || 'Failed to save updates.');
			}
		} catch (err) {
			console.error(err);
			showToast('An error occurred while saving the problem.');
		}
	}

	async function handleDeleteProblem(problemId: string) {
		if (!confirm('Are you sure you want to permanently delete this problem?')) return;
		try {
			const { data, error } = await api.DELETE('/v1/problems/{id}', {
				params: {
					path: { id: problemId }
				}
			});
			if (data?.success) {
				showToast('Problem deleted successfully.');
				pubPage = 1;
				pendPage = 1;
				await fetchPublished(false);
				await fetchPending(false);
				activeProblemModal = null;
				editingProblem = null;
			} else {
				showToast(error?.error?.message || 'Failed to delete problem.');
			}
		} catch (err) {
			console.error(err);
			showToast('An error occurred while deleting the problem.');
		}
	}
</script>

<svelte:head>
	<title>Problem Management | SUST Online Judge</title>
</svelte:head>

<div class="relative flex flex-col gap-6 font-sans">
	{#if toastMessage}
		<div
			class="fixed top-6 right-6 z-[1000] rounded-xl border border-orange-500/20 bg-[#1b1b1c] px-5 py-3.5 shadow-2xl text-xs font-bold text-orange-400 animate-bounce"
		>
			{toastMessage}
		</div>
	{/if}

	<!-- Title -->
	<div class="flex items-center justify-between border-b border-[#333334] pb-4">
		<Heading level="1" class="text-3xl font-extrabold tracking-tight text-white"
			>Problem Management</Heading
		>
		<a
			href="/draft"
			class="flex h-10 items-center justify-center rounded-xl bg-[#f97738] px-5 text-xs font-bold text-white hover:bg-orange-600 transition-colors shadow-lg shadow-orange-500/15"
		>
			Create New Problem
		</a>
	</div>

	<div class="grid grid-cols-1 gap-8 lg:grid-cols-2">
		<!-- Column 1: Published -->
		<div class="flex flex-col gap-4">
			<div class="flex items-center justify-between border-b border-[#333334] pb-2">
				<Heading level="2" class="text-xl font-bold text-white">Published</Heading>
				<button
					type="button"
					onclick={() => (showFilterModal = true)}
					class="flex items-center justify-center p-2 rounded-lg border border-[#333334] hover:bg-[#1b1b1c] text-[#89898b] hover:text-white cursor-pointer transition-colors"
					aria-label="Filter Published"
				>
					<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
						<path
							stroke-linecap="round"
							stroke-linejoin="round"
							stroke-width="2"
							d="M3 4a1 1 0 011-1h16a1 1 0 011 1v2.586a1 1 0 01-.293.707l-6.414 6.414a1 1 0 00-.293.707V17l-4 4v-6.586a1 1 0 00-.293-.707L3.293 7.293A1 1 0 013 6.586V4z"
						></path>
					</svg>
				</button>
			</div>

			<!-- Problem Cards -->
			<div class="flex flex-col gap-4">
				{#each filteredPublished as problem}
					<button
						type="button"
						onclick={() => openActionModal(problem)}
						class="flex flex-col text-left gap-3.5 rounded-2xl border border-[#333334] bg-[#1b1b1c]/80 p-6 transition-all duration-200 hover:border-orange-500/30 hover:bg-[#1b1b1c] cursor-pointer"
					>
						<div class="flex items-center justify-between">
							<span class="text-base font-bold text-white">{problem.title}</span>
							<span
								class="rounded-full bg-emerald-950/40 border border-emerald-500/20 px-3 py-1 text-xs font-semibold text-emerald-400"
							>
								{getDifficulty(problem.tags)}
							</span>
						</div>
						<p class="line-clamp-2 text-xs leading-relaxed text-[#89898b]">
							{problem.statement}
						</p>
						<div class="flex flex-wrap items-center gap-2 text-[10px]">
							<span
								class="flex items-center gap-1 rounded bg-[#2a2a2b] border border-[#333334] px-2 py-1 text-[#aaaaad]"
							>
								<svg class="h-3 w-3" fill="none" stroke="currentColor" viewBox="0 0 24 24">
									<path
										stroke-linecap="round"
										stroke-linejoin="round"
										stroke-width="2"
										d="M16 7a4 4 0 11-8 0 4 4 0 018 0zM12 14a7 7 0 00-7 7h14a7 7 0 00-7-7z"
									></path>
								</svg>
								Admin
							</span>
							{#each problem.tags || [] as tag}
								<span
									class="flex items-center gap-1 rounded bg-[#2a2a2b] border border-[#333334] px-2 py-1 text-[#aaaaad]"
								>
									{tag}
								</span>
							{/each}
						</div>
					</button>
				{:else}
					<div class="py-12 text-center text-xs font-semibold text-[#89898b]">
						No published problems found.
					</div>
				{/each}
			</div>

			<!-- Load More Published -->
			{#if publishedProblems.length < pubTotal}
				<button
					type="button"
					onclick={loadMorePublished}
					class="w-full rounded-xl bg-[#f97738] hover:bg-orange-600 py-3 text-sm font-bold text-white cursor-pointer transition-colors"
				>
					Load More
				</button>
			{/if}
		</div>

		<!-- Column 2: Submissions for Approval -->
		<div class="flex flex-col gap-4">
			<div class="flex items-center justify-between border-b border-[#333334] pb-2">
				<Heading level="2" class="text-xl font-bold text-white">Submissions for approval</Heading>
				<button
					type="button"
					onclick={() => (showFilterModal = true)}
					class="flex items-center justify-center p-2 rounded-lg border border-[#333334] hover:bg-[#1b1b1c] text-[#89898b] hover:text-white cursor-pointer transition-colors"
					aria-label="Filter Submissions"
				>
					<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
						<path
							stroke-linecap="round"
							stroke-linejoin="round"
							stroke-width="2"
							d="M3 4a1 1 0 011-1h16a1 1 0 011 1v2.586a1 1 0 01-.293.707l-6.414 6.414a1 1 0 00-.293.707V17l-4 4v-6.586a1 1 0 00-.293-.707L3.293 7.293A1 1 0 013 6.586V4z"
						></path>
					</svg>
				</button>
			</div>

			<!-- Problem Cards -->
			<div class="flex flex-col gap-4">
				{#each filteredPending as problem}
					<button
						type="button"
						onclick={() => openActionModal(problem)}
						class="flex flex-col text-left gap-3.5 rounded-2xl border border-[#333334] bg-[#1b1b1c]/80 p-6 transition-all duration-200 hover:border-orange-500/30 hover:bg-[#1b1b1c] cursor-pointer"
					>
						<div class="flex items-center justify-between">
							<span class="text-base font-bold text-white">{problem.title}</span>
							<span
								class="rounded-full bg-emerald-950/40 border border-emerald-500/20 px-3 py-1 text-xs font-semibold text-emerald-400"
							>
								{getDifficulty(problem.tags)}
							</span>
						</div>
						<p class="line-clamp-2 text-xs leading-relaxed text-[#89898b]">
							{problem.statement}
						</p>
						<div class="flex flex-wrap items-center gap-2 text-[10px]">
							<span
								class="flex items-center gap-1 rounded bg-[#2a2a2b] border border-[#333334] px-2 py-1 text-[#aaaaad]"
							>
								<svg class="h-3 w-3" fill="none" stroke="currentColor" viewBox="0 0 24 24">
									<path
										stroke-linecap="round"
										stroke-linejoin="round"
										stroke-width="2"
										d="M16 7a4 4 0 11-8 0 4 4 0 018 0zM12 14a7 7 0 00-7 7h14a7 7 0 00-7-7z"
									></path>
								</svg>
								Setter
							</span>
							{#each problem.tags || [] as tag}
								<span
									class="flex items-center gap-1 rounded bg-[#2a2a2b] border border-[#333334] px-2 py-1 text-[#aaaaad]"
								>
									{tag}
								</span>
							{/each}
						</div>
					</button>
				{:else}
					<div class="py-12 text-center text-xs font-semibold text-[#89898b]">
						No submissions pending approval.
					</div>
				{/each}
			</div>

			<!-- Load More Pending -->
			{#if pendingProblems.length < pendTotal}
				<button
					type="button"
					onclick={loadMorePending}
					class="w-full rounded-xl bg-[#f97738] hover:bg-orange-600 py-3 text-sm font-bold text-white cursor-pointer transition-colors"
				>
					Load More
				</button>
			{/if}
		</div>
	</div>

	<!-- ------------------------------ MODALS ------------------------------ -->

	<!-- Modal 1: Filter Problems -->
	{#if showFilterModal}
		<div
			class="fixed inset-0 z-[1000] flex items-center justify-center bg-black/60 backdrop-blur-sm p-4"
		>
			<div
				class="w-full max-w-md rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-2xl flex flex-col gap-5 text-white animate-fade-in"
			>
				<div class="flex items-center justify-between border-b border-[#333334] pb-2">
					<Heading level="3" class="text-lg font-bold text-white">Filter All Problems</Heading>
					<button
						type="button"
						onclick={() => (showFilterModal = false)}
						class="text-[#89898b] hover:text-white cursor-pointer"
					>
						<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path
								stroke-linecap="round"
								stroke-linejoin="round"
								stroke-width="2.5"
								d="M6 18L18 6M6 6l12 12"
							></path>
						</svg>
					</button>
				</div>

				<div class="flex flex-col gap-4">
					<div class="flex flex-col gap-2">
						<label for="pNameFilter" class="text-xs font-bold text-[#89898b]">Name</label>
						<input
							id="pNameFilter"
							type="text"
							placeholder="Enter name here"
							bind:value={nameFilter}
							class="rounded-xl border-2 border-[#333334] bg-transparent px-4 py-2 text-sm text-white placeholder-[#89898B] outline-none focus:border-orange-500 transition-colors"
						/>
					</div>

					<div class="flex flex-col gap-2">
						<label for="pAuthorFilter" class="text-xs font-bold text-[#89898b]">Author</label>
						<input
							id="pAuthorFilter"
							type="text"
							placeholder="Enter name here"
							bind:value={authorFilter}
							class="rounded-xl border-2 border-[#333334] bg-transparent px-4 py-2 text-sm text-white placeholder-[#89898B] outline-none focus:border-orange-500 transition-colors"
						/>
					</div>

					<div class="flex flex-col gap-2">
						<label for="pTagFilter" class="text-xs font-bold text-[#89898b]">Tags</label>
						<input
							id="pTagFilter"
							type="text"
							placeholder="Enter tags here"
							bind:value={tagFilter}
							class="rounded-xl border-2 border-[#333334] bg-transparent px-4 py-2 text-sm text-white placeholder-[#89898B] outline-none focus:border-orange-500 transition-colors"
						/>
					</div>

					<div class="flex flex-col gap-2">
						<label for="pDiffFilter" class="text-xs font-bold text-[#89898b]"
							>Problem Difficulty</label
						>
						<select
							id="pDiffFilter"
							bind:value={difficultyFilter}
							class="rounded-xl border-2 border-[#333334] bg-[#1b1b1c] px-4 py-2 text-sm text-white outline-none focus:border-orange-500 transition-colors"
						>
							<option value="any">Any</option>
							<option value="easy">Easy</option>
							<option value="medium">Medium</option>
							<option value="hard">Hard</option>
						</select>
					</div>
				</div>

				<button
					type="button"
					onclick={() => (showFilterModal = false)}
					class="w-full rounded-xl bg-[#f97738] hover:bg-orange-600 py-3 text-sm font-bold text-white transition-colors cursor-pointer"
				>
					Apply
				</button>
			</div>
		</div>
	{/if}

	<!-- Modal 2: Problem Action/Edit Modal -->
	{#if activeProblemModal && editingProblem}
		<div
			class="fixed inset-0 z-[1000] flex items-center justify-center bg-black/60 backdrop-blur-sm p-4 overflow-y-auto"
		>
			<div
				class="w-full max-w-2xl rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-2xl flex flex-col gap-5 text-white max-h-[90vh] overflow-y-auto"
			>
				<div class="flex items-center justify-between border-b border-[#333334] pb-2">
					<Heading level="3" class="text-lg font-bold text-white"
						>{editingProblem.isEditingDetails ? 'Edit Problem Details' : editingProblem.title}</Heading
					>
					<button
						type="button"
						onclick={() => (activeProblemModal = null)}
						class="text-[#89898b] hover:text-white cursor-pointer"
					>
						<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path
								stroke-linecap="round"
								stroke-linejoin="round"
								stroke-width="2.5"
								d="M6 18L18 6M6 6l12 12"
							></path>
						</svg>
					</button>
				</div>

				{#if !editingProblem.isEditingDetails}
					<!-- Basic status and quick actions form -->
					<div class="flex flex-col gap-4">
						<div class="flex flex-col gap-2">
							<label for="visibilitySelect" class="text-xs font-bold text-[#89898b]">Visibility</label>
							<select
								id="visibilitySelect"
								bind:value={editingProblem.status}
								class="rounded-xl border-2 border-[#333334] bg-[#1b1b1c] px-4 py-2.5 text-sm text-white outline-none focus:border-orange-500 transition-colors cursor-pointer"
							>
								<option value="published">Public</option>
								<option value="pending">Pending</option>
								<option value="draft">Draft</option>
							</select>
						</div>

						<button
							type="button"
							onclick={() => goto(`/draft?id=${editingProblem.id}`)}
							class="w-full rounded-xl bg-[#f97738] hover:bg-orange-600 py-3 text-sm font-bold text-white transition-colors cursor-pointer"
						>
							Edit Problem
						</button>

						<button
							type="button"
							onclick={() => handleDeleteProblem(editingProblem.id)}
							class="w-full rounded-xl bg-red-500 hover:bg-red-600 py-3 text-sm font-bold text-white transition-colors cursor-pointer"
						>
							Delete
						</button>
					</div>
				{:else}
					<!-- Detailed editor form -->
					<div class="flex flex-col gap-4 text-sm">
						<div class="flex flex-col gap-2">
							<label for="editTitle" class="font-bold text-[#89898b] text-xs">Title</label>
							<input
								id="editTitle"
								type="text"
								bind:value={editingProblem.title}
								class="rounded-xl border-2 border-[#333334] bg-transparent px-4 py-2 text-white outline-none focus:border-orange-500"
							/>
						</div>

						<div class="flex flex-col gap-2">
							<label for="editStatement" class="font-bold text-[#89898b] text-xs">Statement</label>
							<textarea
								id="editStatement"
								rows="5"
								bind:value={editingProblem.statement}
								class="rounded-xl border-2 border-[#333334] bg-transparent p-4 text-white outline-none focus:border-orange-500 font-mono text-xs"
							></textarea>
						</div>

						<div class="grid grid-cols-2 gap-4">
							<div class="flex flex-col gap-2">
								<label for="editMemory" class="font-bold text-[#89898b] text-xs"
									>Memory Limit (MB)</label
								>
								<input
									id="editMemory"
									type="number"
									bind:value={editingProblem.memory_limit}
									class="rounded-xl border-2 border-[#333334] bg-transparent px-4 py-2 text-white outline-none focus:border-orange-500"
								/>
							</div>
							<div class="flex flex-col gap-2">
								<label for="editTime" class="font-bold text-[#89898b] text-xs">Time Limit (sec)</label>
								<input
									id="editTime"
									type="number"
									step="0.1"
									bind:value={editingProblem.time_limit}
									class="rounded-xl border-2 border-[#333334] bg-transparent px-4 py-2 text-white outline-none focus:border-orange-500"
								/>
							</div>
						</div>

						<div class="flex flex-col gap-2">
							<label for="editTags" class="font-bold text-[#89898b] text-xs"
								>Tags (comma separated)</label
							>
							<input
								id="editTags"
								type="text"
								value={Array.isArray(editingProblem.tags)
									? editingProblem.tags.join(', ')
									: editingProblem.tags}
								oninput={(e) => (editingProblem.tags = e.currentTarget.value)}
								class="rounded-xl border-2 border-[#333334] bg-transparent px-4 py-2 text-white outline-none focus:border-orange-500"
							/>
						</div>

						<div class="flex flex-col gap-2">
							<label for="editNote" class="font-bold text-[#89898b] text-xs">Note</label>
							<textarea
								id="editNote"
								rows="3"
								bind:value={editingProblem.note}
								class="rounded-xl border-2 border-[#333334] bg-transparent p-4 text-white outline-none focus:border-orange-500 text-xs"
							></textarea>
						</div>

						<div class="flex flex-col gap-2">
							<label for="editEditorial" class="font-bold text-[#89898b] text-xs">Editorial</label>
							<textarea
								id="editEditorial"
								rows="3"
								bind:value={editingProblem.editorial}
								class="rounded-xl border-2 border-[#333334] bg-transparent p-4 text-white outline-none focus:border-orange-500 text-xs"
							></textarea>
						</div>

						<button
							type="button"
							onclick={() => (editingProblem.isEditingDetails = false)}
							class="w-full rounded-xl bg-[#2a2a2b] hover:bg-[#3a3a3b] py-2.5 text-xs font-bold text-white transition-colors cursor-pointer"
						>
							&larr; Back to Visibilty & Delete
						</button>
					</div>
				{/if}

				<!-- Footer Controls -->
				<div class="flex gap-4 border-t border-[#333334] pt-4">
					<button
						type="button"
						onclick={() => (activeProblemModal = null)}
						class="flex-1 rounded-xl border-2 border-[#333334] bg-transparent hover:bg-[#1b1b1c] py-3 text-sm font-bold text-white transition-colors cursor-pointer"
					>
						Cancel
					</button>
					<button
						type="button"
						onclick={handleSaveProblem}
						class="flex-1 rounded-xl bg-[#f97738] hover:bg-orange-600 py-3 text-sm font-bold text-white transition-colors cursor-pointer"
					>
						Save
					</button>
				</div>
			</div>
		</div>
	{/if}
</div>

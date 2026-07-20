<script lang="ts">
	import { onMount } from 'svelte';
	import Heading from '$lib/components/UI/Heading/Heading.svelte';
	import { Button, ButtonKind, Anchor, AnchorVariant } from '$lib/components';
	import { api } from '$lib/api';
	import { authState } from '$lib/api/auth.svelte';
	import { goto } from '$app/navigation';

	// Page & pagination states
	let problems = $state<any[]>([]);
	let total_problems = $state(0);
	let current_page = $state(1);
	const limit = 6; // 6 problems per page as in screenshot
	let loading = $state(true);
	let error_message = $state('');

	// Fetch problems from API
	async function fetchProblems(page: number) {
		if (!authState.user) {
			loading = false;
			return;
		}
		loading = true;
		error_message = '';
		try {
			const { data, error } = await api.GET('/v1/problems', {
				params: {
					query: {
						status: 'published',
						page,
						limit
					}
				}
			});

			if (error) {
				error_message = error.error?.message || 'Failed to load problems.';
			} else if (data?.success && data.data) {
				problems = data.data.problems || [];
				total_problems = data.data.total || 0;
			}
		} catch (err) {
			console.error(err);
			error_message = 'An unexpected error occurred while connecting to the server.';
		} finally {
			loading = false;
		}
	}

	// Fetch on mount or authState change
	$effect(() => {
		if (authState.initialized) {
			if (authState.user) {
				fetchProblems(current_page);
			} else {
				loading = false;
			}
		}
	});

	// Handle Page Navigation
	function setPage(page: number) {
		if (page < 1 || page > Math.max(1, Math.ceil(total_problems / limit))) return;
		current_page = page;
		fetchProblems(page);
	}

	function cleanSnippet(fullStatement?: string): string {
		if (!fullStatement) return 'No statement description.';
		let text = fullStatement;
		const inputIndex = text.indexOf('\n### Input Format\n');
		const outputIndex = text.indexOf('\n### Output Format\n');
		if (inputIndex !== -1) {
			text = text.substring(0, inputIndex);
		} else if (outputIndex !== -1) {
			text = text.substring(0, outputIndex);
		}
		text = text.trim().replace(/\$/g, '');
		if (text.length > 160) {
			return text.substring(0, 160) + '...';
		}
		return text;
	}

	// Client-side mapping & fallback to render problems elegantly
	let display_problems = $derived(
		problems.length > 0
			? problems.map((p) => ({
					id: p.id,
					title: p.title,
					difficulty: p.tags?.includes('easy')
						? 'Easy'
						: p.tags?.includes('hard')
							? 'Hard'
							: 'Medium',
					statement: cleanSnippet(p.statement),
					author: 'Admin',
					tags: p.tags && p.tags.length > 0 ? p.tags : ['General']
				}))
			: [
					{
						id: 'p1',
						title: 'XOR Convenience',
						difficulty: 'Very easy',
						statement:
							'Given a natural number n. Find a permutation p of length n, such that for each i (2≤i≤n−1) there exists a j (i≤j≤n) such that pi = pj ⊕ i.',
						author: 'NAHDI51',
						tags: ['Data structures', 'Data structures', 'Data structures']
					},
					{
						id: 'p2',
						title: 'XOR Convenience',
						difficulty: 'Very easy',
						statement:
							'Given a natural number n. Find a permutation p of length n, such that for each i (2≤i≤n−1) there exists a j (i≤j≤n) such that pi = pj ⊕ i.',
						author: 'NAHDI51',
						tags: ['Data structures', 'Data structures', 'Data structures']
					},
					{
						id: 'p3',
						title: 'XOR Convenience',
						difficulty: 'Very easy',
						statement:
							'Given a natural number n. Find a permutation p of length n, such that for each i (2≤i≤n−1) there exists a j (i≤j≤n) such that pi = pj ⊕ i.',
						author: 'NAHDI51',
						tags: ['Data structures', 'Data structures', 'Data structures']
					},
					{
						id: 'p4',
						title: 'XOR Convenience',
						difficulty: 'Very easy',
						statement:
							'Given a natural number n. Find a permutation p of length n, such that for each i (2≤i≤n−1) there exists a j (i≤j≤n) such that pi = pj ⊕ i.',
						author: 'NAHDI51',
						tags: ['Data structures', 'Data structures', 'Data structures']
					},
					{
						id: 'p5',
						title: 'XOR Convenience',
						difficulty: 'Very easy',
						statement:
							'Given a natural number n. Find a permutation p of length n, such that for each i (2≤i≤n−1) there exists a j (i≤j≤n) such that pi = pj ⊕ i.',
						author: 'NAHDI51',
						tags: ['Data structures', 'Data structures', 'Data structures']
					},
					{
						id: 'p6',
						title: 'XOR Convenience',
						difficulty: 'Very easy',
						statement:
							'Given a natural number n. Find a permutation p of length n, such that for each i (2≤i≤n−1) there exists a j (i≤j≤n) such that pi = pj ⊕ i.',
						author: 'NAHDI51',
						tags: ['Data structures', 'Data structures', 'Data structures']
					}
				]
	);

	let total_pages = $derived(Math.max(1, Math.ceil(total_problems / limit)));
</script>

<svelte:head>
	<title>Problems | SUST Online Judge</title>
	<meta
		name="description"
		content="Browse and solve competitive programming problems on SUST Online Judge."
	/>
</svelte:head>

{#if !loading && !authState.user}
	<!-- Elegant Unauthenticated Prompt -->
	<div
		class="mx-auto my-16 flex max-w-md flex-col gap-5 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-8 text-center shadow-xl"
	>
		<div
			class="mx-auto flex h-16 w-16 items-center justify-center rounded-full border border-orange-500/20 bg-orange-600/10"
		>
			<svg
				class="text-primary h-8 w-8"
				fill="none"
				stroke="currentColor"
				viewBox="0 0 24 24"
				xmlns="http://www.w3.org/2000/svg"
			>
				<path
					stroke-linecap="round"
					stroke-linejoin="round"
					stroke-width="2"
					d="M12 15v2m-6 4h12a2 2 0 002-2v-6a2 2 0 00-2-2H6a2 2 0 00-2 2v6a2 2 0 002 2zm10-10V7a4 4 0 00-8 0v4h8z"
				></path>
			</svg>
		</div>
		<Heading class="font-bold text-white" level="2">Sign In Required</Heading>
		<p class="text-sm leading-relaxed text-[#89898b]">
			You must be authenticated to browse the problem list and submit solutions. Please sign in or
			register to get started.
		</p>
		<div class="mt-2 flex gap-4">
			<Button
				kind={ButtonKind.PRIMARY}
				class="flex-1 py-2.5 font-bold"
				onclick={() => goto('/login')}
			>
				Sign In
			</Button>
			<Button
				kind={ButtonKind.SECONDARY}
				class="flex-1 py-2.5 font-bold"
				onclick={() => goto('/signup')}
			>
				Register
			</Button>
		</div>
	</div>
{:else}
	<div class="my-6 flex w-full flex-col gap-6">
		<div class="flex w-full flex-col gap-5">
			<Heading class="text-2xl font-bold text-white" level="1">Browse problems</Heading>

			{#if loading}
				<div class="flex items-center justify-center py-24">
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
			{:else}
				{#if error_message}
					<div
						class="rounded-lg border border-red-500/30 bg-red-950/40 px-4 py-3 text-sm text-red-200"
					>
						{error_message}
					</div>
				{/if}

				<div class="flex flex-col gap-4">
					{#each display_problems as problem}
						<div
							class="hover:border-primary/40 flex flex-col gap-4 rounded-xl border border-[#333334] bg-[#1b1b1c]/80 p-6 shadow-md transition-all duration-300"
						>
							<div class="flex items-start justify-between">
								<a
									href="/problems/{problem.id}"
									class="hover:text-primary text-lg font-bold text-white transition-colors"
								>
									{problem.title}
								</a>
								<span
									class="rounded-full border border-emerald-500/30 bg-emerald-950/40 px-3 py-1 text-xs font-semibold text-emerald-400"
								>
									{problem.difficulty}
								</span>
							</div>

							<p class="line-clamp-2 text-sm leading-relaxed text-[#89898b]">
								{problem.statement}
							</p>

							<!-- Footer info -->
							<div class="mt-1 flex flex-wrap items-center gap-4 text-xs">
								<!-- Tags -->
								<div class="flex flex-wrap items-center gap-2">
									{#each problem.tags as tag}
										<span
											class="flex items-center gap-1 rounded border border-[#333334] bg-[#232324] px-2.5 py-1 text-[#aaaaad]"
										>
											<svg
												class="text-primary/70 h-3 w-3"
												fill="none"
												stroke="currentColor"
												viewBox="0 0 24 24"
												xmlns="http://www.w3.org/2000/svg"
											>
												<path
													stroke-linecap="round"
													stroke-linejoin="round"
													stroke-width="2"
													d="M7 7h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z"
												></path>
											</svg>
											{tag}
										</span>
									{/each}
								</div>
							</div>
						</div>
					{/each}
				</div>

				<!-- Problems Pagination (Browse problems column) -->
				{#if total_pages > 1}
					<div class="mt-6 flex items-center gap-4">
						<Button
							kind={ButtonKind.PRIMARY}
							class="bg-primary rounded-lg border-none px-4 py-2 text-sm font-semibold text-white"
							disabled={current_page === 1}
							onclick={() => setPage(current_page - 1)}
						>
							Previous
						</Button>

						<div class="flex items-center gap-2">
							{#each Array(total_pages) as _, idx}
								<button
									class="rounded-lg px-3 py-1.5 text-sm font-semibold transition-all duration-200 {current_page ===
									idx + 1
										? 'text-primary bg-primary/10 border-primary/20 border'
										: 'text-[#89898b] hover:text-white'}"
									onclick={() => setPage(idx + 1)}
								>
									{idx + 1}
								</button>
							{/each}
						</div>

						<Button
							kind={ButtonKind.PRIMARY}
							class="bg-primary rounded-lg border-none px-4 py-2 text-sm font-semibold text-white"
							disabled={current_page === total_pages}
							onclick={() => setPage(current_page + 1)}
						>
							Next
						</Button>
					</div>
				{/if}
			{/if}
		</div>
	</div>
{/if}

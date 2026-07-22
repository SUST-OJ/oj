<script lang="ts">
	import { onMount } from 'svelte';
	import Heading from '$lib/components/UI/Heading/Heading.svelte';
	import { Button, ButtonKind, Anchor, AnchorVariant } from '$lib/components';
	import { Tag } from 'lucide-svelte';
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

	let search_query = $state('');

	// Fetch problems from API
	async function fetchProblems(page: number) {
		loading = true;
		error_message = '';
		try {
			const { data, error } = await api.GET('/v1/problems', {
				params: {
					query: {
						status: 'published',
						page,
						limit,
						...(search_query.trim() ? { q: search_query.trim() } : {})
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

	// Debounce search timer
	let searchTimeout: ReturnType<typeof setTimeout>;
	
	function handleSearch() {
		clearTimeout(searchTimeout);
		searchTimeout = setTimeout(() => {
			current_page = 1;
			fetchProblems(1);
		}, 750);
	}

	// Fetch on mount or authState change
	$effect(() => {
		if (authState.initialized) {
			fetchProblems(current_page);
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
		problems.map((p) => ({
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

	<div class="my-6 flex w-full flex-col gap-6">
		<div class="flex w-full flex-col gap-5">
			<div class="flex items-center justify-between">
				<Heading class="text-2xl font-bold text-white" level="1">Browse problems</Heading>
				<div class="relative w-full max-w-sm">
					<div class="absolute inset-y-0 left-0 flex items-center pl-3 pointer-events-none">
						<svg class="w-4 h-4 text-[#89898b]" aria-hidden="true" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 20 20">
							<path stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="m19 19-4-4m0-7A7 7 0 1 1 1 8a7 7 0 0 1 14 0Z"/>
						</svg>
					</div>
					<input 
						type="text" 
						bind:value={search_query}
						oninput={handleSearch}
						class="block w-full p-2 pl-10 text-sm text-white bg-[#1b1b1c] border border-[#333334] rounded-lg focus:ring-primary focus:border-primary placeholder-[#89898b]" 
						placeholder="Search problems by title..." 
					/>
				</div>
			</div>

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
						<a
							href="/problems/{problem.id}"
							class="hover:border-primary/40 group block flex flex-col gap-4 rounded-xl border border-[#333334] bg-[#1b1b1c]/80 p-6 shadow-md transition-all duration-300"
						>
							<div class="flex items-start justify-between">
								<h2
									class="group-hover:text-primary text-lg font-bold text-white transition-colors m-0"
								>
									{problem.title}
								</h2>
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
											<Tag class="text-primary/70 h-3.5 w-3.5" />
											{tag}
										</span>
									{/each}
								</div>
							</div>
						</a>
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

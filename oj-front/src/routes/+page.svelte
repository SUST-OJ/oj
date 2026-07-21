<script lang="ts">
	import { onMount } from 'svelte';
	import Heading from '$lib/components/UI/Heading/Heading.svelte';
	import { Anchor, AnchorVariant, Button, ButtonKind, StateMessageBox } from '$lib/components';
	import { api } from '$lib/api';
	import { authState } from '$lib/api/auth.svelte';

	// State for recent problems
	let recent_problems = $state<any[]>([]);
	let loading_problems = $state(false);
	let current_page = $state(1);
	let total_problems = $state(0);
	const limit = 3;

	// Load recent problems if user is authenticated
	async function loadRecentProblems(page: number) {
		if (!authState.user) return;
		loading_problems = true;
		try {
			const { data, error } = await api.GET('/v1/problems', {
				params: {
					query: { page, limit }
				}
			});
			if (!error && data?.success && data.data) {
				recent_problems = data.data.problems || [];
				total_problems = data.data.total || 0;
			}
		} catch (err) {
			console.error('Failed to load recent problems', err);
		} finally {
			loading_problems = false;
		}
	}

	// Trigger load when authState user is resolved
	$effect(() => {
		if (authState.initialized) {
			loadRecentProblems(current_page);
		}
	});

	function setPage(page: number) {
		if (page < 1 || page > total_pages) return;
		current_page = page;
		if (authState.user) {
			loadRecentProblems(page);
		}
	}

	let total_problems_count = $derived(total_problems);
	let total_pages = $derived(Math.max(1, Math.ceil(total_problems_count / limit)));

	// No mock contests or fallback problems, contests is empty list for now
	const contests: any[] = [];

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
		text = text.trim().replace(/\$/g, '').replace(/#{1,6}\s*/g, '').replace(/[*_`]/g, '');
		if (text.length > 160) {
			return text.substring(0, 160) + '...';
		}
		return text;
	}

	// Determine problems to display
	let display_problems = $derived(
		recent_problems.map((p) => ({
			id: p.id,
			title: p.title,
			difficulty: p.tags?.includes('easy') ? 'Easy' : p.tags?.includes('hard') ? 'Hard' : 'Medium',
			statement: cleanSnippet(p.statement),
			author: 'Admin',
			tags: p.tags && p.tags.length > 0 ? p.tags : ['General']
		}))
	);
</script>

<svelte:head>
	<title>Home | SUST Online Judge</title>
	<meta
		name="description"
		content="The place for the competitive programmers of SUST. Compete and solve problems."
	/>
</svelte:head>

<div class="my-6 flex w-full flex-col gap-8">
	<!-- Hero Section -->
	<div
		class="group hover:shadow-primary/2 relative flex flex-col gap-4 overflow-hidden rounded-xl border border-[#333334] bg-[#1b1b1c] px-12 py-16 shadow-lg"
	>
		<div
			class="bg-primary/5 group-hover:bg-primary/10 absolute -top-20 -right-20 h-80 w-80 rounded-full blur-3xl transition-all duration-700"
		></div>
		<Heading
			class="bg-gradient-to-r from-[#EE964B] to-[#F97738] bg-clip-text text-4xl leading-tight font-bold tracking-tight text-[#EE964B] text-transparent"
			level="1"
		>
			The place for the competitive programmers of SUST
		</Heading>
		<p class="max-w-3xl text-lg leading-relaxed font-medium text-[#b8b8bc]">
			The SUST Online Judge is built specially for the students of SUST for competing and learning
			competitive programming.
		</p>
	</div>

	<!-- Two Column Layout: Problems & Contests -->
	<div class="grid grid-cols-1 gap-8 lg:grid-cols-12">
		<!-- Left Column: Recent Problems (lg:col-span-8) -->
		<div class="flex flex-col gap-5 lg:col-span-8">
			<Heading class="border-b border-[#333334] pb-2 text-xl font-bold text-white" level="2">
				Recent Problems
			</Heading>

			{#if loading_problems}
				<div class="flex items-center justify-center py-12">
					<svg
						class="text-primary h-8 w-8 animate-spin"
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
												class="text-primary/70 h-3.5 w-3.5"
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
					{:else}
						<StateMessageBox
							class="py-12 rounded-xl bg-[#1b1b1c]/40 border border-dashed border-[#333334]"
						>
							{#if !authState.user}
								<span>Please log in to view recent problems.</span>
							{:else}
								<span>No recent problems found.</span>
							{/if}
						</StateMessageBox>
					{/each}
				</div>

				<!-- Problems Pagination -->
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

		<!-- Right Column: Upcoming Contests (lg:col-span-4) -->
		<div class="flex flex-col gap-5 lg:col-span-4">
			<Heading class="border-b border-[#333334] pb-2 text-xl font-bold text-white" level="2">
				Upcoming contests
			</Heading>
			<div class="flex flex-col gap-4">
				{#each contests as contest}
					<div
						class="hover:border-primary/40 flex flex-col gap-4 rounded-xl border border-[#333334] bg-[#1b1b1c]/80 p-6 shadow-md transition-all duration-300"
					>
						<div class="flex items-start justify-between gap-2">
							<h3
								class="hover:text-primary cursor-pointer text-base leading-snug font-bold text-white transition-colors"
							>
								{contest.title}
							</h3>
							{#if contest.rated}
								<span
									class="border-primary/40 text-primary bg-primary/5 shrink-0 rounded-full border px-2 py-0.5 text-[10px] font-semibold"
								>
									Rated
								</span>
							{/if}
						</div>
						<p class="line-clamp-2 text-xs leading-relaxed text-[#89898b]">
							{contest.description}
						</p>
						<p class="-mt-2 text-[10px] font-medium text-[#aaaaad]">
							By {contest.author}
						</p>

						<!-- Metadata Row -->
						<div class="mt-1 flex flex-col gap-2 border-t border-[#232324] pt-2.5">
							<div class="flex items-center gap-1.5 text-[11px] text-[#89898b]">
								<svg
									class="h-3.5 w-3.5 text-emerald-500"
									fill="none"
									stroke="currentColor"
									viewBox="0 0 24 24"
									xmlns="http://www.w3.org/2000/svg"
								>
									<path
										stroke-linecap="round"
										stroke-linejoin="round"
										stroke-width="2"
										d="M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z"
									></path>
								</svg>
								<span>Official Contest</span>
							</div>
							<div class="flex items-center gap-1.5 text-[11px] text-[#89898b]">
								<svg
									class="h-3.5 w-3.5 text-[#aaaaad]"
									fill="none"
									stroke="currentColor"
									viewBox="0 0 24 24"
									xmlns="http://www.w3.org/2000/svg"
								>
									<path
										stroke-linecap="round"
										stroke-linejoin="round"
										stroke-width="2"
										d="M8 7V3m8 4V3m-9 8h10M5 21h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v12a2 2 0 002 2z"
									></path>
								</svg>
								<span class="line-clamp-1">{contest.time}</span>
							</div>
						</div>
					</div>
				{:else}
					<StateMessageBox
						class="py-12 rounded-xl bg-[#1b1b1c]/40 border border-dashed border-[#333334]"
					>
						<span>No upcoming contests.</span>
					</StateMessageBox>
				{/each}
			</div>

			{#if contests.length > 0}
				<div class="mt-1">
					<Button kind={ButtonKind.SECONDARY} class="w-full py-2.5 text-xs font-semibold">
						View more contests
					</Button>
				</div>
			{/if}
		</div>
	</div>
</div>

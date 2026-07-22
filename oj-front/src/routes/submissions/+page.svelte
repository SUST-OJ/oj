<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import Heading from '$lib/components/UI/Heading/Heading.svelte';
	import { Button, ButtonKind, Paginator } from '$lib/components';
	import { api } from '$lib/api';
	import { authState } from '$lib/api/auth.svelte';

	let submissions = $state<any[]>([]);
	let total = $state(0);
	let current_page = $state(1);
	let last_current_page = $state(1);
	const limit = 20;
	let loading = $state(true);
	let error_message = $state('');

	// Filters
	let filter_author = $state('');
	let filter_problem = $state('');
	let filter_language = $state('');
	let filter_verdict = $state('');

	// Typeahead States
	let author_search_results = $state<{ id: string; username: string }[]>([]);
	let show_author_dropdown = $state(false);
	let author_search_loading = $state(false);
	let author_debounce_timer: ReturnType<typeof setTimeout>;

	let problem_search_results = $state<{ id: string; title: string }[]>([]);
	let show_problem_dropdown = $state(false);
	let problem_search_loading = $state(false);
	let problem_debounce_timer: ReturnType<typeof setTimeout>;

	let lastFetchedUrl: string | null = null;

	// Sync filters with URL query parameters on mount is not needed if $effect runs on mount, 
	// but Svelte 5 $effect DOES run on mount. We just need the click outside listener.
	onMount(() => {
		const handleClickOutside = (e: MouseEvent) => {
			if (!((e.target as Element).closest('.author-dropdown'))) show_author_dropdown = false;
			if (!((e.target as Element).closest('.problem-dropdown'))) show_problem_dropdown = false;
		};
		document.addEventListener('click', handleClickOutside);
		return () => document.removeEventListener('click', handleClickOutside);
	});

	// Re-fetch on query string changes using untrack to prevent typing loop
	$effect(() => {
		const searchParams = page.url.searchParams;
		const urlString = searchParams.toString();
		
		untrack(() => {
			if (lastFetchedUrl !== urlString) {
				lastFetchedUrl = urlString;
				
				filter_author = searchParams.get('author') || '';
				filter_problem = searchParams.get('problem_id') || '';
				filter_language = searchParams.get('language') || '';
				filter_verdict = searchParams.get('verdict') || '';
				current_page = parseInt(searchParams.get('page') || '1');
				last_current_page = current_page;
				
				fetchSubmissions(current_page);
			}
		});
	});

	// Push URL when pagination is clicked in the Paginator component
	$effect(() => {
		if (current_page !== last_current_page) {
			last_current_page = current_page;
			updateUrl();
		}
	});

	async function fetchSubmissions(p: number) {
		loading = true;
		error_message = '';
		try {
			const query: Record<string, any> = { page: p, limit };
			if (filter_author) query.author = filter_author.trim();
			if (filter_problem) query.problem_id = filter_problem.trim();
			if (filter_language) query.language = filter_language;
			if (filter_verdict) query.verdict = filter_verdict;

			const { data, error } = await api.GET('/v1/submissions', {
				params: { query }
			});

			if (error) {
				error_message = error.error?.message || 'Failed to load submissions.';
			} else if (data?.success && data.data) {
				submissions = data.data.items || [];
				total = data.data.total || 0;
			}
		} catch (err) {
			console.error(err);
			error_message = 'An unexpected error occurred while connecting to the server.';
		} finally {
			loading = false;
		}
	}

	function handleAuthorInput() {
		show_author_dropdown = true;
		clearTimeout(author_debounce_timer);
		if (!filter_author.trim()) {
			author_search_results = [];
			show_author_dropdown = false;
			return;
		}
		author_search_loading = true;
		author_debounce_timer = setTimeout(async () => {
			const { data } = await api.GET('/v1/users/search', {
				params: { query: { q: filter_author.trim() } }
			});
			author_search_loading = false;
			if (data?.success && data.data) {
				author_search_results = data.data.map((u) => ({
					id: u.id || '',
					username: u.username || ''
				}));
			}
		}, 300);
	}

	function handleProblemInput() {
		show_problem_dropdown = true;
		clearTimeout(problem_debounce_timer);
		if (!filter_problem.trim()) {
			problem_search_results = [];
			show_problem_dropdown = false;
			return;
		}
		problem_search_loading = true;
		problem_debounce_timer = setTimeout(async () => {
			const { data } = await api.GET('/v1/problems', {
				params: { query: { q: filter_problem.trim(), status: 'published', limit: 5 } }
			});
			problem_search_loading = false;
			if (data?.success && data.data?.problems) {
				problem_search_results = data.data.problems.map((p) => ({
					id: p.id || '',
					title: p.title || ''
				}));
			}
		}, 300);
	}

	function selectAuthor(username: string) {
		filter_author = username;
		show_author_dropdown = false;
	}

	function selectProblem(id: string) {
		filter_problem = id;
		show_problem_dropdown = false;
	}

	function applyFilters() {
		current_page = 1;
		show_author_dropdown = false;
		show_problem_dropdown = false;
		updateUrl();
	}

	function clearFilters() {
		filter_author = '';
		filter_problem = '';
		filter_language = '';
		filter_verdict = '';
		current_page = 1;
		show_author_dropdown = false;
		show_problem_dropdown = false;
		updateUrl();
	}

	function updateUrl() {
		const searchParams = new URLSearchParams();
		if (filter_author) searchParams.set('author', filter_author.trim());
		if (filter_problem) searchParams.set('problem_id', filter_problem.trim());
		if (filter_language) searchParams.set('language', filter_language);
		if (filter_verdict) searchParams.set('verdict', filter_verdict);
		if (current_page > 1) searchParams.set('page', current_page.toString());
		goto(`?${searchParams.toString()}`);
	}

	function formatTime(isoStr: string) {
		const d = new Date(isoStr);
		return d.toLocaleString('en-US', {
			month: 'short',
			day: 'numeric',
			year: 'numeric',
			hour: '2-digit',
			minute: '2-digit'
		});
	}

	let total_pages = $derived(Math.max(1, Math.ceil(total / limit)));
</script>

<svelte:head>
	<title>Submissions | SUST Online Judge</title>
	<meta name="description" content="View global submissions on SUST Online Judge." />
</svelte:head>

<div class="my-6 flex w-full flex-col gap-6">
	<!-- Header -->
	<div class="flex flex-col md:flex-row md:items-end justify-between gap-4">
		<Heading class="text-2xl font-bold text-white" level="1">Submissions</Heading>
	</div>

	<!-- Filters -->
	<div class="rounded-xl border border-[#333334] bg-[#1b1b1c] p-4 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-4 items-end">
		<div class="flex flex-col gap-1 w-full author-dropdown relative">
			<label for="author" class="text-sm font-semibold text-[#89898b]">Author</label>
			<div class="flex gap-2">
				<input
					id="author"
					type="text"
					bind:value={filter_author}
					oninput={handleAuthorInput}
					onfocus={handleAuthorInput}
					placeholder="Username..."
					autocomplete="off"
					class="w-full bg-[#101010] border-[#333334] focus:border-primary border text-white px-3 py-2 text-sm placeholder-[#555556] transition-all outline-none focus:ring-1 focus:ring-primary/20 rounded-lg"
				/>
				{#if authState.user}
					<button
						onclick={() => { filter_author = authState.user?.username || ''; show_author_dropdown = false; }}
						class="rounded-lg bg-[#232324] border border-[#333334] px-3 py-2 text-sm font-semibold text-[#aaaaad] transition-colors hover:text-white hover:border-[#555556] hover:bg-[#333334]"
					>
						Me
					</button>
				{/if}
			</div>
			<!-- Dropdown -->
			{#if show_author_dropdown && filter_author.trim() && (author_search_loading || author_search_results.length > 0)}
				<ul class="absolute top-[100%] left-0 mt-1 w-full rounded-lg border border-[#333334] bg-[#101010] shadow-lg z-50 max-h-48 overflow-y-auto">
					{#if author_search_loading}
						<li class="px-4 py-2 text-xs text-[#89898b]">Searching...</li>
					{:else}
						{#each author_search_results as user}
							<li>
								<button
									class="w-full text-left px-4 py-2 text-sm text-white hover:bg-[#232324] transition-colors"
									onclick={() => selectAuthor(user.username)}
								>
									{user.username}
								</button>
							</li>
						{/each}
					{/if}
				</ul>
			{/if}
		</div>

		<div class="flex flex-col gap-1 w-full problem-dropdown relative">
			<label for="problem" class="text-sm font-semibold text-[#89898b]">Problem ID / Title</label>
			<input
				id="problem"
				type="text"
				bind:value={filter_problem}
				oninput={handleProblemInput}
				onfocus={handleProblemInput}
				placeholder="Problem Title..."
				autocomplete="off"
				class="w-full bg-[#101010] border-[#333334] focus:border-primary border text-white px-3 py-2 text-sm placeholder-[#555556] transition-all outline-none focus:ring-1 focus:ring-primary/20 rounded-lg"
			/>
			<!-- Dropdown -->
			{#if show_problem_dropdown && filter_problem.trim() && (problem_search_loading || problem_search_results.length > 0)}
				<ul class="absolute top-[100%] left-0 mt-1 w-full rounded-lg border border-[#333334] bg-[#101010] shadow-lg z-50 max-h-48 overflow-y-auto">
					{#if problem_search_loading}
						<li class="px-4 py-2 text-xs text-[#89898b]">Searching...</li>
					{:else}
						{#each problem_search_results as p}
							<li>
								<button
									class="w-full text-left px-4 py-2 hover:bg-[#232324] transition-colors flex flex-col gap-0.5"
									onclick={() => selectProblem(p.id)}
								>
									<span class="text-sm text-white font-bold">{p.title}</span>
									<span class="text-xs text-[#89898b] font-mono truncate">{p.id.substring(0, 8)}...</span>
								</button>
							</li>
						{/each}
					{/if}
				</ul>
			{/if}
		</div>

		<div class="flex flex-col gap-1 w-full">
			<label for="language" class="text-sm font-semibold text-[#89898b]">Language</label>
			<select
				id="language"
				bind:value={filter_language}
				class="w-full bg-[#101010] border-[#333334] focus:border-primary border text-white px-3 py-2 text-sm transition-all outline-none focus:ring-1 focus:ring-primary/20 rounded-lg"
			>
				<option value="">All</option>
				<option value="c">C</option>
				<option value="cpp">C++</option>
				<option value="java">Java</option>
				<option value="python">Python</option>
				<option value="go">Go</option>
				<option value="rust">Rust</option>
			</select>
		</div>

		<div class="flex flex-col gap-1 w-full">
			<label for="verdict" class="text-sm font-semibold text-[#89898b]">Verdict</label>
			<select
				id="verdict"
				bind:value={filter_verdict}
				class="w-full bg-[#101010] border-[#333334] focus:border-primary border text-white px-3 py-2 text-sm transition-all outline-none focus:ring-1 focus:ring-primary/20 rounded-lg"
			>
				<option value="">All</option>
				<option value="AC">AC</option>
				<option value="WA">WA</option>
				<option value="TLE">TLE</option>
				<option value="MLE">MLE</option>
				<option value="RE">RE</option>
				<option value="CE">CE</option>
				<option value="SE">SE</option>
				<option value="PENDING">PENDING</option>
			</select>
		</div>

		<div class="flex gap-2 w-full">
			<button
				onclick={applyFilters}
				class="w-full rounded-lg bg-primary border border-primary px-3 py-2 text-sm font-semibold text-white shadow-sm transition-colors hover:bg-orange-600 hover:border-orange-600 active:bg-orange-700"
			>
				Filter
			</button>
			<button
				onclick={clearFilters}
				class="w-full rounded-lg bg-[#1b1b1c] border border-[#333334] px-3 py-2 text-sm font-semibold text-[#aaaaad] shadow-sm transition-colors hover:text-white hover:border-[#555556] hover:bg-[#232324] active:bg-[#2a2a2b]"
			>
				Clear
			</button>
		</div>
	</div>

	<!-- Content -->
	{#if loading}
		<div class="flex items-center justify-center py-24">
			<svg
				class="text-primary h-10 w-10 animate-spin"
				xmlns="http://www.w3.org/2000/svg"
				fill="none"
				viewBox="0 0 24 24"
			>
				<circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
				<path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
			</svg>
		</div>
	{:else}
		{#if error_message}
			<div class="rounded-lg border border-red-500/30 bg-red-950/40 px-4 py-3 text-sm text-red-200">
				{error_message}
			</div>
		{/if}

		<div class="rounded-2xl border border-[#333334] bg-[#1b1b1c] overflow-hidden">
			{#if submissions.length === 0}
				<div class="py-12 text-center text-sm text-[#89898b]">
					No submissions found.
				</div>
			{:else}
				<div class="overflow-x-auto">
					<table class="w-full border-collapse text-left text-xs">
						<thead>
							<tr class="border-b border-[#333334] text-[#89898b] bg-[#232324]">
								<th class="px-4 py-4 font-semibold uppercase tracking-wider">ID</th>
								<th class="px-4 py-4 font-semibold uppercase tracking-wider">Submitted At</th>
								<th class="px-4 py-4 font-semibold uppercase tracking-wider">Author</th>
								<th class="px-4 py-4 font-semibold uppercase tracking-wider">Problem</th>
								<th class="px-4 py-4 font-semibold uppercase tracking-wider">Language</th>
								<th class="px-4 py-4 font-semibold uppercase tracking-wider">Verdict</th>
								<th class="px-4 py-4 font-semibold uppercase tracking-wider">Time</th>
								<th class="px-4 py-4 font-semibold uppercase tracking-wider">Memory</th>
							</tr>
						</thead>
						<tbody>
							{#each submissions as sub}
								<tr class="border-b border-[#232324] transition-colors hover:bg-[#232324]/50">
									<td class="px-4 py-3 font-mono font-bold">
										<a href="/submissions/{sub.id}" class="text-primary hover:text-secondary transition-colors hover:underline">
											{sub.id?.substring(0, 8)}
										</a>
									</td>
									<td class="px-4 py-3 text-[#aaaaad]">{formatTime(sub.created_at)}</td>
									<td class="px-4 py-3">
										<a href="/profile/{sub.author_username}" class="font-semibold text-white hover:text-primary transition-colors hover:underline">
											{sub.author_username}
										</a>
									</td>
									<td class="px-4 py-3">
										<a href="/problems/{sub.problem_id}" class="font-semibold text-white hover:text-primary transition-colors hover:underline">
											{sub.problem_title}
										</a>
									</td>
									<td class="px-4 py-3 text-[#aaaaad] uppercase font-mono text-[11px]">{sub.language}</td>
									<td class="px-4 py-3">
										{#if sub.status === 'PENDING' || sub.verdict === 'PENDING'}
											<span class="animate-pulse rounded border border-blue-500/30 bg-blue-950/40 px-2 py-0.5 font-bold text-blue-400 text-[10px] tracking-wider">PENDING</span>
										{:else if sub.verdict === 'AC'}
											<span class="rounded border border-emerald-500/30 bg-emerald-950/40 px-2 py-0.5 font-bold text-emerald-400 text-[10px] tracking-wider">AC</span>
										{:else}
											<span class="rounded border border-red-500/30 bg-red-950/40 px-2 py-0.5 font-bold text-red-400 text-[10px] tracking-wider">{sub.verdict || 'WA'}</span>
										{/if}
									</td>
									<td class="px-4 py-3 text-[#aaaaad]">{sub.time_spent ? Math.round(sub.time_spent) + ' ms' : '0 ms'}</td>
									<td class="px-4 py-3 text-[#aaaaad]">{sub.average_memory_usage ? (sub.average_memory_usage / 1024 / 1024).toFixed(2) + ' MB' : '0 MB'}</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			{/if}
		</div>

		<!-- Pagination -->
		{#if total_pages > 1}
			<div class="mt-4 flex w-full justify-center">
				<Paginator bind:current={current_page} end={total_pages} />
			</div>
		{/if}
	{/if}
</div>

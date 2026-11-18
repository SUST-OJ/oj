<script lang="ts">
	import { onMount, onDestroy } from 'svelte';
	import { page as sveltePage } from '$app/state';
	import { api } from '$lib/api';
	import { authState } from '$lib/api/auth.svelte';
	import Heading from '$lib/components/UI/Heading/Heading.svelte';
	import { Button, ButtonKind, StateMessageBox } from '$lib/components';
	import { goto } from '$app/navigation';
	import hljs from 'highlight.js';
	import 'highlight.js/styles/github-dark.css';

	// Router Params
	const submissionId = $derived(sveltePage.params.id);

	let highlightedCode = $state('');

	// API Data States
	let submission = $state<any>(null);
	let problem = $state<any>(null);
	let testcases = $state<any[]>([]);

	// Loading & UI States
	let loading = $state(true);
	let error_message = $state('');
	let copied = $state(false);
	let expanded_testcases = $state<Record<string, boolean>>({});

	// Polling state
	let polling_interval = $state<any>(null);

	// Load submission details
	async function loadSubmissionData(initial = false) {
		if (!submissionId) return;
		if (initial) loading = true;
		error_message = '';

		try {
			// Fetch main submission details
			const { data, error } = await api.GET('/v1/submissions/{id}', {
				params: {
					path: { id: submissionId }
				}
			});

			if (error) {
				error_message = error.error?.message || 'Failed to fetch submission details.';
				stopPolling();
				return;
			}

			if (data?.success && data.data) {
				submission = data.data;

				// Fetch problem data if not already fetched
				if (!problem && submission.problem_id) {
					loadProblemData(submission.problem_id);
				}

				// If verdict is PENDING, start polling
				const isPending = submission.verdict === 'PENDING' || submission.status === 'PENDING';
				if (isPending) {
					startPolling();
				} else {
					stopPolling();
				}
			}

			// Fetch submission testcases
			const { data: tcData } = await api.GET('/v1/submissions/{id}/testcases', {
				params: {
					path: { id: submissionId }
				}
			});

			if (tcData?.success && tcData.data) {
				testcases = tcData.data;
			}
		} catch (err: any) {
			console.error(err);
			error_message = err.message || 'An unexpected error occurred.';
			stopPolling();
		} finally {
			if (initial) loading = false;
		}
	}

	// Fetch problem metadata
	async function loadProblemData(problemId: string) {
		try {
			const { data } = await api.GET('/v1/problems/{id}', {
				params: {
					path: { id: problemId }
				}
			});
			if (data?.success && data.data) {
				problem = data.data;
			}
		} catch (err) {
			console.warn('Could not fetch problem details. Showing ID only.', err);
		}
	}

	// Polling functions
	function startPolling() {
		if (polling_interval) return;
		polling_interval = setInterval(() => {
			loadSubmissionData(false);
		}, 1500);
	}

	function stopPolling() {
		if (polling_interval) {
			clearInterval(polling_interval);
			polling_interval = null;
		}
	}

	// Trigger load when submissionId is resolved
	$effect(() => {
		if (submissionId) {
			loadSubmissionData(true);
		}
	});

	// Trigger syntax highlighting when submission updates
	$effect(() => {
		if (submission?.source_code) {
			const lang = submission.language || 'plaintext';
			let hljsLang = lang.toLowerCase();
			if (hljsLang === 'c' || hljsLang === 'cpp') {
				hljsLang = 'cpp';
			}
			try {
				const highlighted = hljs.highlight(submission.source_code, { language: hljsLang });
				highlightedCode = highlighted.value;
			} catch (e) {
				console.warn('Failed to highlight syntax', e);
				highlightedCode = '';
			}
		} else {
			highlightedCode = '';
		}
	});

	onDestroy(() => {
		stopPolling();
	});

	// Utilities
	function formatTime(isoStr?: string) {
		if (!isoStr) return '';
		const date = new Date(isoStr);
		return date.toLocaleString();
	}

	function formatMemory(bytes?: number) {
		if (bytes === undefined || bytes === null) return '0.00 MB';
		return (bytes / 1024 / 1024).toFixed(2) + ' MB';
	}

	function formatTimeSpent(ms?: number) {
		if (ms === undefined || ms === null) return '0 ms';
		return Math.round(ms) + ' ms';
	}

	function toggleTestcase(id: string) {
		expanded_testcases[id] = !expanded_testcases[id];
	}

	async function copyCode() {
		if (!submission?.source_code) return;
		try {
			await navigator.clipboard.writeText(submission.source_code);
			copied = true;
			setTimeout(() => {
				copied = false;
			}, 2000);
		} catch (err) {
			console.error('Failed to copy code: ', err);
		}
	}
</script>

<svelte:head>
	<title>Submission Details | SUST Online Judge</title>
	<meta
		name="description"
		content="View online judge submission details and testcase execution metrics."
	/>
</svelte:head>

<div class="my-8 flex w-full flex-col gap-6 px-4 md:px-8">
	<!-- Breadcrumbs / Navigation Back -->
	<div class="flex items-center gap-2 text-xs font-semibold text-[#89898b]">
		<a href="/" class="transition-colors hover:text-white">Home</a>
		<span>/</span>
		{#if submission && submission.problem_id}
			<a href="/problems/{submission.problem_id}" class="transition-colors hover:text-white">
				{problem?.title || 'Problem Detail'}
			</a>
		{:else}
			<span class="transition-colors hover:text-white">Problem</span>
		{/if}
		<span>/</span>
		<span class="text-white">Submission details</span>
	</div>

	{#if loading}
		<div class="flex min-h-64 items-center justify-center py-12">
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
		<StateMessageBox class="rounded-xl border border-dashed border-[#333334] bg-[#1b1b1c]/40 py-12">
			<div class="flex flex-col gap-2 text-center">
				<span class="text-lg font-bold text-red-400">Error</span>
				<span>{error_message}</span>
				<Button kind={ButtonKind.SECONDARY} class="mt-4 px-6 py-2" onclick={() => goto('/')}>
					Back to Home
				</Button>
			</div>
		</StateMessageBox>
	{:else if submission}
		<!-- Submission detail grid layout -->
		<div class="grid grid-cols-1 gap-8 lg:grid-cols-12">
			<!-- Left/Top Section: Verdict details (lg:col-span-8) -->
			<div class="flex flex-col gap-6 lg:col-span-8">
				<!-- Big Verdict Display Panel -->
				<div
					class="relative flex flex-col gap-4 overflow-hidden rounded-xl border border-[#333334] bg-[#1b1b1c] p-6 md:p-8"
				>
					<div
						class="bg-primary/5 absolute -top-16 -right-16 h-64 w-64 rounded-full blur-3xl"
					></div>
					<div class="flex flex-col justify-between gap-4 md:flex-row md:items-center">
						<div class="flex flex-col gap-1.5">
							<span class="text-xs font-semibold tracking-wider text-[#89898b] uppercase"
								>Verdict</span
							>
							<div class="flex items-center gap-3">
								{#if submission.verdict === 'PENDING' || submission.status === 'PENDING'}
									<span
										class="animate-pulse rounded border border-blue-500/30 bg-blue-950/40 px-4 py-1.5 text-2xl font-bold text-blue-400"
									>
										PENDING
									</span>
									<span class="text-xs text-[#89898b]">Running on testcases...</span>
								{:else if submission.verdict === 'AC'}
									<span
										class="rounded border border-emerald-500/30 bg-emerald-950/40 px-4 py-1.5 text-2xl font-bold text-emerald-400"
									>
										AC
									</span>
									<span class="text-xs font-semibold text-emerald-400/70">Accepted</span>
								{:else}
									<span
										class="rounded border border-red-500/30 bg-red-950/40 px-4 py-1.5 text-2xl font-bold text-red-400"
									>
										{submission.verdict || 'WA'}
									</span>
									<span class="text-xs font-semibold text-red-400/70">
										{#if submission.verdict === 'WA'}
											Wrong Answer
										{:else if submission.verdict === 'TLE'}
											Time Limit Exceeded
										{:else if submission.verdict === 'MLE'}
											Memory Limit Exceeded
										{:else if submission.verdict === 'CE'}
											Compilation Error
										{:else if submission.verdict === 'RE'}
											Runtime Error
										{:else}
											Rejected
										{/if}
									</span>
								{/if}
							</div>
						</div>

						<div class="flex flex-wrap gap-4 text-xs">
							<div class="flex flex-col gap-1">
								<span class="text-[#89898b]">Language</span>
								<span class="font-bold text-white uppercase">{submission.language}</span>
							</div>
							<div class="border-r border-[#232324]"></div>
							<div class="flex flex-col gap-1">
								<span class="text-[#89898b]">Submitted</span>
								<span class="font-bold text-white">{formatTime(submission.created_at)}</span>
							</div>
						</div>
					</div>
					{#if submission.status && submission.status !== 'PENDING' && submission.status !== 'Compilation successful'}
						<div class="mt-2 flex flex-col gap-2 border-t border-[#333334] pt-4">
							<div class="flex items-center gap-2 text-[#89898b]">
								<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
									<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"></path>
								</svg>
								<span class="text-xs font-semibold uppercase tracking-wider">Execution / Compiler Feedback</span>
							</div>
							<div class="relative max-h-[500px] overflow-auto rounded-lg bg-[#101010] p-4 border border-[#232324]">
								<pre class="font-mono text-xs leading-relaxed whitespace-pre-wrap text-[#aaaaad] select-text">{submission.status}</pre>
							</div>
						</div>
					{/if}
				</div>

				<!-- Source Code Display with Line Numbers -->
				<div class="flex flex-col gap-4 rounded-xl border border-[#333334] bg-[#1b1b1c] p-6">
					<div class="flex items-center justify-between border-b border-[#232324] pb-3">
						<Heading level="3" class="text-base font-bold text-white">Submitted Source Code</Heading>
						<Button
							kind={ButtonKind.SECONDARY}
							class="px-3 py-1.5 text-xs font-semibold"
							onclick={copyCode}
						>
							{copied ? 'Copied!' : 'Copy Code'}
						</Button>
					</div>

					<div class="relative flex overflow-x-auto rounded-lg border border-[#232324] bg-[#101010] p-4">
						<!-- Line Numbers -->
						<div class="flex flex-col border-r border-[#333334] pr-4 text-right font-mono text-xs leading-relaxed text-[#89898b] select-none md:text-sm">
							{#if submission.source_code}
								{#each Array(submission.source_code.split('\n').length) as _, i}
									<span>{i + 1}</span>
								{/each}
							{/if}
						</div>
						<!-- Code Content -->
						<pre class="pl-4 font-mono text-xs leading-relaxed whitespace-pre text-[#aaaaad] select-text md:text-sm"><code class="hljs !bg-transparent !p-0">{#if highlightedCode}{@html highlightedCode}{:else}{submission.source_code}{/if}</code></pre>
					</div>
				</div>
			</div>

			<!-- Right Column: Performance and Testcase Details (lg:col-span-4) -->
			<div class="flex flex-col gap-6 lg:col-span-4">
				<!-- Metrics Summary Cards -->
				<div class="grid grid-cols-2 gap-4">
					<div class="flex flex-col gap-1.5 rounded-xl border border-[#333334] bg-[#1b1b1c] p-4">
						<span class="text-xs font-semibold text-[#89898b] uppercase">Execution Time</span>
						<span class="font-mono text-xl font-bold text-white">
							{formatTimeSpent(submission.time_spent)}
						</span>
						{#if problem}
							<span class="text-[10px] text-[#89898b]">Limit: {problem.time_limit !== undefined ? problem.time_limit * 1000 : 0} ms</span>
						{/if}
					</div>

					<div class="flex flex-col gap-1.5 rounded-xl border border-[#333334] bg-[#1b1b1c] p-4">
						<span class="text-xs font-semibold text-[#89898b] uppercase">Memory Spent</span>
						<span class="font-mono text-xl font-bold text-white">
							{formatMemory(submission.average_memory_usage)}
						</span>
						{#if problem}
							<span class="text-[10px] text-[#89898b]">Limit: {problem.memory_limit}MB</span>
						{/if}
					</div>
				</div>

				<!-- Testcase Details List -->
				<div class="flex flex-col gap-4 rounded-xl border border-[#333334] bg-[#1b1b1c] p-6">
					<Heading level="3" class="border-b border-[#232324] pb-2 text-base font-bold text-white">
						Testcase Details ({testcases.length})
					</Heading>

					{#if testcases.length === 0}
						{#if submission.verdict === 'PENDING' || submission.status === 'PENDING'}
							<div class="flex items-center justify-center gap-2 py-6 text-xs text-[#89898b]">
								<svg
									class="text-primary h-4 w-4 animate-spin"
									xmlns="http://www.w3.org/2000/svg"
									fill="none"
									viewBox="0 0 24 24"
								>
									<circle
										class="opacity-25"
										cx="12"
										cy="12"
										r="10"
										stroke="currentColor"
										stroke-width="4"
									></circle>
									<path
										class="opacity-75"
										fill="currentColor"
										d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
									></path>
								</svg>
								<span>Waiting for judge execution...</span>
							</div>
						{:else}
							<span class="py-4 text-center text-xs text-[#89898b]"
								>No testcase details recorded.</span
							>
						{/if}
					{:else}
						<div class="flex flex-col gap-3 pr-1">
							{#each testcases as tc}
								<div
									class="flex flex-col overflow-hidden rounded-lg border border-[#232324] bg-[#101010]"
								>
									<!-- Testcase header -->
									<button
										type="button"
										class="flex w-full cursor-pointer items-center justify-between px-4 py-3 text-left transition-colors hover:bg-[#232324]/20"
										onclick={() => toggleTestcase(tc.id)}
									>
										<div class="flex items-center gap-2 text-xs">
											<span class="font-mono font-bold text-white">#{tc.serial}</span>
											<span class="text-[#89898b]"
												>({formatTimeSpent(tc.time_spent)}, {formatMemory(tc.memory_usage)})</span
											>
										</div>

										<div class="flex items-center gap-2">
											{#if tc.verdict === 'AC'}
												<span
													class="rounded border border-emerald-500/20 bg-emerald-950/40 px-2 py-0.5 text-[10px] font-bold text-emerald-400"
												>
													AC
												</span>
											{:else if tc.verdict === 'SK'}
												<span
													class="rounded border border-[#444445] bg-[#232324] px-2 py-0.5 text-[10px] font-bold text-[#89898b]"
												>
													SKIPPED
												</span>
											{:else if tc.verdict === 'PENDING'}
												<span
													class="animate-pulse rounded border border-blue-500/20 bg-blue-950/40 px-2 py-0.5 text-[10px] font-bold text-blue-400"
												>
													PENDING
												</span>
											{:else}
												<span
													class="rounded border border-red-500/20 bg-red-950/40 px-2 py-0.5 text-[10px] font-bold text-red-400"
												>
													{tc.verdict || 'WA'}
												</span>
											{/if}

											<!-- Arrow indicator -->
											<svg
												class="h-4 w-4 text-[#89898b] transition-transform duration-200 {expanded_testcases[
													tc.id
												]
													? 'rotate-180'
													: ''}"
												fill="none"
												stroke="currentColor"
												viewBox="0 0 24 24"
											>
												<path
													stroke-linecap="round"
													stroke-linejoin="round"
													stroke-width="2"
													d="M19 9l-7 7-7-7"
												></path>
											</svg>
										</div>
									</button>

									<!-- Testcase expanded details -->
									{#if expanded_testcases[tc.id]}
										<div
											class="flex flex-col gap-2 border-t border-[#232324] bg-[#131314] px-4 py-3 text-xs"
										>
											<div class="flex flex-col gap-1">
												<span class="text-[10px] font-semibold text-[#89898b] uppercase"
													>Checker Output</span
												>
												<pre
													class="min-h-12 max-h-[400px] overflow-auto rounded border border-[#232324] bg-[#101010] p-3 font-mono text-[11px] leading-relaxed whitespace-pre-wrap break-all text-[#aaaaad] select-text"><code
														>{tc.checker_output || 'No checker output recorded.'}</code
													></pre>
											</div>
										</div>
									{/if}
								</div>
							{/each}
						</div>
					{/if}
				</div>
			</div>
		</div>
	{/if}
</div>

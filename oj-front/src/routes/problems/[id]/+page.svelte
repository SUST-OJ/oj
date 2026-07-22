<script lang="ts">
	import { onMount, onDestroy, untrack } from 'svelte';
	import { page as sveltePage } from '$app/state';
	import Heading from '$lib/components/UI/Heading/Heading.svelte';
	import { Button, ButtonKind, MonacoEditorPopup, Paginator } from '$lib/components';
	import { toast } from 'svelte-sonner';
	import { Tag } from 'lucide-svelte';
	import { api, PUBLIC_API_URL } from '$lib/api';
	import { authState } from '$lib/api/auth.svelte';
	import { goto } from '$app/navigation';
	import hljs from 'highlight.js';
	import 'highlight.js/styles/github-dark.css';

	// Router Params
	const problemId = $derived(sveltePage.params.id);

	// Tabs State
	type Tab = 'statement' | 'submission' | 'editorial';
	let active_tab = $state<Tab>('statement');

	// API Data States
	let problem = $state<any>(null);
	let testcases = $state<any[]>([]);
	let sampleTestcases = $state<{ id: string; serial: number; label?: string; input: string; output: string }[]>([]);
	let submissions = $state<any[]>([]);
	let sub_total = $state(0);
	let sub_current_page = $state(1);
	let sub_last_page = $state(1);
	const sub_limit = 20;

	// Submissions Filters
	let sub_filter_language = $state('');
	let sub_filter_verdict = $state('');

	const sub_total_pages = $derived(Math.max(1, Math.ceil(sub_total / sub_limit)));

	const tabs = $derived<Tab[]>(
		problem?.editorial ? ['statement', 'submission', 'editorial'] : ['statement', 'submission']
	);

	$effect(() => {
		if (active_tab === 'editorial' && !problem?.editorial) {
			active_tab = 'statement';
		}
	});

	// Loading & UI States
	let loading = $state(true);
	let loading_submissions = $state(false);
	let error_message = $state('');

	// Editorial Confirmation Modal State
	let showEditorialConfirmModal = $state(false);
	let editorialConfirmed = $state(false);

	function handleTabSelect(tab: Tab) {
		if (tab === 'editorial' && !editorialConfirmed) {
			showEditorialConfirmModal = true;
			return;
		}
		active_tab = tab;
	}

	function confirmEditorialAccess() {
		editorialConfirmed = true;
		showEditorialConfirmModal = false;
		active_tab = 'editorial';
	}
	let success_message = $state('');

	// Submit Form States
	let selected_lang = $state<'c' | 'cpp' | 'java' | 'python' | 'go' | 'rust'>('cpp');
	let isEditorPopupOpen = $state(false);
	let editor_code = $state('');
	let submitting = $state(false);

	const languageTemplates: Record<string, string> = {
		cpp: `#include <iostream>\n\nusing namespace std;\n\nint main() {\n    // Write your code here\n    return 0;\n}`,
		c: `#include <stdio.h>\n\nint main() {\n    // Write your code here\n    return 0;\n}`,
		python: `# Write your code here\nprint("Hello World")`,
		java: `import java.util.*;\n\npublic class Main {\n    public static void main(String[] args) {\n        // Write your code here\n    }\n}`,
		go: `package main\n\nimport "fmt"\n\nfunc main() {\n    // Write your code here\n}`,
		rust: `fn main() {\n    // Write your code here\n}`
	};

	// Auto-seed template if code is empty or unchanged template
	$effect(() => {
		const lang = selected_lang;
		untrack(() => {
			const isUnchangedTemplate =
				!editor_code ||
				!editor_code.trim() ||
				Object.values(languageTemplates).some((tmpl) => tmpl.trim() === editor_code.trim());

			if (isUnchangedTemplate) {
				editor_code = languageTemplates[lang] || '';
			}
		});
	});

	// Polling State for submissions
	let polling_interval: any = null;

	let sidebar_problems = $state<any[]>([]);

	// Fetch Problem and sample testcases
	async function loadProblemData() {
		if (!problemId) return;
		loading = true;
		error_message = '';
		try {
			// Fetch main problem details
			const { data: probData, error: probErr } = await api.GET('/v1/problems/{id}', {
				params: {
					path: { id: problemId }
				}
			});

			if (probErr) {
				error_message = probErr.error?.message || 'Failed to fetch problem details.';
				loading = false;
				return;
			}

			if (probData?.success && probData.data) {
				problem = probData.data;
			}

			// Fetch sample testcases directly from backend
			const { data: samplesData } = await api.GET('/v1/problems/{id}/samples', {
				params: {
					path: { id: problemId }
				}
			});

			if (samplesData?.success && samplesData.data) {
				sampleTestcases = samplesData.data as any[];
			}



			// Fetch submissions
			await loadSubmissions();
		} catch (err) {
			console.error(err);
			error_message = 'An unexpected error occurred.';
		} finally {
			loading = false;
		}
	}

	// Fetch other problems to show in the sidebar
	async function loadSidebarProblems() {
		try {
			const { data, error } = await api.GET('/v1/problems', {
				params: {
					query: { status: 'published', limit: 20 }
				}
			});
			if (!error && data?.success && data.data?.problems) {
				sidebar_problems = data.data.problems.map((p, index) => {
					const letter = String.fromCharCode(65 + index); // A, B, C...
					return {
						id: p.id,
						label: `${letter}. ${p.title}`
					};
				});
			}
		} catch (e) {
			console.error(e);
		}
	}

	// Fetch submissions for this problem
	async function loadSubmissions(p = sub_current_page) {
		if (!problemId || !authState.user) return;
		loading_submissions = true;
		try {
			const query: Record<string, any> = {
				problem_id: problemId,
				author: authState.user?.username,
				page: p,
				limit: sub_limit
			};
			if (sub_filter_language) query.language = sub_filter_language;
			if (sub_filter_verdict) query.verdict = sub_filter_verdict;

			const { data, error } = await api.GET('/v1/submissions', {
				params: { query }
			});
			if (!error && data?.success && data.data) {
				submissions = data.data.items || [];
				sub_total = data.data.total || 0;
				// Start polling if any submission is pending
				checkAndStartPolling();
			}
		} catch (err) {
			console.error(err);
		} finally {
			loading_submissions = false;
		}
	}

	function applySubFilters() {
		sub_current_page = 1;
		sub_last_page = 1;
		loadSubmissions(1);
	}

	function clearSubFilters() {
		sub_filter_language = '';
		sub_filter_verdict = '';
		sub_current_page = 1;
		sub_last_page = 1;
		loadSubmissions(1);
	}

	$effect(() => {
		if (sub_current_page !== sub_last_page) {
			sub_last_page = sub_current_page;
			loadSubmissions(sub_current_page);
		}
	});

	// Start polling submissions if PENDING exists
	function checkAndStartPolling() {
		const hasPending = submissions.some(
			(sub) => sub.status === 'PENDING' || sub.verdict === 'PENDING'
		);
		if (hasPending) {
			if (!polling_interval) {
				polling_interval = setInterval(async () => {
					try {
						const query: Record<string, any> = {
							problem_id: problemId,
							author: authState.user?.username,
							page: sub_current_page,
							limit: sub_limit
						};
						if (sub_filter_language) query.language = sub_filter_language;
						if (sub_filter_verdict) query.verdict = sub_filter_verdict;

						const { data, error } = await api.GET('/v1/submissions', {
							params: { query }
						});
						if (!error && data?.success && data.data) {
							submissions = data.data.items || [];
							sub_total = data.data.total || 0;
							// Stop polling if no longer pending
							const stillPending = submissions.some(
								(sub) => sub.status === 'PENDING' || sub.verdict === 'PENDING'
							);
							if (!stillPending) {
								stopPolling();
							}
						}
					} catch (e) {
						stopPolling();
					}
				}, 1500);
			}
		} else {
			stopPolling();
		}
	}

	function stopPolling() {
		if (polling_interval) {
			clearInterval(polling_interval);
			polling_interval = null;
		}
	}

	// Submit solution code
	async function handleSubmit(source_code?: string) {
		if (!authState.user) {
			goto('/login');
			return;
		}

		submitting = true;
		error_message = '';
		success_message = '';

		let final_code = source_code || editor_code;

		if (!final_code.trim()) {
			error_message = 'Please write or upload code to submit.';
			submitting = false;
			return;
		}

		try {
			const { data, error } = await api.POST('/v1/submissions', {
				body: {
					problem_id: problemId || '',
					language: selected_lang,
					source_code: final_code
				}
			});

			if (error) {
				toast.error(error.error?.message || 'Failed to submit solution.');
				error_message = error.error?.message || 'Failed to submit solution.';
			} else if (data?.success && data.data?.id) {
				goto(`/submissions/${data.data.id}`);
			}
		} catch (err) {
			console.error(err);
			toast.error('Server connection error.');
			error_message = 'Server connection error.';
		} finally {
			submitting = false;
		}
	}

	// On mount or URL params/auth state changes
	$effect(() => {
		if (authState.initialized && problemId) {
			loadProblemData();
			loadSidebarProblems();
		}
	});

	onDestroy(() => {
		stopPolling();
	});

	// Helper for format time
	function formatTime(isoStr?: string) {
		if (!isoStr) return '';
		const date = new Date(isoStr);
		return date.toLocaleString();
	}

	function parseSavedStatement(fullStatement: string) {
		let mainStatement = fullStatement || '';
		let inputFormat = '';
		let outputFormat = '';

		const inputIndex = mainStatement.indexOf('\n### Input Format\n');
		const outputIndex = mainStatement.indexOf('\n### Output Format\n');

		if (inputIndex !== -1 && outputIndex !== -1 && outputIndex > inputIndex) {
			inputFormat = mainStatement
				.substring(inputIndex + '\n### Input Format\n'.length, outputIndex)
				.trim();
			outputFormat = mainStatement.substring(outputIndex + '\n### Output Format\n'.length).trim();
			mainStatement = mainStatement.substring(0, inputIndex).trim();
		} else if (inputIndex !== -1) {
			inputFormat = mainStatement.substring(inputIndex + '\n### Input Format\n'.length).trim();
			mainStatement = mainStatement.substring(0, inputIndex).trim();
		} else if (outputIndex !== -1) {
			outputFormat = mainStatement.substring(outputIndex + '\n### Output Format\n'.length).trim();
			mainStatement = mainStatement.substring(0, outputIndex).trim();
		}

		return {
			mainStatement,
			inputFormat,
			outputFormat
		};
	}

	let parsedStatement = $derived(parseSavedStatement(problem?.statement || ''));

	// CDN Scripts checking
	let scriptsLoaded = $state(false);

	function checkScripts() {
		if (
			typeof window !== 'undefined' &&
			(window as any).katex &&
			(window as any).renderMathInElement &&
			(window as any).marked
		) {
			scriptsLoaded = true;
			return true;
		}
		return false;
	}

	onMount(() => {
		const interval = setInterval(() => {
			if (checkScripts()) {
				clearInterval(interval);
			}
		}, 100);
		return () => clearInterval(interval);
	});

	// Markdown parsing helper
	function parseMarkdown(text: string): string {
		if (typeof window !== 'undefined' && (window as any).marked) {
			try {
				return (window as any).marked.parse(text);
			} catch (e) {
				console.error(e);
			}
		}
		// Basic line break fallback
		return text.replace(/\n/g, '<br/>');
	}

	// Svelte action to auto-render math equations in element using KaTeX
	function renderMathAction(node: HTMLElement) {
		const render = () => {
			if (typeof window !== 'undefined' && (window as any).katex && (window as any).renderMathInElement) {
				(window as any).renderMathInElement(node, {
					delimiters: [
						{ left: '$$', right: '$$', display: true },
						{ left: '$', right: '$', display: false }
					],
					throwOnError: false
				});
			}
		};

		render();

		const checkInterval = setInterval(() => {
			if (typeof window !== 'undefined' && (window as any).katex && (window as any).renderMathInElement) {
				render();
				clearInterval(checkInterval);
			}
		}, 150);

		return {
			destroy() {
				clearInterval(checkInterval);
			}
		};
	}
</script>

<svelte:head>
	<title>{problem?.title || 'Problem'} | SUST Online Judge</title>
	<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/katex@0.16.9/dist/katex.min.css" />
	<script defer src="https://cdn.jsdelivr.net/npm/katex@0.16.9/dist/katex.min.js"></script>
	<script defer src="https://cdn.jsdelivr.net/npm/katex@0.16.9/dist/contrib/auto-render.min.js"></script>
	<script defer src="https://cdn.jsdelivr.net/npm/marked/marked.min.js"></script>
</svelte:head>

{#if loading}
	<div class="flex items-center justify-center py-32">
		<svg
			class="text-primary h-12 w-12 animate-spin"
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
	<div class="my-6 flex w-full flex-col gap-6">
		{#if error_message}
			<div class="rounded-lg border border-red-500/30 bg-red-950/40 px-4 py-3 text-sm text-red-200">
				{error_message}
			</div>
		{/if}
		{#if success_message}
			<div
				class="rounded-lg border border-emerald-500/30 bg-emerald-950/40 px-4 py-3 text-sm text-emerald-200"
			>
				{success_message}
			</div>
		{/if}

		<div class="grid grid-cols-1 items-start gap-8 lg:grid-cols-12">
			<!-- Left Sidebar Column (lg:col-span-4) -->
			<div class="order-2 flex flex-col gap-6 lg:order-1 lg:col-span-4">
				<!-- Submit Card -->
				<div
					class="flex flex-col gap-5 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md"
				>
					<Heading level="3" class="text-lg font-bold text-white">Submit Solution</Heading>
					<p class="-mt-2 text-xs leading-relaxed text-[#89898b]">
						Open the editor to write or upload your code.
					</p>

					{#if problem?.status === 'draft'}
						<div class="rounded-xl border border-amber-500/30 bg-amber-500/10 p-3 text-xs font-semibold leading-relaxed text-amber-400">
							⚠️ Problem is in draft. If not created properly, you may get system error when submitting.
						</div>
					{/if}

					<div class="mt-1 flex flex-col gap-3">
						{#if authState.user}
							{#if authState.user.type === 'admin' || authState.user.type === 'setter' || authState.user.verified}
								<button
									onclick={() => {
										isEditorPopupOpen = true;
									}}
									class="rounded-lg bg-[#e08e45] px-4 py-2.5 text-xs font-bold text-black shadow-sm transition-colors hover:bg-[#EE964B]"
								>
									Submit Code
								</button>
							{:else}
								<button
									onclick={() => goto('/settings')}
									class="rounded-lg bg-red-950/30 border border-red-500/20 px-4 py-2.5 text-xs font-bold text-red-400 shadow-sm transition-colors hover:bg-red-900/40"
								>
									Verify Account to Submit
								</button>
							{/if}
						{:else}
							<button
								onclick={() => goto('/login')}
								class="rounded-lg bg-primary/20 px-4 py-2.5 text-xs font-bold text-primary shadow-sm transition-colors hover:bg-primary/30"
							>
								Log in to Submit
							</button>
						{/if}
					</div>
				</div>
			</div>

			<!-- Right Main Problem Column (lg:col-span-8) -->
			<div
				class="order-1 flex flex-col gap-6 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-8 shadow-md lg:order-2 lg:col-span-8"
			>
				<!-- Problem Title and metadata -->
				<div class="flex flex-col gap-4">
					<Heading class="text-3xl font-bold text-[#EE964B]" level="1">
						{problem?.title || 'Problem Details'}
					</Heading>

					<!-- Metadata row -->
					<div class="flex flex-wrap items-center gap-4 text-xs">
						<!-- Author -->
						<div
							class="flex items-center gap-1.5 rounded-lg border border-[#333334] bg-[#232324] px-3 py-1.5 text-[#aaaaad]"
						>
							<svg
								class="text-primary h-3.5 w-3.5"
								fill="none"
								stroke="currentColor"
								viewBox="0 0 24 24"
								xmlns="http://www.w3.org/2000/svg"
							>
								<path
									stroke-linecap="round"
									stroke-linejoin="round"
									stroke-width="2"
									d="M16 7a4 4 0 11-8 0 4 4 0 018 0zM12 14a7 7 0 00-7 7h14a7 7 0 00-7-7z"
								></path>
							</svg>
							<span>
								{problem?.collaborators && problem.collaborators.length > 0
									? problem.collaborators.map((c: any) => c.full_name || c.username).join(', ')
									: 'Admin'}
							</span>
						</div>

						<!-- Time Limit -->
						<div
							class="flex items-center gap-1.5 rounded-lg border border-[#333334] bg-[#232324] px-3 py-1.5 text-[#aaaaad]"
						>
							<svg
								class="text-primary h-3.5 w-3.5"
								fill="none"
								stroke="currentColor"
								viewBox="0 0 24 24"
								xmlns="http://www.w3.org/2000/svg"
							>
								<path
									stroke-linecap="round"
									stroke-linejoin="round"
									stroke-width="2"
									d="M12 8v4l3 3m6-3a9 9 0 11-18 0 9 9 0 0118 0z"
								></path>
							</svg>
							<span
								>Time Limit: {problem?.time_limit !== undefined
									? `${problem.time_limit * 1000} ms`
									: '1000 ms'}</span
							>
						</div>

						<!-- Memory Limit -->
						<div
							class="flex items-center gap-1.5 rounded-lg border border-[#333334] bg-[#232324] px-3 py-1.5 text-[#aaaaad]"
						>
							<svg
								class="text-primary h-3.5 w-3.5"
								fill="none"
								stroke="currentColor"
								viewBox="0 0 24 24"
								xmlns="http://www.w3.org/2000/svg"
							>
								<path
									stroke-linecap="round"
									stroke-linejoin="round"
									stroke-width="2"
									d="M9 3v2m6-2v2M9 19v2m6-2v2M5 9H3m2 6H3m18-6h-2m2 6h-2M7 19h10a2 2 0 002-2V7a2 2 0 00-2-2H7a2 2 0 00-2 2v10a2 2 0 002 2z"
								></path>
							</svg>
							<span
								>Memory Limit: {problem?.memory_limit !== undefined
									? `${problem.memory_limit} MB`
									: '256 MB'}</span
							>
						</div>
					</div>

					{#if problem?.status === 'draft'}
						<div
							class="mt-2 flex items-center gap-3 rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-3 text-xs font-semibold text-amber-400 shadow-sm"
						>
							<svg class="h-5 w-5 shrink-0 text-amber-500" fill="none" stroke="currentColor" viewBox="0 0 24 24">
								<path
									stroke-linecap="round"
									stroke-linejoin="round"
									stroke-width="2"
									d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z"
								></path>
							</svg>
							<span>Problem is in draft. If not created properly, you may get system error when submitting.</span>
						</div>
					{/if}
				</div>

				<!-- Navigation Tab Bar -->
				<div class="mt-2 flex gap-8 border-b border-[#333334] pb-0 text-sm font-semibold">
					{#each tabs as tab}
						<button
							onclick={() => handleTabSelect(tab)}
							class="border-b-2 pb-3 capitalize transition-all duration-200 cursor-pointer
							{active_tab === tab
								? 'border-primary text-primary font-bold'
								: 'border-transparent text-[#aaaaad] hover:text-white'}"
						>
							{tab}
						</button>
					{/each}
				</div>

				<!-- Tab Contents -->
				<div class="mt-2 flex flex-col gap-6">
					<!-- 1. Statement Tab -->
					{#if active_tab === 'statement'}
						<div class="flex flex-col gap-6 text-sm leading-relaxed text-[#c5c5c9]">
							<!-- Description -->
							<div class="flex flex-col gap-2">
								<h3 class="text-xs font-bold tracking-wider text-[#EE964B] uppercase">Statement</h3>
								<div class="markdown-content" use:renderMathAction>
									{@html parseMarkdown(parsedStatement.mainStatement || '')}
								</div>
							</div>

							<!-- Input Format -->
							{#if parsedStatement.inputFormat}
								<div class="flex flex-col gap-2">
									<h3 class="text-xs font-bold tracking-wider text-[#EE964B] uppercase">
										Input Format
									</h3>
									<div class="markdown-content" use:renderMathAction>
										{@html parseMarkdown(parsedStatement.inputFormat)}
									</div>
								</div>
							{/if}

							<!-- Output Format -->
							{#if parsedStatement.outputFormat}
								<div class="flex flex-col gap-2">
									<h3 class="text-xs font-bold tracking-wider text-[#EE964B] uppercase">
										Output Format
									</h3>
									<div class="markdown-content" use:renderMathAction>
										{@html parseMarkdown(parsedStatement.outputFormat)}
									</div>
								</div>
							{/if}

							<!-- Sample Testcases / Examples -->
							{#if sampleTestcases.length > 0}
								<div class="flex flex-col gap-6">
									{#each sampleTestcases as sample, idx}
										<div class="flex flex-col gap-2.5">
											<h3 class="text-xs font-bold tracking-wider text-[#EE964B] uppercase">
												{sampleTestcases.length > 1 ? `Example ${idx + 1}` : 'Example'}
											</h3>
											<div class="grid grid-cols-1 gap-4 md:grid-cols-2">
												{#if sample.input}
													<div class="flex flex-col gap-2">
														<span class="text-xs font-bold text-[#aaaaad]">Input</span>
														<pre
															class="rounded-lg border border-[#333334] bg-[#232324] p-4 font-mono text-xs whitespace-pre-wrap text-white">{sample.input}</pre>
													</div>
												{/if}
												{#if sample.output}
													<div class="flex flex-col gap-2">
														<span class="text-xs font-bold text-[#aaaaad]">Output</span>
														<pre
															class="rounded-lg border border-[#333334] bg-[#232324] p-4 font-mono text-xs whitespace-pre-wrap text-white">{sample.output}</pre>
													</div>
												{/if}
											</div>
										</div>
									{/each}
								</div>
							{/if}

							<!-- Note -->
							{#if problem?.note}
								<div class="flex flex-col gap-2">
									<h3 class="text-xs font-bold tracking-wider text-[#EE964B] uppercase">Note</h3>
									<div class="markdown-content" use:renderMathAction>
										{@html parseMarkdown(problem?.note)}
									</div>
								</div>
							{/if}
						</div>
					{/if}

					<!-- 3. Submission Tab -->
					{#if active_tab === 'submission'}
						<div class="flex flex-col gap-4">
							<Heading level="3" class="text-lg font-bold text-white">My Submissions</Heading>

							<!-- Filter Bar -->
							<div
								class="grid grid-cols-1 items-end gap-4 rounded-xl border border-[#333334] bg-[#232324]/40 p-4 sm:grid-cols-3"
							>
								<div class="flex w-full flex-col gap-1">
									<label for="sub-language" class="text-xs font-semibold text-[#89898b]"
										>Language</label
									>
									<select
										id="sub-language"
										bind:value={sub_filter_language}
										class="w-full cursor-pointer rounded-lg border border-[#333334] bg-[#101010] px-3 py-1.5 text-xs text-white outline-none transition-all focus:border-primary focus:ring-1 focus:ring-primary/20"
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

								<div class="flex w-full flex-col gap-1">
									<label for="sub-verdict" class="text-xs font-semibold text-[#89898b]"
										>Verdict</label
									>
									<select
										id="sub-verdict"
										bind:value={sub_filter_verdict}
										class="w-full cursor-pointer rounded-lg border border-[#333334] bg-[#101010] px-3 py-1.5 text-xs text-white outline-none transition-all focus:border-primary focus:ring-1 focus:ring-primary/20"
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

								<div class="flex w-full gap-2">
									<button
										type="button"
										onclick={applySubFilters}
										class="w-full cursor-pointer rounded-lg border border-primary bg-primary px-3 py-1.5 text-xs font-semibold text-white shadow-sm transition-colors hover:border-orange-600 hover:bg-orange-600 active:bg-orange-700"
									>
										Filter
									</button>
									<button
										type="button"
										onclick={clearSubFilters}
										class="w-full cursor-pointer rounded-lg border border-[#333334] bg-[#1b1b1c] px-3 py-1.5 text-xs font-semibold text-[#aaaaad] shadow-sm transition-colors hover:border-[#555556] hover:bg-[#232324] hover:text-white active:bg-[#2a2a2b]"
									>
										Clear
									</button>
								</div>
							</div>

							{#if loading_submissions}
								<div class="flex justify-center py-8">
									<svg
										class="h-6 w-6 animate-spin text-primary"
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
								</div>
							{:else if submissions.length === 0}
								<div
									class="rounded-xl border border-[#333334] bg-[#232324] py-6 text-center text-sm text-[#89898b]"
								>
									No submissions found for this problem matching your filters.
								</div>
							{:else}
								<div class="overflow-x-auto">
									<table class="w-full border-collapse text-left text-xs">
										<thead>
											<tr class="border-b border-[#333334] text-[#89898b]">
												<th class="px-4 py-3">ID</th>
												<th class="px-4 py-3">Submitted At</th>
												<th class="px-4 py-3">Language</th>
												<th class="px-4 py-3">Verdict</th>
												<th class="px-4 py-3">Time Spent</th>
												<th class="px-4 py-3">Memory</th>
											</tr>
										</thead>
										<tbody>
											{#each submissions as sub}
												<tr
													class="border-b border-[#232324] transition-colors hover:bg-[#232324]/50"
												>
													<td class="px-4 py-3 font-mono font-bold">
														<a
															href="/submissions/{sub.id}"
															class="text-primary hover:text-secondary transition-colors hover:underline"
														>
															{sub.id?.substring(0, 8)}
														</a>
													</td>
													<td class="px-4 py-3 text-[#aaaaad]">{formatTime(sub.created_at)}</td>
													<td class="px-4 py-3 text-[#aaaaad] uppercase">{sub.language}</td>
													<td class="px-4 py-3">
														{#if sub.status === 'PENDING' || sub.verdict === 'PENDING'}
															<span
																class="animate-pulse rounded border border-blue-500/30 bg-blue-950/40 px-2 py-0.5 font-bold text-blue-400"
															>
																PENDING
															</span>
														{:else if sub.verdict === 'AC'}
															<span
																class="rounded border border-emerald-500/30 bg-emerald-950/40 px-2 py-0.5 font-bold text-emerald-400"
															>
																AC
															</span>
														{:else}
															<span
																class="rounded border border-red-500/30 bg-red-950/40 px-2 py-0.5 font-bold text-red-400"
															>
																{sub.verdict || 'WA'}
															</span>
														{/if}
													</td>
													<td class="px-4 py-3 text-[#aaaaad]"
														>{sub.time_spent ? Math.round(sub.time_spent) + ' ms' : '0 ms'}</td
													>
													<td class="px-4 py-3 text-[#aaaaad]"
														>{sub.average_memory_usage
															? (sub.average_memory_usage / 1024 / 1024).toFixed(2) + ' MB'
															: '0 MB'}</td
													>
												</tr>
											{/each}
										</tbody>
									</table>
								</div>

								{#if sub_total_pages > 1}
									<div class="mt-4 flex justify-center">
										<Paginator bind:current={sub_current_page} end={sub_total_pages} />
									</div>
								{/if}
							{/if}
						</div>
					{/if}

					<!-- 5. Editorial Tab -->
					{#if active_tab === 'editorial'}
						<div class="flex flex-col gap-6 text-sm leading-relaxed text-[#c5c5c9]">
							<!-- Main editorial text -->
							<div class="markdown-content" use:renderMathAction>
								{@html parseMarkdown(problem?.editorial || '')}
							</div>
						</div>
					{/if}

					<!-- Topics tags at the bottom of Right Column -->
					<div class="mt-4 flex flex-col gap-3 border-t border-[#333334] pt-5">
						<span class="text-sm font-bold text-white">Topics</span>
						<div class="flex flex-wrap items-center gap-2.5">
							{#each problem?.tags && problem.tags.length > 0 ? problem.tags : ['Greedy', 'Dynamic Programming', 'Data structures'] as tag}
								<span
									class="flex items-center gap-1.5 rounded-lg border border-[#333334] bg-[#232324] px-3.5 py-1.5 text-xs font-semibold text-[#aaaaad]"
								>
									<Tag class="text-primary h-3.5 w-3.5" />
									{tag}
								</span>
							{/each}
						</div>
					</div>
				</div>
			</div>
		</div>
	</div>
{/if}

<!-- Editorial Confirmation Modal -->
{#if showEditorialConfirmModal}
	<div
		onclick={() => (showEditorialConfirmModal = false)}
		onkeydown={(e) => e.key === 'Escape' && (showEditorialConfirmModal = false)}
		class="fixed inset-0 z-50 flex items-center justify-center bg-black/80 p-4 backdrop-blur-sm transition-all"
		role="dialog"
		aria-modal="true"
		tabindex="-1"
	>
		<div
			onclick={(e) => e.stopPropagation()}
			onkeydown={(e) => e.stopPropagation()}
			role="document"
			tabindex="0"
			class="relative w-full max-w-lg overflow-hidden rounded-2xl border border-amber-500/30 bg-[#1b1b1c] p-6 text-white shadow-2xl transition-all"
		>
			<!-- Header badge & title -->
			<div class="flex items-start gap-4">
				<div class="flex h-12 w-12 shrink-0 items-center justify-center rounded-2xl border border-amber-500/30 bg-amber-500/10 text-amber-400">
					<svg class="h-6 w-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
						<path
							stroke-linecap="round"
							stroke-linejoin="round"
							stroke-width="2"
							d="M9.663 17h4.673M12 3v1m6.364 1.636l-.707.707M21 12h-1M4 12H3m3.343-5.657l-.707-.707m2.828 9.9a5 5 0 117.072 0l-.548.547A3.374 3.374 0 0014 18.469V19a2 2 0 11-4 0v-.531c0-.895-.356-1.754-.988-2.386l-.548-.547z"
						/>
					</svg>
				</div>
				<div class="flex flex-col gap-1">
					<h3 class="text-lg font-extrabold text-amber-400">Push Yourself to Try Harder!</h3>
					<p class="text-xs font-semibold text-[#aaaaad]">
						Are you sure you want to view the editorial solution right now?
					</p>
				</div>
			</div>

			<!-- Motivational Box -->
			<div class="mt-5 rounded-xl border border-[#333334] bg-[#232324]/60 p-4 text-xs leading-relaxed text-[#c5c5c9]">
				<p class="font-bold text-amber-200 mb-2">
					💡 Competitive programming is all about building problem-solving grit:
				</p>
				<ul class="flex flex-col gap-1.5 list-disc list-inside text-[#b8b8bc]">
					<li>Have you tested manual examples with pen & paper?</li>
					<li>Have you checked edge cases (e.g. N=1, zeros, max constraints)?</li>
					<li>Have you analyzed the expected time & space complexity?</li>
				</ul>
				<p class="mt-3 text-[11px] text-[#89898b] italic">
					Viewing the solution early reduces long-term skill growth and deprives you of that awesome "Aha!" moment.
				</p>
			</div>

			<!-- Action buttons -->
			<div class="mt-6 flex flex-col-reverse sm:flex-row items-center justify-end gap-3">
				<button
					type="button"
					onclick={() => (showEditorialConfirmModal = false)}
					class="w-full sm:w-auto rounded-xl bg-orange-600 px-5 py-2.5 text-xs font-bold text-black shadow-md transition-all hover:bg-orange-500 cursor-pointer"
				>
					💪 Keep Trying (Recommended)
				</button>
				<button
					type="button"
					onclick={confirmEditorialAccess}
					class="w-full sm:w-auto rounded-xl border border-[#333334] bg-[#2a2a2b] px-4 py-2.5 text-xs font-bold text-[#aaaaad] transition-all hover:bg-[#333334] hover:text-white cursor-pointer"
				>
					Reveal Editorial Anyway
				</button>
			</div>
		</div>
	</div>
{/if}

<MonacoEditorPopup
	bind:isOpen={isEditorPopupOpen}
	bind:code={editor_code}
	bind:language={selected_lang}
	{submitting}
	onSubmit={handleSubmit}
/>

<style>
	:global(.markdown-content h1),
	:global(.markdown-content h2),
	:global(.markdown-content h3),
	:global(.markdown-content h4) {
		color: var(--color-primary, #ee964b);
		font-weight: 700;
		margin-top: 1.25rem;
		margin-bottom: 0.5rem;
	}
	:global(.markdown-content ul) {
		list-style-type: disc;
		padding-left: 1.25rem;
		margin-top: 0.5rem;
		margin-bottom: 0.5rem;
	}
	:global(.markdown-content li) {
		margin-bottom: 0.25rem;
	}
	:global(.markdown-content p) {
		margin-bottom: 0.75rem;
	}
	:global(.markdown-content p:last-child) {
		margin-bottom: 0;
	}
</style>

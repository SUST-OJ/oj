<script lang="ts">
	import { onMount, onDestroy, untrack } from 'svelte';
	import { page as sveltePage } from '$app/state';
	import Heading from '$lib/components/UI/Heading/Heading.svelte';
	import { Button, ButtonKind } from '$lib/components';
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
	let sample_input = $state<string>('');
	let sample_output = $state<string>('');
	let submissions = $state<any[]>([]);

	const tabs = $derived<Tab[]>(
		problem?.editorial
			? ['statement', 'submission', 'editorial']
			: ['statement', 'submission']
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
	let success_message = $state('');

	// Submit Form States
	let selected_lang = $state<'c' | 'cpp' | 'java' | 'python' | 'go' | 'rust'>('cpp');
	let editor_open = $state(true); // Open by default
	let editor_code = $state('');
	let lineCount = $derived(editor_code.split('\n').length);
	let selected_file = $state<File | null>(null);
	let file_input: HTMLInputElement | null = $state(null);
	let submitting = $state(false);

	let textareaEl: HTMLTextAreaElement | null = $state(null);
	let lineNumbersEl: HTMLDivElement | null = $state(null);
	let codeOverlayEl: HTMLPreElement | null = $state(null);

	const languageTemplates: Record<string, string> = {
		cpp: `#include <iostream>\n\nusing namespace std;\n\nint main() {\n    // Write your code here\n    return 0;\n}`,
		c: `#include <stdio.h>\n\nint main() {\n    // Write your code here\n    return 0;\n}`,
		python: `# Write your code here\nprint("Hello World")`,
		java: `import java.util.*;\n\npublic class Main {\n    public static void main(String[] args) {\n        // Write your code here\n    }\n}`,
		go: `package main\n\nimport "fmt"\n\nfunc main() {\n    // Write your code here\n}`,
		rust: `fn main() {\n    // Write your code here\n}`
	};

	// Auto-seed template if code is empty (untrack editor_code to prevent recursive tracking issues)
	$effect(() => {
		const lang = selected_lang;
		untrack(() => {
			if (!editor_code || !editor_code.trim()) {
				editor_code = languageTemplates[lang] || '';
			}
		});
	});

	let highlightedCode = $derived.by(() => {
		const code = editor_code;
		const lang = selected_lang || 'cpp';
		let hljsLang = lang.toLowerCase();
		if (hljsLang === 'c' || hljsLang === 'cpp') {
			hljsLang = 'cpp';
		}
		try {
			const highlighted = hljs.highlight(code, { language: hljsLang });
			return highlighted.value + (code.endsWith('\n') ? '\n ' : '');
		} catch (e) {
			return code;
		}
	});

	function handleKeyDown(e: KeyboardEvent) {
		if (e.key === 'Tab') {
			e.preventDefault();
			const textarea = e.currentTarget as HTMLTextAreaElement;
			const start = textarea.selectionStart;
			const end = textarea.selectionEnd;

			const tabValue = '    ';
			editor_code = editor_code.substring(0, start) + tabValue + editor_code.substring(end);

			setTimeout(() => {
				textarea.selectionStart = textarea.selectionEnd = start + tabValue.length;
			}, 0);
		}
	}

	function handleScroll() {
		if (textareaEl) {
			if (lineNumbersEl) {
				lineNumbersEl.scrollTop = textareaEl.scrollTop;
			}
			if (codeOverlayEl) {
				codeOverlayEl.scrollTop = textareaEl.scrollTop;
				codeOverlayEl.scrollLeft = textareaEl.scrollLeft;
			}
		}
	}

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

			// Fetch testcases
			const { data: tcData } = await api.GET('/v1/problems/{id}/testcases', {
				params: {
					path: { id: problemId }
				}
			});

			if (tcData?.success && tcData.data) {
				testcases = tcData.data;
				// Find samples and try fetching files or use fallback
				const samples = testcases.filter((tc: any) => tc.is_sample);
				if (samples.length > 0) {
					// Fetch sample input
					try {
						const sampleTc = samples[0];
						const response = await fetch(`${PUBLIC_API_URL}${sampleTc.input_url}`);
						if (response.ok) {
							sample_input = await response.text();
						}
					} catch (e) {
						console.warn('Could not load sample input file content. Using fallback.');
					}

					// Fetch sample output
					try {
						const sampleTc = samples[0];
						if (sampleTc.output_url) {
							const response = await fetch(`${PUBLIC_API_URL}${sampleTc.output_url}`);
							if (response.ok) {
								sample_output = await response.text();
							}
						}
					} catch (e) {
						console.warn('Could not load sample output file content. Using fallback.');
					}
				}
			}

			// Fallback text if sample files are empty
			if (!sample_input) {
				sample_input = '3\n6\n2 3 6 8 3 4\n5\n2 7 9 10 54 21\n3\n4 65 23';
			}
			if (!sample_output) {
				sample_output = 'YES\nNO\nYES';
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
	async function loadSubmissions() {
		if (!problemId || !authState.user) return;
		loading_submissions = true;
		try {
			const { data, error } = await api.GET('/v1/submissions', {
				params: {
					query: { problem_id: problemId, limit: 50 }
				}
			});
			if (!error && data?.success && data.data?.items) {
				submissions = data.data.items;
				// Start polling if any submission is pending
				checkAndStartPolling();
			}
		} catch (err) {
			console.error(err);
		} finally {
			loading_submissions = false;
		}
	}

	// Start polling submissions if PENDING exists
	function checkAndStartPolling() {
		const hasPending = submissions.some(
			(sub) => sub.status === 'PENDING' || sub.verdict === 'PENDING'
		);
		if (hasPending) {
			if (!polling_interval) {
				polling_interval = setInterval(async () => {
					try {
						const { data, error } = await api.GET('/v1/submissions', {
							params: {
								query: { problem_id: problemId, limit: 50 }
							}
						});
						if (!error && data?.success && data.data?.items) {
							submissions = data.data.items;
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

	// File selection handler
	function handleFileChange(event: Event) {
		const target = event.target as HTMLInputElement;
		if (target.files && target.files.length > 0) {
			selected_file = target.files[0];
		}
	}

	// Submit solution code
	async function handleSubmit() {
		if (!authState.user) {
			goto('/login');
			return;
		}

		submitting = true;
		error_message = '';
		success_message = '';

		let source_code = '';

		if (selected_file) {
			// Read file text
			try {
				source_code = await new Promise<string>((resolve, reject) => {
					const reader = new FileReader();
					reader.onload = () => resolve(reader.result as string);
					reader.onerror = reject;
					reader.readAsText(selected_file!);
				});
			} catch (err) {
				error_message = 'Failed to read selected file.';
				submitting = false;
				return;
			}
		} else if (editor_open && editor_code.trim()) {
			source_code = editor_code;
		} else {
			error_message = 'Please upload a file or write code in the editor.';
			submitting = false;
			return;
		}

		try {
			const { data, error } = await api.POST('/v1/submissions', {
				body: {
					problem_id: problemId || '',
					language: selected_lang,
					source_code
				}
			});

			if (error) {
				error_message = error.error?.message || 'Failed to submit solution.';
			} else if (data?.success) {
				success_message = 'Solution submitted successfully!';
				active_tab = 'submission';
				selected_file = null;
				if (file_input) file_input.value = '';
				await loadSubmissions();
			}
		} catch (err) {
			console.error(err);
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
			inputFormat = mainStatement.substring(inputIndex + '\n### Input Format\n'.length, outputIndex).trim();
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

	// Fallback Markdown content with mathematical formulas
	const defaultStatement = `Given a natural number $n$. Find a permutation* $p$ of length $n$, such that for each $i$ ($2\\le i\\le n-1$) there exists a $j$ ($i\\le j\\le n$) such that $p_i = p_j \\oplus i$.

It can be proven that under the constraints of the problem, there exists at least one suitable permutation $p$.`;

	const defaultInputFormat = `Each test contains multiple test cases. The first line contains the number of test cases $t$ ($1 \\le t \\le 10^4$). The description of the test cases follows.

The only line of each test case contains a single integer $n$ ($3 \\le n \\le 2 \\cdot 10^5$) — the length of the permutation.

It is guaranteed that the sum of $n$ across all test cases does not exceed $2 \\cdot 10^5$.`;

	const defaultOutputFormat = `For each test case, output $n$ integers $p_1, p_2, \\dots, p_n$ — the permutation $p$. If there are multiple solutions, you may output any of them.`;

	const defaultNote = `In the first test case, the permutation $p=[2,1,3]$ is suitable since $p_2=1$ and $p_3=2=p_6 \\oplus 2$. In the second test case, the permutation $p=[3,6,2,5,1,4]$ is suitable, as:

* $p_2 = 6 = 4 \\oplus 2 = p_6 \\oplus 2$
* $p_3 = 2 = 1 \\oplus 3 = p_5 \\oplus 3$
* $p_4 = 5 = 1 \\oplus 4 = p_5 \\oplus 4$
* $p_5 = 1 = 4 \\oplus 5 = p_6 \\oplus 5$`;

	const defaultEditorial = `Suppose $n$ is at position $j$. Assume $j < n$. Then $p_i=p_j=p_j \\oplus i$ for some $i$. But $p_i \\oplus i=p_j$, since $p_i=p_j \\oplus n$, while $p_j < n$ — a contradiction. Hence $j=n$. But then $p_{n-1}=p_n \\oplus (n-1)$. However $p_n \\oplus (n-1)$ is larger than $n$, while $p_{n-1}$ is smaller — again a contradiction.

For $n \\neq 2^x$, we show that an example does exist.

Consider the examples from part C1. Notice that for odd $n$, the example works, because $p_1=n-1$, and somewhere later the number $n$ occurs, and $n \\oplus 1 = -(n-1)$. Now consider the example for even $n$.

Write $n = 2^x + r$, where $r < 2^x$ (in other words, $x$ is the highest bit of $n$). Then let us swap $p_1$ and $p_r$. Let's see what has changed. Since for all $i \\ge 2$ earlier the only $j$ was $n$, the only number that could be broken is the one at position $r$. But now $p_r=n$. Notice that $2^x \\oplus r = n$, and the number $2^x$ is at position $2^x+1$. Thus, for $j=r$, a suitable $j$ is now $j=2^x+1 > r$.

It remains to check that $r=1$ has a suitable $j$. Take $j=r+1$. Since $n$ is even, $r$ is even. Then $p_j=r$ and $p_1=r+1$. Indeed: $r+1=r \\oplus 1$.`;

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
			if (typeof window !== 'undefined' && (window as any).renderMathInElement) {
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
			if (typeof window !== 'undefined' && (window as any).renderMathInElement) {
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
	<script src="https://cdn.jsdelivr.net/npm/katex@0.16.9/dist/katex.min.js"></script>
	<script src="https://cdn.jsdelivr.net/npm/katex@0.16.9/dist/contrib/auto-render.min.js"></script>
	<script src="https://cdn.jsdelivr.net/npm/marked/marked.min.js"></script>
</svelte:head>

{#if !authState.user && authState.initialized}
	<!-- Elegant Unauthenticated Guard -->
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
			You must be authenticated to view problem statements and submit solutions.
		</p>
		<Button
			kind={ButtonKind.PRIMARY}
			class="w-full py-2.5 font-bold"
			onclick={() => goto('/login')}
		>
			Sign In
		</Button>
	</div>
{:else if loading}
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
				<!-- Contest / Dashboard Card -->
				<div
					class="flex flex-col gap-5 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md"
				>
					<div class="flex flex-col gap-3">
						<h3 class="text-base leading-snug font-bold text-white">SUST Online Judge</h3>
						<div>
							<button
								onclick={() => goto('/problems')}
								class="rounded-lg bg-[#e08e45] px-4 py-2 text-xs font-bold text-black shadow-sm transition-colors hover:bg-[#EE964B]"
							>
								Problems Archive
							</button>
						</div>
					</div>

					<div class="flex flex-col gap-3 border-t border-[#333334] pt-4">
						<h4 class="text-xs font-bold tracking-wider text-[#89898b] uppercase">
							Other Problems
						</h4>
						<div class="flex flex-col gap-2.5">
							{#each sidebar_problems as sp}
								<button
									onclick={() => goto('/problems/' + sp.id)}
									class="flex items-center gap-2 text-left text-sm font-semibold transition-all duration-200 hover:translate-x-1
									{sp.id === problemId ? 'text-primary font-bold' : 'text-[#aaaaad]'}"
								>
									{#if sp.id === problemId}
										<span class="bg-primary h-1.5 w-1.5 rounded-full"></span>
									{/if}
									{sp.label}
								</button>
							{/each}
						</div>
					</div>

					<div class="grid grid-cols-2 gap-3 border-t border-[#333334] pt-4">
						<button
							onclick={() => goto('/problems')}
							class="rounded-lg border border-[#333334] px-3 py-2 text-xs font-semibold text-white transition-colors hover:bg-[#232324]"
						>
							Browse All
						</button>
						<button
							class="rounded-lg border border-[#333334] px-3 py-2 text-xs font-semibold text-white transition-colors hover:bg-[#232324]"
							onclick={() => (active_tab = 'submission')}
						>
							My Submissions
						</button>
					</div>
				</div>

				<!-- Submit Card -->
				<div
					class="flex flex-col gap-5 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md"
				>
					<Heading level="3" class="text-lg font-bold text-white">Submit</Heading>
					<p class="-mt-2 text-xs leading-relaxed text-[#89898b]">
						Choose your programming language, and click submit.
					</p>

					<!-- Language Selector -->
					<div class="flex flex-col gap-1.5">
						<label class="text-xs font-semibold text-[#aaaaad]" for="lang-select">Language</label>
						<select
							id="lang-select"
							bind:value={selected_lang}
							class="focus:border-primary w-full rounded-lg border border-[#333334] bg-[#232324] px-3 py-2 text-sm font-semibold text-white focus:outline-none"
						>
							<option value="cpp">C++23 GCC 13.2</option>
							<option value="c">C11 GCC 13.2</option>
							<option value="python">Python 3.11</option>
							<option value="java">Java 21 OpenJDK</option>
							<option value="go">Go 1.22</option>
							<option value="rust">Rust 1.75</option>
						</select>
					</div>

					<!-- File Selection -->
					<div class="flex flex-col gap-2">
						<input
							type="file"
							bind:this={file_input}
							onchange={handleFileChange}
							class="hidden"
							id="solution-file"
						/>
						<label
							for="solution-file"
							class="hover:border-primary/50 flex cursor-pointer flex-col items-center justify-center gap-1.5 rounded-lg border border-dashed border-[#333334] bg-[#232324] px-4 py-3 text-[#aaaaad] transition-all duration-300 hover:text-white"
						>
							<svg
								class="h-6 w-6 text-[#89898b]"
								fill="none"
								stroke="currentColor"
								viewBox="0 0 24 24"
								xmlns="http://www.w3.org/2000/svg"
							>
								<path
									stroke-linecap="round"
									stroke-linejoin="round"
									stroke-width="2"
									d="M7 16a4 4 0 01-.88-7.903A5 5 0 1115.9 6L16 6a5 5 0 011 9.9M15 13l-3-3m0 0l-3 3m3-3v12"
								></path>
							</svg>
							<span class="text-xs font-semibold">
								{selected_file ? selected_file.name : 'Choose file'}
							</span>
							{#if !selected_file}
								<span class="text-[10px] text-[#5e5e60]">No file chosen</span>
							{/if}
						</label>
					</div>

					<!-- Submit Actions -->
					<div class="mt-1 grid grid-cols-2 gap-3">
						<button
							onclick={handleSubmit}
							disabled={submitting}
							class="rounded-lg bg-[#e08e45] px-4 py-2.5 text-xs font-bold text-black shadow-sm transition-colors hover:bg-[#EE964B] disabled:bg-gray-700"
						>
							{submitting ? 'Submitting...' : 'Submit'}
						</button>
						<button
							onclick={() => {
								editor_open = !editor_open;
							}}
							class="rounded-lg border border-[#333334] px-4 py-2.5 text-xs font-semibold text-white transition-colors hover:bg-[#232324]"
						>
							{editor_open ? 'Close Editor' : 'Open Editor'}
						</button>
					</div>

					<!-- Inline Code Editor (Custom Minimal Highlighted Editor) -->
					{#if editor_open}
						<div class="mt-2 flex flex-col gap-2">
							<div class="flex items-center justify-between">
								<label class="text-xs font-semibold text-[#aaaaad]" for="editor-text"
									>Source Code Editor</label
								>
								<span class="text-[10px] text-[#5e5e60] uppercase tracking-wider font-bold">Highlighting Active ({selected_lang})</span>
							</div>
							<div class="flex border border-[#333334] rounded-lg bg-[#101010] overflow-hidden focus-within:border-orange-500/80 h-72">
								<!-- Line Numbers Column -->
								<div 
									bind:this={lineNumbersEl}
									class="bg-[#1b1b1c] text-[#5e5e60] select-none text-right flex flex-col shrink-0 min-w-10 overflow-hidden font-mono border-r border-[#2a2a2b]"
									style="padding-top: 12px !important; padding-bottom: 12px !important; font-size: 12px !important; line-height: 1.5rem !important;"
								>
									{#each Array.from({ length: lineCount }) as _, i}
										<span style="height: 1.5rem !important; display: block;">{i + 1}</span>
									{/each}
								</div>
								
								<!-- Editor Area container (both code block and textarea overlay) -->
								<div class="relative flex-1 h-full overflow-hidden">
									<!-- Highlighted Code Overlay -->
									<pre 
										bind:this={codeOverlayEl}
										class="absolute inset-0 pointer-events-none font-mono overflow-hidden whitespace-pre text-white select-none m-0 border-0"
										style="font-size: 12px !important; line-height: 1.5rem !important; padding: 12px !important; box-sizing: border-box !important; tab-size: 4 !important; -moz-tab-size: 4 !important;"
									><code class="hljs bg-transparent block min-h-full" style="padding: 0 !important; margin: 0 !important; font-size: inherit !important; line-height: inherit !important; font-family: inherit !important;">{@html highlightedCode}</code></pre>
									
									<!-- Interactive Textarea -->
									<textarea
										bind:this={textareaEl}
										id="editor-text"
										bind:value={editor_code}
										onkeydown={handleKeyDown}
										onscroll={handleScroll}
										placeholder="// Write or paste your solution code here..."
										class="absolute inset-0 bg-transparent text-transparent caret-orange-500 focus:outline-none resize-none h-full font-mono overflow-auto whitespace-pre select-text border-0"
										style="font-size: 12px !important; line-height: 1.5rem !important; padding: 12px !important; box-sizing: border-box !important; tab-size: 4 !important; -moz-tab-size: 4 !important;"
									></textarea>
								</div>
							</div>
						</div>
					{/if}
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
				</div>

				<!-- Navigation Tab Bar -->
				<div class="mt-2 flex gap-8 border-b border-[#333334] pb-0 text-sm font-semibold">
					{#each tabs as tab}
						<button
							onclick={() => (active_tab = tab)}
							class="border-b-2 pb-3 capitalize transition-all duration-200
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
								<h3 class="text-xs font-bold text-[#EE964B] uppercase tracking-wider">Statement</h3>
								<div class="markdown-content" use:renderMathAction>
									{@html parseMarkdown(parsedStatement.mainStatement || defaultStatement)}
								</div>
							</div>

							<!-- Input Format -->
							<div class="flex flex-col gap-2">
								<h3 class="text-xs font-bold text-[#EE964B] uppercase tracking-wider">Input Format</h3>
								<div class="markdown-content" use:renderMathAction>
									{@html parseMarkdown(parsedStatement.inputFormat || defaultInputFormat)}
								</div>
							</div>

							<!-- Output Format -->
							<div class="flex flex-col gap-2">
								<h3 class="text-xs font-bold text-[#EE964B] uppercase tracking-wider">Output Format</h3>
								<div class="markdown-content" use:renderMathAction>
									{@html parseMarkdown(parsedStatement.outputFormat || defaultOutputFormat)}
								</div>
							</div>

							<!-- Sample Testcases / Examples -->
							{#if problem?.example_input || problem?.example_output}
								<div class="flex flex-col gap-2.5">
									<h3 class="text-xs font-bold text-[#EE964B] uppercase tracking-wider">Example</h3>
									<div class="grid grid-cols-1 gap-4 md:grid-cols-2">
										<div class="flex flex-col gap-2">
											<span class="text-xs font-bold text-[#aaaaad]">Input</span>
											<pre
												class="rounded-lg border border-[#333334] bg-[#232324] p-4 font-mono text-xs whitespace-pre-wrap text-white">{problem.example_input || ''}</pre>
										</div>
										<div class="flex flex-col gap-2">
											<span class="text-xs font-bold text-[#aaaaad]">Output</span>
											<pre
												class="rounded-lg border border-[#333334] bg-[#232324] p-4 font-mono text-xs whitespace-pre-wrap text-white">{problem.example_output || ''}</pre>
										</div>
									</div>
								</div>
							{:else}
								<div class="flex flex-col gap-2.5">
									<h3 class="text-xs font-bold text-[#EE964B] uppercase tracking-wider">Example</h3>
									<div class="grid grid-cols-1 gap-4 md:grid-cols-2">
										<div class="flex flex-col gap-2">
											<span class="text-xs font-bold text-[#aaaaad]">Input</span>
											<pre
												class="rounded-lg border border-[#333334] bg-[#232324] p-4 font-mono text-xs whitespace-pre-wrap text-white">{sample_input}</pre>
										</div>
										<div class="flex flex-col gap-2">
											<span class="text-xs font-bold text-[#aaaaad]">Output</span>
											<pre
												class="rounded-lg border border-[#333334] bg-[#232324] p-4 font-mono text-xs whitespace-pre-wrap text-white">{sample_output}</pre>
										</div>
									</div>
								</div>
							{/if}

							<!-- Note -->
							{#if problem?.note || defaultNote}
								<div class="flex flex-col gap-2">
									<h3 class="text-xs font-bold text-[#EE964B] uppercase tracking-wider">Note</h3>
									<div class="markdown-content" use:renderMathAction>
										{@html parseMarkdown(problem?.note || defaultNote)}
									</div>
								</div>
							{/if}
						</div>
					{/if}

					<!-- 3. Submission Tab -->
					{#if active_tab === 'submission'}
						<div class="flex flex-col gap-4">
							<Heading level="3" class="text-lg font-bold text-white">My Submissions</Heading>

							{#if loading_submissions}
								<div class="flex justify-center py-8">
									<svg
										class="text-primary h-6 w-6 animate-spin"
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
									No submissions yet for this problem. Choose language and submit code on the left
									bar.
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
							{/if}
						</div>
					{/if}

					<!-- 5. Editorial Tab -->
					{#if active_tab === 'editorial'}
						<div class="flex flex-col gap-6 text-sm leading-relaxed text-[#c5c5c9]">
							<!-- Main editorial text -->
							<div class="markdown-content" use:renderMathAction>
								{@html parseMarkdown(problem?.editorial || defaultEditorial)}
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
											d="M7 7h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z"
										></path>
									</svg>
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

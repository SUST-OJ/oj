<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { onMount, tick } from 'svelte';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { api } from '$lib/api';
	import { authState } from '$lib/api/auth.svelte';
	import Heading from '$lib/components/UI/Heading/Heading.svelte';

	// Parse draft ID if editing
	let problemId = $state<string | null>(null);

	// Load status and notifications
	let loading = $state(false);
	let saving = $state(false);
	let errorMessage = $state('');
	let successMessage = $state('');
	
	// Active workspace tab
	type Tab = 'details' | 'editorial' | 'testcases' | 'checker';
	let activeTab = $state<Tab>('details');

	// Tab details sub-tabs (split screen or editor vs preview)
	let previewActive = $state(false);

	// Draft state details
	let title = $state('');
	let statement = $state('');
	let inputFormat = $state('');
	let outputFormat = $state('');
	let note = $state('');
	let editorial = $state('');
	let sampleTestcases = $state<{ id: string; serial: number; label?: string; input: string; output: string }[]>([]);
	let memoryLimit = $state(256);
	let timeLimit = $state(1.0);
	let tagsInput = $state('');
	let status = $state<'draft' | 'pending' | 'published'>('draft');

	// Testcase state
	let testcases = $state<any[]>([]);
	let selectedFile = $state<File | null>(null);
	let uploadingTestcases = $state(false);

	// Custom checker state
	let checkerName = $state('Custom Checker');
	let checkerSource = $state('');
	let checkerLang = $state<'c' | 'cpp' | 'java' | 'python' | 'go' | 'rust'>('cpp');
	let savingChecker = $state(false);

	// Preview Element for KaTeX LaTeX rendering
	let previewContainer: HTMLElement | null = $state(null);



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

	function assembleStatement(mainStatement: string, inputFormat: string, outputFormat: string) {
		let full = mainStatement.trim();
		if (inputFormat.trim()) {
			full += '\n\n### Input Format\n' + inputFormat.trim();
		}
		if (outputFormat.trim()) {
			full += '\n\n### Output Format\n' + outputFormat.trim();
		}
		return full;
	}

	// Route Protection: Admin and Problem Setters only
	$effect(() => {
		if (authState.initialized) {
			if (!authState.user) {
				goto('/login');
			} else if (authState.user.type !== 'admin' && authState.user.type !== 'problem_setter') {
				goto('/');
			}
		}
	});

	// Get search param id
	$effect(() => {
		const id = page.url.searchParams.get('id');
		if (id !== problemId) {
			problemId = id;
			if (problemId) {
				loadDraftData();
			} else {
				resetDraftForm();
			}
		}
	});

	function resetDraftForm() {
		problemId = null;
		title = '';
		statement = '';
		inputFormat = '';
		outputFormat = '';
		note = '';
		editorial = '';
		sampleTestcases = [];
		memoryLimit = 256;
		timeLimit = 1.0;
		tagsInput = '';
		status = 'draft';
		testcases = [];
		checkerName = 'Custom Checker';
		checkerSource = '';
		checkerLang = 'cpp';
	}

	async function loadDraftData() {
		if (!problemId) return;
		loading = true;
		errorMessage = '';
		try {
			// 1. Fetch Draft Problem details
			const { data: probRes, error: probErr } = await api.GET('/v1/problems/{id}', {
				params: { path: { id: problemId } }
			});

			if (probErr) {
				errorMessage = probErr.error?.message || 'Failed to fetch draft details.';
				return;
			}

			if (probRes?.success && probRes.data) {
				const prob = probRes.data;
				title = prob.title || '';
				const parsed = parseSavedStatement(prob.statement || '');
				statement = parsed.mainStatement;
				inputFormat = parsed.inputFormat;
				outputFormat = parsed.outputFormat;
				note = prob.note || '';
				editorial = prob.editorial || '';
				memoryLimit = prob.memory_limit ?? 256;
				timeLimit = prob.time_limit ?? 1.0;
				tagsInput = prob.tags ? prob.tags.join(', ') : '';
				status = prob.status as any;
			}

			// 2. Fetch testcases
			await fetchTestcases();

			// 3. Fetch custom checker
			const { data: checkerRes } = await api.GET('/v1/problems/{id}/checker', {
				params: { path: { id: problemId } }
			});

			if (checkerRes?.success && checkerRes.data) {
				const check = checkerRes.data;
				checkerName = check.name || 'Custom Checker';
				checkerSource = check.source_code || '';
				checkerLang = check.language as any;
			}
		} catch (err) {
			console.error(err);
			errorMessage = 'An unexpected error occurred while loading draft details.';
		} finally {
			loading = false;
		}
	}

	async function fetchTestcases() {
		if (!problemId) return;
		try {
			const { data: tcRes } = await api.GET('/v1/problems/{id}/testcases', {
				params: { path: { id: problemId } }
			});
			if (tcRes?.success && tcRes.data) {
				testcases = tcRes.data;
			}
			const { data: sampleRes } = await api.GET('/v1/problems/{id}/samples', {
				params: { path: { id: problemId } }
			});
			if (sampleRes?.success && sampleRes.data) {
				sampleTestcases = sampleRes.data as any[];
			}
		} catch (err) {
			console.error('Failed to load testcases', err);
		}
	}

	async function handleSaveDraft(changeStatus: typeof status | null = null) {
		if (!title.trim()) {
			toast.error('Title is required.');
			return;
		}
		if (statement.trim().length < 5) {
			toast.error('Problem statement must be at least 5 characters long.');
			return;
		}

		saving = true;
		errorMessage = '';
		successMessage = '';

		const finalTags = tagsInput
			.split(',')
			.map((t) => t.trim())
			.filter(Boolean);

		const nextStatus = changeStatus || status;
		const fullStatement = assembleStatement(statement, inputFormat, outputFormat);

		try {
			if (!problemId) {
				// Create new draft
				const { data, error } = await api.POST('/v1/problems', {
					body: {
						title,
						statement: fullStatement,
						note: note || undefined,
						editorial: editorial || undefined,
						memory_limit: Number(memoryLimit),
						time_limit: Number(timeLimit),
						tags: finalTags
					}
				});

				if (error) {
					errorMessage = error.error?.message || 'Failed to create problem draft.';
				} else if (data?.success && data.data) {
					successMessage = 'Problem draft created successfully!';
					goto(`/dashboard/edit-problem?id=${data.data.id}`);
				}
			} else {
				// Update existing draft
				const { data, error } = await api.PUT('/v1/problems/{id}', {
					params: { path: { id: problemId } },
					body: {
						title,
						statement: fullStatement,
						note: note || undefined,
						editorial: editorial || undefined,
						memory_limit: Number(memoryLimit),
						time_limit: Number(timeLimit),
						tags: finalTags,
						status: nextStatus
					}
				});

				if (error) {
					errorMessage = error.error?.message || 'Failed to update problem draft.';
				} else if (data?.success && data.data) {
					successMessage = 'Draft saved successfully.';
					status = nextStatus;
					toast.error('Draft saved successfully.');
				}
			}
		} catch (err) {
			console.error(err);
			errorMessage = 'An error occurred while saving the draft.';
		} finally {
			saving = false;
		}
	}

	async function handleUploadTestcases() {
		if (!problemId || !selectedFile) return;
		uploadingTestcases = true;
		errorMessage = '';
		successMessage = '';

		const formData = new FormData();
		formData.append('zip_file', selectedFile);

		try {
			const { data, error } = await api.POST('/v1/problems/{id}/testcases/bulk', {
				params: { path: { id: problemId } },
				body: formData as any
			});

			if (error) {
				errorMessage = error.error?.message || 'Failed to upload testcases.';
			} else if (data?.success) {
				successMessage = 'Testcases uploaded and configured successfully!';
				selectedFile = null;
				await fetchTestcases();
			}
		} catch (err) {
			console.error(err);
			errorMessage = 'An error occurred while uploading testcases.';
		} finally {
			uploadingTestcases = false;
		}
	}

	async function handleDeleteTestcase(tcId: string) {
		if (!problemId) return;
		if (!confirm('Are you sure you want to delete this testcase?')) return;

		try {
			const { data, error } = await api.DELETE('/v1/problems/{id}/testcases/{testcase_id}', {
				params: {
					path: { id: problemId, testcase_id: tcId }
				}
			});

			if (error) {
				toast.error(error.error?.message || 'Failed to delete testcase.');
			} else if (data?.success) {
				toast.success('Testcase deleted.');
				await fetchTestcases();
			}
		} catch (err) {
			console.error(err);
		}
	}

	async function handleToggleSample(tc: any) {
		if (!problemId) return;
		const nextSampleVal = !tc.is_sample;

		try {
			const { data, error } = await api.PUT('/v1/problems/{id}/testcases/{testcase_id}', {
				params: {
					path: { id: problemId, testcase_id: tc.id }
				},
				body: {
					label: tc.label || `Testcase ${tc.serial}`,
					is_sample: nextSampleVal
				}
			});

			if (error) {
				toast.error(error.error?.message || 'Failed to update testcase.');
			} else if (data?.success) {
				toast.success('Testcase sample status updated.');
				await fetchTestcases();
			}
		} catch (err) {
			console.error(err);
		}
	}

	async function handleSaveChecker() {
		if (!problemId) return;
		if (!checkerSource.trim()) {
			toast.error('Checker source code is required.');
			return;
		}

		savingChecker = true;
		errorMessage = '';
		successMessage = '';

		try {
			const { data, error } = await api.PUT('/v1/problems/{id}/checker', {
				params: { path: { id: problemId } },
				body: {
					name: checkerName || 'Custom Checker',
					source_code: checkerSource,
					language: checkerLang
				}
			});

			if (error) {
				errorMessage = error.error?.message || 'Failed to update custom checker.';
			} else if (data?.success) {
				successMessage = 'Custom checker saved successfully!';
				toast.error('Checker saved.');
			}
		} catch (err) {
			console.error(err);
			errorMessage = 'An error occurred while saving the checker.';
		} finally {
			savingChecker = false;
		}
	}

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
		const _ = scriptsLoaded;
		if (typeof window === 'undefined' || !(window as any).marked) return text;
		return (window as any).marked.parse(text || '');
	}

	import { PUBLIC_API_URL } from '$lib/api';

	async function downloadTestcaseFile(url: string, type: 'input' | 'output', testcaseId: string) {
		try {
			const res = await fetch(`${PUBLIC_API_URL}${url}`, {
				credentials: 'include'
			});
			if (!res.ok) {
				const data = await res.json().catch(() => ({}));
				toast.error(data.error?.message || `Failed to download ${type} file`);
				return;
			}
			const blob = await res.blob();
			const objUrl = window.URL.createObjectURL(blob);
			const a = document.createElement('a');
			a.href = objUrl;
			a.download = `${type}_${testcaseId.substring(0, 8)}.txt`;
			document.body.appendChild(a);
			a.click();
			a.remove();
			window.URL.revokeObjectURL(objUrl);
		} catch (e) {
			console.error(e);
			toast.error(`Error downloading ${type} file`);
		}
	}

	function renderMathAction(node: HTMLElement, _watch?: any) {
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

		const checkInterval = setInterval(render, 300);

		return {
			update() {
				render();
			},
			destroy() {
				clearInterval(checkInterval);
			}
		};
	}
</script>

<svelte:head>
	<title>{problemId ? 'Edit Problem' : 'Create Problem'} | SUST Online Judge</title>
	<meta name="description" content="Workspace for competitive programming problem creation and editing." />
	<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/katex@0.16.9/dist/katex.min.css" />
	<script defer src="https://cdn.jsdelivr.net/npm/katex@0.16.9/dist/katex.min.js"></script>
	<script defer src="https://cdn.jsdelivr.net/npm/katex@0.16.9/dist/contrib/auto-render.min.js"></script>
	<script defer src="https://cdn.jsdelivr.net/npm/marked/marked.min.js"></script>
</svelte:head>

<div class="relative my-8 flex flex-col gap-6 font-sans text-white">
	

	<!-- Header Area -->
	<div class="flex flex-col justify-between gap-4 border-b border-[#333334] pb-5 sm:flex-row sm:items-center">
		<div class="flex flex-col gap-1.5">
			<Heading level="1" class="text-3xl font-extrabold tracking-tight">
				{problemId ? 'Edit Problem' : 'Create New Problem'}
			</Heading>
			<p class="text-sm text-[#89898b]">
				{#if problemId}
					Editing draft <code>{problemId}</code> (Status: <span class="capitalize text-orange-400 font-semibold">{status}</span>)
				{:else}
					Fill in basic parameters and upload testcases to build a programming task.
				{/if}
			</p>
		</div>

		<!-- Action buttons -->
		<div class="flex flex-wrap items-center gap-3">
			<button
				type="button"
				onclick={() => handleSaveDraft(null)}
				disabled={saving}
				class="flex h-10 items-center justify-center rounded-xl bg-[#2a2a2b] px-4 text-xs font-bold text-white border border-[#333334] hover:bg-[#3a3a3b] cursor-pointer transition-colors"
			>
				{saving ? 'Saving...' : (status === 'published' ? 'Save Problem' : 'Save Draft')}
			</button>

			{#if problemId}
				{#if status === 'draft'}
					<button
						type="button"
						onclick={() => handleSaveDraft('pending')}
						disabled={saving}
						class="flex h-10 items-center justify-center rounded-xl bg-[#f97738] px-4 text-xs font-bold text-white hover:bg-orange-600 cursor-pointer transition-colors shadow-lg shadow-orange-500/15"
					>
						Submit for Approval
					</button>
				{:else if status === 'pending' && authState.user?.type === 'admin'}
					<button
						type="button"
						onclick={() => handleSaveDraft('published')}
						disabled={saving}
						class="flex h-10 items-center justify-center rounded-xl bg-emerald-600 px-4 text-xs font-bold text-white hover:bg-emerald-500 cursor-pointer transition-colors"
					>
						Publish Problem
					</button>
				{:else if status === 'published'}
					<button
						type="button"
						onclick={() => handleSaveDraft('draft')}
						disabled={saving}
						class="flex h-10 items-center justify-center rounded-xl bg-red-600 px-4 text-xs font-bold text-white hover:bg-red-500 cursor-pointer transition-colors"
					>
						Unpublish Problem
					</button>
				{/if}
			{/if}
		</div>
	</div>

	{#if loading}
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
		<!-- Notifications -->
		{#if errorMessage}
			<div class="rounded-xl border border-red-500/20 bg-red-950/20 px-4 py-3 text-sm text-red-400">
				{errorMessage}
			</div>
		{/if}
		{#if successMessage}
			<div class="rounded-xl border border-emerald-500/20 bg-emerald-950/20 px-4 py-3 text-sm text-emerald-400">
				{successMessage}
			</div>
		{/if}

		<!-- Tabs Bar -->
		<div class="flex gap-1 border-b border-[#333334]">
			<button
				type="button"
				onclick={() => (activeTab = 'details')}
				class="px-5 py-3 text-sm font-semibold border-b-2 transition-all cursor-pointer {activeTab === 'details'
					? 'border-orange-500 text-orange-400'
					: 'border-transparent text-[#89898b] hover:text-white'}"
			>
				1. Statement & Limits
			</button>
			<button
				type="button"
				onclick={() => (activeTab = 'editorial')}
				class="px-5 py-3 text-sm font-semibold border-b-2 transition-all cursor-pointer {activeTab === 'editorial'
					? 'border-orange-500 text-orange-400'
					: 'border-transparent text-[#89898b] hover:text-white'}"
			>
				2. Editorial
			</button>
			<button
				type="button"
				onclick={() => (activeTab = 'testcases')}
				class="px-5 py-3 text-sm font-semibold border-b-2 transition-all cursor-pointer {activeTab === 'testcases'
					? 'border-orange-500 text-orange-400'
					: 'border-transparent text-[#89898b] hover:text-white'}"
			>
				3. Testcase Manager
			</button>
			<button
				type="button"
				onclick={() => (activeTab = 'checker')}
				class="px-5 py-3 text-sm font-semibold border-b-2 transition-all cursor-pointer {activeTab === 'checker'
					? 'border-orange-500 text-orange-400'
					: 'border-transparent text-[#89898b] hover:text-white'}"
			>
				4. Custom Checker
			</button>
		</div>

		<!-- Content Panels -->
		<div class="mt-4">
			<!-- Details tab -->
			{#if activeTab === 'details'}
				<div class="grid grid-cols-1 gap-8 lg:grid-cols-2">
					<!-- Editor side -->
					<div class="flex flex-col gap-5">
						<!-- Split controller for mobile / statement toggle -->
						<div class="flex items-center justify-between border-b border-[#232324] pb-2">
							<span class="text-xs font-bold uppercase tracking-wider text-[#89898b]">Edit Statement Details</span>
							<button
								type="button"
								onclick={() => (previewActive = !previewActive)}
								class="rounded-lg bg-[#2a2a2b] border border-[#333334] px-3 py-1.5 text-xs font-bold text-[#aaaaad] hover:text-white cursor-pointer lg:hidden"
							>
								{previewActive ? 'Switch to Editor' : 'Switch to Live Preview'}
							</button>
						</div>

						<div class="flex flex-col gap-4 {previewActive ? 'hidden lg:flex' : 'flex'}">
							<!-- Title -->
							<div class="flex flex-col gap-2">
								<label for="draftTitle" class="text-xs font-bold text-[#89898b]">Title</label>
								<input
									id="draftTitle"
									type="text"
									placeholder="e.g. A+B Problem"
									bind:value={title}
									class="rounded-xl border-2 border-[#333334] bg-[#1b1b1c] px-4 py-2.5 text-sm outline-none focus:border-orange-500 transition-colors"
								/>
							</div>

							<!-- Statement -->
							<div class="flex flex-col gap-2">
								<label for="draftStatement" class="text-xs font-bold text-[#89898b]">Statement (Markdown + LaTeX Math)</label>
								<textarea
									id="draftStatement"
									rows="8"
									placeholder="Write problem statement here. Support math $a^2 + b^2 = c^2$ or $$E=mc^2$$"
									bind:value={statement}
									class="rounded-xl border-2 border-[#333334] bg-[#1b1b1c] p-4 text-xs font-mono outline-none focus:border-orange-500 transition-colors leading-relaxed"
								></textarea>
							</div>

							<!-- Input Format -->
							<div class="flex flex-col gap-2">
								<label for="draftInputFormat" class="text-xs font-bold text-[#89898b]">Input Format (Markdown, optional)</label>
								<textarea
									id="draftInputFormat"
									rows="4"
									placeholder="Describe the format of the input data..."
									bind:value={inputFormat}
									class="rounded-xl border-2 border-[#333334] bg-[#1b1b1c] p-4 text-xs font-mono outline-none focus:border-orange-500 transition-colors leading-relaxed"
								></textarea>
							</div>

							<!-- Output Format -->
							<div class="flex flex-col gap-2">
								<label for="draftOutputFormat" class="text-xs font-bold text-[#89898b]">Output Format (Markdown, optional)</label>
								<textarea
									id="draftOutputFormat"
									rows="4"
									placeholder="Describe the format of the output data..."
									bind:value={outputFormat}
									class="rounded-xl border-2 border-[#333334] bg-[#1b1b1c] p-4 text-xs font-mono outline-none focus:border-orange-500 transition-colors leading-relaxed"
								></textarea>
							</div>



							<!-- Note -->
							<div class="flex flex-col gap-2">
								<label for="draftNote" class="text-xs font-bold text-[#89898b]">Note (Markdown, optional)</label>
								<textarea
									id="draftNote"
									rows="3"
									placeholder="Write notes or constraints details..."
									bind:value={note}
									class="rounded-xl border-2 border-[#333334] bg-[#1b1b1c] p-4 text-xs font-mono outline-none focus:border-orange-500 transition-colors leading-relaxed"
								></textarea>
							</div>

							<!-- Memory / Time Limits -->
							<div class="grid grid-cols-2 gap-4">
								<div class="flex flex-col gap-2">
									<label for="draftMemory" class="text-xs font-bold text-[#89898b]">Memory Limit (MB)</label>
									<input
										id="draftMemory"
										type="number"
										min="1"
										max="1024"
										bind:value={memoryLimit}
										class="rounded-xl border-2 border-[#333334] bg-[#1b1b1c] px-4 py-2.5 text-sm outline-none focus:border-orange-500 transition-colors"
									/>
								</div>
								<div class="flex flex-col gap-2">
									<label for="draftTime" class="text-xs font-bold text-[#89898b]">Time Limit (seconds)</label>
									<input
										id="draftTime"
										type="number"
										step="0.1"
										min="0.1"
										max="10"
										bind:value={timeLimit}
										class="rounded-xl border-2 border-[#333334] bg-[#1b1b1c] px-4 py-2.5 text-sm outline-none focus:border-orange-500 transition-colors"
									/>
								</div>
							</div>

							<!-- Tags -->
							<div class="flex flex-col gap-2">
								<label for="draftTags" class="text-xs font-bold text-[#89898b]">Tags (comma separated)</label>
								<input
									id="draftTags"
									type="text"
									placeholder="e.g. easy, math, dynamic-programming"
									bind:value={tagsInput}
									class="rounded-xl border-2 border-[#333334] bg-[#1b1b1c] px-4 py-2.5 text-sm outline-none focus:border-orange-500 transition-colors"
								/>
							</div>
						</div>
					</div>

					<!-- Realtime Preview side -->
					<div class="flex flex-col gap-5 {!previewActive ? 'hidden lg:flex' : 'flex'}" bind:this={previewContainer}>
						<div class="flex items-center justify-between border-b border-[#232324] pb-2">
							<span class="text-xs font-bold uppercase tracking-wider text-[#89898b]">Realtime Preview</span>
						</div>

						<div class="flex flex-col gap-6 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 min-h-[500px]" use:renderMathAction={statement + inputFormat + outputFormat + note}>
							<div>
								<h2 class="text-2xl font-extrabold text-white">{title || 'Problem Title'}</h2>
								<!-- Meta specs -->
								<div class="mt-2 flex flex-wrap gap-4 text-xs text-[#89898b] font-medium">
									<span>Time Limit: <strong class="text-white">{timeLimit}s</strong></span>
									<span>Memory Limit: <strong class="text-white">{memoryLimit}MB</strong></span>
								</div>
							</div>

							<!-- Tags list -->
							{#if tagsInput}
								<div class="flex flex-wrap gap-1.5">
									{#each tagsInput.split(',').map((t) => t.trim()).filter(Boolean) as tag}
										<span class="rounded bg-[#2a2a2b] border border-[#333334] px-2 py-0.5 text-[10px] font-semibold text-[#aaaaad]">
											{tag}
										</span>
									{/each}
								</div>
							{/if}

							<!-- Divider -->
							<div class="border-t border-[#232324]"></div>

							<!-- Statement Preview -->
							<div class="flex flex-col gap-2">
								<h3 class="text-sm font-bold text-orange-400 uppercase tracking-wider">Statement</h3>
								<div class="markdown-content text-sm leading-relaxed text-[#b8b8bc]">
									{@html parseMarkdown(assembleStatement(statement, inputFormat, outputFormat) || 'No statement written yet.')}
								</div>
							</div>

							<!-- Sample Testcases Preview -->
							{#if sampleTestcases.length > 0}
								<div class="flex flex-col gap-4 mt-4 border-t border-[#232324]/50 pt-4">
									<h3 class="text-sm font-bold text-orange-400 uppercase tracking-wider">
										Sample Testcases ({sampleTestcases.length})
									</h3>
									<div class="flex flex-col gap-4">
										{#each sampleTestcases as sample, idx}
											<div class="flex flex-col gap-2">
												<span class="text-xs font-bold text-[#89898b]">
													{sample.label ? `Sample: ${sample.label}` : `Sample ${sampleTestcases.length > 1 ? idx + 1 : ''}`}
												</span>
												<div class="grid grid-cols-1 md:grid-cols-2 gap-4">
													{#if sample.input}
														<div class="flex flex-col gap-1.5">
															<span class="text-[10px] font-bold text-[#89898b] uppercase">Input</span>
															<div class="rounded-xl bg-[#232324]/40 p-4 font-mono text-xs leading-relaxed border border-[#333334]">
																<pre class="whitespace-pre-wrap">{sample.input}</pre>
															</div>
														</div>
													{/if}
													{#if sample.output}
														<div class="flex flex-col gap-1.5">
															<span class="text-[10px] font-bold text-[#89898b] uppercase">Output</span>
															<div class="rounded-xl bg-[#232324]/40 p-4 font-mono text-xs leading-relaxed border border-[#333334]">
																<pre class="whitespace-pre-wrap">{sample.output}</pre>
															</div>
														</div>
													{/if}
												</div>
											</div>
										{/each}
									</div>
								</div>
							{/if}

							<!-- Note Preview -->
							{#if note}
								<div class="flex flex-col gap-2 mt-4 border-t border-[#232324]/50 pt-4">
									<h3 class="text-sm font-bold text-orange-400 uppercase tracking-wider">Note</h3>
									<div class="markdown-content text-sm leading-relaxed text-[#b8b8bc]">
										{@html parseMarkdown(note)}
									</div>
								</div>
							{/if}
						</div>
					</div>
				</div>
			{/if}

			<!-- Editorial Tab Panel -->
			{#if activeTab === 'editorial'}
				<div class="grid grid-cols-1 gap-8 lg:grid-cols-2">
					<!-- Editor side -->
					<div class="flex flex-col gap-5 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md">
						<div class="flex items-center justify-between border-b border-[#232324] pb-2">
							<span class="text-xs font-bold uppercase tracking-wider text-[#aaaaad]">Editorial Editor</span>
							<div class="flex items-center gap-2">
								<button
									type="button"
									onclick={() => (previewActive = !previewActive)}
									class="rounded-lg bg-[#2a2a2b] hover:bg-[#3a3a3b] border border-[#333334] px-3 py-1.5 text-xs font-bold text-white lg:hidden cursor-pointer transition-colors"
								>
									{previewActive ? 'Show Editor' : 'Show Preview'}
								</button>
							</div>
						</div>

						<div class="flex flex-col gap-4 {!previewActive ? 'flex' : 'hidden lg:flex'}">
							<div class="flex flex-col gap-2">
								<label for="draftEditorialTab" class="text-xs font-bold text-[#89898b]">Editorial Content (Markdown, LaTeX supported)</label>
								<textarea
									id="draftEditorialTab"
									rows="20"
									placeholder="Explain solution logic, algorithms, complexity analysis..."
									bind:value={editorial}
									class="rounded-xl border-2 border-[#333334] bg-[#1b1b1c] p-4 text-xs font-mono outline-none focus:border-orange-500 transition-colors leading-relaxed"
								></textarea>
							</div>
						</div>
					</div>

					<!-- Preview side -->
					<div class="flex flex-col gap-5 {!previewActive ? 'hidden lg:flex' : 'flex'}" bind:this={previewContainer}>
						<div class="flex items-center justify-between border-b border-[#232324] pb-2">
							<span class="text-xs font-bold uppercase tracking-wider text-[#89898b]">Editorial Preview</span>
						</div>

						<div class="flex flex-col gap-6 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 min-h-[500px]" use:renderMathAction={editorial}>
							<div>
								<h2 class="text-2xl font-extrabold text-white">{title || 'Problem Title'} - Editorial</h2>
							</div>

							<div class="border-t border-[#232324]"></div>

							<div class="flex flex-col gap-2">
								<h3 class="text-sm font-bold text-orange-400 uppercase tracking-wider">Editorial</h3>
								<div class="markdown-content text-sm leading-relaxed text-[#b8b8bc]">
									{@html parseMarkdown(editorial || '*No editorial content written yet.*')}
								</div>
							</div>
						</div>
					</div>
				</div>
			{/if}

			<!-- Testcases tab -->
			{#if activeTab === 'testcases'}
				<div class="flex flex-col gap-6">
					{#if !problemId}
						<!-- Draft not created yet error -->
						<div class="flex flex-col items-center justify-center rounded-2xl border border-dashed border-[#333334] bg-[#1b1b1c]/30 py-16 text-center">
							<svg class="h-12 w-12 text-[#89898b] mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
								<path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z"></path>
							</svg>
							<p class="text-base font-bold text-white mb-1">Draft Save Required</p>
							<p class="text-xs text-[#89898b] max-w-sm leading-relaxed">
								You must write the basic statement metadata and click <strong>Save Draft</strong> first before managing testcases.
							</p>
						</div>
					{:else}
						<!-- Upload Form & list -->
						<div class="grid grid-cols-1 gap-8 lg:grid-cols-12">
							<!-- Upload Box (col-span-5) -->
							<div class="flex flex-col gap-4 lg:col-span-5">
								<div class="rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 flex flex-col gap-4">
									<h3 class="text-base font-bold text-white">Bulk Upload Testcases</h3>
									<p class="text-xs text-[#89898b] leading-relaxed">
										Upload a <strong>ZIP file</strong> containing testcases named as: <br />
										<code>[number]_[name].in</code> (input file) <br />
										<code>[number]_[name].out</code> (matching output file). <br />
										Example: <code>1_sample.in</code> and <code>1_sample.out</code>. Cases with "sample" in the name are automatically marked as sample cases.
									</p>

									<!-- Drag & Drop / selector -->
									<div class="mt-2 flex flex-col items-center justify-center rounded-xl border border-dashed border-[#333334] bg-[#232324]/40 p-8 text-center">
										<svg class="h-10 w-10 text-orange-500 mb-3" fill="none" stroke="currentColor" viewBox="0 0 24 24">
											<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M7 16a4 4 0 01-.88-7.903A5 5 0 1115.9 6L16 6a5 5 0 011 9.9M15 13l-3-3m0 0l-3 3m3-3v12"></path>
										</svg>
										{#if selectedFile}
											<span class="text-xs font-bold text-emerald-400 truncate max-w-xs">{selectedFile.name}</span>
											<span class="text-[10px] text-[#89898b]">{(selectedFile.size / 1024).toFixed(1)} KB</span>
										{:else}
											<span class="text-xs font-semibold text-[#aaaaad]">Choose a ZIP file to upload</span>
										{/if}

										<input
											id="zipFileInput"
											type="file"
											accept=".zip"
											onchange={(e) => (selectedFile = e.currentTarget.files?.[0] || null)}
											class="hidden"
										/>
										<label
											for="zipFileInput"
											class="mt-4 rounded-lg bg-[#2a2a2b] hover:bg-[#3a3a3b] border border-[#333334] px-4 py-2 text-xs font-bold text-white cursor-pointer transition-colors"
										>
											Select File
										</label>
									</div>

									<button
										type="button"
										onclick={handleUploadTestcases}
										disabled={uploadingTestcases || !selectedFile}
										class="w-full h-11 flex items-center justify-center rounded-xl bg-[#f97738] hover:bg-orange-600 text-xs font-bold text-white transition-colors cursor-pointer disabled:bg-[#2a2a2b] disabled:text-[#89898b] disabled:cursor-not-allowed"
									>
										{uploadingTestcases ? 'Uploading & Configuring...' : 'Upload & Configure ZIP'}
									</button>
								</div>
							</div>

							<!-- List Box (col-span-7) -->
							<div class="flex flex-col gap-4 lg:col-span-7">
								<div class="rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6">
									<div class="flex items-center justify-between border-b border-[#232324] pb-3 mb-4">
										<h3 class="text-base font-bold text-white">Configured Testcases</h3>
										<span class="rounded bg-orange-600/10 px-2.5 py-1 text-[11px] font-bold text-orange-500">
											{testcases.length} Total
										</span>
									</div>

									{#if testcases.length === 0}
										<p class="py-12 text-center text-xs font-medium text-[#89898b]">No testcases uploaded yet.</p>
									{:else}
										<div class="overflow-x-auto">
											<table class="w-full text-left text-xs border-collapse">
												<thead>
													<tr class="border-b border-[#232324] text-[#89898b] font-bold uppercase tracking-wider">
														<th class="py-3 pr-4">Serial</th>
														<th class="py-3 px-4">Label</th>
														<th class="py-3 px-4">Type</th>
														<th class="py-3 px-4">Outputs</th>
														<th class="py-3 pl-4 text-right">Actions</th>
													</tr>
												</thead>
												<tbody class="divide-y divide-[#232324]">
													{#each testcases as tc}
														<tr class="hover:bg-[#232324]/20 transition-colors">
															<td class="py-3 pr-4 font-mono text-[#89898b]">#{tc.serial}</td>
															<td class="py-3 px-4 font-bold text-white">{tc.label || 'Unnamed case'}</td>
															<td class="py-3 px-4">
																<button
																	type="button"
																	onclick={() => handleToggleSample(tc)}
																	class="rounded-full px-2.5 py-0.5 text-[10px] font-bold border transition-colors cursor-pointer {tc.is_sample
																		? 'bg-emerald-950/40 border-emerald-500/30 text-emerald-400'
																		: 'bg-[#2a2a2b] border-[#333334] text-[#aaaaad] hover:text-white'}"
																>
																	{tc.is_sample ? 'Sample Case' : 'Hidden Case'}
																</button>
															</td>
															<td class="py-3 px-4 font-medium text-[#aaaaad]">{tc.has_output ? 'Yes' : 'No'}</td>
															<td class="py-3 pl-4 text-right flex justify-end gap-2.5">
																<button
																	type="button"
																	onclick={() => downloadTestcaseFile(tc.input_url, 'input', tc.id)}
																	class="text-orange-400 hover:underline hover:text-orange-300 font-semibold cursor-pointer"
																>
																	Input
																</button>
																{#if tc.has_output && tc.output_url}
																	<button
																		type="button"
																		onclick={() => downloadTestcaseFile(tc.output_url, 'output', tc.id)}
																		class="text-orange-400 hover:underline hover:text-orange-300 font-semibold cursor-pointer"
																	>
																		Output
																	</button>
																{/if}
																<button
																	type="button"
																	onclick={() => handleDeleteTestcase(tc.id)}
																	class="text-red-400 hover:text-red-300 font-bold ml-2 cursor-pointer"
																>
																	Delete
																</button>
															</td>
														</tr>
													{/each}
												</tbody>
											</table>
										</div>
									{/if}

									<!-- Sample Testcases Statement Preview -->
									{#if sampleTestcases.length > 0}
										<div class="rounded-2xl border border-orange-500/20 bg-[#1b1b1c] p-6">
											<div class="flex items-center justify-between border-b border-[#232324] pb-3 mb-4">
												<h3 class="text-sm font-bold uppercase tracking-wider text-orange-400">
													Sample Testcases Preview ({sampleTestcases.length})
												</h3>
												<span class="text-xs text-[#89898b]">Live preview of samples shown in statement</span>
											</div>
											<div class="flex flex-col gap-5">
												{#each sampleTestcases as sample, idx}
													<div class="flex flex-col gap-2">
														<span class="text-xs font-bold text-[#aaaaad]">
															{sample.label ? `Sample: ${sample.label}` : `Sample ${sampleTestcases.length > 1 ? idx + 1 : ''}`}
														</span>
														<div class="grid grid-cols-1 md:grid-cols-2 gap-4">
															{#if sample.input}
																<div class="flex flex-col gap-1.5">
																	<span class="text-[10px] font-bold text-[#89898b] uppercase">Input</span>
																	<div class="rounded-xl bg-[#232324]/40 p-4 font-mono text-xs leading-relaxed border border-[#333334]">
																		<pre class="whitespace-pre-wrap">{sample.input}</pre>
																	</div>
																</div>
															{/if}
															{#if sample.output}
																<div class="flex flex-col gap-1.5">
																	<span class="text-[10px] font-bold text-[#89898b] uppercase">Output</span>
																	<div class="rounded-xl bg-[#232324]/40 p-4 font-mono text-xs leading-relaxed border border-[#333334]">
																		<pre class="whitespace-pre-wrap">{sample.output}</pre>
																	</div>
																</div>
															{/if}
														</div>
													</div>
												{/each}
											</div>
										</div>
									{/if}
								</div>
							</div>
						</div>
					{/if}
				</div>
			{/if}

			<!-- Checker tab -->
			{#if activeTab === 'checker'}
				<div class="flex flex-col gap-6">
					{#if !problemId}
						<!-- Draft not created yet error -->
						<div class="flex flex-col items-center justify-center rounded-2xl border border-dashed border-[#333334] bg-[#1b1b1c]/30 py-16 text-center">
							<svg class="h-12 w-12 text-[#89898b] mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
								<path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z"></path>
							</svg>
							<p class="text-base font-bold text-white mb-1">Draft Save Required</p>
							<p class="text-xs text-[#89898b] max-w-sm leading-relaxed">
								You must save your draft problem statement details first before editing checker code.
							</p>
						</div>
					{:else}
						<!-- Custom checker code -->
						<div class="rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 flex flex-col gap-5">
							<div class="flex items-center justify-between border-b border-[#232324] pb-3">
								<div class="flex flex-col gap-0.5">
									<h3 class="text-base font-bold text-white">Custom Output Checker</h3>
									<p class="text-xs text-[#89898b]">
										By default, a standard word-by-word diff checker is used. Upload a custom checker to support floating points precision, multiple correct solutions, etc.
									</p>
								</div>
							</div>

							<div class="grid grid-cols-1 gap-6 md:grid-cols-2">
								<div class="flex flex-col gap-2">
									<label for="checkerName" class="text-xs font-bold text-[#89898b]">Checker Name</label>
									<input
										id="checkerName"
										type="text"
										bind:value={checkerName}
										placeholder="e.g. Precision Checker"
										class="rounded-xl border-2 border-[#333334] bg-[#232324]/40 px-4 py-2 text-sm outline-none focus:border-orange-500 transition-colors"
									/>
								</div>

								<div class="flex flex-col gap-2">
									<label for="checkerLanguage" class="text-xs font-bold text-[#89898b]">Checker Language</label>
									<select
										id="checkerLanguage"
										bind:value={checkerLang}
										class="rounded-xl border-2 border-[#333334] bg-[#1b1b1c] px-4 py-2 text-sm outline-none focus:border-orange-500 transition-colors cursor-pointer text-white"
									>
										<option value="cpp">C++ (Recommended)</option>
										<option value="c">C</option>
										<option value="python">Python</option>
										<option value="go">Go</option>
										<option value="rust">Rust</option>
										<option value="java">Java</option>
									</select>
								</div>
							</div>

							<div class="flex flex-col gap-2">
								<label for="checkerSource" class="text-xs font-bold text-[#89898b]">Checker Source Code</label>
								<textarea
									id="checkerSource"
									rows="15"
									placeholder="Write checker source code here..."
									bind:value={checkerSource}
									class="rounded-xl border-2 border-[#333334] bg-[#232324]/40 p-4 text-xs font-mono outline-none focus:border-orange-500 transition-colors leading-relaxed"
								></textarea>
							</div>

							<div class="flex justify-end mt-2">
								<button
									type="button"
									onclick={handleSaveChecker}
									disabled={savingChecker}
									class="h-11 px-6 flex items-center justify-center rounded-xl bg-[#f97738] hover:bg-orange-600 text-xs font-bold text-white transition-colors cursor-pointer disabled:bg-[#2a2a2b] disabled:text-[#89898b] disabled:cursor-not-allowed"
								>
									{savingChecker ? 'Saving Checker...' : 'Save Checker Code'}
								</button>
							</div>
						</div>
					{/if}
				</div>
			{/if}
		</div>
	{/if}
</div>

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

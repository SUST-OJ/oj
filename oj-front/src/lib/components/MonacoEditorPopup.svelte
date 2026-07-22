<script lang="ts">
	import { onMount, onDestroy } from 'svelte';
	import type * as Monaco from 'monaco-editor';
	import loader from '@monaco-editor/loader';
	import { fade, fly } from 'svelte/transition';

	let {
		isOpen = $bindable(false),
		code = $bindable(''),
		language = $bindable('cpp'),
		submitting = false,
		onSubmit
	}: {
		isOpen: boolean;
		code: string;
		language: 'c' | 'cpp' | 'java' | 'python' | 'go' | 'rust';
		submitting: boolean;
		onSubmit: (source_code: string) => void;
	} = $props();

	let editorContainer = $state<HTMLDivElement>();
	let editor = $state<Monaco.editor.IStandaloneCodeEditor>();
	let monaco = $state<typeof Monaco>();
	
	let file_input = $state<HTMLInputElement>();
	
	const langMap: Record<string, string> = {
		'c': 'c',
		'cpp': 'cpp',
		'java': 'java',
		'python': 'python',
		'go': 'go',
		'rust': 'rust'
	};

	$effect(() => {
		if (editor && monaco) {
			const model = editor.getModel();
			if (model) {
				monaco.editor.setModelLanguage(model, langMap[language] || 'cpp');
			}
		}
	});

	$effect(() => {
		if (editor && code !== editor.getValue()) {
			editor.setValue(code);
		}
	});

	let monacoLoaderPromise: Promise<typeof Monaco> | null = null;

	function loadMonaco(): Promise<typeof Monaco> {
		if (typeof window === 'undefined') {
			return Promise.reject('SSR environment');
		}
		if ((window as any).monaco) {
			return Promise.resolve((window as any).monaco);
		}
		if (!monacoLoaderPromise) {
			monacoLoaderPromise = loader.init();
		}
		return monacoLoaderPromise;
	}

	onMount(async () => {
		try {
			monaco = await loadMonaco();
		} catch (err) {
			console.error('Failed to load Monaco editor:', err);
		}
	});
	
	$effect(() => {
		if (isOpen && editorContainer && monaco && !editor) {
			editor = monaco.editor.create(editorContainer, {
				value: code,
				language: langMap[language] || 'cpp',
				theme: 'vs-dark',
				automaticLayout: true,
				minimap: { enabled: false },
				fontSize: 14,
				padding: { top: 16 }
			});

			editor.onDidChangeModelContent(() => {
				if (editor) code = editor.getValue();
			});
		} else if (!isOpen && editor) {
			editor.dispose();
			editor = undefined;
		}
	});

	onDestroy(() => {
		if (editor) {
			editor.dispose();
		}
	});

	function handleFileChange(event: Event) {
		const target = event.target as HTMLInputElement;
		if (target.files && target.files.length > 0) {
			const file = target.files[0];
			const reader = new FileReader();
			reader.onload = () => {
				code = reader.result as string;
				if (editor) {
					editor.setValue(code);
				}
			};
			reader.readAsText(file);
			target.value = '';
		}
	}

	function handleSubmit() {
		onSubmit(code);
	}
	
	function close() {
		isOpen = false;
	}
</script>

<svelte:window onkeydown={(e) => { if (isOpen && e.key === 'Escape') close(); }} />

{#if isOpen}
	<div 
		class="fixed inset-0 z-[100] flex items-center justify-center bg-black/60 backdrop-blur-sm"
		transition:fade={{ duration: 150 }}
		onclick={(e) => { if (e.target === e.currentTarget) close(); }}
		aria-hidden="true"
	>
		<div 
			class="flex h-[90vh] w-[90vw] max-w-6xl flex-col overflow-hidden rounded-2xl border border-[#333334] bg-[#1b1b1c] shadow-2xl"
			transition:fly={{ y: 20, duration: 250 }}
		>
			<div class="flex items-center justify-between border-b border-[#333334] bg-[#232324] px-6 py-4">
				<h2 class="text-lg font-bold text-white">Submit Solution</h2>
				<button 
					onclick={close}
					aria-label="Close popup"
					class="rounded-lg p-1.5 text-[#aaaaad] transition-colors hover:bg-[#333334] hover:text-white"
				>
					<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
						<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" />
					</svg>
				</button>
			</div>

			<div class="flex items-center justify-between border-b border-[#333334] bg-[#1b1b1c] px-6 py-3">
				<div class="flex items-center gap-4">
					<div class="flex items-center gap-2">
						<label for="lang-select-popup" class="text-xs font-semibold text-[#aaaaad]">Language:</label>
						<select
							id="lang-select-popup"
							bind:value={language}
							class="rounded-lg border border-[#333334] bg-[#232324] px-3 py-1.5 text-sm font-semibold text-white focus:border-orange-500 focus:outline-none"
						>
							<option value="cpp">C++23</option>
							<option value="c">C11</option>
							<option value="python">Python 3</option>
							<option value="java">Java 21</option>
							<option value="go">Go 1.22</option>
							<option value="rust">Rust 1.75</option>
						</select>
					</div>
					
					<div class="h-6 w-[1px] bg-[#333334]"></div>
					
					<input
						type="file"
						bind:this={file_input}
						onchange={handleFileChange}
						class="hidden"
						id="solution-file-popup"
					/>
					<label
						for="solution-file-popup"
						class="flex cursor-pointer items-center gap-2 rounded-lg border border-[#333334] bg-[#232324] px-3 py-1.5 text-sm font-semibold text-[#aaaaad] transition-colors hover:bg-[#333334] hover:text-white"
					>
						<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-8l-4-4m0 0L8 8m4-4v12" />
						</svg>
						Upload File
					</label>
				</div>
				
				<div>
					<button
						onclick={handleSubmit}
						disabled={submitting}
						class="flex items-center gap-2 rounded-lg bg-[#e08e45] px-5 py-2 text-sm font-bold text-black shadow-sm transition-colors hover:bg-[#EE964B] disabled:opacity-50"
					>
						{#if submitting}
							<svg class="h-4 w-4 animate-spin" fill="none" viewBox="0 0 24 24">
								<circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
								<path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
							</svg>
							Submitting...
						{:else}
							Submit
						{/if}
					</button>
				</div>
			</div>

			<div class="flex-1 bg-[#1e1e1e]">
				<div bind:this={editorContainer} class="h-full w-full"></div>
			</div>
		</div>
	</div>
{/if}

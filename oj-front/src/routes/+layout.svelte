<script lang="ts">
	import { Toaster } from 'svelte-sonner';
	import '../app.css';
	import './layout.css';
	import favicon from '$lib/assets/favicon.svg';
	import { Footer, NavBar } from '$lib/components';
	import { onMount } from 'svelte';
	import { authState } from '$lib/api/auth.svelte';

	let { children } = $props();

	onMount(() => {
		authState.init();
	});
</script>

<svelte:head><link rel="icon" href={favicon} /></svelte:head>
<div class="relative flex min-h-screen flex-col">
	<Toaster theme="dark" position="top-center" richColors />
	<NavBar />
	<div class="flex flex-1 flex-col items-center justify-center">
		<div class="flex w-full max-w-342 flex-1 flex-col px-4 md:px-6 lg:px-8">
			<div class="flex-1">
				{@render children()}
			</div>
			<Footer />
		</div>
	</div>
</div>

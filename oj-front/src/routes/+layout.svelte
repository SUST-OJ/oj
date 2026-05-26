<script lang="ts">
	import '../app.css';
	import './layout.css';
	import favicon from '$lib/assets/favicon.svg';
	import {Footer, NavBar} from "$lib/components";

	let { children } = $props();
</script>

<svelte:head><link rel="icon" href={favicon} /></svelte:head>
<div class="flex flex-col min-h-screen relative">
	<NavBar />
	<div class="flex-1 flex flex-col items-center justify-center">
		<div class="flex-1 flex flex-col max-w-342">
			<div class="flex-1">
				{@render children()}
			</div>
			<Footer />
		</div>
	</div>
</div>
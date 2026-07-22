<script lang="ts">
	import { authState } from '$lib/api/auth.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { LogoFull } from '$lib/assets';

	let { children } = $props();

	// Redirect unauthorized users
	$effect(() => {
		if (authState.initialized) {
			if (!authState.user) {
				goto('/login');
			} else if (authState.user.type !== 'admin' && authState.user.type !== 'problem_setter') {
				goto('/');
			}
		}
	});

	async function handleSignout() {
		await authState.signout();
		goto('/login');
	}

	let activeRoute = $derived(page.url.pathname);
	let isDrawerOpen = $state(false);

	// Close drawer automatically on path navigation
	$effect(() => {
		if (activeRoute) {
			isDrawerOpen = false;
		}
	});
</script>

{#if !authState.initialized}
	<div class="fixed inset-0 z-[10000] flex items-center justify-center bg-[#101010] text-white">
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
{:else if authState.user && (authState.user.type === 'admin' || authState.user.type === 'problem_setter')}
	<div class="fixed inset-0 z-[999] flex flex-col lg:flex-row bg-[#101010] text-white font-sans overflow-hidden">
		<!-- Mobile Header (Visible only on screens below lg) -->
		<header class="flex items-center gap-4 border-b border-[#333334] bg-[#101010] px-6 py-4 lg:hidden shrink-0">
			<button
				type="button"
				onclick={() => isDrawerOpen = !isDrawerOpen}
				class="rounded-lg border border-[#333334] p-2 text-[#89898b] hover:bg-[#1b1b1c] hover:text-white transition-colors cursor-pointer"
				aria-label="Toggle Navigation Menu"
			>
				<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
					{#if isDrawerOpen}
						<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"></path>
					{:else}
						<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 6h16M4 12h16M4 18h16"></path>
					{/if}
				</svg>
			</button>

			<div class="flex items-center gap-3">
				<img class="w-8" src={LogoFull} alt="SUST OJ Logo" />
				<span class="text-xs font-bold tracking-wider text-orange-500 uppercase">SUST OJ Dashboard</span>
			</div>
		</header>

		<!-- Desktop Sidebar (Hidden on mobile/tablet) -->
		<aside class="hidden lg:flex w-72 flex-col justify-between border-r border-[#333334] bg-[#101010] p-6 shrink-0 font-sans">
			<div class="flex flex-col gap-8">
				<!-- Brand Header -->
				<div class="flex items-center gap-3">
					<img class="w-10" src={LogoFull} alt="SUST OJ Logo" />
					<div class="flex flex-col">
						<span class="text-sm font-bold tracking-wider text-orange-500 uppercase">SUST OJ</span>
						<span class="text-[11px] text-[#89898b] font-medium">Dashboard Workspace</span>
					</div>
				</div>

				<!-- Navigation Menu -->
				<nav class="flex flex-col gap-2">
					<a
						href="/dashboard"
						class="flex items-center gap-3.5 rounded-xl px-4 py-3 text-sm font-semibold tracking-tight transition-all duration-200 {activeRoute === '/dashboard'
							? 'bg-[#f97738] text-white shadow-lg shadow-orange-500/20'
							: 'text-[#89898b] hover:bg-[#1b1b1c] hover:text-white'}"
					>
						<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 6a2 2 0 012-2h2a2 2 0 012 2v4a2 2 0 01-2 2H6a2 2 0 01-2-2V6zM14 6a2 2 0 012-2h2a2 2 0 012 2v4a2 2 0 01-2 2h-2a2 2 0 01-2-2V6zM4 16a2 2 0 012-2h2a2 2 0 012 2v4a2 2 0 01-2 2H6a2 2 0 01-2-2v-4zM14 16a2 2 0 012-2h2a2 2 0 012 2v4a2 2 0 01-2 2h-2a2 2 0 01-2-2v-4z"></path>
						</svg>
						Summary
					</a>

					<a
						href="/dashboard/problems"
						class="flex items-center gap-3.5 rounded-xl px-4 py-3 text-sm font-semibold tracking-tight transition-all duration-200 {activeRoute.startsWith('/dashboard/problems')
							? 'bg-[#f97738] text-white shadow-lg shadow-orange-500/20'
							: 'text-[#89898b] hover:bg-[#1b1b1c] hover:text-white'}"
					>
						<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 002-2h2a2 2 0 012 2m-3 7h3m-3 4h3m-6-4h.01M9 16h.01"></path>
						</svg>
						Problem Management
					</a>

					{#if authState.user?.type === 'admin'}
						<a
							href="/dashboard/users"
							class="flex items-center gap-3.5 rounded-xl px-4 py-3 text-sm font-semibold tracking-tight transition-all duration-200 {activeRoute.startsWith('/dashboard/users')
								? 'bg-[#f97738] text-white shadow-lg shadow-orange-500/20'
								: 'text-[#89898b] hover:bg-[#1b1b1c] hover:text-white'}"
						>
							<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
								<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 4.354a4 4 0 110 5.292M15 21H3v-1a6 6 0 0112 0v1zm0 0h6v-1a6 6 0 00-9-5.197M13 7a4 4 0 11-8 0 4 4 0 018 0z"></path>
							</svg>
							User Management
						</a>
					{/if}

					<a
						href="/dashboard/sessions"
						class="flex items-center gap-3.5 rounded-xl px-4 py-3 text-sm font-semibold tracking-tight transition-all duration-200 {activeRoute.startsWith('/dashboard/sessions')
							? 'bg-[#f97738] text-white shadow-lg shadow-orange-500/20'
							: 'text-[#89898b] hover:bg-[#1b1b1c] hover:text-white'}"
					>
						<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9.75 17L9 20l-1 1h8l-1-1-.75-3M3 13h18M5 17h14a2 2 0 002-2V5a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z"></path>
						</svg>
						Session Management
					</a>
				</nav>
			</div>

			<!-- Footer links -->
			<div class="flex flex-col gap-3 border-t border-[#333334] pt-4">
				<a
					href="/"
					class="flex items-center gap-2.5 px-2 py-1 text-xs font-semibold text-[#89898b] transition-colors hover:text-white"
				>
					<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
						<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M10 19l-7-7m0 0l7-7m-7 7h18"></path>
					</svg>
					Go back to homepage
				</a>
				<button
					type="button"
					onclick={handleSignout}
					class="flex items-center gap-2.5 px-2 py-1 text-left text-xs font-semibold text-red-400 transition-colors hover:text-red-300 cursor-pointer"
				>
					<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
						<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M17 16l4-4m0 0l-4-4m4 4H7m6 4v1a3 3 0 01-3 3H6a3 3 0 01-3-3V7a3 3 0 013-3h4a3 3 0 013 3v1"></path>
					</svg>
					Log out
				</button>
			</div>
		</aside>

		<!-- Mobile Sidebar Drawer Overlay & Menu -->
		{#if isDrawerOpen}
			<!-- Overlay Background -->
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<!-- svelte-ignore a11y_no_static_element_interactions -->
			<div 
				class="fixed inset-0 z-[1000] bg-black/70 backdrop-blur-xs lg:hidden"
				onclick={() => isDrawerOpen = false}
			></div>
		{/if}

		<!-- Mobile Drawer container -->
		<aside 
			class="fixed inset-y-0 left-0 z-[1001] flex w-72 flex-col justify-between border-r border-[#333334] bg-[#101010] p-6 transition-transform duration-300 ease-in-out lg:hidden {isDrawerOpen ? 'translate-x-0' : '-translate-x-full'}"
		>
			<div class="flex flex-col gap-8">
				<!-- Brand Header -->
				<div class="flex items-center gap-3">
					<img class="w-10" src={LogoFull} alt="SUST OJ Logo" />
					<div class="flex flex-col">
						<span class="text-sm font-bold tracking-wider text-orange-500 uppercase">SUST OJ</span>
						<span class="text-[11px] text-[#89898b] font-medium">Dashboard Workspace</span>
					</div>
				</div>

				<!-- Navigation Menu -->
				<nav class="flex flex-col gap-2">
					<a
						href="/dashboard"
						class="flex items-center gap-3.5 rounded-xl px-4 py-3 text-sm font-semibold tracking-tight transition-all duration-200 {activeRoute === '/dashboard'
							? 'bg-[#f97738] text-white shadow-lg shadow-orange-500/20'
							: 'text-[#89898b] hover:bg-[#1b1b1c] hover:text-white'}"
					>
						<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 6a2 2 0 012-2h2a2 2 0 012 2v4a2 2 0 01-2 2H6a2 2 0 01-2-2V6zM14 6a2 2 0 012-2h2a2 2 0 012 2v4a2 2 0 01-2 2h-2a2 2 0 01-2-2V6zM4 16a2 2 0 012-2h2a2 2 0 012 2v4a2 2 0 01-2 2H6a2 2 0 01-2-2v-4zM14 16a2 2 0 012-2h2a2 2 0 012 2v4a2 2 0 01-2 2h-2a2 2 0 01-2-2v-4z"></path>
						</svg>
						Summary
					</a>

					<a
						href="/dashboard/problems"
						class="flex items-center gap-3.5 rounded-xl px-4 py-3 text-sm font-semibold tracking-tight transition-all duration-200 {activeRoute.startsWith('/dashboard/problems')
							? 'bg-[#f97738] text-white shadow-lg shadow-orange-500/20'
							: 'text-[#89898b] hover:bg-[#1b1b1c] hover:text-white'}"
					>
						<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 002-2h2a2 2 0 012 2m-3 7h3m-3 4h3m-6-4h.01M9 16h.01"></path>
						</svg>
						Problem Management
					</a>

					{#if authState.user?.type === 'admin'}
						<a
							href="/dashboard/users"
							class="flex items-center gap-3.5 rounded-xl px-4 py-3 text-sm font-semibold tracking-tight transition-all duration-200 {activeRoute.startsWith('/dashboard/users')
								? 'bg-[#f97738] text-white shadow-lg shadow-orange-500/20'
								: 'text-[#89898b] hover:bg-[#1b1b1c] hover:text-white'}"
						>
							<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
								<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 4.354a4 4 0 110 5.292M15 21H3v-1a6 6 0 0112 0v1zm0 0h6v-1a6 6 0 00-9-5.197M13 7a4 4 0 11-8 0 4 4 0 018 0z"></path>
							</svg>
							User Management
						</a>
					{/if}

					<a
						href="/dashboard/sessions"
						class="flex items-center gap-3.5 rounded-xl px-4 py-3 text-sm font-semibold tracking-tight transition-all duration-200 {activeRoute.startsWith('/dashboard/sessions')
							? 'bg-[#f97738] text-white shadow-lg shadow-orange-500/20'
							: 'text-[#89898b] hover:bg-[#1b1b1c] hover:text-white'}"
					>
						<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9.75 17L9 20l-1 1h8l-1-1-.75-3M3 13h18M5 17h14a2 2 0 002-2V5a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z"></path>
						</svg>
						Session Management
					</a>
				</nav>
			</div>

			<!-- Footer links -->
			<div class="flex flex-col gap-3 border-t border-[#333334] pt-4">
				<a
					href="/"
					class="flex items-center gap-2.5 px-2 py-1 text-xs font-semibold text-[#89898b] transition-colors hover:text-white"
				>
					<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
						<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M10 19l-7-7m0 0l7-7m-7 7h18"></path>
					</svg>
					Go back to homepage
				</a>
				<button
					type="button"
					onclick={handleSignout}
					class="flex items-center gap-2.5 px-2 py-1 text-left text-xs font-semibold text-red-400 transition-colors hover:text-red-300 cursor-pointer"
				>
					<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
						<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M17 16l4-4m0 0l-4-4m4 4H7m6 4v1a3 3 0 01-3 3H6a3 3 0 01-3-3V7a3 3 0 013-3h4a3 3 0 013 3v1"></path>
					</svg>
					Log out
				</button>
			</div>
		</aside>

		<!-- Main Workspace Area -->
		<main class="flex-1 bg-[#101010] p-6 sm:p-8 overflow-y-auto">
			{@render children()}
		</main>
	</div>
{/if}

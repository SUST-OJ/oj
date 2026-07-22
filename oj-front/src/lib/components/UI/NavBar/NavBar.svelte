<script lang="ts">
	import { LogoFull } from '$lib/assets';
	import { Anchor, AnchorVariant, TextInput, Button, ButtonKind } from '$lib/components';
	import { authState } from '$lib/api/auth.svelte';
	import { goto } from '$app/navigation';

	let menu_open = $state(false);

	async function handleSignout() {
		menu_open = false;
		await authState.signout();
		goto('/login');
	}

	function getInitials(name?: string, username?: string): string {
		if (name && name.trim()) {
			return name
				.trim()
				.split(' ')
				.map((w) => w[0])
				.join('')
				.toUpperCase()
				.slice(0, 2);
		}
		if (username) return username.slice(0, 2).toUpperCase();
		return '??';
	}

	function handleOutsideClick(e: MouseEvent) {
		const target = e.target as HTMLElement;
		if (!target.closest('#profile-menu-root')) {
			menu_open = false;
		}
	}
</script>

<svelte:window onclick={handleOutsideClick} />

<nav
	class="bg-background sticky top-0 z-50 flex items-center justify-center border-b border-[#333334] py-3"
>
	<div class="flex w-full max-w-342 items-center justify-between px-4 md:px-6 lg:px-8">
		<!-- Left: Logo + nav links -->
		<div class="flex items-center gap-6">
			<a href="/"><img class="h-8 w-auto cursor-pointer" src={LogoFull} alt="Logo" /></a>
			<div class="flex gap-6">
				<Anchor href="/problems" text="Problems" variant={AnchorVariant.ORANGE} />
				<Anchor href="/submissions" text="Submissions" variant={AnchorVariant.ORANGE} />
			</div>
		</div>

		<!-- Right: search + user -->
		<div class="flex items-center gap-4">
			{#if authState.user}
				<!-- Profile avatar dropdown -->
				<div id="profile-menu-root" class="relative">
					<button
						type="button"
						onclick={() => (menu_open = !menu_open)}
						class="group flex cursor-pointer items-center gap-2.5 rounded-xl border border-transparent px-2 py-1.5 transition-all duration-200 hover:border-[#333334] hover:bg-[#1b1b1c]"
						aria-label="Open profile menu"
					>
						<!-- Avatar circle -->
						<div
							class="from-primary to-secondary flex h-8 w-8 items-center justify-center rounded-lg bg-gradient-to-br text-[11px] font-bold text-black shadow-sm transition-transform duration-200 group-hover:scale-105"
						>
							{getInitials(authState.user.full_name, authState.user.username)}
						</div>
						<!-- Username + caret -->
						<div class="hidden flex-col items-start sm:flex">
							<span class="text-[13px] leading-tight font-semibold text-white">
								{authState.user.username}
							</span>
							{#if authState.user.full_name}
								<span class="max-w-[120px] truncate text-[11px] leading-tight text-[#89898b]">
									{authState.user.full_name}
								</span>
							{/if}
						</div>
						<!-- Chevron -->
						<svg
							class="h-3.5 w-3.5 text-[#89898b] transition-transform duration-200 {menu_open
								? 'rotate-180'
								: ''}"
							fill="none"
							stroke="currentColor"
							viewBox="0 0 24 24"
						>
							<path
								stroke-linecap="round"
								stroke-linejoin="round"
								stroke-width="2.5"
								d="M19 9l-7 7-7-7"
							></path>
						</svg>
					</button>

					<!-- Dropdown menu -->
					{#if menu_open}
						<div
							class="absolute top-full right-0 z-50 mt-2 w-52 overflow-hidden rounded-xl border border-[#333334] bg-[#1b1b1c] shadow-2xl shadow-black/40"
						>
							<!-- User info header -->
							<a href="/profile" onclick={() => (menu_open = false)} class="block border-b border-[#2a2a2b] px-4 py-3 hover:bg-[#232324] transition-colors cursor-pointer">
								<div class="flex items-center gap-2.5">
									<div
										class="from-primary to-secondary flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-gradient-to-br text-[12px] font-bold text-black"
									>
										{getInitials(authState.user.full_name, authState.user.username)}
									</div>
									<div class="flex min-w-0 flex-col">
										<span class="truncate text-[13px] font-semibold text-white">
											{authState.user.full_name || authState.user.username}
										</span>
										<span class="truncate text-[11px] text-[#89898b]">
											@{authState.user.username}
										</span>
									</div>
								</div>
							</a>

							<!-- Menu items -->
							<div class="p-1.5">
								{#if authState.user && (authState.user.type === 'admin' || authState.user.type === 'problem_setter')}
									<a
										href="/dashboard"
										onclick={() => (menu_open = false)}
										class="flex items-center gap-2.5 rounded-lg px-3 py-2 text-[13px] font-medium text-orange-400 transition-colors hover:bg-[#232324] hover:text-orange-300 font-semibold"
									>
										<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
											<path
												stroke-linecap="round"
												stroke-linejoin="round"
												stroke-width="2"
												d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2"
											></path>
										</svg>
										Dashboard
									</a>
								{/if}


								<a
									href="/settings"
									onclick={() => (menu_open = false)}
									class="flex items-center gap-2.5 rounded-lg px-3 py-2 text-[13px] font-medium text-[#aaaaad] transition-colors hover:bg-[#232324] hover:text-white"
								>
									<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
										<path
											stroke-linecap="round"
											stroke-linejoin="round"
											stroke-width="2"
											d="M10.325 4.317c.426-1.756 2.924-1.756 3.35 0a1.724 1.724 0 002.573 1.066c1.543-.94 3.31.826 2.37 2.37a1.724 1.724 0 001.065 2.572c1.756.426 1.756 2.924 0 3.35a1.724 1.724 0 00-1.066 2.573c.94 1.543-.826 3.31-2.37 2.37a1.724 1.724 0 00-2.572 1.065c-.426 1.756-2.924 1.756-3.35 0a1.724 1.724 0 00-2.573-1.066c-1.543.94-3.31-.826-2.37-2.37a1.724 1.724 0 00-1.065-2.572c-1.756-.426-1.756-2.924 0-3.35a1.724 1.724 0 001.066-2.573c-.94-1.543.826-3.31 2.37-2.37.996.608 2.296.07 2.572-1.065z"
										></path>
										<path
											stroke-linecap="round"
											stroke-linejoin="round"
											stroke-width="2"
											d="M15 12a3 3 0 11-6 0 3 3 0 016 0z"
										></path>
									</svg>
									Settings
								</a>

								<div class="my-1.5 border-t border-[#2a2a2b]"></div>

								<button
									type="button"
									onclick={handleSignout}
									class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-[13px] font-medium text-red-400 transition-colors hover:bg-red-950/40 hover:text-red-300"
								>
									<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
										<path
											stroke-linecap="round"
											stroke-linejoin="round"
											stroke-width="2"
											d="M17 16l4-4m0 0l-4-4m4 4H7m6 4v1a3 3 0 01-3 3H6a3 3 0 01-3-3V7a3 3 0 013-3h4a3 3 0 013 3v1"
										></path>
									</svg>
									Sign Out
								</button>
							</div>
						</div>
					{/if}
				</div>
			{:else}
				<Anchor href="/signup" text="Register" variant={AnchorVariant.ORANGE} />
				<Anchor href="/login" text="Login" variant={AnchorVariant.ORANGE} />
			{/if}
		</div>
	</div>
</nav>

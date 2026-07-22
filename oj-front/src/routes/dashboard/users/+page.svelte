<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { onMount } from 'svelte';
	import { api, formatS3Url } from '$lib/api';
	import { authState } from '$lib/api/auth.svelte';
	import { Heading, Button, ButtonKind, TextInput } from '$lib/components';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';

	// Redirect unauthorized users
	$effect(() => {
		if (authState.initialized && authState.user && authState.user.type !== 'admin') {
			goto('/dashboard');
		}
	});

	// Tab states
	type ActiveTab = 'users' | 'verifications';
	let activeTab = $state<ActiveTab>('users');

	$effect(() => {
		const tab = page.url.searchParams.get('tab');
		if (tab === 'verifications') {
			activeTab = 'verifications';
		} else if (tab === 'users') {
			activeTab = 'users';
		}
	});

	// State lists
	let users = $state<any[]>([]);
	let totalUsers = $state(0);
	let currentPage = $state(1);
	let verifications = $state<any[]>([]);

	let loadingUsers = $state(false);
	let loadingVerif = $state(false);

	// Server-side filters
	let nameFilter = $state('');
	let roleFilter = $state<'any' | 'student' | 'problem_setter' | 'admin'>('any');


	// Modals controls
	let activeUserModal = $state<any>(null);
	let activeVerifModal = $state<any>(null);
	let selectedIDPhoto = $state<string | null>(null);
	let activeCreateUserModal = $state(false);
	let creatingUser = $state(false);
	let newUser = $state({ full_name: '', username: '', email: '', type: 'student', verified: false });


	async function fetchUsers(append = false) {
		loadingUsers = true;
		try {
			const typeQuery = roleFilter === 'any' ? undefined : roleFilter;
			const { data } = await api.GET('/v1/users', {
				params: {
					query: {
						page: currentPage,
						limit: 20,
						q: nameFilter || undefined,
						type: typeQuery
					}
				}
			});
			if (data?.success && data.data) {
				const res = data.data as any;
				if (append) {
					users = [...users, ...(data.data.users || [])];
				} else {
					users = data.data.users || [];
				}
				totalUsers = data.data.total || 0;
			}
		} catch (err) {
			console.error(err);
			toast.error('Failed to fetch user list.');
		} finally {
			loadingUsers = false;
		}
	}

	function handleKeydown(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			activeUserModal = null;
			activeVerifModal = null;
			selectedIDPhoto = null;
			activeCreateUserModal = false;
		}
	}

	async function fetchVerifications() {
		loadingVerif = true;
		try {
			const { data } = await api.GET('/v1/users/admin/verify-manual');
			if (data?.success) {
				verifications = data.data || [];
			}
		} catch (err) {
			console.error(err);
			toast.error('Failed to fetch pending verifications.');
		} finally {
			loadingVerif = false;
		}
	}

	function loadMoreUsers() {
		currentPage += 1;
		fetchUsers(true);
	}

	// Trigger fetch users when filters update
	$effect(() => {
		// Run search on page 1 when filter values change
		if (nameFilter || roleFilter) {
			currentPage = 1;
		}
		fetchUsers(false);
	});

	onMount(() => {
		fetchVerifications();
	});

	// Filtering computation for verifications (client-side matching on current list)
	let filteredVerifications = $derived.by(() => {
		return verifications.filter((v) => {
			if (nameFilter) {
				const term = nameFilter.toLowerCase();
				const matchesName = v.full_name?.toLowerCase().includes(term);
				const matchesUser = v.username?.toLowerCase().includes(term);
				if (!matchesName && !matchesUser) return false;
			}
			return true;
		});
	});

	// Actions
	async function toggleUserVerification(user: any) {
		const targetVerified = !user.verified;
		try {
			const { data, error } = await api.PUT('/v1/users/{id}', {
				params: {
					path: { id: user.id }
				},
				body: {
					email: user.email,
					full_name: user.full_name,
					type: user.type,
					verified: targetVerified
				}
			});
			if (data?.success) {
				toast.error(`Verification status updated successfully for @${user.username}.`);
				currentPage = 1;
				await fetchUsers(false);
				activeUserModal = null;
			} else {
				toast.error(error?.error?.message || 'Failed to update user.');
			}
		} catch (err) {
			console.error(err);
			toast.error('An error occurred while updating the user.');
		}
	}

	async function updateUserRole(user: any, newRole: string) {
		try {
			const { data, error } = await api.PUT('/v1/users/{id}', {
				params: {
					path: { id: user.id }
				},
				body: {
					email: user.email,
					full_name: user.full_name,
					type: newRole as any,
					verified: user.verified
				}
			});
			if (data?.success) {
				toast.error(`Role updated successfully for @${user.username}.`);
				currentPage = 1;
				await fetchUsers(false);
				activeUserModal = null;
			} else {
				toast.error(error?.error?.message || 'Failed to update user role.');
			}
		} catch (err) {
			console.error(err);
			toast.error('An error occurred while updating the user role.');
		}
	}

	async function handleCreateUser(e: Event) {
		e.preventDefault();
		creatingUser = true;
		try {
			const { data, error } = await api.POST('/v1/users', {
				body: {
					full_name: newUser.full_name,
					username: newUser.username,
					email: newUser.email,
					type: newUser.type as any,
					verified: newUser.verified
				}
			});
			if (data?.success) {
				toast.error(`User @${newUser.username} created successfully.`);
				activeCreateUserModal = false;
				newUser = { full_name: '', username: '', email: '', type: 'student', verified: false };
				currentPage = 1;
				await fetchUsers(false);
			} else {
				toast.error(error?.error?.message || 'Failed to create user.');
			}
		} catch (err) {
			console.error(err);
			toast.error('An error occurred while creating the user.');
		} finally {
			creatingUser = false;
		}
	}

	async function reviewManualVerification(verification: any, status: 'approved' | 'rejected') {
		try {
			const { data, error } = await api.PUT('/v1/users/admin/verify-manual/{id}', {
				params: {
					path: { id: verification.id }
				},
				body: {
					status
				}
			});
			if (data?.success) {
				toast.error(`Verification request has been ${status}.`);
				await fetchVerifications();
				currentPage = 1;
				await fetchUsers(false);
				activeVerifModal = null;
			} else {
				toast.error(error?.error?.message || 'Failed to review verification.');
			}
		} catch (err) {
			console.error(err);
			toast.error('An error occurred during verification review.');
		}
	}

	async function handleDeleteUser(userId: string, username: string) {
		if (!confirm(`Are you sure you want to permanently delete user @${username}?`)) return;
		try {
			const { data, error } = await api.DELETE('/v1/users/{id}', {
				params: {
					path: { id: userId }
				}
			});
			if (data?.success) {
				toast.error(`User @${username} was deleted.`);
				currentPage = 1;
				await fetchUsers(false);
				activeUserModal = null;
				activeVerifModal = null;
			} else {
				toast.error(error?.error?.message || 'Failed to delete user.');
			}
		} catch (err) {
			console.error(err);
			toast.error('An error occurred while deleting the user.');
		}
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
</script>

<svelte:head>
	<title>User Management | SUST Online Judge</title>
</svelte:head>

<svelte:window onkeydown={handleKeydown} />



<div class="flex flex-col gap-8 font-sans">
	<!-- Page Header -->
	<div class="flex flex-col gap-1.5 border-b border-[#2a2a2b] pb-6">
		<Heading level="1" class="text-3xl font-extrabold tracking-tight text-white bg-gradient-to-r from-white to-[#aaaaad] bg-clip-text text-transparent">User Administration</Heading>
		<p class="text-sm text-[#89898b]">Review student verification requests, manage permissions, and supervise registered accounts.</p>
	</div>

	<div class="grid grid-cols-1 gap-6 sm:grid-cols-2">
		<div class="flex flex-col gap-3 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md transition-all hover:border-orange-500/20">
			<span class="text-xs font-bold text-[#89898b] uppercase tracking-wider">Total Population</span>
			<div class="flex items-baseline gap-2">
				<span class="text-3xl font-extrabold text-white">{totalUsers}</span>
				<span class="text-xs text-[#89898b]">registered users</span>
			</div>
		</div>

		<div class="flex flex-col gap-3 rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-md transition-all hover:border-yellow-500/20">
			<span class="text-xs font-bold text-[#89898b] uppercase tracking-wider">Manual Verification Queue</span>
			<div class="flex items-baseline gap-2">
				<span class="text-3xl font-extrabold text-yellow-500">{verifications.length}</span>
				<span class="text-xs text-[#89898b]">pending reviews</span>
			</div>
		</div>
	</div>

	<!-- Control tabs -->
	<div class="flex flex-col gap-5 rounded-2xl border border-[#333334] bg-[#161617]/40 p-6 backdrop-blur-md">
		<div class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
			<!-- Tab Toggles -->
			<div class="flex overflow-hidden rounded-xl border border-[#2a2a2b] bg-[#1b1b1c] p-1 font-semibold text-xs text-[#89898b]">
				<button
					type="button"
					onclick={() => activeTab = 'users'}
					class="rounded-lg px-4.5 py-2 transition-all duration-200 cursor-pointer {activeTab === 'users' ? 'bg-[#f97738] text-white shadow-sm' : 'hover:text-white hover:bg-[#232324]'}"
				>
					User Database ({totalUsers})
				</button>
				<button
					type="button"
					onclick={() => activeTab = 'verifications'}
					class="relative rounded-lg px-4.5 py-2 transition-all duration-200 cursor-pointer {activeTab === 'verifications' ? 'bg-[#f97738] text-white shadow-sm' : 'hover:text-white hover:bg-[#232324]'}"
				>
					Manual Verifications
					{#if verifications.length > 0}
						<span class="absolute -top-1 -right-1 flex h-4.5 w-4.5 items-center justify-center rounded-full bg-yellow-500 text-[9px] font-extrabold text-black">
							{verifications.length}
						</span>
					{/if}
				</button>
			</div>

			<!-- Quick filters -->
			<div class="flex flex-wrap items-center gap-3 w-full sm:w-auto">
				{#if activeTab === 'users'}
					<select
						bind:value={roleFilter}
						class="w-full sm:w-auto rounded-xl border border-[#333334] bg-[#1b1b1c] px-3.5 py-2 text-xs font-semibold text-white outline-none focus:border-orange-500 cursor-pointer"
					>
						<option value="any">All Roles</option>
						<option value="student">Student</option>
						<option value="problem_setter">Problem Setter</option>
						<option value="admin">Admin</option>
					</select>
				{/if}

				<div class="w-full sm:w-64">
					<TextInput
						name="user_search"
						placeholder="Search by name or username..."
						bind:value={nameFilter}
						class="py-2 text-xs font-medium"
					/>
				</div>
				{#if activeTab === 'users'}
					<button
						type="button"
						onclick={() => activeCreateUserModal = true}
						class="rounded-xl bg-[#f97738] hover:bg-[#ff8f59] px-4 py-2.5 text-xs font-bold text-white transition-colors cursor-pointer whitespace-nowrap shadow-sm"
					>
						+ Create User
					</button>
				{/if}
			</div>
		</div>

		<!-- CONTENT: USER DATABASE -->
		{#if activeTab === 'users'}
			<div class="relative rounded-xl sm:border border-[#2a2a2b] sm:bg-[#101010]/55 overflow-x-auto">
				{#if loadingUsers && users.length === 0}
					<div class="flex h-64 flex-col items-center justify-center gap-3">
						<svg class="h-8 w-8 animate-spin text-orange-500" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24">
							<circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
							<path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
						</svg>
						<span class="text-xs text-[#89898b]">Loading users list...</span>
					</div>
				{:else if users.length === 0}
					<div class="flex h-64 flex-col items-center justify-center p-6 text-center border border-[#2a2a2b] bg-[#101010]/55 rounded-xl">
						<svg class="h-10 w-10 text-[#444] mb-2" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M12 4.354a4 4 0 110 5.292M15 21H3v-1a6 6 0 0112 0v1zm0 0h6v-1a6 6 0 00-9-5.197M13 7a4 4 0 11-8 0 4 4 0 018 0z"></path>
						</svg>
						<span class="text-xs text-[#89898b] font-semibold">No registered users matched search filters.</span>
					</div>
				{:else}
					<!-- Desktop table view -->
					<table class="hidden sm:table w-full text-left text-xs text-white border-collapse font-medium">
						<thead class="border-b border-[#2a2a2b] bg-[#1b1b1c]/30 text-[#89898b] uppercase tracking-wider text-[10px]">
							<tr>
								<th class="px-6 py-4">User</th>
								<th class="px-6 py-4">Role</th>
								<th class="px-6 py-4">Status</th>
								<th class="px-6 py-4 text-right">Actions</th>
							</tr>
						</thead>
						<tbody class="divide-y divide-[#2a2a2b]">
							{#each users as user}
								<tr class="hover:bg-[#1b1b1c]/20 transition-colors">
									<td class="px-6 py-4">
										<div class="flex items-center gap-3">
											<div class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-orange-500/10 font-bold text-orange-500 text-xs">
												{getInitials(user.full_name, user.username)}
											</div>
											<a href="/profile/{user.username}" class="flex flex-col min-w-0 hover:underline transition-all">
												<span class="font-bold text-white max-w-[180px] truncate">{user.full_name}</span>
												<span class="text-[10px] text-[#89898b] truncate">@{user.username} &bull; {user.email}</span>
											</a>
										</div>
									</td>
									<td class="px-6 py-4">
										{#if user.type === 'admin'}
											<span class="rounded-lg bg-red-950/40 border border-red-500/20 px-2.5 py-1 text-[10px] font-bold text-red-400">Admin</span>
										{:else if user.type === 'problem_setter'}
											<span class="rounded-lg bg-blue-950/40 border border-blue-500/20 px-2.5 py-1 text-[10px] font-bold text-blue-400">Setter</span>
										{:else}
											<span class="rounded-lg bg-[#232324] border border-[#2a2a2b] px-2.5 py-1 text-[10px] font-bold text-[#aaaaad]">Student</span>
										{/if}
									</td>
									<td class="px-6 py-4">
										{#if user.verified}
											<span class="rounded-lg bg-emerald-950/30 border border-emerald-500/10 px-2.5 py-1 text-[10px] font-bold text-emerald-400">✓ Verified</span>
										{:else}
											<span class="rounded-lg bg-yellow-950/30 border border-yellow-500/10 px-2.5 py-1 text-[10px] font-bold text-yellow-400">Unverified</span>
										{/if}
									</td>
									<td class="px-6 py-4 text-right">
										<div class="flex items-center justify-end gap-3 font-semibold">
											<button
												type="button"
												onclick={() => activeUserModal = user}
												class="rounded-lg bg-[#232324] hover:bg-[#2e2e2f] border border-[#2a2a2b] px-2.5 py-1.5 transition-colors cursor-pointer text-xs text-[#aaaaad] hover:text-white"
											>
												Manage
											</button>
										</div>
									</td>
								</tr>
							{/each}
						</tbody>
					</table>

					<!-- Mobile card view -->
					<div class="flex flex-col gap-4 sm:hidden">
						{#each users as user}
							<div class="flex flex-col gap-3.5 rounded-xl border border-[#2a2a2b] bg-[#101010]/55 p-4">
								<div class="flex items-center gap-3">
									<div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-orange-500/10 font-bold text-orange-500 text-xs">
										{getInitials(user.full_name, user.username)}
									</div>
									<a href="/profile/{user.username}" class="flex flex-col min-w-0 hover:underline transition-all">
										<span class="font-bold text-white truncate">{user.full_name}</span>
										<span class="text-[10px] text-[#89898b] truncate">@{user.username} &bull; {user.email}</span>
									</a>
								</div>
								<div class="flex items-center justify-between border-t border-[#2a2a2b]/40 pt-3">
									<div class="flex flex-wrap items-center gap-2">
										{#if user.type === 'admin'}
											<span class="rounded-lg bg-red-950/40 border border-red-500/20 px-2 py-0.5 text-[9px] font-bold text-red-400">Admin</span>
										{:else if user.type === 'problem_setter'}
											<span class="rounded-lg bg-blue-950/40 border border-blue-500/20 px-2 py-0.5 text-[9px] font-bold text-blue-400">Setter</span>
										{:else}
											<span class="rounded-lg bg-[#232324] border border-[#2a2a2b] px-2 py-0.5 text-[9px] font-bold text-[#aaaaad]">Student</span>
										{/if}
										{#if user.verified}
											<span class="rounded-lg bg-emerald-950/30 border border-emerald-500/10 px-2 py-0.5 text-[9px] font-bold text-emerald-400">✓ Verified</span>
										{:else}
											<span class="rounded-lg bg-yellow-950/30 border border-yellow-500/10 px-2 py-0.5 text-[9px] font-bold text-yellow-400">Unverified</span>
										{/if}
									</div>
									<button
										type="button"
										onclick={() => activeUserModal = user}
										class="rounded-lg bg-[#232324] hover:bg-[#2e2e2f] border border-[#2a2a2b] px-3 py-1.5 transition-colors cursor-pointer text-xs text-[#aaaaad] hover:text-white font-semibold"
									>
										Manage
									</button>
								</div>
							</div>
						{/each}
					</div>
				{/if}
			</div>

			<!-- Load More trigger -->
			{#if users.length < totalUsers}
				<div class="mt-4 flex justify-center">
					<Button
						type="button"
						kind={ButtonKind.SECONDARY}
						onclick={loadMoreUsers}
						class="w-full py-2.5 text-xs font-bold"
					>
						Load More Users
					</Button>
				</div>
			{/if}
		{/if}

		<!-- CONTENT: PENDING MANUAL VERIFICATIONS -->
		{#if activeTab === 'verifications'}
			<div class="relative rounded-xl sm:border border-[#2a2a2b] sm:bg-[#101010]/55 overflow-x-auto">
				{#if loadingVerif}
					<div class="flex h-64 flex-col items-center justify-center gap-3">
						<svg class="h-8 w-8 animate-spin text-orange-500" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24">
							<circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
							<path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
						</svg>
						<span class="text-xs text-[#89898b]">Loading pending manual verification queue...</span>
					</div>
				{:else if filteredVerifications.length === 0}
					<div class="flex h-64 flex-col items-center justify-center p-6 text-center border border-[#2a2a2b] bg-[#101010]/55 rounded-xl">
						<svg class="h-10 w-10 text-[#444] mb-2" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z"></path>
						</svg>
						<span class="text-xs text-[#89898b] font-semibold">No manual verification requests pending review.</span>
					</div>
				{:else}
					<!-- Desktop table view -->
					<table class="hidden sm:table w-full text-left text-xs text-white border-collapse font-medium font-sans">
						<thead class="border-b border-[#2a2a2b] bg-[#1b1b1c]/30 text-[#89898b] uppercase tracking-wider text-[10px]">
							<tr>
								<th class="px-6 py-4">User</th>
								<th class="px-6 py-4">Student ID</th>
								<th class="px-6 py-4">ID Photo preview</th>
								<th class="px-6 py-4 text-right">Actions</th>
							</tr>
						</thead>
						<tbody class="divide-y divide-[#2a2a2b]">
							{#each filteredVerifications as verif}
								<tr class="hover:bg-[#1b1b1c]/20 transition-colors">
									<td class="px-6 py-4">
										<div class="flex items-center gap-3">
											<div class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-orange-500/10 font-bold text-orange-500 text-xs">
												{getInitials(verif.full_name, verif.username)}
											</div>
											<div class="flex flex-col min-w-0">
												<span class="font-bold text-white max-w-[180px] truncate">{verif.full_name}</span>
												<span class="text-[10px] text-[#89898b] truncate">@{verif.username} &bull; {verif.email}</span>
											</div>
										</div>
									</td>
									<td class="px-6 py-4 text-white font-mono font-bold">{verif.student_id}</td>
									<td class="px-6 py-4">
										{#if verif.id_card_photo_url}
											<button
												type="button"
												onclick={() => selectedIDPhoto = formatS3Url(verif.id_card_photo_url)}
												class="text-orange-400 hover:text-orange-300 font-bold underline transition-colors cursor-pointer"
											>
												View Uploaded ID Card
											</button>
										{:else}
											<span class="text-[#5f5f61] italic font-normal">None</span>
										{/if}
									</td>
									<td class="px-6 py-4 text-right">
										<div class="flex items-center justify-end gap-2.5">
											<button
												type="button"
												onclick={() => activeVerifModal = verif}
												class="rounded-lg bg-[#232324] hover:bg-[#2e2e2f] border border-[#2a2a2b] px-2.5 py-1.5 transition-colors cursor-pointer text-[#aaaaad] hover:text-white"
											>
												Review
											</button>
											<button
												type="button"
												onclick={() => reviewManualVerification(verif, 'approved')}
												class="rounded-lg bg-emerald-600 hover:bg-emerald-500 px-3 py-1.5 text-white transition-colors cursor-pointer font-bold"
											>
												Approve
											</button>
											<button
												type="button"
												onclick={() => reviewManualVerification(verif, 'rejected')}
												class="rounded-lg bg-red-950/30 hover:bg-red-600 border border-red-500/20 px-3 py-1.5 text-red-400 hover:text-white transition-colors cursor-pointer font-bold"
											>
												Reject
											</button>
										</div>
									</td>
								</tr>
							{/each}
						</tbody>
					</table>

					<!-- Mobile card view -->
					<div class="flex flex-col gap-4 sm:hidden">
						{#each filteredVerifications as verif}
							<div class="flex flex-col gap-3.5 rounded-xl border border-[#2a2a2b] bg-[#101010]/55 p-4">
								<div class="flex items-center gap-3">
									<div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-orange-500/10 font-bold text-orange-500 text-xs">
										{getInitials(verif.full_name, verif.username)}
									</div>
									<div class="flex flex-col min-w-0">
										<span class="font-bold text-white truncate">{verif.full_name}</span>
										<span class="text-[10px] text-[#89898b] truncate">@{verif.username} &bull; {verif.email}</span>
									</div>
								</div>
								<div class="flex flex-col gap-1 border-t border-[#2a2a2b]/40 pt-3 text-xs">
									<div class="flex items-center justify-between">
										<span class="text-[#89898b]">Student ID:</span>
										<span class="font-mono font-bold text-white">{verif.student_id}</span>
									</div>
									{#if verif.id_card_photo_url}
										<div class="flex items-center justify-between mt-1">
											<span class="text-[#89898b]">ID Photo:</span>
											<button
												type="button"
												onclick={() => selectedIDPhoto = formatS3Url(verif.id_card_photo_url)}
												class="text-orange-400 hover:text-orange-300 font-bold underline transition-colors cursor-pointer text-xs"
											>
												View ID Card
											</button>
										</div>
									{/if}
								</div>
								<div class="flex items-center gap-2 border-t border-[#2a2a2b]/40 pt-3">
									<button
										type="button"
										onclick={() => activeVerifModal = verif}
										class="flex-1 rounded-lg bg-[#232324] hover:bg-[#2e2e2f] border border-[#2a2a2b] py-2 text-center text-xs font-semibold text-[#aaaaad] hover:text-white cursor-pointer"
									>
										Review
									</button>
									<button
										type="button"
										onclick={() => reviewManualVerification(verif, 'approved')}
										class="flex-1 rounded-lg bg-emerald-600 hover:bg-emerald-500 py-2 text-center text-xs font-bold text-white cursor-pointer"
									>
										Approve
									</button>
									<button
										type="button"
										onclick={() => reviewManualVerification(verif, 'rejected')}
										class="flex-1 rounded-lg bg-red-950/30 hover:bg-red-600 border border-red-500/20 py-2 text-center text-xs font-bold text-red-400 hover:text-white cursor-pointer"
									>
										Reject
									</button>
								</div>
							</div>
						{/each}
					</div>
				{/if}
			</div>
		{/if}
	</div>
</div>

<!-- ================================== MODALS ================================== -->

<!-- Modal 1: User Management Panel Details -->
{#if activeUserModal}
	<div class="fixed inset-0 z-[10000] flex items-center justify-center bg-black/60 backdrop-blur-sm p-4">
		<div class="relative flex w-full max-w-md flex-col rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-2xl transition-all duration-300 font-sans text-white">
			<div class="flex items-center justify-between border-b border-[#2a2a2b] pb-4">
				<div class="flex items-center gap-3">
					<div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-orange-500/10 font-bold text-orange-500 text-xs">
						{getInitials(activeUserModal.full_name, activeUserModal.username)}
					</div>
					<div class="flex flex-col min-w-0">
						<span class="text-sm font-bold text-white max-w-[240px] truncate">{activeUserModal.full_name || 'Anonymous User'}</span>
						<span class="text-[10px] text-[#89898b]">@{activeUserModal.username}</span>
					</div>
				</div>
				<button
					type="button"
					onclick={() => (activeUserModal = null)}
					class="rounded-lg p-1.5 text-[#89898b] hover:bg-[#2a2a2b] hover:text-white transition-colors cursor-pointer"
					aria-label="Close modal"
				>
					<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
						<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"></path>
					</svg>
				</button>
			</div>

			<!-- User Details List -->
			<div class="my-5 flex flex-col gap-3.5 text-xs">
				<div class="grid grid-cols-2 gap-3.5">
					<div class="rounded-xl border border-[#2a2a2b] bg-[#101010]/35 px-4.5 py-3">
						<span class="text-[9px] font-bold text-[#89898b] uppercase tracking-wider">Account Role</span>
						<select
							class="mt-1 block w-full rounded bg-[#1b1b1c] border border-[#333334] text-xs font-bold text-white outline-none focus:border-orange-500 py-1 px-2 cursor-pointer"
							value={activeUserModal.type}
							onchange={(e) => updateUserRole(activeUserModal, e.currentTarget.value)}
						>
							<option value="student">Student</option>
							<option value="problem_setter">Problem Setter</option>
							<option value="admin">Admin</option>
						</select>
					</div>
					<div class="rounded-xl border border-[#2a2a2b] bg-[#101010]/35 px-4.5 py-3">
						<span class="text-[9px] font-bold text-[#89898b] uppercase tracking-wider">Verification status</span>
						<span class="mt-1 block text-xs font-bold {activeUserModal.verified ? 'text-emerald-400' : 'text-yellow-500'}">
							{activeUserModal.verified ? 'Verified' : 'Unverified'}
						</span>
					</div>
				</div>

				<div class="rounded-xl border border-[#2a2a2b] bg-[#101010]/35 px-4.5 py-3">
					<span class="text-[9px] font-bold text-[#89898b] uppercase tracking-wider">Email Address</span>
					<span class="mt-1 block text-xs text-white break-all">{activeUserModal.email}</span>
				</div>
			</div>

			<!-- Admin Actions Section -->
			<div class="flex flex-col gap-3 border-t border-[#2a2a2b] pt-4.5">
				<button
					type="button"
					onclick={() => toggleUserVerification(activeUserModal)}
					class="w-full rounded-xl bg-orange-600 hover:bg-orange-500 py-3 text-xs font-extrabold text-white transition-colors cursor-pointer"
				>
					{activeUserModal.verified ? 'Revoke Profile Verification' : 'Approve & Verify Profile'}
				</button>

				<div class="flex items-center gap-3">
					<button
						type="button"
						onclick={() => handleDeleteUser(activeUserModal.id, activeUserModal.username)}
						class="flex-1 rounded-xl bg-red-950/20 hover:bg-red-600 border border-red-500/20 py-3 text-xs font-extrabold text-red-400 hover:text-white transition-all cursor-pointer"
					>
						Delete Account
					</button>
				</div>
			</div>
		</div>
	</div>
{/if}

<!-- Modal 2: Verification Details Modal -->
{#if activeVerifModal}
	<div class="fixed inset-0 z-[10000] flex items-center justify-center bg-black/60 backdrop-blur-sm p-4">
		<div class="relative flex w-full max-w-md flex-col rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-2xl transition-all duration-300 font-sans text-white">
			<div class="flex items-center justify-between border-b border-[#2a2a2b] pb-4">
				<div class="flex items-center gap-3">
					<div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-orange-500/10 font-bold text-orange-500 text-xs">
						{getInitials(activeVerifModal.full_name, activeVerifModal.username)}
					</div>
					<div class="flex flex-col min-w-0">
						<span class="text-sm font-bold text-white max-w-[240px] truncate">{activeVerifModal.full_name}</span>
						<span class="text-[10px] text-[#89898b]">@{activeVerifModal.username}</span>
					</div>
				</div>
				<button
					type="button"
					onclick={() => (activeVerifModal = null)}
					class="rounded-lg p-1.5 text-[#89898b] hover:bg-[#2a2a2b] hover:text-white transition-colors cursor-pointer"
					aria-label="Close modal"
				>
					<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
						<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"></path>
					</svg>
				</button>
			</div>

			<!-- Verification details box -->
			<div class="my-5 flex flex-col gap-3 text-xs text-[#aaaaad]">
				<div class="rounded-xl border border-[#2a2a2b] bg-[#101010]/35 px-4.5 py-3">
					<span class="text-[9px] font-bold text-[#89898b] uppercase tracking-wider">Registration / Student ID</span>
					<span class="mt-1 block text-sm font-bold text-white font-mono">{activeVerifModal.student_id}</span>
				</div>

				<div class="rounded-xl border border-[#2a2a2b] bg-[#101010]/35 px-4.5 py-3">
					<span class="text-[9px] font-bold text-[#89898b] uppercase tracking-wider">Verification Request Details</span>
					<div class="mt-2.5 flex flex-col gap-2">
						{#if activeVerifModal.id_card_photo_url}
							<div class="overflow-hidden rounded-lg border border-[#2a2a2b] bg-[#151516] max-h-80 flex items-center justify-center">
								<!-- svelte-ignore a11y_click_events_have_key_events -->
								<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
								<img
									src={formatS3Url(activeVerifModal.id_card_photo_url)}
									alt="Uploaded Student ID Card"
									class="max-h-80 w-auto object-contain cursor-zoom-in transition-transform duration-200 hover:scale-[1.02]"
									onclick={() => selectedIDPhoto = formatS3Url(activeVerifModal.id_card_photo_url)}
								/>
							</div>
							<span class="text-[10px] text-[#89898b] text-center">Click image to view fullscreen</span>
						{:else}
							<span class="italic text-[#5f5f61]">No document photo uploaded.</span>
						{/if}
					</div>
				</div>
			</div>

			<!-- Actions -->
			<div class="flex items-center gap-3 border-t border-[#2a2a2b] pt-4.5">
				<button
					type="button"
					onclick={() => reviewManualVerification(activeVerifModal, 'approved')}
					class="flex-1 rounded-xl bg-emerald-600 hover:bg-emerald-500 py-3 text-xs font-extrabold text-white transition-colors cursor-pointer"
				>
					Approve Profile
				</button>
				<button
					type="button"
					onclick={() => reviewManualVerification(activeVerifModal, 'rejected')}
					class="flex-1 rounded-xl bg-red-950/20 hover:bg-red-600 border border-red-500/20 py-3 text-xs font-extrabold text-red-400 hover:text-white transition-colors cursor-pointer"
				>
					Reject Request
				</button>
			</div>
		</div>
	</div>
{/if}

<!-- Modal 3: Fullscreen Image Preview -->
{#if selectedIDPhoto}
	<div class="fixed inset-0 z-[11000] flex items-center justify-center bg-black/85 backdrop-blur-md p-4">
		<div class="relative flex w-full max-w-2xl flex-col items-center gap-4">
			<button
				type="button"
				onclick={() => selectedIDPhoto = null}
				class="absolute -top-12 right-0 rounded-full bg-[#1b1b1c]/80 border border-[#333334] p-2 text-white hover:bg-[#232324] transition-colors cursor-pointer"
				aria-label="Close image preview"
			>
				<svg class="h-6 w-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
					<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"></path>
				</svg>
			</button>
			<img
				src={selectedIDPhoto}
				alt="Uploaded Document Full Preview"
				class="max-h-[75vh] max-w-full rounded-2xl border border-[#333334] object-contain bg-[#101010]"
			/>
		</div>
	</div>
{/if}

<!-- Modal 4: Create User Modal -->
{#if activeCreateUserModal}
	<div class="fixed inset-0 z-[10000] flex items-center justify-center bg-black/60 backdrop-blur-sm p-4">
		<div class="relative flex w-full max-w-md flex-col rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-2xl transition-all duration-300 font-sans text-white">
			<div class="flex items-center justify-between border-b border-[#2a2a2b] pb-4">
				<h2 class="text-lg font-bold text-white">Create New User</h2>
				<button
					type="button"
					onclick={() => (activeCreateUserModal = false)}
					class="rounded-lg p-1.5 text-[#89898b] hover:bg-[#2a2a2b] hover:text-white transition-colors cursor-pointer"
					aria-label="Close modal"
				>
					<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
						<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"></path>
					</svg>
				</button>
			</div>

			<form onsubmit={handleCreateUser} class="mt-4 flex flex-col gap-4">
				<div class="flex flex-col gap-1.5">
					<label for="newUserFullName" class="text-[9px] font-bold text-[#89898b] uppercase tracking-wider">Full Name</label>
					<TextInput id="newUserFullName" name="full_name" bind:value={newUser.full_name} placeholder="John Doe" required />
				</div>
				<div class="flex flex-col gap-1.5">
					<label for="newUserUsername" class="text-[9px] font-bold text-[#89898b] uppercase tracking-wider">Username</label>
					<TextInput id="newUserUsername" name="username" bind:value={newUser.username} placeholder="johndoe" required />
				</div>
				<div class="flex flex-col gap-1.5">
					<label for="newUserEmail" class="text-[9px] font-bold text-[#89898b] uppercase tracking-wider">Email</label>
					<TextInput id="newUserEmail" name="email" type="email" bind:value={newUser.email} placeholder="john@example.com" required />
				</div>
				<div class="grid grid-cols-2 gap-4">
					<div class="flex flex-col gap-1.5">
						<label for="newUserRole" class="text-[9px] font-bold text-[#89898b] uppercase tracking-wider">Role</label>
						<select id="newUserRole" bind:value={newUser.type} class="rounded-xl border border-[#333334] bg-[#1b1b1c] px-3.5 py-2.5 text-xs font-semibold text-white outline-none focus:border-orange-500 cursor-pointer w-full h-11">
							<option value="student">Student</option>
							<option value="problem_setter">Problem Setter</option>
							<option value="admin">Admin</option>
						</select>
					</div>
					<div class="flex flex-col gap-1.5 justify-end">
						<label class="flex items-center justify-center gap-2 cursor-pointer h-11 px-3.5 rounded-xl border border-[#333334] bg-[#1b1b1c] hover:border-orange-500 transition-colors">
							<input type="checkbox" bind:checked={newUser.verified} class="accent-[#f97738] cursor-pointer" />
							<span class="text-xs font-bold text-white">Verified</span>
						</label>
					</div>
				</div>
				<div class="mt-2 border-t border-[#2a2a2b] pt-5">
					<button type="submit" disabled={creatingUser} class="w-full rounded-xl bg-orange-600 hover:bg-orange-500 py-3 text-xs font-extrabold text-white transition-colors cursor-pointer disabled:opacity-50">
						{creatingUser ? 'Creating...' : 'Create Account'}
					</button>
				</div>
			</form>
		</div>
	</div>
{/if}

<style>
	/* Custom animations */
	@keyframes slideIn {
		from {
			transform: translateY(-20px);
			opacity: 0;
		}
		to {
			transform: translateY(0);
			opacity: 1;
		}
	}
	:global(.animate-slide-in) {
		animation: slideIn 0.3s cubic-bezier(0.16, 1, 0.3, 1) forwards;
	}
</style>

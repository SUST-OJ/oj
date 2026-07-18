<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api';
	import { Heading } from '$lib/components';

	// State lists
	let users = $state<any[]>([]);
	let totalUsers = $state(0);
	let currentPage = $state(1);
	let verifications = $state<any[]>([]);

	let loadingUsers = $state(false);
	let loadingVerif = $state(false);

	// In-memory filters
	let nameFilter = $state('');
	let verifStatusFilter = $state<'any' | 'verified' | 'unverified'>('any');
	let accountStatusFilter = $state<'any' | 'active' | 'banned'>('any');

	// Banned users tracking in-memory (to mock the ban functionality dynamically)
	let bannedUsernames = $state(new Set<string>());

	// Modals controls
	let showFilterModal = $state(false);
	let activeUserModal = $state<any>(null);
	let activeVerifModal = $state<any>(null);

	// Toaster notifications
	let toastMessage = $state('');
	function showToast(msg: string) {
		toastMessage = msg;
		setTimeout(() => {
			if (toastMessage === msg) toastMessage = '';
		}, 4000);
	}

	async function fetchUsers(append = false) {
		loadingUsers = true;
		try {
			const { data, error } = await api.GET('/v1/users', {
				params: {
					query: {
						page: currentPage,
						limit: 20
					}
				}
			});
			if (data?.success && data.data) {
				if (append) {
					users = [...users, ...(data.data.users || [])];
				} else {
					users = data.data.users || [];
				}
				totalUsers = data.data.total || 0;
			}
		} catch (err) {
			console.error(err);
			showToast('Failed to fetch user list.');
		} finally {
			loadingUsers = false;
		}
	}

	async function fetchVerifications() {
		loadingVerif = true;
		try {
			const { data, error } = await api.GET('/v1/users/admin/verify-manual');
			if (data?.success && data.data) {
				verifications = data.data;
			}
		} catch (err) {
			console.error(err);
			showToast('Failed to fetch pending verifications.');
		} finally {
			loadingVerif = false;
		}
	}

	function loadMoreUsers() {
		currentPage += 1;
		fetchUsers(true);
	}

	onMount(() => {
		fetchUsers(false);
		fetchVerifications();
	});

	// Filtering computation
	let filteredUsers = $derived.by(() => {
		return users.filter((u) => {
			// Name / Username filter
			if (nameFilter) {
				const term = nameFilter.toLowerCase();
				const matchesName = u.full_name?.toLowerCase().includes(term);
				const matchesUser = u.username?.toLowerCase().includes(term);
				if (!matchesName && !matchesUser) return false;
			}
			// Verification status
			if (verifStatusFilter === 'verified' && !u.verified) return false;
			if (verifStatusFilter === 'unverified' && u.verified) return false;
			// Account status (banned vs active)
			const isBanned = bannedUsernames.has(u.username);
			if (accountStatusFilter === 'active' && isBanned) return false;
			if (accountStatusFilter === 'banned' && !isBanned) return false;

			return true;
		});
	});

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
				showToast(`Verification status updated successfully for @${user.username}.`);
				currentPage = 1;
				await fetchUsers(false);
				activeUserModal = null;
			} else {
				showToast(error?.error?.message || 'Failed to update user.');
			}
		} catch (err) {
			console.error(err);
			showToast('An error occurred while updating the user.');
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
				showToast(`Verification request has been ${status}.`);
				await fetchVerifications();
				currentPage = 1;
				await fetchUsers(false);
				activeVerifModal = null;
			} else {
				showToast(error?.error?.message || 'Failed to review verification.');
			}
		} catch (err) {
			console.error(err);
			showToast('An error occurred during verification review.');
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
				showToast(`User @${username} was deleted.`);
				currentPage = 1;
				await fetchUsers(false);
				activeUserModal = null;
				activeVerifModal = null;
			} else {
				showToast(error?.error?.message || 'Failed to delete user.');
			}
		} catch (err) {
			console.error(err);
			showToast('An error occurred while deleting the user.');
		}
	}

	function toggleBan(username: string) {
		if (bannedUsernames.has(username)) {
			bannedUsernames.delete(username);
			showToast(`User @${username} unbanned.`);
		} else {
			bannedUsernames.add(username);
			showToast(`User @${username} banned in-memory.`);
		}
		activeUserModal = null;
		activeVerifModal = null;
	}

	function getDepartment(studentId?: string): string {
		if (!studentId) return 'Computer Science and Engineering';
		if (studentId.substring(4, 7) === '331') {
			return 'Computer Science and Engineering';
		}
		return 'Computer Science and Engineering'; // Fallback / default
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

<div class="relative flex flex-col gap-6 font-sans">
	{#if toastMessage}
		<div
			class="fixed top-6 right-6 z-[1000] rounded-xl border border-orange-500/20 bg-[#1b1b1c] px-5 py-3.5 shadow-2xl text-xs font-bold text-orange-400 animate-bounce"
		>
			{toastMessage}
		</div>
	{/if}

	<!-- Title -->
	<Heading level="1" class="text-3xl font-extrabold tracking-tight text-white"
		>User Management</Heading
	>

	<div class="grid grid-cols-1 gap-8 lg:grid-cols-2">
		<!-- Column 1: All Users -->
		<div class="flex flex-col gap-4">
			<div class="flex items-center justify-between border-b border-[#333334] pb-2">
				<div class="flex items-center gap-2">
					<Heading level="2" class="text-xl font-bold text-white">All Users</Heading>
				</div>
				<!-- Filter Button -->
				<button
					type="button"
					onclick={() => (showFilterModal = true)}
					class="flex items-center justify-center p-2 rounded-lg border border-[#333334] hover:bg-[#1b1b1c] text-[#89898b] hover:text-white cursor-pointer transition-colors"
					aria-label="Filter Users"
				>
					<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
						<path
							stroke-linecap="round"
							stroke-linejoin="round"
							stroke-width="2"
							d="M3 4a1 1 0 011-1h16a1 1 0 011 1v2.586a1 1 0 01-.293.707l-6.414 6.414a1 1 0 00-.293.707V17l-4 4v-6.586a1 1 0 00-.293-.707L3.293 7.293A1 1 0 013 6.586V4z"
						></path>
					</svg>
				</button>
			</div>

			<!-- User Cards -->
			<div class="flex flex-col gap-3">
				{#each filteredUsers as user}
					<button
						type="button"
						onclick={() => (activeUserModal = user)}
						class="flex w-full text-left items-center gap-4 rounded-xl border border-[#333334] bg-[#1b1b1c]/80 p-4 transition-all duration-200 hover:border-orange-500/30 hover:bg-[#1b1b1c] cursor-pointer"
					>
						<!-- User profile block -->
						<div
							class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-orange-500 font-bold text-white text-xs"
						>
							{getInitials(user.full_name, user.username)}
						</div>
						<div class="flex-1 min-w-0">
							<p class="truncate text-sm font-bold text-white">
								{user.full_name || 'Anonymous User'}
							</p>
							<p class="truncate text-xs text-[#89898b]">@{user.username}</p>
						</div>
						<span
							class="rounded-full bg-[#2a2a2b] px-3 py-1 text-xs font-semibold text-orange-400 shrink-0"
						>
							{bannedUsernames.has(user.username) ? 'Banned' : user.verified ? 'Verified' : '4000'}
						</span>
					</button>
				{:else}
					<div class="py-12 text-center text-xs font-semibold text-[#89898b]">No users found.</div>
				{/each}
			</div>

			<!-- Load More Button -->
			{#if users.length < totalUsers}
				<button
					type="button"
					onclick={loadMoreUsers}
					class="w-full rounded-xl bg-[#f97738] hover:bg-orange-600 py-3 text-sm font-bold text-white cursor-pointer transition-colors shadow-lg shadow-orange-500/10"
				>
					Load More
				</button>
			{/if}
		</div>

		<!-- Column 2: Manual Verification Request -->
		<div class="flex flex-col gap-4">
			<div class="flex items-center justify-between border-b border-[#333334] pb-2">
				<Heading level="2" class="text-xl font-bold text-white">Manual Verification Request</Heading>
				<button
					type="button"
					onclick={() => (showFilterModal = true)}
					class="flex items-center justify-center p-2 rounded-lg border border-[#333334] hover:bg-[#1b1b1c] text-[#89898b] hover:text-white cursor-pointer transition-colors"
					aria-label="Filter Verifications"
				>
					<svg class="h-4.5 w-4.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
						<path
							stroke-linecap="round"
							stroke-linejoin="round"
							stroke-width="2"
							d="M3 4a1 1 0 011-1h16a1 1 0 011 1v2.586a1 1 0 01-.293.707l-6.414 6.414a1 1 0 00-.293.707V17l-4 4v-6.586a1 1 0 00-.293-.707L3.293 7.293A1 1 0 013 6.586V4z"
						></path>
					</svg>
				</button>
			</div>

			<!-- Verification Cards -->
			<div class="flex flex-col gap-3">
				{#each filteredVerifications as verif}
					<button
						type="button"
						onclick={() => (activeVerifModal = verif)}
						class="flex w-full text-left items-center gap-4 rounded-xl border border-[#333334] bg-[#1b1b1c]/80 p-4 transition-all duration-200 hover:border-orange-500/30 hover:bg-[#1b1b1c] cursor-pointer"
					>
						<div
							class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-orange-500 font-bold text-white text-xs"
						>
							{getInitials(verif.full_name, verif.username)}
						</div>
						<div class="flex-1 min-w-0">
							<p class="truncate text-sm font-bold text-white">
								{verif.full_name || 'Anonymous User'}
							</p>
							<p class="truncate text-xs text-[#89898b]">Registration: {verif.student_id}</p>
						</div>
						<span
							class="rounded-full bg-[#2a2a2b] px-3 py-1 text-xs font-semibold text-orange-400 shrink-0"
						>
							{verif.status}
						</span>
					</button>
				{:else}
					<div class="py-12 text-center text-xs font-semibold text-[#89898b]">
						No pending verification requests.
					</div>
				{/each}
			</div>
		</div>
	</div>

	<!-- ------------------------------ MODALS ------------------------------ -->

	<!-- Modal Backdrop & Modal 1: Filter Users -->
	{#if showFilterModal}
		<div
			class="fixed inset-0 z-[1000] flex items-center justify-center bg-black/60 backdrop-blur-sm p-4"
		>
			<div
				class="w-full max-w-md rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-2xl flex flex-col gap-5 text-white"
			>
				<div class="flex items-center justify-between border-b border-[#333334] pb-2">
					<Heading level="3" class="text-lg font-bold text-white">Filter All Users</Heading>
					<button
						type="button"
						onclick={() => (showFilterModal = false)}
						class="text-[#89898b] hover:text-white cursor-pointer"
					>
						<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path
								stroke-linecap="round"
								stroke-linejoin="round"
								stroke-width="2.5"
								d="M6 18L18 6M6 6l12 12"
							></path>
						</svg>
					</button>
				</div>

				<div class="flex flex-col gap-4">
					<div class="flex flex-col gap-2">
						<label for="nameFilter" class="text-xs font-bold text-[#89898b]">Name</label>
						<input
							id="nameFilter"
							type="text"
							placeholder="Enter name here"
							bind:value={nameFilter}
							class="rounded-xl border-2 border-[#333334] bg-transparent px-4 py-2 text-sm text-white placeholder-[#89898B] outline-none focus:border-orange-500 transition-colors"
						/>
					</div>

					<div class="flex flex-col gap-2">
						<label for="verifFilter" class="text-xs font-bold text-[#89898b]"
							>Verification Status</label
						>
						<select
							id="verifFilter"
							bind:value={verifStatusFilter}
							class="rounded-xl border-2 border-[#333334] bg-[#1b1b1c] px-4 py-2 text-sm text-white outline-none focus:border-orange-500 transition-colors"
						>
							<option value="any">Any</option>
							<option value="verified">Verified</option>
							<option value="unverified">Unverified</option>
						</select>
					</div>

					<div class="flex flex-col gap-2">
						<label for="statusFilter" class="text-xs font-bold text-[#89898b]">Account Status</label
						>
						<select
							id="statusFilter"
							bind:value={accountStatusFilter}
							class="rounded-xl border-2 border-[#333334] bg-[#1b1b1c] px-4 py-2 text-sm text-white outline-none focus:border-orange-500 transition-colors"
						>
							<option value="any">Any</option>
							<option value="active">Active</option>
							<option value="banned">Banned</option>
						</select>
					</div>
				</div>

				<button
					type="button"
					onclick={() => (showFilterModal = false)}
					class="w-full rounded-xl bg-[#f97738] hover:bg-orange-600 py-3 text-sm font-bold text-white transition-colors cursor-pointer"
				>
					Apply
				</button>
			</div>
		</div>
	{/if}

	<!-- Modal 2: Normal User Action Modal -->
	{#if activeUserModal}
		<div
			class="fixed inset-0 z-[1000] flex items-center justify-center bg-black/60 backdrop-blur-sm p-4"
		>
			<div
				class="w-full max-w-md rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-2xl flex flex-col gap-5 text-white"
			>
				<div class="flex items-center justify-between border-b border-[#333334] pb-2">
					<Heading level="3" class="text-lg font-bold text-white"
						>{activeUserModal.full_name || activeUserModal.username}</Heading
					>
					<button
						type="button"
						onclick={() => (activeUserModal = null)}
						class="text-[#89898b] hover:text-white cursor-pointer"
					>
						<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path
								stroke-linecap="round"
								stroke-linejoin="round"
								stroke-width="2.5"
								d="M6 18L18 6M6 6l12 12"
							></path>
						</svg>
					</button>
				</div>

				<div class="flex flex-col gap-3">
					<a
						href="/profile"
						class="w-full rounded-xl bg-[#f97738] hover:bg-orange-600 py-3 text-center text-sm font-bold text-white transition-colors cursor-pointer block"
					>
						View Profile
					</a>

					<button
						type="button"
						onclick={() => toggleUserVerification(activeUserModal)}
						class="w-full rounded-xl bg-[#f97738] hover:bg-orange-600 py-3 text-sm font-bold text-white transition-colors cursor-pointer"
					>
						{activeUserModal.verified ? 'Unapprove Profile' : 'Approve Profile'}
					</button>

					<button
						type="button"
						onclick={() => toggleBan(activeUserModal.username)}
						class="w-full rounded-xl bg-red-500 hover:bg-red-600 py-3 text-sm font-bold text-white transition-colors cursor-pointer"
					>
						{bannedUsernames.has(activeUserModal.username) ? 'Unban User' : 'Ban'}
					</button>

					<button
						type="button"
						onclick={() => handleDeleteUser(activeUserModal.id, activeUserModal.username)}
						class="w-full rounded-xl bg-red-500 hover:bg-red-600 py-3 text-sm font-bold text-white transition-colors cursor-pointer"
					>
						Delete
					</button>
				</div>
			</div>
		</div>
	{/if}

	<!-- Modal 3: Manual Verification Details Modal -->
	{#if activeVerifModal}
		<div
			class="fixed inset-0 z-[1000] flex items-center justify-center bg-black/60 backdrop-blur-sm p-4"
		>
			<div
				class="w-full max-w-md rounded-2xl border border-[#333334] bg-[#1b1b1c] p-6 shadow-2xl flex flex-col gap-5 text-white animate-fade-in"
			>
				<div class="flex items-center justify-between border-b border-[#333334] pb-2">
					<Heading level="3" class="text-lg font-bold text-white"
						>{activeVerifModal.full_name}</Heading
					>
					<button
						type="button"
						onclick={() => (activeVerifModal = null)}
						class="text-[#89898b] hover:text-white cursor-pointer"
					>
						<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path
								stroke-linecap="round"
								stroke-linejoin="round"
								stroke-width="2.5"
								d="M6 18L18 6M6 6l12 12"
							></path>
						</svg>
					</button>
				</div>

				<!-- Verification Info Box -->
				<div class="rounded-xl bg-[#2a2a2b] p-4 text-xs flex flex-col gap-2.5 text-[#aaaaad]">
					<div class="flex flex-col">
						<span class="font-bold text-white">Department:</span>
						<span>{getDepartment(activeVerifModal.student_id)}</span>
					</div>
					<div class="flex flex-col">
						<span class="font-bold text-white">Registration number:</span>
						<span>{activeVerifModal.student_id}</span>
					</div>
					<div class="flex flex-col">
						<span class="font-bold text-white">Section:</span>
						<span>A</span>
					</div>
					<div class="flex flex-col">
						<span class="font-bold text-white">Personal e-mail:</span>
						<span class="truncate">{activeVerifModal.email}</span>
					</div>
					<div class="flex flex-col">
						<span class="font-bold text-white">Personal phone number:</span>
						<span>017XXXXXXXX</span>
					</div>
					{#if activeVerifModal.id_card_photo_url}
						<div class="flex flex-col mt-2">
							<span class="font-bold text-white mb-1.5">ID Card Photo:</span>
							<a
								href={activeVerifModal.id_card_photo_url}
								target="_blank"
								class="text-orange-400 hover:underline block"
							>
								View Uploaded ID Image &rarr;
							</a>
						</div>
					{/if}
				</div>

				<div class="flex flex-col gap-3">
					<button
						type="button"
						onclick={() => reviewManualVerification(activeVerifModal, 'approved')}
						class="w-full rounded-xl bg-[#f97738] hover:bg-orange-600 py-3 text-sm font-bold text-white transition-colors cursor-pointer"
					>
						Approve Profile
					</button>

					<a
						href="/profile"
						class="w-full rounded-xl bg-[#f97738] hover:bg-orange-600 py-3 text-center text-sm font-bold text-white transition-colors cursor-pointer block"
					>
						View Profile
					</a>

					<button
						type="button"
						onclick={() => toggleBan(activeVerifModal.username)}
						class="w-full rounded-xl bg-red-500 hover:bg-red-600 py-3 text-sm font-bold text-white transition-colors cursor-pointer"
					>
						{bannedUsernames.has(activeVerifModal.username) ? 'Unban User' : 'Ban'}
					</button>

					<button
						type="button"
						onclick={() => handleDeleteUser(activeVerifModal.user_id, activeVerifModal.username)}
						class="w-full rounded-xl bg-red-500 hover:bg-red-600 py-3 text-sm font-bold text-white transition-colors cursor-pointer"
					>
						Delete
					</button>
				</div>
			</div>
		</div>
	{/if}
</div>

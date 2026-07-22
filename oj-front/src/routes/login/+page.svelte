<script lang="ts">
	import { TextInput, Button, ButtonKind, Anchor, AnchorVariant } from '$lib/components';
	import Heading from '$lib/components/UI/Heading/Heading.svelte';
	import { api } from '$lib/api';
	import { authState } from '$lib/api/auth.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/stores';

	let username_or_email = $state('');
	let password = $state('');
	let loading = $state(false);
	let error_message = $state('');
	let field_errors = $state<Record<string, string>>({});

	let signup_success = $derived($page.url.searchParams.get('signup_success') === 'true');
	let reset_success = $derived($page.url.searchParams.get('reset_success') === 'true');

	$effect(() => {
		if (authState.user) {
			if (authState.user.type === 'admin' || authState.user.type === 'problem_setter') {
				goto('/dashboard');
			} else {
				goto('/');
			}
		}
	});

	async function handleSubmit(e: SubmitEvent) {
		e.preventDefault();
		if (!username_or_email || !password) {
			error_message = 'Please fill in all fields.';
			return;
		}

		loading = true;
		error_message = '';
		field_errors = {};

		try {
			const { data, error } = await api.POST('/v1/auth/signin', {
				body: {
					username_or_email,
					password
				}
			});

			if (error) {
				error_message = error.error?.message || 'Invalid credentials. Please try again.';
				if (error.error?.details) {
					field_errors = error.error.details;
				}
			} else if (data?.success && data.data?.user) {
				authState.user = data.data.user;
				if (authState.user.type === 'admin' || authState.user.type === 'problem_setter') {
					goto('/dashboard');
				} else {
					goto('/');
				}
			} else {
				error_message = 'An unexpected error occurred.';
			}
		} catch (err) {
			console.error(err);
			error_message = 'Could not connect to the authentication server.';
		} finally {
			loading = false;
		}
	}
</script>

<svelte:head>
	<title>Login | SUST Online Judge</title>
	<meta
		name="description"
		content="Sign in to your SUST Online Judge account to solve problems, submit code, and participate in contests."
	/>
</svelte:head>

<div
	class="hover:shadow-primary/5 mx-auto my-12 flex w-[450px] flex-col gap-6 rounded-xl border border-[#333334] bg-[#1b1b1c]/80 p-8 shadow-2xl backdrop-blur-md transition-all duration-300"
>
	<div class="text-center">
		<span class="text-primary text-xs font-semibold tracking-widest uppercase">Welcome Back</span>
		<Heading
			class="mt-1 mb-2 bg-gradient-to-r from-white to-[#aaaaad] bg-clip-text font-bold text-transparent text-white"
			level="1"
		>
			Sign In
		</Heading>
		<p class="text-sm font-medium text-[#89898b]">Solve problems, test your skills</p>
	</div>

	{#if error_message}
		<div
			class="animate-pulse rounded-lg border border-red-500/30 bg-red-950/40 px-4 py-3 text-sm font-medium text-red-200"
		>
			{error_message}
		</div>
	{/if}

	{#if signup_success}
		<div
			class="rounded-lg border border-emerald-500/30 bg-emerald-950/40 px-4 py-3 text-sm font-medium text-emerald-200"
		>
			Account created successfully! Please sign in.
		</div>
	{/if}

	{#if reset_success}
		<div
			class="rounded-lg border border-emerald-500/30 bg-emerald-950/40 px-4 py-3 text-sm font-medium text-emerald-200"
		>
			Password reset successfully! Please sign in with your new password.
		</div>
	{/if}

	<form onsubmit={handleSubmit} class="flex flex-col gap-5">
		<div class="flex flex-col gap-1">
			<TextInput
				label="Username or Email"
				name="username_or_email"
				type="text"
				placeholder="Enter your username or email"
				bind:value={username_or_email}
				disabled={loading}
			/>
			{#if field_errors.username_or_email}
				<span class="mt-1 text-xs text-red-400">{field_errors.username_or_email}</span>
			{/if}
		</div>

		<div class="flex flex-col gap-1">
			<TextInput
				label="Password"
				name="password"
				type="password"
				placeholder="••••••••"
				bind:value={password}
				disabled={loading}
			/>
			{#if field_errors.password}
				<span class="mt-1 text-xs text-red-400">{field_errors.password}</span>
			{/if}
		</div>

		<div class="-mt-2 flex justify-end">
			<Anchor
				href="/password-reset"
				text="Forgot Password?"
				variant={AnchorVariant.GRAY}
				class="text-xs transition-colors hover:text-white"
			/>
		</div>

		<Button
			type="submit"
			kind={ButtonKind.PRIMARY}
			class="relative mt-2 w-full py-2.5 font-semibold"
			disabled={loading}
		>
			{#if loading}
				<span class="flex items-center justify-center gap-2">
					<svg
						class="h-5 w-5 animate-spin text-white"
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
					Signing In...
				</span>
			{:else}
				Sign In
			{/if}
		</Button>
	</form>

	<div class="border-t border-[#333334]/60 pt-4 text-center">
		<p class="text-sm font-medium text-[#89898b]">
			New to SUST OJ?
			<Anchor
				href="/signup"
				text="Create an account"
				variant={AnchorVariant.ORANGE}
				class="ml-1 text-sm font-bold"
			/>
		</p>
	</div>
</div>

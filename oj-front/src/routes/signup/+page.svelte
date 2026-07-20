<script lang="ts">
	import { TextInput, Button, ButtonKind, Anchor, AnchorVariant } from '$lib/components';
	import Heading from '$lib/components/UI/Heading/Heading.svelte';
	import { api } from '$lib/api';
	import { goto } from '$app/navigation';
	import { authState } from '$lib/api/auth.svelte';

	$effect(() => {
		if (authState.user) {
			goto('/');
		}
	});

	// Form values
	let full_name = $state('');
	let username = $state('');
	let email = $state('');
	let password = $state('');
	let confirm_password = $state('');
	let otp = $state('');

	// UI states
	let step = $state(1); // 1 = Details, 2 = OTP Verification
	let loading = $state(false);
	let error_message = $state('');
	let success_message = $state('');
	let field_errors = $state<Record<string, string>>({});

	// Request Signup OTP (Step 1 -> Step 2)
	async function handleRequestOTP(e: SubmitEvent) {
		e.preventDefault();
		error_message = '';
		field_errors = {};

		if (!full_name || !username || !email || !password || !confirm_password) {
			error_message = 'Please fill in all fields.';
			return;
		}

		if (password !== confirm_password) {
			error_message = 'Passwords do not match.';
			return;
		}

		if (password.length < 8) {
			error_message = 'Password must be at least 8 characters long.';
			return;
		}

		loading = true;

		try {
			const { data, error } = await api.POST('/v1/auth/signup/otp', {
				body: { email }
			});

			if (error) {
				error_message = error.error?.message || 'Failed to send OTP. Check your details.';
				if (error.error?.details) {
					field_errors = error.error.details;
				}
			} else if (data?.success) {
				success_message = 'OTP sent to your email address.';
				step = 2;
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

	// Submit Signup Details with OTP (Step 2 completion)
	async function handleSignup(e: SubmitEvent) {
		e.preventDefault();
		error_message = '';
		field_errors = {};

		if (!otp) {
			error_message = 'Please enter the 6-digit OTP code.';
			return;
		}

		if (otp.length !== 6) {
			error_message = 'OTP must be exactly 6 digits.';
			return;
		}

		loading = true;

		try {
			const { data, error } = await api.POST('/v1/auth/signup', {
				body: {
					email,
					full_name,
					otp,
					password,
					username
				}
			});

			if (error) {
				error_message =
					error.error?.message || 'Verification failed. The OTP might be invalid or expired.';
				if (error.error?.details) {
					field_errors = error.error.details;
				}
			} else if (data?.success) {
				// Redirect to login page with success notification
				goto('/login?signup_success=true');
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

	function goBack() {
		step = 1;
		otp = '';
		error_message = '';
		success_message = '';
	}
</script>

<svelte:head>
	<title>Sign Up | SUST Online Judge</title>
	<meta
		name="description"
		content="Create a new account on SUST Online Judge to solve programming challenges and view judge results."
	/>
</svelte:head>

<div
	class="hover:shadow-primary/5 mx-auto my-12 flex w-[480px] flex-col gap-6 rounded-xl border border-[#333334] bg-[#1b1b1c]/80 p-8 shadow-2xl backdrop-blur-md transition-all duration-300"
>
	<div class="text-center">
		<span class="text-primary text-xs font-semibold tracking-widest uppercase">Join Us</span>
		<Heading
			class="mt-1 mb-2 bg-gradient-to-r from-white to-[#aaaaad] bg-clip-text font-bold text-transparent text-white"
			level="1"
		>
			Create Account
		</Heading>
		<p class="text-sm font-medium text-[#89898b]">
			Step {step} of 2: {step === 1 ? 'Profile details' : 'Email verification'}
		</p>
	</div>

	{#if error_message}
		<div
			class="rounded-lg border border-red-500/30 bg-red-950/40 px-4 py-3 text-sm font-medium text-red-200"
		>
			{error_message}
		</div>
	{/if}

	{#if success_message && step === 2}
		<div
			class="rounded-lg border border-emerald-500/30 bg-emerald-950/40 px-4 py-3 text-sm font-medium text-emerald-200"
		>
			{success_message}
		</div>
	{/if}

	{#if step === 1}
		<!-- STEP 1 FORM -->
		<form onsubmit={handleRequestOTP} class="flex flex-col gap-4">
			<div class="flex flex-col gap-1">
				<TextInput
					label="Full Name"
					name="full_name"
					type="text"
					placeholder="Enter your full name"
					bind:value={full_name}
					disabled={loading}
				/>
				{#if field_errors.full_name}
					<span class="mt-1 text-xs text-red-400">{field_errors.full_name}</span>
				{/if}
			</div>

			<div class="flex flex-col gap-1">
				<TextInput
					label="Username"
					name="username"
					type="text"
					placeholder="Choose a username"
					bind:value={username}
					disabled={loading}
				/>
				{#if field_errors.username}
					<span class="mt-1 text-xs text-red-400">{field_errors.username}</span>
				{/if}
			</div>

			<div class="flex flex-col gap-1">
				<TextInput
					label="Email Address"
					name="email"
					type="email"
					placeholder="Enter your personal email"
					bind:value={email}
					disabled={loading}
				/>
				{#if field_errors.email}
					<span class="mt-1 text-xs text-red-400">{field_errors.email}</span>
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

			<div class="flex flex-col gap-1">
				<TextInput
					label="Confirm Password"
					name="confirm_password"
					type="password"
					placeholder="••••••••"
					bind:value={confirm_password}
					disabled={loading}
				/>
			</div>

			<Button
				type="submit"
				kind={ButtonKind.PRIMARY}
				class="mt-4 w-full py-2.5 font-semibold"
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
						Sending OTP...
					</span>
				{:else}
					Continue & Send OTP
				{/if}
			</Button>
		</form>
	{:else}
		<!-- STEP 2 FORM -->
		<form onsubmit={handleSignup} class="flex flex-col gap-5">
			<div class="text-sm leading-relaxed text-[#aaaaad]">
				We have sent a verification code to <strong class="text-white">{email}</strong>. Please
				check your inbox (and spam folder) and enter it below to complete registration.
			</div>

			<div class="flex flex-col gap-1">
				<TextInput
					label="Verification OTP (6 digits)"
					name="otp"
					type="text"
					inputmode="numeric"
					pattern="[0-9]*"
					maxlength={6}
					placeholder="Enter 6-digit OTP"
					bind:value={otp}
					disabled={loading}
				/>
				{#if field_errors.otp}
					<span class="mt-1 text-xs text-red-400">{field_errors.otp}</span>
				{/if}
			</div>

			<div class="mt-2 flex gap-4">
				<Button
					type="button"
					kind={ButtonKind.SECONDARY}
					class="flex-1 justify-center py-2.5 text-center font-semibold"
					onclick={goBack}
					disabled={loading}
				>
					Go Back
				</Button>
				<Button
					type="submit"
					kind={ButtonKind.PRIMARY}
					class="flex-2 py-2.5 font-semibold"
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
							Registering...
						</span>
					{:else}
						Verify & Sign Up
					{/if}
				</Button>
			</div>
		</form>
	{/if}

	<div class="border-t border-[#333334]/60 pt-4 text-center">
		<p class="text-sm font-medium text-[#89898b]">
			Already have an account?
			<Anchor
				href="/login"
				text="Sign In"
				variant={AnchorVariant.ORANGE}
				class="ml-1 text-sm font-bold"
			/>
		</p>
	</div>
</div>

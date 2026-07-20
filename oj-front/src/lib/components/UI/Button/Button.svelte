<script lang="ts">
	import type { HTMLAnchorAttributes, HTMLButtonAttributes } from 'svelte/elements';
	import { ButtonKind } from '$lib/components/UI/Button/ButtonKind';
	import type { Snippet } from 'svelte';
	import { squircle } from '@squircle-js/svelte';

	type Props = HTMLButtonAttributes &
		HTMLAnchorAttributes & {
			class?: string;
			kind?: ButtonKind;
			href?: string;
			children?: Snippet;
			aria_label?: string;
			disabled?: boolean;
		};

	let {
		class: class_name,
		kind = ButtonKind.PRIMARY,
		href,
		children,
		aria_label,
		disabled = false,
		...rest
	}: Props = $props();

	let base_class = $derived(
		`px-4 py-2 text-xl font-medium tracking-tight rounded-md border-2 transition-colors ${disabled ? 'opacity-40 cursor-not-allowed pointer-events-none' : 'cursor-pointer'}`
	);
	let kind_class = $derived.by(() => {
		switch (kind) {
			case ButtonKind.PRIMARY:
				return 'bg-primary border-primary text-white active:bg-secondary active:border-secondary';
			case ButtonKind.SECONDARY:
				return 'bg-background border-primary text-primary active:border-secondary active:text-secondary';
			case ButtonKind.SECONDARY_BORDERLESS:
				return 'bg-transparent border-transparent text-primary active:bg-secondary active:text-white';
		}
	});
</script>

{#if href}
	<a
		use:squircle={{ cornerRadius: 6, cornerSmoothing: 1 }}
		class="{base_class} {kind_class} {class_name}"
		{href}
		aria-label={aria_label}
		{...rest}
	>
		{@render children?.()}
	</a>
{:else}
	<button
		use:squircle={{ cornerRadius: 6, cornerSmoothing: 1 }}
		class="{base_class} {kind_class} {class_name}"
		{disabled}
		{...rest}
	>
		{@render children?.()}
	</button>
{/if}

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
		`px-4 py-2 text-sm font-semibold tracking-tight whitespace-nowrap transition-colors flex items-center justify-center gap-2 ${disabled ? 'opacity-40 cursor-not-allowed pointer-events-none' : 'cursor-pointer'}`
	);
	let kind_class = $derived.by(() => {
		switch (kind) {
			case ButtonKind.PRIMARY:
				return 'bg-primary border border-primary text-white hover:bg-orange-600 hover:border-orange-600 active:bg-orange-700 shadow-sm';
			case ButtonKind.SECONDARY:
				return 'bg-[#1b1b1c] border border-[#333334] text-[#aaaaad] hover:text-white hover:border-[#555556] hover:bg-[#232324] active:bg-[#2a2a2b] shadow-sm';
			case ButtonKind.SECONDARY_BORDERLESS:
				return 'bg-transparent border border-transparent text-[#89898b] hover:text-white hover:bg-[#232324]/50 active:bg-[#232324]';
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

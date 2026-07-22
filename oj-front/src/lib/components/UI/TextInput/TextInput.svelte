<script lang="ts">
	import type { HTMLInputAttributes } from 'svelte/elements';
	import { squircle } from '@squircle-js/svelte';

	type Props = HTMLInputAttributes & {
		label?: string;
		name: string;
		placeholder?: string;
	};

	let {
		label,
		class: class_name,
		value = $bindable(),
		name,
		placeholder,
		disabled,
		...rest
	}: Props = $props();
</script>

<div class="flex flex-col gap-2 font-medium tracking-tight">
	{#if label}
		<label for={name} class="text-sm font-semibold text-[#89898b]">{label}</label>
	{/if}
	<input
		use:squircle={{ cornerRadius: 8, cornerSmoothing: 1 }}
		id={name}
		{name}
		class="bg-[#101010] border-[#333334] focus:border-primary border text-white px-4 py-2.5 text-sm placeholder-[#555556] transition-all outline-none focus:ring-1 focus:ring-primary/20 {class_name}"
		{placeholder}
		{disabled}
		bind:value
		{...rest}
	/>
</div>

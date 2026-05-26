<script lang="ts">
	import type { HTMLInputAttributes } from 'svelte/elements';
	import { squircle } from "@squircle-js/svelte";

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

<div class="flex flex-col gap-2 tracking-tight font-medium">
	{#if label}
		<label for={name} class="text-xl font-medium text-white">{label}</label>
	{/if}
	<input
			use:squircle={{ cornerRadius: 6, cornerSmoothing: 1 }}
			id={name}
			{name}
			class="text-[14px] px-4 py-2 border-2 border-primary focus:border-secondary placeholder-[#89898B] transition-colors outline-none {class_name}"
			{placeholder}
			{disabled}
			bind:value
			{...rest}
	/>
</div>
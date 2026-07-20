<script lang="ts">
	import type { HTMLSelectAttributes } from 'svelte/elements';
	import type { SelectOption } from '$lib/components';
	import { squircle } from '@squircle-js/svelte';

	type Props = HTMLSelectAttributes & {
		options: SelectOption[];
		class?: string;
		selected?: SelectOption;
	};

	let { class: class_name, options, selected = $bindable(), ...rest }: Props = $props();
</script>

<select
	use:squircle={{ cornerRadius: 6, cornerSmoothing: 1 }}
	class="text-primary border-primary bg-background cursor-pointer border-2 px-4 py-2
		 text-xl font-medium tracking-tight
		 outline-none {class_name}"
	bind:value={selected}
	{...rest}
>
	{#each options as option}
		<option value={option}>{option.text}</option>
	{/each}
</select>

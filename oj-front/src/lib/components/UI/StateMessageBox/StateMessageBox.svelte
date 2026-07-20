<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import type { Snippet } from 'svelte';
	import { squircle } from '@squircle-js/svelte';

	type Props = HTMLAttributes<HTMLDivElement> & {
		children?: Snippet;
		class?: string;
	};

	let { children, class: class_name, ...rest }: Props = $props();
</script>

<div
	class="bg-background flex min-h-32 items-center justify-center border-2 border-dashed border-[#3B3B3B] px-4
	py-2 text-[18.72px] font-medium text-[#AAAAAD] {class_name}"
	use:squircle={{ cornerRadius: 6, cornerSmoothing: 1 }}
	{...rest}
>
	{@render children?.()}
</div>

<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLAttributes } from 'svelte/elements';

	type Props = HTMLAttributes<HTMLParagraphElement> & {
		children: Snippet;
		class?: string;
	};

	let { class: class_name, children, ...rest }: Props = $props();
</script>

<p class="text-[16px] font-medium tracking-tight {class_name}" {...rest}>
	{@render children?.()}
</p>

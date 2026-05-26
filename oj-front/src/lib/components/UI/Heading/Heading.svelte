<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLAttributes } from 'svelte/elements';

	type Props = HTMLAttributes<HTMLHeadingElement> & {
		level: '1' | '2' | '3' | '4' | '5' | '6';
		class?: string;
		children?: Snippet;
	};

	let {
		level,
		children,
		class: class_name = '',
		...rest
	}: Props = $props();

	// Map string keys to match the 'level' type
	const sizeMap: Record<Props['level'], string> = {
		'1': 'text-[40px]',
		'2': 'text-[32px]',
		'3': 'text-[26.72px]',
		'4': 'text-[24px]',
		'5': 'text-[21.28px]',
		'6': 'text-[18.72px]'
	};

	let combinedClass = $derived(`${sizeMap[level]} tracking-tighter font-semibold ${class_name}`.trim());
</script>

<svelte:element this={`h${level}`} class={combinedClass} {...rest}>
	{#if children}
		{@render children()}
	{/if}
</svelte:element>
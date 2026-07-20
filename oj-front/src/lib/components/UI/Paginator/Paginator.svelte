<script lang="ts">
	import { Button, ButtonKind } from '$lib/components';

	type Props = {
		class?: string;
		current: number;
		end: number;
	};

	function range3(start: number, end: number) {
		return [...Array(Math.min(end - start + 1, 3)).keys()].map((i) => i + start);
	}

	let { class: class_name, current = $bindable(), end }: Props = $props();

	function previous() {
		current = Math.max(1, current - 1);
	}

	function next() {
		current = Math.min(current + 1, end);
	}
</script>

<div class="flex gap-2 px-3 py-2">
	<Button onclick={previous}>Previous</Button>
	{#if end > 3 && current > end - 3}
		<Button kind={ButtonKind.SECONDARY_BORDERLESS}>1</Button>
		<p class="text-primary px-4 py-2 font-medium">...</p>
	{/if}
	{#each range3(current, end) as page}
		<Button
			class={`${current === page && 'bg-secondary! text-white!'}`}
			onclick={() => (current = page)}
			kind={ButtonKind.SECONDARY_BORDERLESS}>{page}</Button
		>
	{/each}
	{#if end > 3 && current <= end - 3}
		<p class="text-primary px-4 py-2 font-medium">...</p>
		<Button onclick={() => (current = end)} kind={ButtonKind.SECONDARY_BORDERLESS}>{end}</Button>
	{/if}
	<Button onclick={next}>Next</Button>
</div>

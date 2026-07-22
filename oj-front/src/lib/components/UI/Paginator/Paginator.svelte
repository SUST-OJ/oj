<script lang="ts">
	type Props = {
		class?: string;
		current: number;
		end: number;
	};

	function range3(start: number, end: number) {
		return [...Array(Math.min(end - start + 1, 3)).keys()].map((i) => i + start);
	}

	let { class: class_name = '', current = $bindable(), end }: Props = $props();

	function previous() {
		current = Math.max(1, current - 1);
	}

	function next() {
		current = Math.min(current + 1, end);
	}
</script>

<div class="flex items-center gap-2 {class_name}">
	<button
		class="rounded-lg border border-[#333334] bg-[#232324] px-4 py-2 text-sm font-semibold text-white transition-colors hover:bg-[#333334] disabled:cursor-not-allowed disabled:opacity-40"
		disabled={current === 1}
		onclick={previous}
	>
		Previous
	</button>

	<div class="flex items-center gap-1.5 px-2">
		{#if end > 3 && current > end - 3}
			<button
				class="rounded-lg px-3 py-1.5 text-sm font-semibold text-[#89898b] transition-all duration-200 hover:text-white"
				onclick={() => (current = 1)}>1</button
			>
			<span class="px-1 py-1.5 text-[#89898b]">...</span>
		{/if}
		
		{#each range3(current, end) as page}
			<button
				class="rounded-lg px-3 py-1.5 text-sm font-semibold transition-all duration-200 {current === page
					? 'border border-primary/20 bg-primary/10 text-primary'
					: 'text-[#89898b] hover:text-white'}"
				onclick={() => (current = page)}>{page}</button
			>
		{/each}

		{#if end > 3 && current <= end - 3}
			<span class="px-1 py-1.5 text-[#89898b]">...</span>
			<button
				class="rounded-lg px-3 py-1.5 text-sm font-semibold text-[#89898b] transition-all duration-200 hover:text-white"
				onclick={() => (current = end)}>{end}</button
			>
		{/if}
	</div>

	<button
		class="rounded-lg border border-[#333334] bg-[#232324] px-4 py-2 text-sm font-semibold text-white transition-colors hover:bg-[#333334] disabled:cursor-not-allowed disabled:opacity-40"
		disabled={current === end}
		onclick={next}
	>
		Next
	</button>
</div>

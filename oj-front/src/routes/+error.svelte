<script lang="ts">
	import { page } from '$app/state';
	import Heading from '$lib/components/UI/Heading/Heading.svelte';
	import { Button, ButtonKind } from '$lib/components';
</script>

<div class="flex h-full items-center justify-center">
	<div class="flex flex-col items-center gap-5">
		<div class="text-center">
			<Heading class="text-primary text-8xl!" level="1">{page.status}</Heading>
			<Heading level="3" class="text-4xl!">{page.error?.message}</Heading>
		</div>
		<Button href="/" kind={ButtonKind.SECONDARY_BORDERLESS}>Go to home</Button>
	</div>
</div>

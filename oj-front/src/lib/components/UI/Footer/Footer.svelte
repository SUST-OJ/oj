<script>
	import { LogoFull } from '$lib/assets/index';
	import Heading from '$lib/components/UI/Heading/Heading.svelte';
	import { Anchor, AnchorVariant } from '$lib/components/index';
</script>

<div
	class="bg-background flex flex-col gap-2.5 rounded-md rounded-b-none border border-[#333334] px-12 pt-18 pb-8"
>
	<div class="flex flex-wrap justify-between pb-4">
		<div class="flex flex-col gap-2.5">
			<img class="w-24" src={LogoFull} alt="Logo" loading="lazy" />
			<Heading level="1">The SUST Online Judge</Heading>
		</div>
		<div class="flex flex-wrap gap-10">
			<div class="flex flex-col gap-2.5">
				<Heading level="5">Quick Links</Heading>
				<Anchor href="/" text="Home" variant={AnchorVariant.GRAY} />
				<Anchor href="/dashboard/edit-problem" text="Create Problem" variant={AnchorVariant.GRAY} />
				<Anchor
					href="https://github.com/sust-oj"
					target="_blank"
					text="GitHub"
					variant={AnchorVariant.GRAY}
				/>
			</div>
			<div class="flex flex-col gap-2.5">
				<Heading level="5">Info Hub</Heading>
				<Anchor
					href="/compilation-commands"
					text="Compilation Commands"
					variant={AnchorVariant.GRAY}
				/>
				<Anchor href="/about" text="About the creators" variant={AnchorVariant.GRAY} />
			</div>
		</div>
	</div>
	<hr class="border-[#B8B8BC]" />
	<p class="text-center text-[12px] font-medium tracking-tight text-[#B8B8BC]">
		Made with ❤️ by
		<Anchor href="https://axcerus.com" text="Axcerus" variant={AnchorVariant.BLUE} />
		and the students of
		<Anchor href="https://sustcse24.vercel.app" text="SUST CSE'24" variant={AnchorVariant.BLUE} />
	</p>
</div>

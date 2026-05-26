<script>
import {LogoFull} from "$lib/assets";
import {Anchor, AnchorVariant, TextInput} from "$lib/components";
</script>

<nav class="bg-background border-b border-[#333334] top-0 sticky py-4 flex justify-center items-center">
	<div class="w-full max-w-342 flex justify-between">
		<div class="flex gap-6 items-center">
			<img class="w-16" src={LogoFull} alt="Logo" />
			<div class="flex gap-6">
				<Anchor href="/problems" text="Problems" variant={AnchorVariant.ORANGE} />
			</div>
		</div>
		<div class="flex items-center justify-center gap-6">
			<TextInput name="search_query" placeholder="Search in SUST OJ" />
			<div class="flex gap-4">
				<Anchor href="/problems" text="Register" variant={AnchorVariant.ORANGE} />
				<Anchor href="/problems" text="Login" variant={AnchorVariant.ORANGE} />
			</div>
		</div>
	</div>
</nav>
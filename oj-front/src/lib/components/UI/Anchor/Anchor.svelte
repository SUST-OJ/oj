<script lang="ts">
	import type {HTMLAnchorAttributes} from "svelte/elements";
	import {AnchorVariant} from "$lib/components";

	type Props = HTMLAnchorAttributes & {
		class?: string;
		href: string;
		text: string;
		variant: AnchorVariant;
	}

	let { class: class_name, href, text, variant, ...rest }: Props = $props();
	let base_class = "font-medium tracking-tight";
	let variant_colors = {
		[AnchorVariant.GRAY]: "text-[#89898B]",
		[AnchorVariant.BLUE]: "text-[#4FACFD]",
		[AnchorVariant.ORANGE]: "text-primary",
	};
</script>

<a class="{base_class} {variant_colors[variant]} {class_name}" href={href} {...rest}>{text}</a>
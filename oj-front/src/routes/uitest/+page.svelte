<script lang="ts">
	import {
		Button,
		ButtonKind,
		Dropdown,
		Paragraph,
		type SelectOption,
		StateMessageBox,
		TextInput
	} from "$lib/components";
    import Heading from "$lib/components/UI/Heading/Heading.svelte";
	import Paginator from "$lib/components/UI/Paginator/Paginator.svelte";

    let selected: SelectOption | undefined = $state();
    let dropdown_options: SelectOption[] = [
		{
			id: "1",
			text: "OpenJDK 23",
		},
		{
			id: "2",
			text: "Python 3.14",
		},
		{
			id: "3",
			text: "C++23 GCC 13.2"
		},
		{
			id: "4",
			text: "Rust 1.69.0"
		}
	];

	let current_page = $state(1);
</script>

<Button kind={ButtonKind.PRIMARY}>Submit</Button>
<Button kind={ButtonKind.SECONDARY}>Submit</Button>
<Button kind={ButtonKind.SECONDARY_BORDERLESS}>Submit</Button>

<TextInput name="name" label="Name" placeholder={"Enter your name here"} />

<Heading level="1">Heading 1</Heading>
<Heading level="2">Heading 2</Heading>
<Heading level="3">Heading 3</Heading>
<Heading level="4">Heading 4</Heading>
<Heading level="5">Heading 5</Heading>
<Heading level="6">Heading 6</Heading>

<Paragraph>
	Lorem ipsum dolor sit amet, consectetur adipiscing elit. Maecenas sollicitudin mi nec quam congue,
	sed sodales sem aliquam. Donec rutrum, leo eget tristique lobortis, lectus leo auctor augue, ac
	pretium turpis nisl ut odio. Proin quam libero, placerat maximus sollicitudin non, aliquam ac dolor.
	Nulla ut ligula ac lorem dapibus vestibulum. Pellentesque commodo turpis magna, a volutpat est vulputate
	a. Aenean porta mi ac sapien placerat vestibulum. Nulla lacus leo, vehicula id porttitor id, malesuada
	vel risus. Duis pharetra suscipit urna id convallis. In hac habitasse platea dictumst. Cras at interdum
	odio, eu dignissim nunc. Morbi nec facilisis ante. Nam cursus dui nisi, id aliquet massa volutpat id.
</Paragraph>

<Dropdown options={dropdown_options} bind:selected={selected} />

<StateMessageBox>
	<span>Contest Unavailable</span>
</StateMessageBox>

<Paginator bind:current={current_page} end={69} />

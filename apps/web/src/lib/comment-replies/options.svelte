<!-- A few choices that need a line of explanation each. -->
<script lang="ts" generics="T extends string">
	import * as RadioGroup from '@openpost/ui/components/radio-group';

	let {
		legend,
		value = $bindable(),
		options,
		disabled = false
	}: {
		legend: string;
		value: T;
		options: { value: T; label: string; description?: string }[];
		disabled?: boolean;
	} = $props();
	const uid = $props.id();
</script>

<div class="space-y-1">
	<p id="{uid}-legend" class="text-sm font-medium">{legend}</p>
	<RadioGroup.Root class="grid gap-0" {disabled} bind:value aria-labelledby="{uid}-legend">
		{#each options as option (option.value)}
			<label
				class="-mx-2 flex min-h-9 cursor-pointer items-start gap-3 rounded-md px-2 py-2 text-sm hover:bg-muted has-disabled:cursor-default pointer-coarse:min-h-11"
			>
				<RadioGroup.Item
					value={option.value}
					class="mt-0.5"
					aria-labelledby="{uid}-{option.value}"
					aria-describedby={option.description ? `${uid}-${option.value}-more` : undefined}
				/>
				<span class="min-w-0">
					<span id="{uid}-{option.value}" class="block">{option.label}</span>
					{#if option.description}
						<span id="{uid}-{option.value}-more" class="block text-pretty text-muted-foreground"
							>{option.description}</span
						>
					{/if}
				</span>
			</label>
		{/each}
	</RadioGroup.Root>
</div>

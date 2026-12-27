<!-- Chooses where a step keeps its text: a draft in Posts or an entry in Ideas. -->
<script lang="ts">
	import { Label } from '@openpost/ui/components/label';
	import { m } from '#lib/paraglide/messages.js';
	import Choice from './choice.svelte';
	import type { Step } from './api';
	import { switchSave } from './save-idea';

	let { step, onchange }: { step: Step; onchange: (edit: (target: Step) => void) => void } =
		$props();
</script>

<div class="space-y-2">
	<Label for="save-target">{m.video_editor_new_video_save_to()}</Label>
	<Choice
		id="save-target"
		value={step.kind}
		options={[
			{ value: 'create_draft', label: m.common_posts() },
			{ value: 'save_idea', label: m.common_ideas() }
		]}
		onchange={(kind) => {
			if (kind !== step.kind && (kind === 'create_draft' || kind === 'save_idea'))
				onchange((target) => switchSave(target, kind));
		}}
	/>
</div>

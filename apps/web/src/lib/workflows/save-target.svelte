<!-- Chooses where a step keeps its text: a draft in Posts or an entry in Ideas. -->
<script lang="ts">
	import { Label } from '@openpost/ui/components/label';
	import { m } from '#lib/paraglide/messages.js';
	import Choice from './choice.svelte';
	import type { Step } from './api';
	import { switchSave, type SaveKind } from './save-idea';

	let { step, onchange }: { step: Step; onchange: (edit: (target: Step) => void) => void } =
		$props();
	/** Settings of the place not chosen, by step, so changing your mind loses nothing. */
	const kept = new Map<string, Step['inputs']>();
	function choose(kind: SaveKind) {
		kept.set(`${step.id}:${step.kind}`, $state.snapshot(step.inputs));
		const settings = structuredClone(kept.get(`${step.id}:${kind}`));
		onchange((target) => switchSave(target, kind, settings));
	}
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
			if (kind !== step.kind && (kind === 'create_draft' || kind === 'save_idea')) choose(kind);
		}}
	/>
</div>

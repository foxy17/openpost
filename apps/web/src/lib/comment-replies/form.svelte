<!-- One post's own choices. Everything left alone follows the workspace defaults. -->
<script lang="ts">
	import { untrack } from 'svelte';
	import type { CommentReplyPost } from '@openpost/query-catalog';
	import { Button } from '@openpost/ui/components/button';
	import * as Panel from '@openpost/ui/components/panel';
	import { Textarea } from '@openpost/ui/components/textarea';
	import Disclosure from '#lib/components/disclosure.svelte';
	import FormField from '#lib/components/form-field.svelte';
	import InlineNotice from '#lib/components/inline-notice.svelte';
	import SettingSwitch from '#lib/components/setting-switch.svelte';
	import { toUserMessage } from '#lib/errors.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { saveCommentReplyPost, type CommentReplySettings } from '#lib/query/comment-replies.ts';
	import ModelField from './model-field.svelte';
	import Options from './options.svelte';
	import Trial from './trial.svelte';

	let {
		workspaceId,
		publicationId,
		saved,
		onsaved
	}: {
		workspaceId: string;
		publicationId: string;
		saved: CommentReplyPost;
		onsaved: () => void;
	} = $props();

	const uid = $props.id();
	let settings = $state<CommentReplySettings>(
		untrack(() => ({
			enabled: saved.enabled,
			context: saved.context,
			context_mode: saved.context_mode,
			model: saved.model,
			delivery: saved.delivery
		}))
	);
	let saving = $state(false);
	let error = $state('');
	const defaults = $derived(saved.defaults);
	const unavailable = $derived(!defaults.available);
	const sendsAlone = (enabled: boolean, delivery: string) =>
		enabled && (delivery === 'default' ? defaults.delivery : delivery) === 'automatic';
	/** Saving would start replies that nobody checks. */
	const startsAutomatic = $derived(
		sendsAlone(settings.enabled, settings.delivery) && !sendsAlone(saved.enabled, saved.delivery)
	);
	const saveLabel = $derived(
		startsAutomatic ? m.comment_replies_start_automatic() : m.common_save_changes()
	);

	async function save() {
		saving = true;
		error = '';
		try {
			await saveCommentReplyPost(workspaceId, publicationId, $state.snapshot(settings));
			onsaved();
		} catch (cause) {
			error = toUserMessage(cause, m.comment_replies_save_failed());
		} finally {
			saving = false;
		}
	}
</script>

<form
	class="flex min-h-0 flex-1 flex-col"
	onsubmit={(event) => {
		event.preventDefault();
		void save();
	}}
>
	<Panel.Body class="space-y-5">
		{#if unavailable}
			<InlineNotice tone="info" message={m.comment_replies_unavailable()} />
		{:else if defaults.problem && settings.enabled}
			<InlineNotice tone="error" message={defaults.problem} />
		{/if}
		<SettingSwitch
			id="{uid}-enabled"
			class="py-0"
			label={m.comment_replies_enable()}
			description={m.comment_replies_enable_help()}
			disabled={saving || (unavailable && !settings.enabled)}
			bind:checked={settings.enabled}
		/>
		<Options
			legend={m.comment_replies_sending()}
			disabled={saving}
			bind:value={settings.delivery}
			options={[
				{
					value: 'default',
					label: m.comment_replies_follow(),
					description:
						defaults.delivery === 'automatic'
							? m.comment_replies_follow_automatic()
							: m.comment_replies_follow_review()
				},
				{
					value: 'review',
					label: m.comment_replies_review(),
					description: m.comment_replies_review_help()
				},
				{
					value: 'automatic',
					label: m.workflows_comment_automatic(),
					description: m.comment_replies_automatic_help()
				}
			]}
		/>
		<div class="space-y-3">
			<FormField
				id="{uid}-context"
				label={m.comment_replies_notes()}
				description={m.comment_replies_notes_help()}
			>
				{#snippet children({ id, describedBy })}
					<Textarea
						{id}
						aria-describedby={describedBy}
						disabled={saving}
						bind:value={settings.context}
						maxlength={8000}
						rows={4}
						dir="auto"
						placeholder={m.comment_replies_notes_placeholder()}
					/>
				{/snippet}
			</FormField>
			<Options
				legend={m.comment_replies_use_notes()}
				disabled={saving}
				bind:value={settings.context_mode}
				options={[
					{ value: 'add', label: m.comment_replies_notes_add() },
					{ value: 'replace', label: m.comment_replies_notes_replace() }
				]}
			/>
			<Disclosure summary={m.comment_replies_default_context()}>
				<p class="text-sm whitespace-pre-wrap text-muted-foreground" dir="auto">
					{defaults.context || m.comment_replies_default_context_empty()}
				</p>
				<Button href="/settings?tab=workspace#comment-replies" variant="link" size="sm" class="px-0"
					>{m.comment_replies_edit_defaults()}</Button
				>
			</Disclosure>
		</div>
		<ModelField
			bind:value={settings.model}
			{workspaceId}
			inherited={defaults.model || defaults.server_model}
			disabled={saving}
		/>
		<Trial {workspaceId} {publicationId} {settings} disabled={saving || unavailable} />
	</Panel.Body>
	<Panel.Footer>
		{#if error}<InlineNotice class="basis-full" tone="error" message={error} />{/if}
		<Panel.Close>
			{#snippet child({ props })}
				<Button {...props} type="button" variant="outline" disabled={saving}
					>{m.common_cancel()}</Button
				>
			{/snippet}
		</Panel.Close>
		<Button type="submit" disabled={saving}>{saving ? m.common_saving() : saveLabel}</Button>
	</Panel.Footer>
</form>

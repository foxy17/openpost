<!-- How AI answers comments unless a post chooses otherwise. -->
<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { commentReplyDefaultsQueryOptions } from '@openpost/query-catalog';
	import { Button } from '@openpost/ui/components/button';
	import { Input } from '@openpost/ui/components/input';
	import { Textarea } from '@openpost/ui/components/textarea';
	import ModelField from '#lib/comment-replies/model-field.svelte';
	import Options from '#lib/comment-replies/options.svelte';
	import FormField from '#lib/components/form-field.svelte';
	import InlineNotice from '#lib/components/inline-notice.svelte';
	import SectionLoading from '#lib/components/section-loading.svelte';
	import SettingGroup from '#lib/components/setting-group.svelte';
	import SettingSwitch from '#lib/components/setting-switch.svelte';
	import SettingsSaveBar from '#lib/components/settings-save-bar.svelte';
	import { toUserMessage } from '#lib/errors.ts';
	import { m } from '#lib/paraglide/messages.js';
	import {
		commentReplyAPI,
		saveCommentReplyDefaults,
		type CommentReplyDefaults
	} from '#lib/query/comment-replies.ts';
	import { showToast } from '#lib/toast.ts';

	let { workspaceId }: { workspaceId: string } = $props();
	const query = createQuery(() => commentReplyDefaultsQueryOptions(commentReplyAPI, workspaceId));
	const saved = $derived<CommentReplyDefaults | undefined>(
		query.data && {
			context: query.data.context,
			model: query.data.model,
			delivery: query.data.delivery,
			daily_limit: query.data.daily_limit,
			new_posts: query.data.new_posts
		}
	);
	let edits = $state<Partial<CommentReplyDefaults>>({});
	let saving = $state(false);
	/** Remounts the fields after Discard, so the model field leaves its typing mode. */
	let version = $state(0);
	const draft = $derived(saved && { ...saved, ...edits });
	const dirty = $derived(JSON.stringify(draft) !== JSON.stringify(saved));
	const limitError = $derived(
		draft &&
			!(Number.isInteger(draft.daily_limit) && draft.daily_limit >= 1 && draft.daily_limit <= 1000)
			? m.comment_replies_limit_invalid()
			: ''
	);

	async function save() {
		if (!draft || limitError) return;
		saving = true;
		try {
			await saveCommentReplyDefaults(workspaceId, $state.snapshot(draft));
			edits = {};
			version += 1;
		} catch (cause) {
			showToast(toUserMessage(cause, m.comment_replies_save_failed()), 'error');
		} finally {
			saving = false;
		}
	}
</script>

<SettingGroup
	id="comment-replies"
	title={m.comment_replies()}
	description={m.comment_replies_defaults_help()}
>
	{#if query.data && draft}
		{#key version}
			<div class="space-y-5 py-3">
				{#if !query.data.available}
					<InlineNotice tone="info" message={m.comment_replies_unavailable()} />
				{:else if query.data.problem}
					<InlineNotice tone="error" message={query.data.problem} />
				{/if}
				<FormField
					id="reply-context"
					label={m.comment_replies_default_context()}
					description={m.comment_replies_default_context_help()}
				>
					{#snippet children({ id, describedBy })}
						<Textarea
							{id}
							aria-describedby={describedBy}
							disabled={saving}
							maxlength={8000}
							rows={5}
							dir="auto"
							placeholder={m.comment_replies_default_context_placeholder()}
							bind:value={() => draft.context, (value) => (edits.context = value)}
						/>
					{/snippet}
				</FormField>
				<Options
					legend={m.comment_replies_sending()}
					disabled={saving}
					bind:value={() => draft.delivery, (value) => (edits.delivery = value)}
					options={[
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
				{#if draft.delivery !== query.data.delivery}
					<InlineNotice tone="info" message={m.comment_replies_delivery_affects()} />
				{/if}
				<div class="grid gap-5 sm:grid-cols-2">
					<ModelField
						{workspaceId}
						inherited={query.data.server_model}
						disabled={saving}
						bind:value={() => draft.model, (value) => (edits.model = value)}
					/>
					<FormField id="reply-limit" label={m.comment_replies_limit()} error={limitError} touched>
						{#snippet children({ id, describedBy, invalid })}
							<Input
								{id}
								type="number"
								min={1}
								max={1000}
								aria-describedby={describedBy}
								aria-invalid={invalid}
								disabled={saving}
								bind:value={() => draft.daily_limit, (value) => (edits.daily_limit = Number(value))}
							/>
						{/snippet}
					</FormField>
				</div>
				<SettingSwitch
					id="reply-new-posts"
					class="py-0"
					label={m.comment_replies_new_posts()}
					description={m.comment_replies_new_posts_help()}
					disabled={saving || (!query.data.available && !draft.new_posts)}
					bind:checked={() => draft.new_posts, (value) => (edits.new_posts = value)}
				/>
			</div>
		{/key}
		<SettingsSaveBar
			{dirty}
			{saving}
			invalidReason={limitError}
			onSave={save}
			onDiscard={() => {
				edits = {};
				version += 1;
			}}
		/>
	{:else if query.isError}
		<InlineNotice tone="error" class="my-3" message={m.comment_replies_load_failed()}>
			{#snippet actions()}
				<Button variant="outline" size="sm" onclick={() => void query.refetch()}
					>{m.common_retry()}</Button
				>
			{/snippet}
		</InlineNotice>
	{:else}
		<SectionLoading rows={3} class="py-3" />
	{/if}
</SettingGroup>

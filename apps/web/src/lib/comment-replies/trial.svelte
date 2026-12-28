<!-- Writes a reply to a made-up comment with the settings on screen. Nothing is sent. -->
<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { workflowRunQueryOptions } from '@openpost/query-catalog';
	import { Button } from '@openpost/ui/components/button';
	import { Input } from '@openpost/ui/components/input';
	import FormField from '#lib/components/form-field.svelte';
	import InlineNotice from '#lib/components/inline-notice.svelte';
	import { toUserMessage } from '#lib/errors.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { tryCommentReply, type CommentReplySettings } from '#lib/query/comment-replies.ts';
	import { workflowQueryAPI } from '#lib/query/workflows.ts';

	let {
		workspaceId,
		publicationId,
		settings,
		disabled = false
	}: {
		workspaceId: string;
		publicationId: string;
		settings: CommentReplySettings;
		disabled?: boolean;
	} = $props();

	const uid = $props.id();
	let comment = $state('');
	let runId = $state('');
	let starting = $state(false);
	let failure = $state('');

	const run = createQuery(() => ({
		...workflowRunQueryOptions(workflowQueryAPI, workspaceId, runId),
		refetchInterval: ({ state }: { state: { data?: { state: string } } }) =>
			['queued', 'running'].includes(state.data?.state ?? 'queued') ? 1000 : false
	}));
	const writing = $derived(
		starting ||
			Boolean(runId && !run.isError && ['queued', 'running'].includes(run.data?.state ?? 'queued'))
	);
	const reply = $derived(
		run.data?.state === 'succeeded' ? String(run.data.steps?.[0]?.output?.text ?? '').trim() : ''
	);
	const problem = $derived(
		failure || run.data?.error || (run.isError ? m.comment_replies_try_failed() : '')
	);

	async function start() {
		if (writing || !comment.trim()) return;
		starting = true;
		failure = '';
		runId = '';
		try {
			runId = await tryCommentReply(workspaceId, publicationId, comment.trim(), settings);
		} catch (cause) {
			failure = toUserMessage(cause, m.comment_replies_try_failed());
		} finally {
			starting = false;
		}
	}
</script>

<div class="space-y-3 border-t pt-5">
	<FormField
		id="{uid}-comment"
		label={m.comment_replies_try()}
		description={m.comment_replies_try_help()}
	>
		{#snippet children({ id, describedBy })}
			<div class="flex gap-2">
				<Input
					{id}
					{disabled}
					aria-describedby={describedBy}
					bind:value={comment}
					maxlength={500}
					dir="auto"
					placeholder={m.comment_replies_try_placeholder()}
					onkeydown={(event) => {
						if (event.key !== 'Enter' || event.isComposing) return;
						event.preventDefault();
						void start();
					}}
				/>
				<Button
					type="button"
					variant="outline"
					disabled={disabled || writing || !comment.trim()}
					onclick={start}
					>{writing ? m.compose_rewrite_writing() : m.comment_replies_try_action()}</Button
				>
			</div>
		{/snippet}
	</FormField>
	<div role="status">
		{#if reply.includes('NEEDS_HUMAN')}
			<InlineNotice tone="info" message={m.comment_replies_try_handoff()} />
		{:else if reply}
			<blockquote class="border-s-2 ps-3 text-sm whitespace-pre-wrap" dir="auto">
				{reply}
			</blockquote>
		{/if}
	</div>
	{#if problem && !writing}<InlineNotice tone="error" message={problem} />{/if}
</div>

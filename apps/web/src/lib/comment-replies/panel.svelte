<!-- The reply settings of one post, from the composer or from the published post. -->
<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { commentReplyPostQueryOptions } from '@openpost/query-catalog';
	import { Button } from '@openpost/ui/components/button';
	import * as Panel from '@openpost/ui/components/panel';
	import InlineNotice from '#lib/components/inline-notice.svelte';
	import SectionLoading from '#lib/components/section-loading.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { commentReplyAPI } from '#lib/query/comment-replies.ts';
	import Form from './form.svelte';

	let {
		open = $bindable(),
		workspaceId,
		publicationId
	}: { open: boolean; workspaceId: string; publicationId: string } = $props();

	const query = createQuery(() => ({
		...commentReplyPostQueryOptions(commentReplyAPI, workspaceId, publicationId),
		enabled: open && Boolean(workspaceId && publicationId)
	}));
</script>

<Panel.Root bind:open>
	<Panel.Content size="md" data-testid="comment-replies-panel">
		<Panel.Header title={m.comment_replies()} description={m.comment_replies_about()} />
		{#if query.data}
			<Form {workspaceId} {publicationId} saved={query.data} onsaved={() => (open = false)} />
		{:else}
			<Panel.Body>
				{#if query.isError}
					<InlineNotice tone="error" message={m.comment_replies_load_failed()}>
						{#snippet actions()}
							<Button variant="outline" size="sm" onclick={() => void query.refetch()}
								>{m.common_retry()}</Button
							>
						{/snippet}
					</InlineNotice>
				{:else}
					<SectionLoading rows={4} />
				{/if}
			</Panel.Body>
		{/if}
	</Panel.Content>
</Panel.Root>

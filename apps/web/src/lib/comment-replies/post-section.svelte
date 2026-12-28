<!-- Whether AI answers the comments under a published post, with the way to change it. -->
<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { commentReplyPostQueryOptions } from '@openpost/query-catalog';
	import { Button } from '@openpost/ui/components/button';
	import SectionHeading from '#lib/components/section-heading.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { commentReplyAPI } from '#lib/query/comment-replies.ts';
	import { OnDemand } from '#lib/on-demand.svelte.ts';

	let { workspaceId, publicationId }: { workspaceId: string; publicationId: string } = $props();

	let open = $state(false);
	const panel = new OnDemand(
		() => import('./panel.svelte'),
		() => open,
		() => (open = false)
	);
	const query = createQuery(() =>
		commentReplyPostQueryOptions(commentReplyAPI, workspaceId, publicationId)
	);
	const status = $derived.by(() => {
		const settings = query.data;
		if (!settings) return query.isError ? m.comment_replies_load_failed() : m.common_loading();
		if (!settings.enabled) return m.comment_replies_status_off();
		if (!settings.defaults.available) return m.comment_replies_unavailable();
		if (settings.defaults.problem) return settings.defaults.problem;
		const delivery =
			settings.delivery === 'default' ? settings.defaults.delivery : settings.delivery;
		return delivery === 'automatic'
			? m.comment_replies_status_automatic()
			: m.comment_replies_status_review();
	});
</script>

<section aria-labelledby="comment-replies-heading">
	<div class="flex items-center justify-between gap-4">
		<div class="min-w-0">
			<SectionHeading id="comment-replies-heading">{m.comment_replies()}</SectionHeading>
			<p class="text-sm text-pretty text-muted-foreground">{status}</p>
		</div>
		<Button variant="outline" size="sm" class="shrink-0" onclick={() => (open = true)}
			>{query.data?.enabled ? m.common_edit() : m.accounts_provider_admin_configure()}</Button
		>
	</div>
</section>
{#if panel.component}
	<panel.component bind:open {workspaceId} {publicationId} />
{/if}

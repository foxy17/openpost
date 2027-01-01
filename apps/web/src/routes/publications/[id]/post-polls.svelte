<!-- How people voted in the post's poll, from the latest stored reading. -->
<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { postPollsQueryOptions, type PostPoll } from '@openpost/query-catalog';
	import ProgressMeter from '#lib/components/progress-meter.svelte';
	import SectionHeading from '#lib/components/section-heading.svelte';
	import { formatCount, formatRatio } from '#lib/format-number.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { postPollsAPI } from '#lib/query/post-polls.ts';
	import { formatDateTime } from '#lib/relative-time.ts';

	let {
		workspaceId,
		publicationId,
		accountLabel,
		timeZone,
		now
	}: {
		workspaceId: string;
		publicationId: string;
		accountLabel: (accountId: string) => string | undefined;
		timeZone: string;
		now: number;
	} = $props();

	const query = createQuery(() => postPollsQueryOptions(postPollsAPI, workspaceId, publicationId));
	const polls = $derived(query.data ?? []);

	function voting({ ends_at }: PostPoll) {
		if (!ends_at) return m.post_poll_open();
		const time = formatDateTime(ends_at, timeZone);
		return Date.parse(ends_at) > now ? m.post_poll_ends({ time }) : m.post_poll_ended({ time });
	}
	const votes = (total: number) =>
		total === 1
			? m.post_poll_vote_one({ count: total })
			: m.post_poll_votes({ count: formatCount(total) });
	/** Every answer that shares the lead. Nothing leads before the first vote. */
	const leads = (poll: PostPoll, share: number) =>
		poll.total_votes > 0 && share === Math.max(...poll.options.map((option) => option.share));
</script>

{#if polls.length}
	<section aria-labelledby="post-polls-heading" data-testid="post-polls">
		<SectionHeading id="post-polls-heading">{m.compose_poll_title()}</SectionHeading>
		{#each polls as poll (poll.rendition_id)}
			<div class="mt-3">
				{#if polls.length > 1}
					<p class="mb-2 text-sm font-medium">{accountLabel(poll.account_id) ?? poll.platform}</p>
				{/if}
				<ul class="space-y-3">
					{#each poll.options as option, index (index)}
						{@const leading = leads(poll, option.share)}
						<li>
							<div
								class={['mb-1.5 flex justify-between gap-3 text-sm', leading && 'font-semibold']}
							>
								<span class="min-w-0 wrap-anywhere">{option.text}</span>
								<span class="shrink-0 tabular-nums">{formatRatio(option.share, { digits: 1 })}</span
								>
							</div>
							<ProgressMeter
								fraction={option.share}
								label={option.text}
								class="h-2"
								fillClass={leading ? undefined : 'bg-muted-foreground/40'}
							/>
						</li>
					{/each}
				</ul>
				<p class="mt-3 text-sm text-muted-foreground tabular-nums">
					{votes(poll.total_votes)} · {voting(poll)}
				</p>
				<p class="mt-1 text-xs text-muted-foreground">
					{m.post_poll_checked({ time: formatDateTime(poll.checked_at, timeZone) })}
				</p>
			</div>
		{/each}
	</section>
{/if}

<!-- How each of a post's numbers grew since it went live, from the stored readings. -->
<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { postGrowthQueryOptions } from '@openpost/query-catalog';
	import { AreaChart, BarChart, StatCard } from '@openpost/ui/components/dither';
	import SegmentedControl from '@openpost/ui/components/segmented-control';
	import { analyticsMetricLabel } from '#lib/analytics-metric-label.ts';
	import InlineNotice from '#lib/components/inline-notice.svelte';
	import SectionHeading from '#lib/components/section-heading.svelte';
	import { toUserMessage } from '#lib/errors.ts';
	import { formatCompactCount, formatCount, formatRatio } from '#lib/format-number.ts';
	import { getLocaleTag } from '#lib/i18n.ts';
	import { m } from '#lib/paraglide/messages.js';
	import {
		accumulates,
		growthMetrics,
		growthUnit,
		hourlySteps,
		readingsOf,
		stepHours,
		totalSteps,
		type GrowthStep
	} from '#lib/post-growth.ts';
	import { postGrowthAPI } from '#lib/query/post-growth.ts';
	import { formatDateTime } from '#lib/relative-time.ts';
	import { navigateMetricTabs } from '../../analytics/metric-tabs.ts';

	let {
		workspaceId,
		publicationId,
		accountLabel,
		timeZone
	}: {
		workspaceId: string;
		publicationId: string;
		accountLabel: (accountId: string) => string | undefined;
		timeZone: string;
	} = $props();

	const query = createQuery(() =>
		postGrowthQueryOptions(postGrowthAPI, workspaceId, publicationId)
	);

	let renditionId = $state('');
	let metric = $state('views');
	let view = $state<'total' | 'hourly'>('total');
	let scrubbed = $state<number | null>(null);
	let width = $state(0);

	const outputs = $derived(query.data ?? []);
	const growth = $derived(outputs.find((item) => item.rendition_id === renditionId) ?? outputs[0]);
	const palette = [1, 2, 3, 4, 5].map((index) => `var(--chart-${index})`);
	const cards = $derived(
		growth
			? growthMetrics(growth.points).map((key, index) => ({
					key,
					label: analyticsMetricLabel(key),
					color: palette[index % palette.length]!,
					readings: readingsOf(growth, key)
				}))
			: []
	);
	const active = $derived(cards.find(({ key }) => key === metric) ?? cards[0]);
	const hourly = $derived(view === 'hourly' && Boolean(active && accumulates(active.key)));
	const steps = $derived.by(() => {
		if (!active || !width) return [];
		const hours = stepHours(active.readings, Math.max(12, Math.floor((width - 60) / 6)));
		return hourly ? hourlySteps(active.readings, hours) : totalSteps(active.readings, hours);
	});
	const checked = $derived(growth?.points.at(-1)?.captured_at);

	function format(value: number, short = false) {
		const unit = growthUnit(active?.key ?? '');
		return formatAs(unit, value, short);
	}
	function formatAs(unit: ReturnType<typeof growthUnit>, value: number, short: boolean) {
		if (unit === 'rate') return formatRatio(value / 10_000, { digits: 1 });
		if (unit === 'duration') {
			const [size, name] =
				Math.abs(value) < 60_000
					? ([1000, 'second'] as const)
					: Math.abs(value) < 3_600_000
						? ([60_000, 'minute'] as const)
						: ([3_600_000, 'hour'] as const);
			return new Intl.NumberFormat(getLocaleTag(), {
				style: 'unit',
				unit: name,
				unitDisplay: 'narrow',
				maximumFractionDigits: 1
			}).format(value / size);
		}
		const rounded = Math.abs(value) < 10 ? Math.round(value * 10) / 10 : Math.round(value);
		return short ? formatCompactCount(rounded) : formatCount(rounded);
	}
	const time = (at: number) => formatDateTime(at, timeZone);
	/** The chart draws straight lines between readings. The words give only what was read. */
	const readout = $derived.by(() => {
		const step = scrubbed === null ? undefined : steps[scrubbed];
		if (!step) return '';
		if (!hourly) {
			const near = step.at - step.before.at < step.after.at - step.at ? step.before : step.after;
			return `${format(near.value)} · ${time(near.at)}`;
		}
		const gained = step.after.value - step.before.value;
		return m.post_growth_gained({
			value: `${gained > 0 ? '+' : ''}${format(gained)}`,
			from: time(step.before.at),
			to: time(step.after.at)
		});
	});
	const chart = $derived({
		data: steps,
		x: (step: GrowthStep) => time(step.at),
		series: [
			{
				label: active?.label ?? '',
				color: active?.color ?? palette[0]!,
				value: (step: GrowthStep) => step.value
			}
		] as const,
		height: width < 640 ? 200 : 240,
		tooltip: false,
		format: (value: number) => format(value, true),
		locale: getLocaleTag(),
		ariaLabel: hourly ? `${active?.label}, ${m.post_growth_per_hour()}` : active?.label,
		onscrub: (index: number | null) => (scrubbed = index)
	});
	function choose(key: string) {
		metric = key;
		scrubbed = null;
	}
</script>

{#if query.isError && !query.data}
	<InlineNotice tone="error" message={toUserMessage(query.error, m.load_failed_analytics())} />
{:else if growth && active}
	<section aria-labelledby="post-growth-heading" data-testid="post-growth">
		<div class="mb-2 flex min-h-8 flex-wrap items-center justify-between gap-2">
			<SectionHeading id="post-growth-heading">{m.post_growth()}</SectionHeading>
			<div class="flex flex-wrap gap-2">
				{#if outputs.length > 1}
					<SegmentedControl
						label={m.common_account()}
						value={growth.rendition_id}
						options={outputs.map((item) => ({
							value: item.rendition_id,
							label: accountLabel(item.account_id) ?? item.platform
						}))}
						onchange={(id) => {
							renditionId = id;
							scrubbed = null;
						}}
					/>
				{/if}
				{#if accumulates(active.key)}
					<SegmentedControl
						label={m.post_growth_view()}
						value={view}
						options={[
							{ value: 'total', label: m.analytics_split_total() },
							{ value: 'hourly', label: m.post_growth_per_hour() }
						]}
						onchange={(next) => {
							view = next;
							scrubbed = null;
						}}
					/>
				{/if}
			</div>
		</div>
		<div class="metrics" role="tablist" aria-label={m.analytics_chart_metric_label()}>
			{#each cards as card (card.key)}
				<StatCard
					label={card.label}
					value={formatAs(growthUnit(card.key), card.readings.at(-1)?.value ?? 0, true)}
					trend={card.readings.map(({ value }) => value)}
					color={card.color}
					onclick={() => choose(card.key)}
					tab={{
						id: `post-growth-tab-${card.key}`,
						'aria-controls': 'post-growth-chart',
						'aria-selected': active === card,
						tabindex: active === card ? 0 : -1,
						onkeydown: navigateMetricTabs
					}}
				/>
			{/each}
		</div>
		<div
			id="post-growth-chart"
			class="mt-3 min-w-0"
			role="tabpanel"
			aria-labelledby="post-growth-tab-{active.key}"
			bind:clientWidth={width}
		>
			<p
				class="min-h-5 text-sm text-muted-foreground tabular-nums"
				data-testid="post-growth-readout"
			>
				{readout}
			</p>
			{#if steps.length > 1 || (hourly && steps.length)}
				{#if hourly}
					<BarChart {...chart} />
				{:else}
					<AreaChart {...chart} curve="linear" />
				{/if}
			{:else if width}
				<p class="py-12 text-center text-sm text-muted-foreground">{m.post_growth_waiting()}</p>
			{/if}
		</div>
		{#if checked}
			<p class="mt-2 text-xs text-muted-foreground">
				{m.post_growth_checked({ time: formatDateTime(checked, timeZone) })}
			</p>
		{/if}
	</section>
{/if}

<style>
	.metrics {
		display: grid;
		grid-auto-flow: column;
		grid-auto-columns: minmax(8.875rem, 1fr);
		gap: 0.5rem;
		overflow-x: auto;
		scroll-snap-type: inline proximity;
		padding: 0.25rem;
		scroll-padding: 0.25rem;
	}
	.metrics :global(.stat-card) {
		scroll-snap-align: start;
	}
	.metrics :global(.stat-label) {
		font-size: 0.8125rem;
	}
	.metrics :global(.stat-label > span) {
		white-space: normal;
		overflow-wrap: anywhere;
	}
</style>

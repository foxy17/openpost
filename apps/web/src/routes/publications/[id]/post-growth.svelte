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
		hourlySteps,
		readingsOf,
		stepHours,
		totalSteps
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
			? growthMetrics(growth).map((key, index) => ({
					key,
					label: analyticsMetricLabel(key),
					color: palette[index % palette.length]!,
					readings: readingsOf(growth, key)
				}))
			: []
	);
	const active = $derived(cards.find(({ key }) => key === metric) ?? cards[0]);
	const adds = $derived(Boolean(growth && active && accumulates(growth, active.key)));
	const hourly = $derived(view === 'hourly' && adds);
	const hours = $derived(
		stepHours(active?.readings ?? [], Math.max(12, Math.floor((width - 60) / 6)))
	);
	const totals = $derived(active && width ? totalSteps(active.readings, hours) : []);
	const gains = $derived(active && width ? hourlySteps(active.readings, hours) : []);
	/** This metric's own last reading: Instagram can leave one out of a newer check. */
	const checked = $derived(active?.readings.at(-1)?.at);

	function format(value: number, short = false, metricKey = active?.key ?? '') {
		const unit = growth?.metric_metadata[metricKey]?.unit;
		if (unit === 'basis_points') return formatRatio(value / 10_000, { digits: 1 });
		if (unit === 'milliseconds') {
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
	/** Says what the chart draws, and when that is an estimate between readings. */
	const readout = $derived.by(() => {
		if (scrubbed === null) return '';
		if (!hourly) {
			const step = totals[scrubbed];
			if (!step) return '';
			const words = { value: format(step.value), time: time(step.at) };
			return step.measured ? `${words.value} · ${words.time}` : m.post_growth_estimate(words);
		}
		const bar = gains[scrubbed];
		if (!bar) return '';
		const signed = (value: number) => `${value >= 0 ? '+' : ''}${format(value)}`;
		const words = { value: signed(bar.gained), from: time(bar.at), to: time(bar.end) };
		// The bar's height is a rate, which is the gain itself only over a whole hour.
		return bar.gained === bar.value
			? m.post_growth_gained(words)
			: m.post_growth_gained_rate({ ...words, rate: signed(bar.value) });
	});
	const chart = $derived({
		x: (step: { at: number }) => time(step.at),
		series: [
			{
				label: active?.label ?? '',
				color: active?.color ?? palette[0]!,
				value: (step: { value: number }) => step.value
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
				{#if adds}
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
					value={format(card.readings.at(-1)?.value ?? 0, true, card.key)}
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
			{#if gains.length}
				{#if hourly}
					<BarChart {...chart} data={gains} />
				{:else}
					<AreaChart {...chart} data={totals} curve="linear" />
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

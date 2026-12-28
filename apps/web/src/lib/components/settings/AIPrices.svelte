<!-- The prices that turn workflow AI tokens into an estimated cost. -->
<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import {
		adminQueryKeys,
		aiPricesQueryOptions,
		type AIPriceStatus
	} from '@openpost/query-catalog';
	import { Button } from '@openpost/ui/components/button';
	import { Input } from '@openpost/ui/components/input';
	import { client } from '#lib/api/client.ts';
	import InlineNotice from '#lib/components/inline-notice.svelte';
	import PageLoading from '#lib/components/page-loading.svelte';
	import SectionHeader from '#lib/components/section-header.svelte';
	import SettingSwitch from '#lib/components/setting-switch.svelte';
	import { apiProblem } from '#lib/errors.ts';
	import { formatCount, formatSmallMoney } from '#lib/format-number.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { adminQueryAPI } from '#lib/query/admin.ts';
	import { queryClient } from '#lib/query/client.ts';
	import { readQueryErrorMessage } from '#lib/query/error-message.ts';
	import { formatDateTime } from '#lib/relative-time.ts';

	type Model = AIPriceStatus['models'][number];
	let { userID }: { userID: string } = $props();
	const prices = createQuery(() => aiPricesQueryOptions(adminQueryAPI, userID));
	const status = $derived(prices.data);
	const updated = $derived(status?.fetched_at ? formatDateTime(status.fetched_at) : '');

	let editing = $state('');
	let input = $state('');
	let output = $state('');
	let cached = $state('');
	let saving = $state(false);
	let error = $state('');

	function edit(model: Model) {
		editing = model.model;
		input = String(model.rates?.input ?? '');
		output = String(model.rates?.output ?? '');
		cached = String(model.rates?.cached_input ?? '');
		error = '';
	}
	/** Every change answers with the prices as they are afterwards. */
	async function change(
		request: Promise<{ data?: AIPriceStatus; error?: unknown; response: Response }>
	) {
		if (saving) return;
		saving = true;
		error = '';
		try {
			const result = await request;
			if (!result.data) throw apiProblem(result);
			queryClient.setQueryData(adminQueryKeys.aiPrices(userID), result.data);
			editing = '';
			void queryClient.invalidateQueries({ queryKey: adminQueryKeys.aiSpendRoot(userID) });
		} catch (problem) {
			error = readQueryErrorMessage(problem) ?? m.workflows_operation_failed();
		} finally {
			saving = false;
		}
	}
	function save(event: SubmitEvent) {
		event.preventDefault();
		void change(
			client.PUT('/admin/ai-prices/model', {
				body: {
					model: editing,
					input: Number(input),
					output: Number(output),
					...(cached !== '' && { cached_input: Number(cached) })
				}
			})
		);
	}
</script>

{#snippet amount(
	id: string,
	label: string,
	value: string,
	set: (next: string) => void,
	required = true
)}
	<label class="grid min-w-0 flex-1 basis-24 gap-1" for={id}>
		{label}
		<Input
			{id}
			type="number"
			min="0"
			max="10000"
			step="any"
			inputmode="decimal"
			{required}
			bind:value={() => value, (next) => set(String(next ?? ''))}
		/>
	</label>
{/snippet}

<section aria-label={m.ai_prices_title()} class="min-w-0 space-y-3 text-sm">
	<SectionHeader title={m.ai_prices_title()} description={m.ai_prices_note()} />
	{#if prices.error || error}
		<InlineNotice
			tone={status ? 'warning' : 'error'}
			message={error || (readQueryErrorMessage(prices.error) ?? '')}
		/>
	{/if}
	{#if status}
		<SettingSwitch
			id="ai-prices-automatic"
			label={m.ai_prices_automatic()}
			description={status.failed
				? m.ai_prices_failed()
				: updated
					? m.ai_prices_updated({ date: updated })
					: undefined}
			checked={status.automatic}
			busy={saving}
			onCheckedChange={(automatic) =>
				void change(client.PUT('/admin/ai-prices/settings', { body: { automatic } }))}
		/>
		{#if status.fillable}
			<Button
				variant="outline"
				size="sm"
				disabled={saving}
				onclick={() => void change(client.POST('/admin/ai-prices/fill'))}
				>{m.ai_prices_fill({ count: formatCount(status.fillable) })}</Button
			>
		{/if}
		<ul class="divide-y tabular-nums">
			{#each status.models as model (model.model)}
				<li class="py-2">
					<div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
						<div class="min-w-0 flex-1 basis-36">
							<bdi class="wrap-anywhere">{model.model}</bdi>
							<p class="text-xs text-muted-foreground">
								{#if model.rates}{m.ai_prices_rates({
										input: formatSmallMoney(model.rates.input),
										output: formatSmallMoney(model.rates.output)
									})}{:else}{m.ai_prices_none()}{/if}{#if model.source === 'manual'}
									· {m.ai_prices_yours()}{/if}
							</p>
						</div>
						{#if editing !== model.model}
							<Button
								variant="ghost"
								size="sm"
								aria-label={m.ai_prices_set_for({ model: model.model })}
								onclick={() => edit(model)}>{m.ai_prices_set()}</Button
							>
						{/if}
					</div>
					{#if editing === model.model}
						<form class="mt-2 grid gap-3" onsubmit={save}>
							<div class="flex flex-wrap gap-2">
								{@render amount('ai-price-input', m.workflows_input(), input, (v) => (input = v))}
								{@render amount(
									'ai-price-output',
									m.workflows_output(),
									output,
									(v) => (output = v)
								)}
								{@render amount(
									'ai-price-cached',
									m.ai_prices_cached(),
									cached,
									(v) => (cached = v),
									false
								)}
							</div>
							<div class="flex flex-wrap items-center gap-2">
								<Button type="submit" size="sm" disabled={saving}>{m.common_save()}</Button>
								<Button variant="ghost" size="sm" onclick={() => (editing = '')}
									>{m.common_cancel()}</Button
								>
								{#if model.source === 'manual'}
									<Button
										variant="ghost"
										size="sm"
										disabled={saving}
										onclick={() =>
											void change(
												client.DELETE('/admin/ai-prices/model', {
													params: { query: { model: model.model } }
												})
											)}>{m.ai_prices_remove()}</Button
									>
								{/if}
							</div>
						</form>
					{/if}
				</li>
			{/each}
		</ul>
	{:else if prices.isPending}
		<PageLoading layout="list" label={m.common_loading()} items={2} />
	{/if}
</section>

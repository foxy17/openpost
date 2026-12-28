<!-- The Python packages workflow steps can import. -->
<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import {
		adminQueryKeys,
		isWorkflowPythonQueryKey,
		pythonPackagesQueryOptions
	} from '@openpost/query-catalog';
	import { Button } from '@openpost/ui/components/button';
	import { Input } from '@openpost/ui/components/input';
	import { Label } from '@openpost/ui/components/label';
	import { client } from '#lib/api/client.ts';
	import type { components } from '#lib/api/types.js';
	import InlineNotice from '#lib/components/inline-notice.svelte';
	import PageLoading from '#lib/components/page-loading.svelte';
	import SectionHeader from '#lib/components/section-header.svelte';
	import { apiProblem } from '#lib/errors.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { adminQueryAPI } from '#lib/query/admin.ts';
	import { queryClient } from '#lib/query/client.ts';
	import { readQueryErrorMessage } from '#lib/query/error-message.ts';

	type Status = components['schemas']['PythonStatus'];
	type Check = components['schemas']['PythonPackageCheck'];
	type Answer<T> = Promise<{ data?: T; error?: unknown; response: Response }>;
	let { userID }: { userID: string } = $props();
	const packages = createQuery(() => pythonPackagesQueryOptions(adminQueryAPI, userID));
	const status = $derived(packages.data);

	let requirement = $state('');
	let found = $state.raw<Check>();
	let busy = $state(false);
	let error = $state('');

	async function attempt<T>(request: Answer<T>, done: (data: T) => void) {
		if (busy) return;
		busy = true;
		error = '';
		try {
			const result = await request;
			if (!result.data) throw apiProblem(result);
			done(result.data);
		} catch (problem) {
			error = readQueryErrorMessage(problem) ?? m.workflows_operation_failed();
		} finally {
			busy = false;
		}
	}
	/** Every change answers with the packages as they are afterwards. */
	function change(request: Answer<Status>) {
		return attempt(request, (data) => {
			queryClient.setQueryData(adminQueryKeys.pythonPackages(userID), data);
			found = undefined;
			void queryClient.invalidateQueries({
				predicate: ({ queryKey }) => isWorkflowPythonQueryKey(queryKey)
			});
		});
	}
	function check(event: SubmitEvent) {
		event.preventDefault();
		found = undefined;
		void attempt(
			client.POST('/admin/python-packages/check', { body: { requirement } }),
			(data) => (found = data)
		);
	}
	function install({ name, version, digest }: Check) {
		void change(
			client.POST('/admin/python-packages', {
				body: { requirement: `${name}==${version}`, digest }
			})
		).then(() => {
			if (!error) requirement = '';
		});
	}
	const one = (name: string, version: string) => ({
		params: { path: { name }, query: { version } }
	});
</script>

<section aria-label={m.python_packages_title()} class="min-w-0 space-y-3 text-sm">
	<SectionHeader title={m.python_packages_title()} description={m.python_packages_note()} />
	{#if packages.error || error}
		<InlineNotice
			tone={status ? 'warning' : 'error'}
			message={error || (readQueryErrorMessage(packages.error) ?? '')}
		/>
	{/if}
	{#if status}
		{#if status.available}
			<form class="flex flex-wrap items-end gap-2" onsubmit={check}>
				<div class="min-w-0 flex-1 basis-48 space-y-2">
					<Label for="python-package">{m.python_packages_name()}</Label>
					<Input
						id="python-package"
						bind:value={() => requirement, (next) => ((requirement = next), (found = undefined))}
						placeholder="requests==2.32.0"
						autocapitalize="off"
						autocomplete="off"
						spellcheck={false}
						maxlength={200}
						dir="ltr"
						disabled={busy}
						required
					/>
				</div>
				<Button type="submit" variant="outline" disabled={busy}>{m.python_packages_check()}</Button>
			</form>
			{#if found}
				{@const next = found}
				<div class="space-y-2" role="status">
					{#if next.needs?.length}
						<p class="wrap-anywhere text-muted-foreground">
							{m.python_packages_needs({ packages: next.needs.join(', ') })}
						</p>
					{/if}
					<Button size="sm" disabled={busy} onclick={() => install(next)}>
						{m.python_packages_install({ name: next.name, version: next.version })}
					</Button>
				</div>
			{/if}
		{:else}
			<p class="text-muted-foreground">{m.workflows_ready_python()}</p>
		{/if}
		<ul class="divide-y">
			{#each status.packages as { name, version, active, needs } (`${name} ${version}`)}
				<li class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 py-2">
					<div class="min-w-0 flex-1 basis-36">
						<bdi class="wrap-anywhere">{name} {version}</bdi>
						{#if active || needs?.length}
							<p class="text-xs wrap-anywhere text-muted-foreground">
								{[active ? m.media_replace_in_use() : '', ...(needs ?? [])]
									.filter(Boolean)
									.join(' · ')}
							</p>
						{/if}
					</div>
					{#if status.available}
						<div class="flex gap-1">
							{#if !active}
								<Button
									variant="ghost"
									size="sm"
									disabled={busy}
									aria-label={m.python_packages_use_version({ name, version })}
									onclick={() =>
										void change(client.PUT('/admin/python-packages/{name}', one(name, version)))
									}
								>
									{m.stock_media_use()}
								</Button>
							{/if}
							<Button
								variant="ghost"
								size="sm"
								disabled={busy}
								aria-label={m.python_packages_remove_version({ name, version })}
								onclick={() =>
									void change(client.DELETE('/admin/python-packages/{name}', one(name, version)))
								}
							>
								{m.common_remove()}
							</Button>
						</div>
					{/if}
				</li>
			{/each}
		</ul>
	{:else if packages.isPending}
		<PageLoading layout="list" label={m.common_loading()} items={2} />
	{/if}
</section>

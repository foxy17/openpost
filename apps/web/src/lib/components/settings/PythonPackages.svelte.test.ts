import { QueryClientProvider } from '@tanstack/svelte-query';
import { workflowQueryKeys } from '@openpost/query-catalog';
import { afterEach, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { cleanup, render } from 'vitest-browser-svelte';
import type { components } from '#lib/api/types.js';
import { client } from '#lib/api/client.ts';
import { queryClient } from '#lib/query/client.ts';
import PythonPackages from './PythonPackages.svelte';
import '../../../routes/layout.css';

type Status = components['schemas']['PythonStatus'];

afterEach(() => {
	cleanup();
	vi.restoreAllMocks();
	queryClient.clear();
});

/** The client's answer to any package request. */
function answer(data: Status | components['schemas']['PythonPackageCheck']) {
	// SAFETY: Each test gives the body its endpoint answers with.
	return { data, response: new Response() } as never;
}
function show(status: Status) {
	vi.spyOn(client, 'GET').mockResolvedValue(answer(status));
	render(
		PythonPackages,
		{ userID: 'operator' },
		{ wrapper: QueryClientProvider, wrapperProps: { client: queryClient } }
	);
}
const old: NonNullable<Status['packages']>[number] = {
	name: 'ytscrape',
	version: '2.1.0',
	active: true,
	needs: [],
	created_at: '2026-12-28T06:00:00Z'
};
const latest = { ...old, version: '2.2.0', needs: ['requests 2.34'] };

it('shows what a package brings before installing it, then switches back', async () => {
	await page.viewport(390, 844);
	const start: Status = { available: true, python: '3.12.16', packages: [old] };
	show(start);
	const post = vi
		.spyOn(client, 'POST')
		.mockResolvedValueOnce(
			answer({ name: 'ytscrape', version: '2.2.0', needs: ['requests 2.34'], digest: 'abc' })
		)
		.mockResolvedValueOnce(
			answer({ available: true, packages: [latest, { ...old, active: false }] })
		);
	await page.getByLabelText('Package name').fill('ytscrape');
	await page.getByRole('button', { name: 'Check', exact: true }).click();
	await expect.element(page.getByText('Also installs requests 2.34')).toBeVisible();
	expect(post).toHaveBeenCalledTimes(1);
	queryClient.setQueryData(workflowQueryKeys.python('studio'), start);
	await page.getByRole('button', { name: 'Install ytscrape 2.2.0' }).click();
	expect(post).toHaveBeenLastCalledWith('/admin/python-packages', {
		body: { requirement: 'ytscrape==2.2.0', digest: 'abc' }
	});
	await expect
		.poll(() => queryClient.getQueryState(workflowQueryKeys.python('studio'))?.isInvalidated)
		.toBe(true);
	const put = vi
		.spyOn(client, 'PUT')
		.mockResolvedValue(answer({ available: true, packages: [old] }));
	await page.getByRole('button', { name: 'Use ytscrape 2.1.0' }).click();
	expect(put).toHaveBeenCalledWith('/admin/python-packages/{name}', {
		params: { path: { name: 'ytscrape' }, query: { version: '2.1.0' } }
	});
	await expect
		.element(page.getByRole('button', { name: 'Use ytscrape 2.1.0' }))
		.not.toBeInTheDocument();
});

it('forgets a check when the name changes', async () => {
	show({ available: true, packages: [] });
	vi.spyOn(client, 'POST').mockResolvedValue(
		answer({ name: 'requests', version: '2.34', needs: [], digest: 'abc' })
	);
	const name = page.getByLabelText('Package name');
	await name.fill('requests');
	await page.getByRole('button', { name: 'Check', exact: true }).click();
	const install = page.getByRole('button', { name: 'Install requests 2.34' });
	await expect.element(install).toBeVisible();
	await name.fill('request');
	await expect.element(install).not.toBeInTheDocument();
});

it('offers nothing to install without a runner', async () => {
	show({ available: false, packages: [old] });
	await expect.element(page.getByText('Python is not set up on this server.')).toBeVisible();
	await expect.element(page.getByText('ytscrape 2.1.0')).toBeVisible();
	await expect.element(page.getByRole('button')).not.toBeInTheDocument();
});

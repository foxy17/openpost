import type { PostGrowthQueryAPI } from '@openpost/query-catalog';
import { client } from '#lib/api/client.ts';
import { m } from '#lib/paraglide/messages.js';
import { queryGET } from './transport';

export const postGrowthAPI: PostGrowthQueryAPI = {
	async getPostGrowth(workspaceId, publicationId, signal) {
		const { data } = await queryGET({
			signal,
			fallback: m.load_failed_analytics(),
			request: (requestSignal) =>
				client.GET('/analytics/posts/{publication_id}/growth', {
					params: {
						path: { publication_id: publicationId },
						query: { workspace_id: workspaceId }
					},
					signal: requestSignal
				})
		});
		return data.items;
	}
};

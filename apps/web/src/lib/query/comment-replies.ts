import type { CommentReplyQueryAPI } from '@openpost/query-catalog';
import { commentReplyQueryKeys } from '@openpost/query-catalog';
import type { components } from '#lib/api/types.js';
import { client } from '#lib/api/client.ts';
import { m } from '#lib/paraglide/messages.js';
import { captureQueryMutationSession, settleQueryMutationSession } from './authorization-boundary';
import { queryClient } from './client';
import { reconcileQueryMutation } from './mutation-reconciliation';
import { queryGET } from './transport';

export type CommentReplyDefaults = components['schemas']['CommentReplyDefaults'];
export type CommentReplySettings = components['schemas']['CommentReplySettings'];

export const commentReplyAPI: CommentReplyQueryAPI = {
	async getModels(workspaceId, signal) {
		const { data } = await queryGET({
			signal,
			fallback: m.comment_replies_load_failed(),
			request: (requestSignal) =>
				client.GET('/comment-replies/models', {
					params: { query: { workspace_id: workspaceId } },
					signal: requestSignal
				})
		});
		return data.models;
	},
	async getDefaults(workspaceId, signal) {
		const { data } = await queryGET({
			signal,
			fallback: m.comment_replies_load_failed(),
			request: (requestSignal) =>
				client.GET('/comment-replies/defaults', {
					params: { query: { workspace_id: workspaceId } },
					signal: requestSignal
				})
		});
		return data;
	},
	async getPost(workspaceId, publicationId, signal) {
		const { data } = await queryGET({
			signal,
			fallback: m.comment_replies_load_failed(),
			request: (requestSignal) =>
				client.GET('/publications/{publication_id}/comment-replies', {
					params: {
						path: { publication_id: publicationId },
						query: { workspace_id: workspaceId }
					},
					signal: requestSignal
				})
		});
		return data;
	}
};

/** Saves, then reloads the defaults and every post that inherits them. */
async function save(
	workspaceId: string,
	request: () => Promise<{ error?: unknown; response: Response }>
) {
	const session = captureQueryMutationSession();
	const { error, response } = await request();
	if (!settleQueryMutationSession(session, response)) return;
	if (error) throw error;
	const affected = [{ queryKey: commentReplyQueryKeys.root(workspaceId) }];
	await reconcileQueryMutation(queryClient, session, { cancel: affected, invalidate: affected });
}

export const saveCommentReplyDefaults = (workspaceId: string, body: CommentReplyDefaults) =>
	save(workspaceId, () =>
		client.PUT('/comment-replies/defaults', {
			params: { query: { workspace_id: workspaceId } },
			body
		})
	);

export const saveCommentReplyPost = (
	workspaceId: string,
	publicationId: string,
	body: CommentReplySettings
) =>
	save(workspaceId, () =>
		client.PUT('/publications/{publication_id}/comment-replies', {
			params: { path: { publication_id: publicationId }, query: { workspace_id: workspaceId } },
			body
		})
	);

/** Starts a trial with unsaved settings. The returned run holds the reply once it is written. */
export async function tryCommentReply(
	workspaceId: string,
	publicationId: string,
	comment: string,
	settings: CommentReplySettings
) {
	const { data, error } = await client.POST('/publications/{publication_id}/comment-replies/try', {
		params: { path: { publication_id: publicationId }, query: { workspace_id: workspaceId } },
		body: { comment, settings }
	});
	if (error) throw error;
	return data.id;
}

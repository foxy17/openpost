import type { components } from "@openpost/api-contract";
import type { QueryFunctionContext } from "@tanstack/query-core";
import { openPostWorkspaceKey } from "./keys";
import { openPostQueryPolicy, queryStaleTime } from "./policies";

export type CommentReplyOverview = components["schemas"]["CommentReplyOverview"];
export type CommentReplyPost = components["schemas"]["CommentReplyPost"];

export interface CommentReplyQueryAPI {
  getModels(workspaceId: string, signal: AbortSignal): Promise<string[]>;
  getDefaults(workspaceId: string, signal: AbortSignal): Promise<CommentReplyOverview>;
  getPost(
    workspaceId: string,
    publicationId: string,
    signal: AbortSignal,
  ): Promise<CommentReplyPost>;
}

/** A post shows the defaults it inherits, so both live under one root. */
export const commentReplyQueryKeys = {
  root: (workspaceId: string) => openPostWorkspaceKey(workspaceId, "comment-replies"),
  defaults: (workspaceId: string) =>
    [...commentReplyQueryKeys.root(workspaceId), "defaults"] as const,
  models: (workspaceId: string) => openPostWorkspaceKey(workspaceId, "comment-reply-models"),
  post: (workspaceId: string, publicationId: string) =>
    [...commentReplyQueryKeys.root(workspaceId), "post", publicationId] as const,
};

export function commentReplyDefaultsQueryOptions(api: CommentReplyQueryAPI, workspaceId: string) {
  const queryKey = commentReplyQueryKeys.defaults(workspaceId);
  return {
    ...openPostQueryPolicy(queryStaleTime),
    queryKey,
    enabled: Boolean(workspaceId),
    queryFn: ({ signal }: QueryFunctionContext<typeof queryKey>) =>
      api.getDefaults(workspaceId, signal),
  };
}

export function commentReplyModelsQueryOptions(api: CommentReplyQueryAPI, workspaceId: string) {
  const queryKey = commentReplyQueryKeys.models(workspaceId);
  return {
    ...openPostQueryPolicy(queryStaleTime),
    queryKey,
    enabled: Boolean(workspaceId),
    queryFn: ({ signal }: QueryFunctionContext<typeof queryKey>) =>
      api.getModels(workspaceId, signal),
  };
}

export function commentReplyPostQueryOptions(
  api: CommentReplyQueryAPI,
  workspaceId: string,
  publicationId: string,
) {
  const queryKey = commentReplyQueryKeys.post(workspaceId, publicationId);
  return {
    ...openPostQueryPolicy(queryStaleTime),
    queryKey,
    enabled: Boolean(workspaceId && publicationId),
    queryFn: ({ signal }: QueryFunctionContext<typeof queryKey>) =>
      api.getPost(workspaceId, publicationId, signal),
  };
}

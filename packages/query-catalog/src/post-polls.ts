import type { components } from "@openpost/api-contract";
import type { QueryFunctionContext } from "@tanstack/query-core";
import { analyticsQueryKeys } from "./analytics";
import { openPostQueryPolicy, queryStaleTime } from "./policies";

export type PostPoll = components["schemas"]["PostPoll"];

export interface PostPollsQueryAPI {
  getPostPolls(
    workspaceId: string,
    publicationId: string,
    signal: AbortSignal,
  ): Promise<PostPoll[]>;
}

/** The latest stored votes of each poll on one post. */
export function postPollsQueryOptions(
  api: PostPollsQueryAPI,
  workspaceId: string,
  publicationId: string,
) {
  const queryKey = [...analyticsQueryKeys.post(workspaceId, publicationId), "polls"] as const;
  return {
    ...openPostQueryPolicy(queryStaleTime),
    queryKey,
    enabled: Boolean(workspaceId && publicationId),
    queryFn: ({ signal }: QueryFunctionContext<typeof queryKey>) =>
      api.getPostPolls(workspaceId, publicationId, signal),
  };
}

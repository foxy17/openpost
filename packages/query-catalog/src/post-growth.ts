import type { components } from "@openpost/api-contract";
import type { QueryFunctionContext } from "@tanstack/query-core";
import { analyticsQueryKeys } from "./analytics";
import { openPostQueryPolicy, queryStaleTime } from "./policies";

export type PostGrowth = components["schemas"]["PostGrowth"];

export interface PostGrowthQueryAPI {
  getPostGrowth(
    workspaceId: string,
    publicationId: string,
    signal: AbortSignal,
  ): Promise<PostGrowth[]>;
}

/** Every stored reading of one post, oldest first. */
export function postGrowthQueryOptions(
  api: PostGrowthQueryAPI,
  workspaceId: string,
  publicationId: string,
) {
  const queryKey = [...analyticsQueryKeys.post(workspaceId, publicationId), "growth"] as const;
  return {
    ...openPostQueryPolicy(queryStaleTime),
    queryKey,
    enabled: Boolean(workspaceId && publicationId),
    queryFn: ({ signal }: QueryFunctionContext<typeof queryKey>) =>
      api.getPostGrowth(workspaceId, publicationId, signal),
  };
}

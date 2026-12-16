// React Query hooks: one per API call. React Query caches each result under its key,
// tracks loading/error state, retries once, and refetches on an interval where noted.
import { keepPreviousData, QueryClient, useQuery } from "@tanstack/react-query";
import { ApiDownError, ApiError, api } from "./client";
import type { EventFilter, Window } from "./types";

export function makeQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        // Don't retry 4xx answers: asking again won't change a bad filter.
        retry: (count, err) => !(err instanceof ApiError && err.status < 500) && count < 1,
        refetchOnWindowFocus: false,
      },
    },
  });
}

/** Health badge: polled every 10 s. "down" = the API could not be reached at all. */
export function useHealth() {
  const q = useQuery({
    queryKey: ["health"],
    queryFn: ({ signal }) => api.health(signal),
    refetchInterval: 10_000,
    retry: false,
  });
  let state: "loading" | "ok" | "degraded" | "down" | "error" = "loading";
  if (q.data && !q.isError) state = q.data.status;
  else if (q.error instanceof ApiDownError) state = "down";
  else if (q.isError) state = "error";
  return { ...q, state };
}

export function useStats(window: Window) {
  return useQuery({
    queryKey: ["stats", window],
    queryFn: ({ signal }) => api.stats(window, signal),
    refetchInterval: 15_000,
    placeholderData: keepPreviousData, // keep the old charts on screen while switching
  });
}

export function useRules() {
  return useQuery({
    queryKey: ["rules"],
    queryFn: ({ signal }) => api.rules(signal),
    staleTime: 60_000,
  });
}

export function useEvents(filter: EventFilter) {
  return useQuery({
    queryKey: ["events", filter],
    queryFn: ({ signal }) => api.events(filter, signal),
    placeholderData: keepPreviousData,
  });
}

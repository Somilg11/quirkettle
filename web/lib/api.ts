import type { Attempt, Catalog, CuratedScenario, Explanation, Plan, Run, RunSummary, Snapshot, Suggestion } from "./types";

export class ApiError extends Error {
  constructor(
    readonly code: string,
    message: string,
    readonly problems: string[] = [],
  ) {
    super(message);
  }
}

async function call<T>(path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  let res: Response;
  // Slightly longer than the API may take, so its own error arrives first.
  const limit = AbortSignal.timeout(65_000);
  try {
    res = await fetch(`/api${path}`, {
      method: body === undefined ? "GET" : "POST",
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: signal ? AbortSignal.any([signal, limit]) : limit,
    });
  } catch (e) {
    if (signal?.aborted) throw e;
    if (limit.aborted) throw new ApiError("timeout", "The API took too long to answer. Try again.");
    throw new ApiError("unreachable", "The API is not reachable. Start it with: make api");
  }
  const data: unknown = await res.json().catch(() => null);
  if (!res.ok) {
    const err = (data as { error?: { code: string; message: string; problems?: string[] } } | null)?.error;
    // The proxy answers without a JSON error when the API is down.
    if (!err) throw new ApiError("unreachable", "The API is not reachable. Start it with: make api");
    throw new ApiError(err.code, err.message, err.problems);
  }
  if (data === null) throw new ApiError("bad_response", "The API sent an answer that could not be read. Try again.");
  return data as T;
}

export type StoredEvent = { seq: number } & ({ kind: "attempt"; data: Attempt } | { kind: "snapshot"; data: Snapshot });

export const api = {
  catalog: (s?: AbortSignal) => call<Catalog>("/catalog", undefined, s),
  scenarios: (s?: AbortSignal) => call<CuratedScenario[]>("/scenarios", undefined, s),
  validate: (source: string, s?: AbortSignal) => call<{ plan: Plan }>("/scenarios/validate", { source }, s),
  suggest: (hypothesis: string) => call<Suggestion>("/scenarios/suggest", { hypothesis }),
  runs: (s?: AbortSignal) => call<RunSummary[]>("/runs", undefined, s),
  run: (id: string, s?: AbortSignal) => call<Run>(`/runs/${encodeURIComponent(id)}`, undefined, s),
  events: (id: string, after: number, s?: AbortSignal) =>
    call<{ state: Run["state"]; events: StoredEvent[] }>(`/runs/${encodeURIComponent(id)}/events?after=${after}`, undefined, s),
  start: (source: string, target: string, seed: number) => call<{ id: string }>("/runs", { source, target, seed }),
  replay: (id: string, target: string, minimized: boolean) => call<{ id: string }>(`/runs/${id}/replay`, { target, minimized }),
  cancel: (id: string) => call<{ id: string }>(`/runs/${id}/cancel`, {}),
  explain: (id: string, ai: boolean) => call<Explanation>(`/runs/${id}/explain`, { ai }),
};

export function message(e: unknown): string {
  return e instanceof Error ? e.message : "Something went wrong.";
}

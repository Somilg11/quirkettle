"use client";

import { useEffect, useState } from "react";
import { api, ApiError, message } from "./api";
import type { Run, RunSummary, Trace } from "./types";

const unreachable = (e: unknown) => e instanceof ApiError && e.code === "unreachable";

export interface Loaded<T> {
  data?: T;
  error?: string;
}

/** Loads once per key, retrying while the API is away. load must depend only on key. */
export function useLoad<T>(load: (s: AbortSignal) => Promise<T>, key = ""): Loaded<T> {
  const [state, setState] = useState<{ key: string } & Loaded<T>>({ key });
  useEffect(() => {
    const c = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const attempt = async () => {
      try {
        const data = await load(c.signal);
        setState({ key, data });
      } catch (e) {
        if (c.signal.aborted) return;
        setState({ key, error: message(e) });
        if (unreachable(e)) timer = setTimeout(attempt, 1500);
      }
    };
    void attempt();
    return () => {
      c.abort();
      clearTimeout(timer);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- load is identified by key
  }, [key]);
  return state.key === key ? state : {};
}

/** Follows a run: live evidence while it executes, the full record once finished. */
export function useRun(id: string | null): Loaded<Run> & { live?: Trace } {
  const [state, setState] = useState<{ id: string | null; live?: Trace } & Loaded<Run>>({ id });
  useEffect(() => {
    if (!id) return;
    const c = new AbortController();
    const live: Trace = { attempts: [], snapshots: [] };
    let after = 0;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const tick = async () => {
      try {
        const res = await api.events(id, after, c.signal);
        for (const e of res.events) {
          after = e.seq;
          if (e.kind === "attempt") live.attempts.push(e.data);
          else live.snapshots.push(e.data);
        }
        const run = await api.run(id, c.signal);
        setState({ id, data: run, live: { attempts: [...live.attempts], snapshots: [...live.snapshots] } });
        if (run.state !== "finished") timer = setTimeout(tick, 250);
      } catch (e) {
        if (c.signal.aborted) return;
        // Keep what is already shown and keep trying while the API is away.
        setState((s) => ({ ...(s.id === id ? s : {}), id, error: message(e) }));
        if (unreachable(e)) timer = setTimeout(tick, 1500);
      }
    };
    void tick();
    return () => {
      c.abort();
      clearTimeout(timer);
    };
  }, [id]);
  return state.id === id ? state : {};
}

/** Lists runs, refreshing while any is active or the API is unreachable. */
export function useRuns(): Loaded<RunSummary[]> {
  const [state, setState] = useState<Loaded<RunSummary[]>>({});
  useEffect(() => {
    const c = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const tick = async () => {
      try {
        const data = await api.runs(c.signal);
        setState({ data });
        if (data.some((r) => r.state !== "finished")) timer = setTimeout(tick, 1000);
      } catch (e) {
        if (c.signal.aborted) return;
        setState((s) => ({ ...s, error: message(e) }));
        if (unreachable(e)) timer = setTimeout(tick, 1500);
      }
    };
    void tick();
    return () => {
      c.abort();
      clearTimeout(timer);
    };
  }, []);
  return state;
}

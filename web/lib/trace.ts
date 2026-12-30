import type { Attempt, Snapshot, State, Trace } from "./types";

export type Row = { kind: "attempt"; seq: number; item: Attempt } | { kind: "snapshot"; seq: number; item: Snapshot; changes: string[] };

/** Formats integer paise without floating point. */
export function rupees(paise: number): string {
  const sign = paise < 0 ? "-" : "";
  const abs = Math.abs(paise);
  const whole = Math.trunc(abs / 100).toLocaleString("en-IN");
  return `${sign}₹${whole}.${String(abs % 100).padStart(2, "0")}`;
}

export function ms(us: number): string {
  const v = us / 1000;
  return `${v < 10 ? v.toFixed(1) : Math.round(v)} ms`;
}

/** Plain-language differences between two states of one namespace. */
export function changes(before: State | null, after: State | null): string[] {
  if (!before || !after) return [];
  const out: string[] = [];
  for (const o of after.orders ?? []) {
    const prev = before.orders?.find((x) => x.id === o.id);
    if (prev && prev.status !== o.status) out.push(`order ${prev.status} → ${o.status}`);
  }
  for (const p of after.payments ?? []) {
    const prev = before.payments?.find((x) => x.id === p.id);
    if (!prev) out.push(`${p.id} ${p.status}`);
    else if (prev.status !== p.status) out.push(`${p.id} ${prev.status} → ${p.status}`);
    const was = prev?.refunded_paise ?? 0;
    const now = p.refunded_paise ?? 0;
    if (was !== now) out.push(`refunded ${rupees(was)} → ${rupees(now)}`);
  }
  const was = before.fulfillments?.length ?? 0;
  const now = after.fulfillments?.length ?? 0;
  if (was !== now) out.push(`fulfillments ${was} → ${now}`);
  return out;
}

export function rows(trace: Trace): Row[] {
  const out: Row[] = trace.attempts.map((item) => ({ kind: "attempt", seq: item.seq, item }));
  let prev: State | null = null;
  for (const item of trace.snapshots) {
    out.push({ kind: "snapshot", seq: item.seq, item, changes: changes(prev, item.state) });
    prev = item.state;
  }
  return out.sort((a, b) => a.seq - b.seq);
}

/** Turns a kebab-case scenario name into a title. */
export function title(name: string): string {
  const s = name.replaceAll("-", " ");
  return s.charAt(0).toUpperCase() + s.slice(1);
}

export function answer(a: Attempt): string {
  if (a.outcome === "response") return String(a.status);
  if (a.hidden_status) return `lost (was ${a.hidden_status})`;
  return { timeout: "timed out", connection_error: "not delivered", cancelled: "cancelled" }[a.outcome];
}

export function isProblem(r: Row): boolean {
  if (r.kind === "snapshot") return !r.item.state;
  return r.item.outcome !== "response" || (r.item.status ?? 0) >= 300 || r.item.signature !== "valid";
}

export type Filter = "all" | "deliveries" | "state" | "problems";

export function filterRows(all: Row[], filter: Filter, query: string): Row[] {
  const q = query.trim().toLowerCase();
  return all.filter((r) => {
    if (filter === "deliveries" && r.kind !== "attempt") return false;
    if (filter === "state" && r.kind !== "snapshot") return false;
    if (filter === "problems" && !isProblem(r)) return false;
    if (!q) return true;
    const text =
      r.kind === "attempt"
        ? [r.item.event_type, r.item.event_id, r.item.fault, r.item.signature, answer(r.item)].join(" ")
        : [r.item.label, ...r.changes].join(" ");
    return text.toLowerCase().includes(q);
  });
}

/** Position of an interval on the run's time axis, in percent. */
export function span(trace: Trace, from: number, to: number): { left: number; width: number } {
  const end = Math.max(1, ...trace.attempts.map((a) => a.finished_us), ...trace.snapshots.map((s) => s.at_us));
  const left = (from / end) * 100;
  return { left, width: Math.max(0, (to / end) * 100 - left) };
}

/** Marks an edited scenario as the user's own. */
export function asUserSource(yaml: string): string {
  return yaml.replace(/^source: \w+$/m, "source: user");
}

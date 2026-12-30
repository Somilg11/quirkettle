"use client";

import { useState } from "react";
import { FaultTag, Tag } from "@/components/bits";
import { Card, CardAction, CardHeader } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { answer, filterRows, ms, rows, span, type Filter, type Row } from "@/lib/trace";
import type { Trace } from "@/lib/types";

const filters: { id: Filter; label: string }[] = [
  { id: "all", label: "All" },
  { id: "deliveries", label: "Deliveries" },
  { id: "state", label: "State" },
  { id: "problems", label: "Not 2xx" },
];

export function TraceView({ trace }: { trace: Trace }) {
  const [filter, setFilter] = useState<Filter>("all");
  const [query, setQuery] = useState("");
  const shown = filterRows(rows(trace), filter, query);
  const end = Math.max(1, ...trace.attempts.map((a) => a.finished_us), ...trace.snapshots.map((s) => s.at_us));
  return (
    <Card className="trace" role="region" aria-labelledby="trace-h">
      <CardHeader className="max-md:flex max-md:flex-wrap">
        <h2 id="trace-h">Trace</h2>
        <CardAction className="flex flex-wrap gap-2">
          <ToggleGroup type="single" size="sm" spacing={0.5} aria-label="Filter trace" value={filter} onValueChange={(v) => v && setFilter(v as Filter)}>
            {filters.map((f) => <ToggleGroupItem key={f.id} value={f.id}>{f.label}</ToggleGroupItem>)}
          </ToggleGroup>
          <Input className="h-7 w-44" type="search" aria-label="Search trace" placeholder="Search event or state" value={query} onChange={(e) => setQuery(e.target.value)} />
        </CardAction>
      </CardHeader>
      <div className="trace-head" aria-hidden="true">
        <span>Delivery or state read</span>
        <span className="axis"><span>0</span><span>{ms(end / 2)}</span><span>{ms(end)}</span></span>
        <span className="answer">Gateway saw</span>
      </div>
      {shown.length === 0 ? (
        <p className="p-3 text-muted-foreground">Nothing in the trace matches.</p>
      ) : (
        <ul>{shown.map((r) => <li key={r.seq} id={`seq-${r.seq}`}><TraceRow row={r} trace={trace} /></li>)}</ul>
      )}
    </Card>
  );
}

function TraceRow({ row, trace }: { row: Row; trace: Trace }) {
  if (row.kind === "snapshot") {
    const s = row.item;
    const at = span(trace, s.at_us, s.at_us);
    return (
      <details>
        <summary>
          <span className="name">
            <span className="text-muted-foreground">{s.group < 0 ? "Initial state" : `State ${s.label}`}</span>
            {row.changes.map((c) => <span key={c}>{c}</span>)}
          </span>
          <span className="track"><i className="tick" style={{ left: `max(9px, ${at.left}%)` }} /></span>
          <span className="answer text-muted-foreground">{s.state ? "" : "unreadable"}</span>
        </summary>
        <div className="grid gap-2 bg-muted px-3 py-2">
          {s.error && <p>{s.error}</p>}
          <pre className="max-h-64 overflow-auto rounded-md border bg-card p-2 break-words whitespace-pre-wrap" tabIndex={0}>{JSON.stringify(s.state, null, 2)}</pre>
        </div>
      </details>
    );
  }
  const a = row.item;
  const pos = span(trace, a.started_us, a.finished_us);
  const clean = a.outcome === "response" && (a.status ?? 0) < 300;
  return (
    <details>
      <summary>
        <span className="name">
          <span>{a.event_type}</span>
          <code className="text-muted-foreground">{a.event_id}</code>
          {a.number > 1 && <Tag>retry {a.number - 1}</Tag>}
          {a.signature !== "valid" && <FaultTag>{a.signature} signature</FaultTag>}
          {a.fault && a.signature === "valid" && <FaultTag>{a.fault.replaceAll("_", " ")}</FaultTag>}
        </span>
        <span className="track"><i className={clean ? undefined : "bad"} style={{ left: `min(${pos.left}%, calc(100% - 3px))`, width: `${pos.width}%` }} /></span>
        <code className="answer">{answer(a)}</code>
      </summary>
      <div className="grid gap-2 bg-muted px-3 py-2">
        <dl className="flex flex-wrap gap-x-5 gap-y-1 *:min-w-0 [&_dd]:break-words [&_dt]:text-xs [&_dt]:text-muted-foreground">
          <div><dt>Started</dt><dd>{ms(a.started_us)}</dd></div>
          <div><dt>Took</dt><dd>{ms(a.finished_us - a.started_us)}</dd></div>
          <div><dt>Signature</dt><dd>{a.signature}</dd></div>
          <div><dt>Released</dt><dd>{a.concurrent ? "together with others" : "alone"}</dd></div>
          {a.response && <div><dt>Response</dt><dd className="font-mono">{a.response}</dd></div>}
          {a.error && <div><dt>Note</dt><dd>{a.error}</dd></div>}
          <div><dt>Body SHA-256</dt><dd className="font-mono">{a.body_sha256.slice(0, 16)}…</dd></div>
        </dl>
        <pre className="max-h-64 overflow-auto rounded-md border bg-card p-2 break-words whitespace-pre-wrap" tabIndex={0} aria-label="Synthetic payload">{JSON.stringify(a.payload, null, 2)}</pre>
      </div>
    </details>
  );
}

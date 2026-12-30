"use client";

import { useState } from "react";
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
    <section className="panel trace" aria-labelledby="trace-h">
      <header>
        <h2 id="trace-h">Trace</h2>
        <div className="row">
          <div className="segmented" role="group" aria-label="Filter trace">
            {filters.map((f) => (
              <button key={f.id} type="button" aria-pressed={filter === f.id} onClick={() => setFilter(f.id)}>{f.label}</button>
            ))}
          </div>
          <input type="search" aria-label="Search trace" placeholder="Search event or state" value={query} onChange={(e) => setQuery(e.target.value)} />
        </div>
      </header>
      <div className="trace-head" aria-hidden="true">
        <span>Delivery or state read</span>
        <span className="axis"><span>0</span><span>{ms(end / 2)}</span><span>{ms(end)}</span></span>
        <span className="answer">Gateway saw</span>
      </div>
      {shown.length === 0 ? (
        <p className="body muted">Nothing in the trace matches.</p>
      ) : (
        <ul>{shown.map((r) => <li key={r.seq} id={`seq-${r.seq}`}><TraceRow row={r} trace={trace} /></li>)}</ul>
      )}
    </section>
  );
}

function TraceRow({ row, trace }: { row: Row; trace: Trace }) {
  if (row.kind === "snapshot") {
    const s = row.item;
    const at = span(trace, s.at_us, s.at_us);
    return (
      <details>
        <summary>
          <span className="name snap">
            <span className="muted">{s.group < 0 ? "Initial state" : `State ${s.label}`}</span>
            {row.changes.map((c) => <span key={c}>{c}</span>)}
          </span>
          <span className="track"><i className="tick" style={{ left: `max(9px, ${at.left}%)` }} /></span>
          <span className="answer muted">{s.state ? "" : "unreadable"}</span>
        </summary>
        <div className="detail">
          {s.error && <p>{s.error}</p>}
          <pre tabIndex={0}>{JSON.stringify(s.state, null, 2)}</pre>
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
          <code className="muted">{a.event_id}</code>
          {a.number > 1 && <span className="tag">retry {a.number - 1}</span>}
          {a.signature !== "valid" && <span className="tag fault">{a.signature} signature</span>}
          {a.fault && a.signature === "valid" && <span className="tag fault">{a.fault.replaceAll("_", " ")}</span>}
        </span>
        <span className="track"><i className={clean ? undefined : "bad"} style={{ left: `min(${pos.left}%, calc(100% - 3px))`, width: `${pos.width}%` }} /></span>
        <code className="answer">{answer(a)}</code>
      </summary>
      <div className="detail">
        <dl className="facts">
          <div><dt>Started</dt><dd>{ms(a.started_us)}</dd></div>
          <div><dt>Took</dt><dd>{ms(a.finished_us - a.started_us)}</dd></div>
          <div><dt>Signature</dt><dd>{a.signature}</dd></div>
          <div><dt>Released</dt><dd>{a.concurrent ? "together with others" : "alone"}</dd></div>
          {a.response && <div><dt>Response</dt><dd className="mono">{a.response}</dd></div>}
          {a.error && <div><dt>Note</dt><dd>{a.error}</dd></div>}
          <div><dt>Body SHA-256</dt><dd className="mono">{a.body_sha256.slice(0, 16)}…</dd></div>
        </dl>
        <pre tabIndex={0} aria-label="Synthetic payload">{JSON.stringify(a.payload, null, 2)}</pre>
      </div>
    </details>
  );
}

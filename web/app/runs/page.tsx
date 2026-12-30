"use client";

import Link from "next/link";
import { useState } from "react";
import { ErrorNotice, VerdictBadge } from "@/components/bits";
import { useRuns } from "@/lib/hooks";
import { title } from "@/lib/trace";

export default function Runs() {
  const { data, error } = useRuns();
  const [query, setQuery] = useState("");
  const [verdict, setVerdict] = useState("");
  const q = query.trim().toLowerCase();
  const shown = data?.filter((r) => (!verdict || r.verdict === verdict) && `${r.scenario} ${r.target} ${r.id}`.toLowerCase().includes(q));
  return (
    <div className="stack">
      <div className="row between">
        <h1>Runs</h1>
        <div className="row">
          <select aria-label="Verdict" value={verdict} onChange={(e) => setVerdict(e.target.value)}>
            <option value="">All verdicts</option>
            {["pass", "fail", "unknown", "error", "cancelled"].map((v) => <option key={v}>{v}</option>)}
          </select>
          <input type="search" aria-label="Search runs" placeholder="Scenario, target or ID" value={query} onChange={(e) => setQuery(e.target.value)} />
        </div>
      </div>
      {error && <ErrorNotice>{error}</ErrorNotice>}
      {!data && !error && <p className="muted" role="status">Loading runs…</p>}
      {data?.length === 0 && (
        <div className="panel body stack" style={{ justifyItems: "start" }}>
          <p>No runs yet. Pick a scenario and run it against a demo merchant.</p>
          <Link className="button primary" href="/">Choose a scenario</Link>
        </div>
      )}
      {data && data.length > 0 && (
        <div className="panel scroll" tabIndex={0} role="region" aria-label="Run list">
          <table className="checks" style={{ minWidth: 640 }}>
            <thead><tr><th>Verdict</th><th>Scenario</th><th>Target</th><th>Seed</th><th>Took</th><th>Started</th></tr></thead>
            <tbody>
              {shown?.map((r) => (
                <tr key={r.id}>
                  <td><VerdictBadge verdict={r.verdict} state={r.state} /></td>
                  <td><Link href={`/runs/${r.id}`}>{title(r.scenario)}</Link>{r.parent_id && <span className="muted small"> replay</span>}</td>
                  <td>{r.target}</td>
                  <td className="mono">{r.seed}</td>
                  <td className="mono">{r.duration_ms} ms</td>
                  <td>{new Date(r.created_at).toLocaleString()}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {shown?.length === 0 && <p className="body muted">No run matches these filters.</p>}
        </div>
      )}
    </div>
  );
}

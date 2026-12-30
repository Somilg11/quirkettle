"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useState } from "react";
import { ErrorNotice, PlanSteps, SourceTag, value, VerdictBadge } from "@/components/bits";
import { TraceView } from "@/components/trace";
import { api, message } from "@/lib/api";
import { useLoad, useRun } from "@/lib/hooks";
import { title } from "@/lib/trace";
import type { Explanation, Run } from "@/lib/types";

export default function RunPage() {
  const { id } = useParams<{ id: string }>();
  const { data: run, live, error } = useRun(id);
  const [failure, setFailure] = useState<string>();
  if (error && !run) return <div className="stack"><ErrorNotice>{error}</ErrorNotice><p><Link href="/runs">Back to runs</Link></p></div>;
  if (!run) return <p className="muted" role="status">Loading run…</p>;
  const done = run.state === "finished";
  const trace = run.trace ?? live;
  return (
    <div className="stack" style={{ gap: 20 }}>
      <div className="stack" style={{ gap: 8 }} aria-live="polite">
        <div className="row"><h1>{title(run.plan.name)}</h1><VerdictBadge verdict={run.verdict} state={run.state} /></div>
        <p>
          {done ? <>{capital(run.message ?? "")} against <strong>{run.target.name}</strong>.</> : <>Running against <strong>{run.target.name}</strong>…</>}
        </p>
        <div className="row muted small">
          <SourceTag source={run.plan.source} />
          <span>Seed <code>{run.plan.seed}</code></span>
          {done && <span>{run.duration_ms} ms</span>}
          <span>Plan <code>{run.plan_hash.slice(0, 12)}</code></span>
        </div>
        {run.parent_id && <Replayed run={run} parent={run.parent_id} />}
        {!done && <div><button type="button" onClick={() => api.cancel(run.id).catch((e) => setFailure(message(e)))}>Cancel run</button></div>}
      </div>
      {error && <ErrorNotice>{error}</ErrorNotice>}
      {failure && <ErrorNotice>{failure}</ErrorNotice>}
      {run.delivery_errors.length > 0 && <ErrorNotice problems={run.delivery_errors}>Some deliveries did not complete:</ErrorNotice>}

      {run.assertions.length > 0 && (
        <section className="panel scroll" aria-label="Invariants" tabIndex={0}>
          <table className="checks results">
            <thead><tr><th>Invariant</th><th>Expected</th><th>Observed</th><th>Evidence</th></tr></thead>
            <tbody>
              {run.assertions.map((a) => (
                <tr key={a.invariant + (a.payment_id ?? "")} className={a.status === "fail" ? "failed" : undefined}>
                  <td><div className="row"><VerdictBadge verdict={a.status} /><code>{a.invariant}{a.payment_id ? ` ${a.payment_id}` : ""}</code></div></td>
                  <td className="mono" data-label="Expected">{value(a.expected, a.invariant)}</td>
                  <td className="mono" data-label="Observed">{value(a.actual, a.invariant)}</td>
                  <td>{a.detail}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}

      {done && run.verdict === "fail" && <Inspector run={run} />}
      {trace && (trace.attempts.length > 0 || trace.snapshots.length > 0) && <TraceView trace={trace} />}
      <section className="panel" aria-labelledby="plan-h">
        <header><h2 id="plan-h">{done ? "Planned steps and what each one got" : "Planned steps"}</h2></header>
        <div className="body"><PlanSteps plan={run.plan} attempts={done ? (run.trace?.attempts ?? []) : undefined} /></div>
      </section>
      {done && <Actions run={run} />}
    </div>
  );
}

/** Says how a replay relates to the run it came from. */
function Replayed({ run, parent }: { run: Run; parent: string }) {
  const { data, error } = useLoad((s) => api.run(parent, s), parent);
  const link = <Link href={`/runs/${parent}`}>Replay of an earlier run</Link>;
  if (error || !data || run.state !== "finished") return <p className="small">{link}</p>;
  const samePlan = data.plan_hash === run.plan_hash;
  const sameTarget = data.target.config_hash === run.target.config_hash;
  return (
    <p className="row small">
      {link}
      <span>
        {!samePlan && "This one uses the smallest failing sequence."}
        {samePlan && sameTarget && (data.outcome_digest === run.outcome_digest ? "Same logical outcome as the original." : "Different logical outcome from the original.")}
        {samePlan && !sameTarget && <>The original ran on {data.target.name}: {data.verdict}. <Link href={`/compare?a=${parent}&b=${run.id}`}>Compare them</Link></>}
      </span>
    </p>
  );
}

const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

function Inspector({ run }: { run: Run }) {
  const base = useLoad(() => api.explain(run.id, false), run.id);
  const catalog = useLoad(api.catalog);
  const [ai, setAI] = useState<Explanation>();
  const [asking, setAsking] = useState(false);
  const m = run.minimized;
  async function ask() {
    setAsking(true);
    try {
      setAI(await api.explain(run.id, true));
    } catch (e) {
      setAI({ summary: "", findings: [], regression: [], note: message(e) });
    }
    setAsking(false);
  }
  return (
    <section className="panel" aria-labelledby="why-h">
      <header><h2 id="why-h">Why it failed</h2></header>
      <div className="body stack" style={{ gap: 20 }}>
        {base.error && <ErrorNotice>{base.error}</ErrorNotice>}
        {base.data?.findings.map((f) => (
          <div key={f.invariant} className="stack prose" style={{ gap: 2 }}>
            <code>{f.invariant}</code>
            <p>{f.likely_cause}</p>
            <p className="muted small">Likely cause, inferred from the trace. <a href={`#seq-${f.evidence.at(-1)}`}>Show evidence</a></p>
          </div>
        ))}
        {m && (
          <div className="stack" style={{ gap: 8 }}>
            <h2>{m.complete ? "Smallest sequence that still fails" : "Smaller sequence that still fails"}</h2>
            <PlanSteps plan={m.plan} />
            <p className="muted small">
              {m.deliveries} of {m.original_deliveries} deliveries, found with {m.runs} reruns on fresh state.
              {!m.complete && " The search stopped at its limit, so a shorter one may exist."}
            </p>
          </div>
        )}
        {catalog.data && catalog.data.ai.provider !== "offline" && !ai?.commentary && (
          <div><button type="button" disabled={asking} onClick={ask}>{asking ? "Asking…" : `Ask ${catalog.data.ai.provider} to explain`}</button></div>
        )}
        {ai?.commentary && (
          <div className="notice prose">
            <p>{ai.commentary.text}</p>
            <p className="muted small">AI commentary by {ai.commentary.provider} {ai.commentary.model}, citing trace steps {ai.commentary.evidence.join(", ")}. It does not affect the verdict.</p>
          </div>
        )}
        {ai?.note && <p className="muted">{ai.note}</p>}
      </div>
    </section>
  );
}

function Actions({ run }: { run: Run }) {
  const router = useRouter();
  const catalog = useLoad(api.catalog);
  const [target, setTarget] = useState(run.target.name);
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  async function replay(minimized: boolean) {
    setBusy(true);
    try {
      router.push(`/runs/${(await api.replay(run.id, target, minimized)).id}`);
    } catch (e) {
      setError(message(e));
      setBusy(false);
    }
  }
  const file = (format: string) => `/api/runs/${run.id}/report?format=${format}`;
  return (
    <section className="panel" aria-labelledby="replay-h">
      <header><h2 id="replay-h">Replay and export</h2></header>
      <div className="body stack">
        <div className="row" style={{ alignItems: "end" }}>
          <label className="field">Target
            <select value={target} onChange={(e) => setTarget(e.target.value)}>
              {(catalog.data?.targets ?? [run.target]).map((t) => <option key={t.name}>{t.name}</option>)}
            </select>
          </label>
          <button type="button" className="primary" disabled={busy} onClick={() => replay(false)}>Replay this run</button>
          {run.minimized && <button type="button" disabled={busy} onClick={() => replay(true)}>Replay smallest sequence</button>}
        </div>
        {error && <ErrorNotice>{error}</ErrorNotice>}
        <div className="row">
          <a href={file("bundle")} download>Replay bundle</a>
          {run.minimized && <a href={file("minimized")} download>Smallest bundle</a>}
          <a href={file("junit")} download>JUnit XML</a>
          <a href={file("json")} download>Full JSON</a>
        </div>
        <div>
          <p className="muted small">Run the bundle in CI. The command exits with 1 when an invariant is violated.</p>
          <pre className="command" tabIndex={0}>quirkettle replay --bundle {run.plan.name}-{run.target.name}.bundle.json --target {target} --junit report.xml</pre>
        </div>
      </div>
    </section>
  );
}

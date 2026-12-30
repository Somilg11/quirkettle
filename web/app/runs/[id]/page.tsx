"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useState } from "react";
import { ErrorNotice, PlanSteps, SourceTag, value, VerdictBadge } from "@/components/bits";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Boundary } from "@/components/boundary";
import { Loading } from "@/components/loading";
import { names, Picker } from "@/components/picker";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { TraceView } from "@/components/trace";
import { api, message } from "@/lib/api";
import { useLoad, useRun } from "@/lib/hooks";
import { title } from "@/lib/trace";
import type { Explanation, Run } from "@/lib/types";

export default function RunPage() {
  const { id } = useParams<{ id: string }>();
  const { data: run, live, error } = useRun(id);
  const [failure, setFailure] = useState<string>();
  if (error && !run) return <div className="grid gap-2"><ErrorNotice>{error}</ErrorNotice><p><Link className="link" href="/runs">Back to runs</Link></p></div>;
  if (!run) return <Loading label="Loading run" shape="run" />;
  const done = run.state === "finished";
  const trace = run.trace ?? live;
  return (
    <div className="grid gap-3 *:min-w-0">
      <div className="grid gap-1" aria-live="polite">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1"><h1>{title(run.plan.name)}</h1><VerdictBadge verdict={run.verdict} state={run.state} /></div>
        <p>
          {done ? <>{capital(run.message ?? "")} against <strong>{run.target.name}</strong>.</> : <>Running against <strong>{run.target.name}</strong>…</>}
        </p>
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
          <SourceTag source={run.plan.source} />
          <span>Seed <code>{run.plan.seed}</code></span>
          {done && <span>{run.duration_ms} ms</span>}
          <span>Plan <code>{run.plan_hash.slice(0, 12)}</code></span>
        </div>
        {run.parent_id && <Replayed run={run} parent={run.parent_id} />}
        {!done && <div><Button type="button" variant="outline" onClick={() => api.cancel(run.id).catch((e) => setFailure(message(e)))}>Cancel run</Button></div>}
      </div>
      {error && <ErrorNotice>{error}</ErrorNotice>}
      {failure && <ErrorNotice>{failure}</ErrorNotice>}
      {run.delivery_errors.length > 0 && <ErrorNotice problems={run.delivery_errors}>Some deliveries did not complete:</ErrorNotice>}

      {run.assertions.length > 0 && (
        <Card role="region" aria-label="Invariants">
          <Table className="results">
            <TableHeader><TableRow><TableHead>Invariant</TableHead><TableHead>Expected</TableHead><TableHead>Observed</TableHead><TableHead>Evidence</TableHead></TableRow></TableHeader>
            <TableBody>
              {run.assertions.map((a) => (
                <TableRow key={a.invariant + (a.payment_id ?? "")} className={a.status === "fail" ? "bg-fail-bg hover:bg-fail-bg [&_[data-verdict]]:bg-card" : undefined}>
                  <TableCell><div className="flex flex-wrap items-center gap-x-2 gap-y-1"><VerdictBadge verdict={a.status} /><code>{a.invariant}{a.payment_id ? ` ${a.payment_id}` : ""}</code></div></TableCell>
                  <TableCell className="font-mono text-xs" data-label="Expected">{value(a.expected, a.invariant)}</TableCell>
                  <TableCell className="font-mono text-xs" data-label="Observed">{value(a.actual, a.invariant)}</TableCell>
                  <TableCell>{a.detail}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Card>
      )}

      {done && run.verdict === "fail" && <Boundary name="The explanation"><Inspector run={run} /></Boundary>}
      {trace && (trace.attempts.length > 0 || trace.snapshots.length > 0) && <Boundary name="The trace"><TraceView trace={trace} /></Boundary>}
      <div className="grid items-start gap-3 *:min-w-0 lg:grid-cols-2">
        <Card role="region" aria-labelledby="plan-h">
          <CardHeader><h2 id="plan-h">{done ? "Planned steps and what each one got" : "Planned steps"}</h2></CardHeader>
          <CardContent><PlanSteps plan={run.plan} attempts={done ? (run.trace?.attempts ?? []) : undefined} /></CardContent>
        </Card>
        {done && <Actions run={run} />}
      </div>
    </div>
  );
}

/** Says how a replay relates to the run it came from. */
function Replayed({ run, parent }: { run: Run; parent: string }) {
  const { data, error } = useLoad((s) => api.run(parent, s), parent);
  const link = <Link className="link" href={`/runs/${parent}`}>Replay of an earlier run</Link>;
  if (error || !data || run.state !== "finished") return <p>{link}</p>;
  const samePlan = data.plan_hash === run.plan_hash;
  const sameTarget = data.target.config_hash === run.target.config_hash;
  return (
    <p className="flex flex-wrap items-center gap-x-3 gap-y-1">
      {link}
      <span>
        {!samePlan && "This one uses the smallest failing sequence."}
        {samePlan && sameTarget && (data.outcome_digest === run.outcome_digest ? "Same logical outcome as the original." : "Different logical outcome from the original.")}
        {samePlan && !sameTarget && <>The original ran on {data.target.name}: {data.verdict}. <Link className="link" href={`/compare?a=${parent}&b=${run.id}`}>Compare them</Link></>}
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
    <Card role="region" aria-labelledby="why-h">
      <CardHeader><h2 id="why-h">Why it failed</h2></CardHeader>
      <CardContent className="grid gap-3 *:min-w-0">
        {base.error && <ErrorNotice>{base.error}</ErrorNotice>}
        <div className="grid items-start gap-3 lg:grid-cols-2">
          <div className="grid gap-2">
            {base.data?.findings.map((f) => (
              <div key={f.invariant} className="max-w-[68ch]">
                <code>{f.invariant}</code>
                <p>{f.likely_cause}</p>
                <p className="text-xs text-muted-foreground">Likely cause, inferred from the trace. <a className="link" href={`#seq-${f.evidence.at(-1)}`}>Show evidence</a></p>
              </div>
            ))}
          </div>
          {m && (
            <div className="grid gap-1">
              <h3>{m.complete ? "Smallest sequence that still fails" : "Smaller sequence that still fails"}</h3>
              <PlanSteps plan={m.plan} />
              <p className="text-xs text-muted-foreground">
                {m.deliveries} of {m.original_deliveries} deliveries, found with {m.runs} reruns on fresh state.
                {!m.complete && " The search stopped at its limit, so a shorter one may exist."}
              </p>
            </div>
          )}
        </div>
        {catalog.data && catalog.data.ai.provider !== "offline" && !ai?.commentary && (
          <Button type="button" variant="outline" size="sm" className="justify-self-start" disabled={asking} onClick={ask}>{asking ? "Asking…" : `Ask ${catalog.data.ai.provider} to explain`}</Button>
        )}
        {ai?.commentary && (
          <Alert role="status" className="bg-muted">
            <AlertDescription className="text-foreground">
              <p>{ai.commentary.text}</p>
              <p className="text-xs text-muted-foreground">AI commentary by {ai.commentary.provider} {ai.commentary.model}, citing trace steps {ai.commentary.evidence.join(", ")}. It does not affect the verdict.</p>
            </AlertDescription>
          </Alert>
        )}
        {ai?.note && <p className="text-muted-foreground">{ai.note}</p>}
      </CardContent>
    </Card>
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
    <Card role="region" aria-labelledby="replay-h">
      <CardHeader><h2 id="replay-h">Replay and export</h2></CardHeader>
      <CardContent className="grid gap-3 *:min-w-0">
        <div className="flex flex-wrap items-end gap-2">
          <Picker label="Target" value={target} onChange={setTarget} options={names(catalog.data?.targets ?? [run.target])} />
          <Button type="button" disabled={busy} onClick={() => replay(false)}>Replay this run</Button>
          {run.minimized && <Button type="button" variant="outline" disabled={busy} onClick={() => replay(true)}>Replay smallest sequence</Button>}
        </div>
        {error && <ErrorNotice>{error}</ErrorNotice>}
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <a className="link tap" href={file("bundle")} download>Replay bundle</a>
          {run.minimized && <a className="link tap" href={file("minimized")} download>Smallest bundle</a>}
          <a className="link tap" href={file("junit")} download>JUnit XML</a>
          <a className="link tap" href={file("json")} download>Full JSON</a>
        </div>
        <div>
          <p className="text-xs text-muted-foreground">Run the bundle in CI. The command exits with 1 when an invariant is violated.</p>
          <pre className="mt-1 overflow-x-auto rounded-md bg-muted px-2 py-1.5" tabIndex={0}>quirkettle replay --bundle {run.plan.name}-{run.target.name}.bundle.json --target {target} --junit report.xml</pre>
        </div>
      </CardContent>
    </Card>
  );
}

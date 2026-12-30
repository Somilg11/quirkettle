"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useState } from "react";
import { ErrorNotice, Field, PlanSteps, value, VerdictBadge } from "@/components/bits";
import { Boundary } from "@/components/boundary";
import { Loading } from "@/components/loading";
import { names, Picker } from "@/components/picker";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { api, message } from "@/lib/api";
import { useLoad, useRun } from "@/lib/hooks";
import { title } from "@/lib/trace";
import type { Run } from "@/lib/types";

export default function Page() {
  return <Suspense fallback={<Loading label="Loading" shape="list" />}><Compare /></Suspense>;
}

function Compare() {
  const router = useRouter();
  const params = useSearchParams();
  const a = useRun(params.get("a"));
  const b = useRun(params.get("b"));
  const list = useLoad(api.scenarios);
  const catalog = useLoad(api.catalog);
  const [name, setName] = useState("concurrent-duplicate-capture");
  const [left, setLeft] = useState("demo-buggy");
  const [right, setRight] = useState("demo-fixed");
  const [seed, setSeed] = useState("42");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();
  const seedOk = /^-?\d{1,15}$/.test(seed);

  async function start() {
    const s = list.data?.find((x) => x.name === name);
    if (!s) return;
    setBusy(true);
    setError(undefined);
    try {
      const [x, y] = await Promise.all([left, right].map((t) => api.start(s.yaml, t, Number(seed))));
      router.push(`/compare?a=${x?.id}&b=${y?.id}`);
    } catch (e) {
      setError(message(e));
    }
    setBusy(false);
  }

  const targets = (value: string, set: (v: string) => void, label: string) => (
    <Picker label={label} value={value} onChange={set} options={names(catalog.data?.targets ?? [])} />
  );
  const incomplete = Boolean(params.get("a")) !== Boolean(params.get("b"));
  const problem = error ?? (incomplete ? "This link names only one run. Choose a scenario and run both." : undefined) ?? list.error ?? a.error ?? b.error;
  return (
    <div className="grid gap-3 *:min-w-0">
      <h1>Compare two targets</h1>
      <div className="flex flex-wrap items-end gap-2">
        <Picker label="Scenario" value={name} options={(list.data ?? []).map((s) => ({ value: s.name, label: title(s.name) }))}
          onChange={(v) => { setName(v); setSeed(String(list.data?.find((s) => s.name === v)?.plan.seed ?? 42)); }} />
        {targets(left, setLeft, "First target")}
        {targets(right, setRight, "Second target")}
        <Field label="Seed"><Input className="w-24" inputMode="numeric" value={seed} aria-invalid={!seedOk} onChange={(e) => setSeed(e.target.value)} /></Field>
        <Button type="button" disabled={busy || !seedOk || !list.data} onClick={start}>Run both</Button>
      </div>
      {problem && <ErrorNotice>{problem}</ErrorNotice>}
      {!problem && !params.get("a") && <p className="text-muted-foreground">Both targets get the same plan and seed, each in its own empty namespace.</p>}
      {params.get("a") && !incomplete && !problem && !(a.data && b.data) && <Loading label="Loading runs" shape="list" />}
      {a.data && b.data && <Boundary name="The comparison"><Result a={a.data} b={b.data} /></Boundary>}
    </div>
  );
}

function Result({ a, b }: { a: Run; b: Run }) {
  const same = a.plan_hash === b.plan_hash;
  const head = (r: Run) => (
    <Card><CardContent className="grid gap-1">
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1"><strong>{r.target.name}</strong><VerdictBadge verdict={r.verdict} state={r.state} /></div>
      <p className="text-muted-foreground">{r.target.description}</p>
      <p className="flex flex-wrap items-center gap-x-2 gap-y-1"><Link className="link" href={`/runs/${r.id}`}>Open run</Link><span className="text-xs text-muted-foreground">{r.trace?.attempts.length ?? 0} attempts, {r.duration_ms} ms</span></p>
    </CardContent></Card>
  );
  return (
    <>
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1"><h2>{title(a.plan.name)}</h2><span className="text-xs text-muted-foreground">Seed {a.plan.seed}, {same ? <>same plan <code>{a.plan_hash.slice(0, 12)}</code></> : "different plans"}</span></div>
      {!same && <ErrorNotice>These runs used different plans, so their results are not comparable.</ErrorNotice>}
      <div className="grid gap-3 sm:grid-cols-2">{head(a)}{head(b)}</div>
      {same && a.assertions.length > 0 && b.assertions.length > 0 && (
        <Card role="region" aria-label="Invariants side by side">
          <Table className="results versus">
            <TableHeader><TableRow><TableHead>Invariant</TableHead><TableHead>Expected</TableHead><TableHead>{a.target.name}</TableHead><TableHead>{b.target.name}</TableHead></TableRow></TableHeader>
            <TableBody>
              {a.assertions.map((x, i) => {
                const y = b.assertions[i];
                return (
                  <TableRow key={x.invariant + (x.payment_id ?? "")}>
                    <TableCell><code>{x.invariant}{x.payment_id ? ` ${x.payment_id}` : ""}</code></TableCell>
                    <TableCell data-label="Expected" className="font-mono text-xs">{value(x.expected, x.invariant)}</TableCell>
                    {[x, y].map((r, j) => <TableCell key={j} data-label={(j ? b : a).target.name}>{r && <div className="flex flex-wrap items-center gap-x-2 gap-y-1"><VerdictBadge verdict={r.status} /><code>{value(r.actual, r.invariant)}</code></div>}</TableCell>)}
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </Card>
      )}
      <Card role="region" aria-labelledby="same-h">
        <CardHeader><h2 id="same-h">Deliveries sent to both</h2></CardHeader>
        <CardContent><PlanSteps plan={a.plan} /></CardContent>
      </Card>
    </>
  );
}

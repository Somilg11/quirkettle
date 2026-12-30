"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useState } from "react";
import { ErrorNotice, PlanSteps, value, VerdictBadge } from "@/components/bits";
import { api, message } from "@/lib/api";
import { useLoad, useRun } from "@/lib/hooks";
import { title } from "@/lib/trace";
import type { Run } from "@/lib/types";

export default function Page() {
  return <Suspense fallback={<p className="muted">Loading…</p>}><Compare /></Suspense>;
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
    <label className="field">{label}
      <select value={value} onChange={(e) => set(e.target.value)}>{(catalog.data?.targets ?? []).map((t) => <option key={t.name}>{t.name}</option>)}</select>
    </label>
  );
  const incomplete = Boolean(params.get("a")) !== Boolean(params.get("b"));
  const problem = error ?? (incomplete ? "This link names only one run. Choose a scenario and run both." : undefined) ?? list.error ?? a.error ?? b.error;
  return (
    <div className="stack" style={{ gap: 20 }}>
      <h1>Compare two targets</h1>
      <div className="row" style={{ alignItems: "end" }}>
        <label className="field">Scenario
          <select value={name} onChange={(e) => { setName(e.target.value); setSeed(String(list.data?.find((s) => s.name === e.target.value)?.plan.seed ?? 42)); }}>
            {(list.data ?? []).map((s) => <option key={s.name} value={s.name}>{title(s.name)}</option>)}
          </select>
        </label>
        {targets(left, setLeft, "First target")}
        {targets(right, setRight, "Second target")}
        <label className="field">Seed<input style={{ width: 100 }} inputMode="numeric" value={seed} aria-invalid={!seedOk} onChange={(e) => setSeed(e.target.value)} /></label>
        <button type="button" className="primary" disabled={busy || !seedOk || !list.data} onClick={start}>Run both</button>
      </div>
      {problem && <ErrorNotice>{problem}</ErrorNotice>}
      {!problem && !params.get("a") && <p className="muted">Both targets get the same plan and seed, each in its own empty namespace.</p>}
      {params.get("a") && !incomplete && !problem && !(a.data && b.data) && <p className="muted" role="status">Loading runs…</p>}
      {a.data && b.data && <Result a={a.data} b={b.data} />}
    </div>
  );
}

function Result({ a, b }: { a: Run; b: Run }) {
  const same = a.plan_hash === b.plan_hash;
  const head = (r: Run) => (
    <div className="panel body stack" style={{ gap: 6 }}>
      <div className="row"><strong>{r.target.name}</strong><VerdictBadge verdict={r.verdict} state={r.state} /></div>
      <p className="muted">{r.target.description}</p>
      <p className="row"><Link href={`/runs/${r.id}`}>Open run</Link><span className="muted small">{r.trace?.attempts.length ?? 0} attempts, {r.duration_ms} ms</span></p>
    </div>
  );
  return (
    <>
      <div className="row"><h2>{title(a.plan.name)}</h2><span className="muted small">Seed {a.plan.seed}, {same ? <>same plan <code>{a.plan_hash.slice(0, 12)}</code></> : "different plans"}</span></div>
      {!same && <ErrorNotice>These runs used different plans, so their results are not comparable.</ErrorNotice>}
      <div className="pair">{head(a)}{head(b)}</div>
      {same && a.assertions.length > 0 && b.assertions.length > 0 && (
        <section className="panel scroll" aria-label="Invariants side by side" tabIndex={0}>
          <table className="checks" style={{ minWidth: 560 }}>
            <thead><tr><th>Invariant</th><th>Expected</th><th>{a.target.name}</th><th>{b.target.name}</th></tr></thead>
            <tbody>
              {a.assertions.map((x, i) => {
                const y = b.assertions[i];
                return (
                  <tr key={x.invariant + (x.payment_id ?? "")}>
                    <td><code>{x.invariant}{x.payment_id ? ` ${x.payment_id}` : ""}</code></td>
                    <td className="mono">{value(x.expected, x.invariant)}</td>
                    {[x, y].map((r, j) => <td key={j}>{r && <div className="row"><VerdictBadge verdict={r.status} /><code>{value(r.actual, r.invariant)}</code></div>}</td>)}
                  </tr>
                );
              })}
            </tbody>
          </table>
        </section>
      )}
      <section className="panel" aria-labelledby="same-h">
        <header><h2 id="same-h">Deliveries sent to both</h2></header>
        <div className="body"><PlanSteps plan={a.plan} /></div>
      </section>
    </>
  );
}

"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";
import { ErrorNotice, PlanSteps, SourceTag, value } from "@/components/bits";
import { api, ApiError, message } from "@/lib/api";
import { useLoad } from "@/lib/hooks";
import { asUserSource, title } from "@/lib/trace";
import type { Plan } from "@/lib/types";

interface Draft {
  yaml: string;
  plan: Plan;
  notes: string[];
  author?: string;
}

export default function Scenarios() {
  const router = useRouter();
  const list = useLoad(api.scenarios);
  const catalog = useLoad(api.catalog);
  const [draft, setDraft] = useState<Draft>();
  const [edited, setEdited] = useState<string>();
  const [invalid, setInvalid] = useState<{ message: string; problems: string[] }>();
  const [checking, setChecking] = useState(false);
  const [query, setQuery] = useState("");
  const [idea, setIdea] = useState("");
  const [busy, setBusy] = useState<"suggest" | "run">();
  const [error, setError] = useState<string>();
  const [target, setTarget] = useState("demo-buggy");
  const [seed, setSeed] = useState<string>();

  const first = list.data?.[0];
  const current: Draft | undefined = draft ?? (first && { yaml: first.yaml, plan: first.plan, notes: [] });
  const seedText = seed ?? String(current?.plan.seed ?? "");
  const seedOk = /^-?\d{1,15}$/.test(seedText);

  // Check edits against the real compiler shortly after typing stops.
  useEffect(() => {
    if (edited === undefined) return;
    const c = new AbortController();
    const timer = setTimeout(async () => {
      try {
        const { plan } = await api.validate(edited, c.signal);
        setDraft({ yaml: edited, plan, notes: [] });
        setInvalid(undefined);
      } catch (e) {
        if (c.signal.aborted) return;
        setInvalid({ message: message(e), problems: e instanceof ApiError ? e.problems : [] });
      }
      setChecking(false);
    }, 350);
    return () => {
      clearTimeout(timer);
      c.abort();
    };
  }, [edited]);

  function open(d: Draft) {
    setDraft(d);
    setEdited(undefined);
    setInvalid(undefined);
    setChecking(false);
    setSeed(undefined);
    setError(undefined);
  }

  async function suggest(e: FormEvent) {
    e.preventDefault();
    setBusy("suggest");
    setError(undefined);
    try {
      const s = await api.suggest(idea);
      open({ yaml: s.yaml, plan: s.plan, notes: s.notes, author: s.model ? `${s.provider} ${s.model}` : s.provider });
    } catch (err) {
      setError(message(err));
    }
    setBusy(undefined);
  }

  async function run(both: boolean) {
    if (!current) return;
    setBusy("run");
    setError(undefined);
    try {
      if (both) {
        const [a, b] = await Promise.all(["demo-buggy", "demo-fixed"].map((t) => api.start(current.yaml, t, Number(seedText))));
        router.push(`/compare?a=${a?.id}&b=${b?.id}`);
      } else {
        const { id } = await api.start(current.yaml, target, Number(seedText));
        router.push(`/runs/${id}`);
      }
    } catch (err) {
      setError(message(err));
      setBusy(undefined);
    }
  }

  const matches = list.data?.filter((s) => `${s.name} ${s.plan.description}`.toLowerCase().includes(query.trim().toLowerCase())) ?? [];
  const ai = catalog.data?.ai;
  const runnable = current && !invalid && !checking && seedOk && !busy;

  return (
    <>
      <h1 className="skip">Scenarios</h1>
      <section className="author" aria-label="Describe a failure">
        <label htmlFor="idea">What could go wrong with your webhooks?</label>
        <form onSubmit={suggest}>
          <input id="idea" value={idea} onChange={(e) => setIdea(e.target.value)} minLength={5} maxLength={500} required
            placeholder="What if capture arrives before authorization and the gateway retries twice?" />
          <button className="primary" disabled={!!busy}>{busy === "suggest" ? "Drafting…" : "Draft scenario"}</button>
        </form>
        {ai && (
          <p className="muted small">
            {ai.provider === "offline"
              ? "No AI key is set, so a keyword composer drafts the scenario. You review it before anything runs."
              : `${ai.provider} ${ai.model} drafts the scenario. You review it before anything runs.`}
          </p>
        )}
      </section>
      {error && <div style={{ marginBottom: 16 }}><ErrorNotice>{error}</ErrorNotice></div>}
      {list.error && <ErrorNotice>{list.error}</ErrorNotice>}
      {!list.error && !current && <p className="muted" role="status">Loading scenarios…</p>}
      {current && (
        <div className="workbench">
          <section aria-label="Curated scenarios">
            <input type="search" style={{ width: "100%" }} aria-label="Search curated scenarios" placeholder="Search curated scenarios" value={query} onChange={(e) => setQuery(e.target.value)} />
            <ul className="picker">
              {matches.map((s) => (
                <li key={s.name}>
                  <button type="button" aria-pressed={current.plan.source === "curated" && current.plan.name === s.name} onClick={() => open({ yaml: s.yaml, plan: s.plan, notes: [] })}>
                    {title(s.name)}
                  </button>
                </li>
              ))}
            </ul>
            {matches.length === 0 && <p className="muted small" style={{ padding: 10 }}>No scenario matches.</p>}
          </section>

          <section className="panel" aria-labelledby="scenario-h">
            <div className="body stack" style={{ gap: 20 }}>
              <div className="stack" style={{ gap: 6 }}>
                <div className="row">
                  <h2 id="scenario-h" style={{ fontSize: 18, overflowWrap: "anywhere" }}>{title(current.plan.name)}</h2>
                  <SourceTag source={current.plan.source} />
                </div>
                <p className="prose">{current.plan.description}</p>
              </div>
              {current.author && (
                <div className="notice" role="status">
                  Draft by {current.author}. Nothing has been sent yet; check the steps, then run it.
                  {current.notes.length > 0 && <ul>{current.notes.map((n) => <li key={n}>{n}</li>)}</ul>}
                </div>
              )}
              <div className="stack" style={{ gap: 8 }}>
                <h2>Deliveries</h2>
                <PlanSteps plan={current.plan} />
              </div>
              <div className="stack" style={{ gap: 4 }}>
                <h2>Must hold afterwards</h2>
                <ul>
                  {current.plan.assertions.map((a) => (
                    <li className="row" key={a.invariant + (a.payment_id ?? "")}>
                      <code>{a.invariant}{a.payment_id ? ` ${a.payment_id}` : ""}</code>
                      <code className="muted">= {value(a.expected, a.invariant)}</code>
                    </li>
                  ))}
                </ul>
              </div>
              <details>
                <summary style={{ cursor: "pointer", fontWeight: 500 }}>Edit as YAML</summary>
                <textarea className="mono" style={{ marginTop: 8 }} rows={18} spellCheck={false} aria-label="Scenario YAML" aria-invalid={!!invalid}
                  value={edited ?? current.yaml} onChange={(e) => { setChecking(true); setEdited(asUserSource(e.target.value)); }} />
              </details>
              {invalid && <ErrorNotice problems={invalid.problems}>{invalid.message}</ErrorNotice>}
            </div>
            <div className="runbar">
              <label className="field">Target
                <select value={target} onChange={(e) => setTarget(e.target.value)}>
                  {(catalog.data?.targets ?? []).map((t) => <option key={t.name} value={t.name}>{t.name}</option>)}
                </select>
              </label>
              <label className="field">Seed
                <input inputMode="numeric" value={seedText} aria-invalid={!seedOk} onChange={(e) => setSeed(e.target.value)} />
              </label>
              <button type="button" className="primary" disabled={!runnable} onClick={() => run(false)}>{busy === "run" ? "Starting…" : "Run scenario"}</button>
              <button type="button" disabled={!runnable} onClick={() => run(true)}>Compare buggy and fixed</button>
            </div>
          </section>
        </div>
      )}
    </>
  );
}

"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState, type FormEvent } from "react";
import { ErrorNotice, Field, PlanSteps, SourceTag, value } from "@/components/bits";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Loading } from "@/components/loading";
import { names, Picker } from "@/components/picker";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter, CardHeader } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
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

export default function Page() {
  return <Suspense fallback={<Loading label="Loading scenarios" shape="scenarios" />}><Scenarios /></Suspense>;
}

function Scenarios() {
  // Links can open one scenario or prefill a sentence. Neither sends anything.
  const params = useSearchParams();
  const router = useRouter();
  const list = useLoad(api.scenarios);
  const catalog = useLoad(api.catalog);
  const [draft, setDraft] = useState<Draft>();
  const [edited, setEdited] = useState<string>();
  const [invalid, setInvalid] = useState<{ message: string; problems: string[] }>();
  const [checking, setChecking] = useState(false);
  const [query, setQuery] = useState("");
  const [idea, setIdea] = useState((params.get("idea") ?? "").slice(0, 500));
  const [busy, setBusy] = useState<"suggest" | "run">();
  const [error, setError] = useState<string>();
  const [target, setTarget] = useState("demo-buggy");
  const [seed, setSeed] = useState<string>();

  const first = list.data?.find((s) => s.name === params.get("scenario")) ?? list.data?.[0];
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
    <div className="grid gap-3">
      <h1 className="sr-only">Scenarios</h1>
      <section aria-label="Describe a failure">
        <form onSubmit={suggest} className="grid gap-1">
          <Label htmlFor="idea">What could go wrong with your webhooks?</Label>
          <div className="flex gap-2 max-sm:flex-col">
            <Input id="idea" className="h-9 text-ellipsis" value={idea} onChange={(e) => setIdea(e.target.value)} minLength={5} maxLength={500} required
              placeholder="What if capture arrives before authorization and the gateway retries twice?" />
            <Button className="h-9" disabled={!!busy}>{busy === "suggest" ? "Drafting…" : "Draft scenario"}</Button>
          </div>
          {ai && (
            <p className="text-xs text-muted-foreground">
              {ai.provider === "offline"
                ? "No AI key is set, so a keyword composer drafts the scenario. You review it before anything runs."
                : `${ai.provider} ${ai.model} drafts the scenario. You review it before anything runs.`}
            </p>
          )}
        </form>
      </section>
      {error && <ErrorNotice>{error}</ErrorNotice>}
      {list.error && <ErrorNotice>{list.error}</ErrorNotice>}
      {!list.error && !current && <Loading label="Loading scenarios" shape="scenarios" />}
      {current && (
        <div className="grid items-start gap-3 md:grid-cols-[230px_minmax(0,1fr)]">
          <Card role="region" aria-label="Curated scenarios" className="p-1.5">
            <Input type="search" className="h-7" aria-label="Search curated scenarios" placeholder="Search curated scenarios" value={query} onChange={(e) => setQuery(e.target.value)} />
            <ul className="mt-1.5 grid gap-px">
              {matches.map((s) => (
                <li key={s.name}>
                  <Button variant="ghost" size="sm" className="w-full justify-start font-normal transition-none aria-pressed:bg-accent aria-pressed:font-medium aria-pressed:text-accent-foreground max-md:h-8"
                    type="button" aria-pressed={current.plan.source === "curated" && current.plan.name === s.name} onClick={() => open({ yaml: s.yaml, plan: s.plan, notes: [] })}>
                    {title(s.name)}
                  </Button>
                </li>
              ))}
            </ul>
            {matches.length === 0 && <p className="p-2 text-muted-foreground">No scenario matches.</p>}
          </Card>

          <Card role="region" aria-labelledby="scenario-h">
            <CardHeader>
              <div className="flex flex-wrap items-center gap-2">
                <h2 id="scenario-h" className="text-lg break-words">{title(current.plan.name)}</h2>
                <SourceTag source={current.plan.source} />
              </div>
              <p className="max-w-[80ch] text-muted-foreground">{current.plan.description}</p>
            </CardHeader>
            <CardContent className="grid gap-3 *:min-w-0">
              {current.author && (
                <Alert role="status" className="bg-muted">
                  <AlertDescription className="text-foreground">
                    <p>Draft by {current.author}. Nothing has been sent yet; check the steps, then run it.</p>
                    {current.notes.length > 0 && <ul className="list-disc pl-4">{current.notes.map((n) => <li key={n}>{n}</li>)}</ul>}
                  </AlertDescription>
                </Alert>
              )}
              <div className="grid gap-3 lg:grid-cols-[3fr_2fr]">
                <div>
                  <h3 className="mb-1">Deliveries</h3>
                  <PlanSteps plan={current.plan} />
                </div>
                <div>
                  <h3 className="mb-1">Must hold afterwards</h3>
                  <ul>
                    {current.plan.assertions.map((a) => (
                      <li className="flex min-h-[22px] flex-wrap items-center gap-x-2" key={a.invariant + (a.payment_id ?? "")}>
                        <code>{a.invariant}{a.payment_id ? ` ${a.payment_id}` : ""}</code>
                        <code className="text-muted-foreground">= {value(a.expected, a.invariant)}</code>
                      </li>
                    ))}
                  </ul>
                </div>
              </div>
              <details>
                <summary className="font-medium max-md:py-2">Edit as YAML</summary>
                <Textarea className="mt-1.5 max-h-96 font-mono text-xs" spellCheck={false} aria-label="Scenario YAML" aria-invalid={!!invalid}
                  value={edited ?? current.yaml} onChange={(e) => { setChecking(true); setEdited(asUserSource(e.target.value)); }} />
              </details>
              {invalid && <ErrorNotice problems={invalid.problems}>{invalid.message}</ErrorNotice>}
            </CardContent>
            <CardFooter className="flex-wrap items-end gap-2">
              <Picker label="Target" value={target} onChange={setTarget} options={names(catalog.data?.targets ?? [])} />
              <Field label="Seed">
                <Input className="w-24" inputMode="numeric" value={seedText} aria-invalid={!seedOk} onChange={(e) => setSeed(e.target.value)} />
              </Field>
              <Button type="button" disabled={!runnable} onClick={() => run(false)}>{busy === "run" ? "Starting…" : "Run scenario"}</Button>
              <Button type="button" variant="outline" disabled={!runnable} onClick={() => run(true)}>Compare buggy and fixed</Button>
            </CardFooter>
          </Card>
        </div>
      )}
    </div>
  );
}

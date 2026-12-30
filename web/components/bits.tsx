import type { ReactNode } from "react";
import type { AssertionResult, Attempt, Plan, Source, Verdict } from "@/lib/types";
import { answer, rupees } from "@/lib/trace";

const looks: Record<Verdict, { mark: string; tone: string; label: string }> = {
  pass: { mark: "✓", tone: "pass", label: "Pass" },
  fail: { mark: "✕", tone: "fail", label: "Fail" },
  unknown: { mark: "?", tone: "warn", label: "Unknown" },
  error: { mark: "!", tone: "warn", label: "Error" },
  cancelled: { mark: "–", tone: "", label: "Cancelled" },
};

export function VerdictBadge({ verdict, state }: { verdict?: Verdict | ""; state?: string }) {
  if (!verdict) return <span className="verdict">{state === "queued" ? "Queued" : "Running"}</span>;
  const l = looks[verdict];
  return (
    <span className={`verdict ${l.tone}`}>
      <span aria-hidden="true">{l.mark}</span>
      {l.label}
    </span>
  );
}

const sources: Record<Source, string> = {
  curated: "Curated",
  user: "Edited by you",
  ai: "Proposed by AI",
  offline: "Composed offline",
};
export const SourceTag = ({ source }: { source: Source }) => <span className="tag">{sources[source]}</span>;

export function ErrorNotice({ children, problems = [] }: { children: ReactNode; problems?: string[] }) {
  return (
    <div className="notice bad" role="alert">
      {children}
      {problems.length > 0 && <ul>{problems.map((p) => <li key={p}>{p}</li>)}</ul>}
    </div>
  );
}

export function value(v: AssertionResult["actual"], invariant: string): string {
  if (v === null) return "not observed";
  if (typeof v === "number" && invariant.endsWith("_paise")) return `${v} (${rupees(v)})`;
  return String(v);
}

/** The normalized sequence. With attempts, it also shows what each step got. */
export function PlanSteps({ plan, attempts }: { plan: Plan; attempts?: Attempt[] }) {
  return (
    <ol className="plan">
      {plan.groups.map((g) => (
        <li key={g.index}>
          <div className={g.concurrent ? "together" : undefined}>
            {g.concurrent && <div className="muted small">{g.deliveries.length} released together</div>}
            {g.deliveries.map((d) => (
              <div className="line" key={d.index}>
                <span>{d.event.type}</span>
                <code className="muted">{d.event.id}</code>
                {d.event.payment_id !== plan.fixture.payment_id && <code className="muted">{d.event.payment_id}</code>}
                {d.event.refund_amount_paise ? <span className="muted small">{rupees(d.event.refund_amount_paise)}</span> : null}
                {d.delay_ms > 0 && <span className="muted small">after {d.delay_ms} ms</span>}
                {d.fault && (
                  <span className="tag fault">
                    {d.fault.replaceAll("_", " ")}
                    {(d.fault_attempts ?? 1) > 1 && ` ×${d.fault_attempts}`}
                  </span>
                )}
                {d.retries > 0 && <span className="muted small">up to {d.retries} {d.retries === 1 ? "retry" : "retries"}</span>}
                {attempts && (
                  <code className="result">
                    {attempts.filter((a) => a.delivery === d.index).map(answer).join(", then ") || "not sent"}
                  </code>
                )}
              </div>
            ))}
          </div>
        </li>
      ))}
    </ol>
  );
}

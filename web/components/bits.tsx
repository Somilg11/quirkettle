import type { ReactNode } from "react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Label } from "@/components/ui/label";
import type { AssertionResult, Attempt, Plan, Source, Verdict } from "@/lib/types";
import { answer, rupees } from "@/lib/trace";

const looks: Record<Verdict, { mark: string; tone: "pass" | "fail" | "warn" | "secondary"; label: string }> = {
  pass: { mark: "✓", tone: "pass", label: "Pass" },
  fail: { mark: "✕", tone: "fail", label: "Fail" },
  unknown: { mark: "?", tone: "warn", label: "Unknown" },
  error: { mark: "!", tone: "warn", label: "Error" },
  cancelled: { mark: "■", tone: "secondary", label: "Cancelled" },
};

export function VerdictBadge({ verdict, state }: { verdict?: Verdict | ""; state?: string }) {
  if (!verdict) return <Badge variant="secondary" data-verdict="">{state === "queued" ? "Queued" : "Running"}</Badge>;
  const l = looks[verdict];
  return (
    <Badge variant={l.tone} data-verdict={verdict} className="font-semibold">
      <span aria-hidden="true">{l.mark}</span>
      {l.label}
    </Badge>
  );
}

const sources: Record<Source, string> = {
  curated: "Curated",
  user: "Edited by you",
  ai: "Proposed by AI",
  offline: "Composed offline",
};
export const SourceTag = ({ source }: { source: Source }) => <Tag>{sources[source]}</Tag>;
export const Tag = ({ children }: { children: ReactNode }) => <Badge variant="outline" className="font-normal text-muted-foreground">{children}</Badge>;
export const FaultTag = ({ children }: { children: ReactNode }) => <Badge variant="warn" className="font-normal">{children}</Badge>;

export function ErrorNotice({ children, problems = [] }: { children: ReactNode; problems?: string[] }) {
  // With a single problem, the message already is that problem.
  const list = problems.length === 1 && String(children).includes(problems[0] ?? "") ? [] : problems;
  return (
    <Alert variant="destructive">
      <AlertDescription>
        <p>{children}</p>
        {list.length > 0 && <ul className="list-disc pl-4">{list.map((p) => <li key={p}>{p}</li>)}</ul>}
      </AlertDescription>
    </Alert>
  );
}

export const Field = ({ label, children }: { label: string; children: ReactNode }) => (
  <Label className="grid gap-1">{label}{children}</Label>
);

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
            {g.concurrent && <div className="text-xs text-muted-foreground">{g.deliveries.length} released together</div>}
            {g.deliveries.map((d) => (
              <div className="line" key={d.index}>
                <span>{d.event.type}</span>
                <code className="text-muted-foreground">{d.event.id}</code>
                {d.event.payment_id !== plan.fixture.payment_id && <code className="text-muted-foreground">{d.event.payment_id}</code>}
                {d.event.refund_amount_paise ? <span className="text-xs text-muted-foreground">{rupees(d.event.refund_amount_paise)}</span> : null}
                {d.delay_ms > 0 && <span className="text-xs text-muted-foreground">after {d.delay_ms} ms</span>}
                {d.fault && (
                  <FaultTag>
                    {d.fault.replaceAll("_", " ")}
                    {(d.fault_attempts ?? 1) > 1 && ` ×${d.fault_attempts}`}
                  </FaultTag>
                )}
                {d.retries > 0 && <span className="text-xs text-muted-foreground">up to {d.retries} {d.retries === 1 ? "retry" : "retries"}</span>}
                {attempts && (
                  <code className="sm:ml-auto">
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

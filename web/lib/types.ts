// Shapes returned by the Go API. Keep in step with internal/engine and friends.
export type Verdict = "pass" | "fail" | "unknown" | "error" | "cancelled";
export type Source = "curated" | "user" | "ai" | "offline";

export interface Target {
  name: string;
  description: string;
  fault_hooks: boolean;
  bundled: boolean;
  config_hash: string;
}

export interface WebhookEvent {
  id: string;
  type: string;
  order_id: string;
  payment_id: string;
  refund_id?: string;
  amount_paise: number;
  refund_amount_paise?: number;
}

export interface Delivery {
  index: number;
  event: WebhookEvent;
  delay_ms: number;
  fault?: string;
  fault_attempts?: number;
  retries: number;
  retry_backoff_ms: number;
}

export interface Group {
  index: number;
  concurrent: boolean;
  deliveries: Delivery[];
}

export interface PlanAssertion {
  invariant: string;
  payment_id?: string;
  expected: string | number | boolean;
}

export interface Plan {
  name: string;
  description?: string;
  source: Source;
  seed: number;
  timeout_ms: number;
  catalog_version: string;
  fixture: { order_id: string; payment_id: string; amount_paise: number; currency: string };
  groups: Group[];
  assertions: PlanAssertion[];
}

export interface State {
  orders: { id: string; status: string; amount_paise: number; currency: string }[] | null;
  payments:
    | { id: string; status: string; captured_paise: number | null; refunded_paise: number | null }[]
    | null;
  fulfillments: { order_id: string; trigger_event_id: string }[] | null;
}

export interface Attempt {
  seq: number;
  group: number;
  delivery: number;
  number: number;
  concurrent: boolean;
  event_id: string;
  event_type: string;
  fault?: string;
  signature: "valid" | "tampered" | "missing";
  started_us: number;
  finished_us: number;
  outcome: "response" | "timeout" | "connection_error" | "cancelled";
  status?: number;
  hidden_status?: number;
  response?: string;
  error?: string;
  body_sha256: string;
  payload: unknown;
}

export interface Snapshot {
  seq: number;
  group: number;
  label: string;
  at_us: number;
  state: State | null;
  error?: string;
}

export interface AssertionResult {
  invariant: string;
  payment_id?: string;
  expected: string | number | boolean;
  actual: string | number | boolean | null;
  status: "pass" | "fail" | "unknown";
  detail: string;
  evidence: number[];
}

export interface Trace {
  attempts: Attempt[];
  snapshots: Snapshot[];
}

export interface Run {
  id: string;
  parent_id?: string;
  state: "queued" | "running" | "finished";
  target: Target;
  plan: Plan;
  plan_hash: string;
  created_at: string;
  duration_ms: number;
  verdict?: Verdict;
  failure_class?: string;
  message?: string;
  delivery_errors: string[];
  outcome_digest?: string;
  assertions: AssertionResult[];
  trace: Trace | null;
  minimized?: {
    plan: Plan;
    plan_hash: string;
    original_deliveries: number;
    deliveries: number;
    runs: number;
    complete: boolean;
  };
}

export interface RunSummary {
  id: string;
  parent_id?: string;
  state: Run["state"];
  scenario: string;
  source: Source;
  seed: number;
  target: string;
  verdict: Verdict | "";
  failure_class: string;
  message: string;
  created_at: string;
  duration_ms: number;
}

export interface CuratedScenario {
  name: string;
  yaml: string;
  plan: Plan;
}

export interface Catalog {
  version: string;
  targets: Target[];
  ai: { provider: string; model: string };
}

export interface Suggestion {
  source: Source;
  provider: string;
  model?: string;
  notes: string[];
  attempts: number;
  yaml: string;
  plan: Plan;
}

export interface Explanation {
  summary: string;
  findings: { invariant: string; observed: string; likely_cause: string; evidence: number[] }[];
  regression: string[];
  commentary?: { provider: string; model: string; text: string; evidence: number[] };
  note?: string;
}

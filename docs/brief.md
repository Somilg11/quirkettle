# Quirkettle

**Payment integration chaos testing, powered by AI and verified by code.**

Quirkettle is a developer tool that finds correctness bugs in merchant payment backends before production. Instead of simply sending webhooks or monitoring outages, it generates reproducible payment-event sequences, injects failures, observes the merchant application's actual state and verifies business invariants. It gives developers a failing trace they can replay locally and in CI.

> Status: this document is the implementation brief for a new project, not a claim that anything is already implemented or deployed. Build this independently from scratch. Earlier payment-recovery projects are background domain knowledge, not this project's code or evidence.

## 1. Problem and product

Payment gateways deliver asynchronous events. A real integration can receive duplicate events, delayed or reordered notifications, an invalid signature, a response timeout after committing an order, or a refund event during another operation. A HTTP 200 alone cannot establish correctness: a backend might acknowledge an event and still fulfill twice.

Razorpay offers test-mode payments, webhook testing and replay. Quirkettle complements these with **systematic fault scenarios, verified merchant-side state, reproducible failures and automated CI assertions**. It does not claim that Razorpay lacks internal testing tools.

### Example user workflow

1. Developer registers their own disposable staging endpoint and an explicit read-only test-state adapter. Or start with the bundled demo merchant.
2. Choose a payment lifecycle scenario, for example: order paid, duplicated captured event, then an older authorization event.
3. The runner creates isolated test IDs, delivers the exact scheduled/signed HTTP requests, and reads authoritative test state.
4. Quirkettle verifies that fulfillment occurred once, paid state never regressed and amount is correct.
5. On failure, show the observed vs expected state, minimal replayable sequence and suggested regression test. Fix the backend and run exactly the same seed again.
6. Export a report or run the suite from GitHub Actions; nonzero exit code on failed assertions so regressions prevent a merge.

## 2. MVP scope and product promise

Build a complete, runnable vertical slice rather than disconnected mocks.

- Local demo merchant backend with two deliberately labelled modes: buggy and corrected. Both use real request handling and persisted test state; no hardcoded test results.
- Razorpay-flavored event catalog, versioned fixtures based on official public docs, signatures over raw request bytes with HMAC-SHA256, stable event IDs, configurable synthetic timestamps.
- Deterministic scenario runner: serial events, concurrent delivery groups, duplicates, reordering, delay, invalid signature, simulated timeout/connection failure, cancellation and replay.
- State observation adapter: scoped, read-only snapshot of orders, payments, refunds and observable fulfillment effects. Demonstrate real state assertions through the demo service; for arbitrary backends, require the developer to supply an adapter or clearly report UNKNOWN.
- AI scenario author: converts a plain-language failure hypothesis to a bounded, structured scenario; validates against the same catalog and rules; no arbitrary code, no direct payment operations. Human reviews before execution.
- API and Go CLI (`quirkettle run`, `quirkettle replay`, `quirkettle explain`); a small interactive Next.js dashboard showing scenarios, events, results and CI artifacts.
- Reports include JSON, JUnit XML and seed/replay bundle.

Out of scope for MVP: production payment processing, automatic retries of real charges, actual refunds, fraud scoring, financial advice, broad observability suite, paid auth/payment infrastructure, proprietary merchant data, generic arbitrary-code execution, autonomous changes to external repos, and an elaborate marketing website.

## 3. Technical architecture

Prefer a small monorepo with a Go core, TypeScript frontend and minimal dependencies:

```text
quirkettle/
  README.md
  docs/architecture.md
  docs/scenario-format.md
  docs/threat-model.md
  docs/evaluation.md
  cmd/quirkettle/       # CLI
  cmd/api/              # local API + SSE (optional)
  internal/catalog/     # typed event fixtures, lifecycle rules, signatures
  internal/scenario/    # schema, normalization, bounded compiler
  internal/runner/      # scheduling, delivery, concurrency, timeouts, replays
  internal/observe/     # read-only adapter contract
  internal/assert/      # invariants and result classifications
  internal/store/       # SQLite run metadata, traces, results
  internal/ai/          # provider interface + structured scenario proposal
  internal/report/      # JSON, JUnit XML, minimized replay bundle
  demo/merchant/        # real test-only fixture backend with buggy/fixed modes
  scenarios/            # curated versioned YAML or JSON scenarios
  web/                  # Next.js, React, TypeScript
  tests/integration/
  .github/workflows/ci.yml
  docker-compose.yml
  Makefile
  .env.example
```

Start with Go standard library where practical, SQLite for durable run metadata, HTTP/JSON for local APIs, and a supported Go SQLite driver. Use Go race detector and context cancellation. React/Next.js can use the API or polling initially; SSE for event progress if useful. Do not start with Redis/Kafka/Kubernetes or mandatory cloud accounts. Add dependencies only when justified. Pin versions and commit lockfiles; choose actual stable tool versions available in the environment.

```text
CLI / UI
   -> scenario author (manual or AI proposal)
   -> strict parser + catalog validation + bounded plan
   -> deterministic scheduler -> fault injector -> authorized fixture/staging target
   -> read-only state adapter -> invariant evaluator
   -> persisted trace + report -> CI exit code / reproducible regression
```

Avoid a false claim of exactly-once network delivery. The target should provide **effectively-once business effects**, even under at-least-once delivery.

## 4. Scenario contract

A scenario is data, not executable code. Version the format. Enforce limits on events, total payload bytes, runtime, concurrency, delays and retries. Seeded schedule and event IDs must be replayable. Validate transition compatibility while allowing deliberate transport-level reorder. Record source (curated / AI / user), catalog version, seed, target configuration hash and normalized plan.

Illustrative YAML:

```yaml
version: 1
name: duplicate-capture-and-late-authorization
seed: 42
fixture:
  order_id: order_demo_01
  payment_id: pay_demo_01
  amount_paise: 125000
  currency: INR
steps:
  - event: payment.authorized
    id: event_auth_01
  - parallel:
      - event: payment.captured
        id: event_cap_01
      - event: payment.captured
        id: event_cap_01
  - event: payment.authorized
    id: event_auth_01
    delay_ms: 40
assert:
  - invariant: order_status
    expected: paid
  - invariant: fulfillment_count
    expected: 1
  - invariant: captured_amount_paise
    expected: 125000
```

This is illustrative, not a real Razorpay payload. Keep event names/payload structure accurate against docs, and label synthetic IDs. The same logical event ID stays stable across duplicates; a different real payment ID is not a duplicate. Event time and delivery order are independent.

### Minimum curated scenarios

| Scenario | Correctness property |
|---|---|
| Normal authorization/capture/order-paid sequence | Order and amount match; one fulfillment |
| Exact duplicate captured delivery | Same event ID produces one effect |
| Concurrent duplicate request | Concurrent processing cannot create two effects |
| Captured before authorized | Late older event must not regress paid state |
| Timeout after commit then retry | Repeated event must not fulfill twice |
| Tampered signature | Rejected; no order/payment/fulfillment mutation |
| Payment failed then successful separate payment on same order | Correct state; no multiple fulfillment |
| Partial and duplicate refund event | No double refund accounting; total stays within captured amount |
| Storage unavailable and retry | No false acknowledgment; deterministic recovery |
| Unknown or unsupported event | Safe documented handling; no incorrect transition |

Real time may affect system behavior: where necessary, capture the realized scheduling/timing and explicit barriers; reproducibility claims should state what is controlled, not promise identical OS thread timing. A seed and ordered logical schedule are necessary but not sufficient for exact nondeterministic replay.

## 5. The correctness oracle

Do not grade success from status codes or an LLM explanation. Assert actual application state via a documented test-state observation endpoint or test adapter. Use disposable synthetic data and namespaces per run.

- One order fulfillment per successful order.
- Duplicate event IDs do not create duplicate effects.
- A late event cannot regress a terminal state.
- Captured amount and currency match the fixture; use integer minor units, never floating point.
- Cumulative refunds cannot exceed captured amount; duplicate refund events count once.
- Unauthenticated/tampered requests have zero side effects.
- Acknowledgment implies either durable event acceptance or documented rejection; retries after uncertain outcomes remain safe.
- Missing or unreadable state means UNKNOWN/ERROR, never PASS.
- Separate delivery error, invariant failure, timeout, invalid scenario, unsupported assertion and infrastructure error. No false pass and no partial success presented as full coverage.

Use simple independent reference models and explicit expected-state fixtures. Assertions should show expected vs actual. Include a reproducible minimal failing subsequence where safe (e.g. remove irrelevant steps and rerun against fresh isolated fixture state, preserving validity and limits).

## 6. AI functionality

AI is useful for scenario creation and developer-facing explanation, not correctness authority.

- Provide a provider abstraction for Gemini/Groq or another user-supplied API key, plus offline deterministic sample suggestions. No paid services required for baseline execution.
- Prompt only with official event catalog, allowed invariants, developer-supplied test contract and sanitized trace. Describe possible corner cases; return structured JSON matching a finite scenario schema.
- Reject malformed or off-catalog output; enforce resource budgets, signatures, synthetic IDs, allowed routes and permitted target. Model may not issue requests, execute shell commands or invent observed results.
- Preview a generated scenario before running. Show the difference between AI-proposed steps and deterministic execution results.
- Explain observed invariant failures only from trace evidence. If generating a regression-test snippet, label it a draft; export the actual replay scenario as the authoritative test. Never auto-apply code changes.
- Evaluate AI on held-out seeded hypotheses: measure valid-schema rate, unique scenarios, invariant failures discovered on deliberately buggy fixture, false positives on corrected fixture, and reproducibility. Keep curated and AI-generated scores separate; report real measured counts and limitations.

## 7. API, CLI and interface

Suggested endpoints: `POST /api/scenarios/validate`, `POST /api/scenarios/suggest`, `POST /api/runs`, `GET /api/runs/{id}`, `GET /api/runs/{id}/events`, `POST /api/runs/{id}/replay`, `GET /api/runs/{id}/report`. Make errors typed, run IDs unguessable, validate bodies and bound queues. Local unauthenticated mode binds loopback by default. Any publicly deployed demo must be restricted to bundled isolated targets and must not expose a general-purpose request proxy.

CLI target:
- `quirkettle run --scenario scenarios/duplicate-capture.yaml --target demo-fixed --seed 42 --junit report.xml`
- `quirkettle replay --bundle result.json --target demo-fixed`
- `quirkettle explain --run <id>` (offline explanations always possible; optional AI)

Frontend:
- **Scenarios:** curated cases and AI-generated plan editor; preview normalized steps/invariants.
- **Run detail:** chronological event delivery timeline, attempts, signature validity, status responses and actual-state snapshots; useful filters and search.
- **Failure inspector:** expected/actual state, violated invariant, exact event sequence and replay/export.
- **Compare:** same seed against buggy vs corrected demo targets; no fake metrics.
- Keep typography compact, neutral, responsive, accessible, and focused on a developer tool. Design UI after a functioning runner. No decorative charts with invented data.

## 8. Security and safe testing

Quirkettle is for developer-owned, explicitly authorized **test/staging systems only**. Never send to live merchant endpoints or create actual monetary operations. Use synthetic fixtures and test credentials; don't expose secrets, customer data or full tokens in traces.

- Strict target registration; local fixture targets only by default. If remote staging support is added, use explicit allowlist and opt-in, HTTPS, address/DNS validation, reject private/internal addresses when remotely hosted, disable redirects and limit response sizes. Protect against SSRF and DNS rebinding. Local demo exceptions must be explicit and not exposed on a public service.
- Separate test signing secrets from live credentials; HMAC raw bytes; redact signature/key values and sensitive payload fields in logs.
- Request timeouts, bounded parallelism, deterministic seed, context cancellation, run-size caps, backpressure and retention/pruning.
- Read-only state adapter is limited to that run's namespace. Reset creates a disposable run namespace; do not truncate a shared or real database.
- No privileged shell execution or model-controlled arbitrary URL, code, or headers. No payment/integration modifications without a human decision.
- Security tests: malformed DSL, disallowed targets, oversized events, invalid signatures, duplicate IDs, timeout/cancel behavior, path traversal, secret redaction and resource exhaustion.

## 9. Build plan for Codex / Claude Code

Implement end-to-end in phases. Inspect the repo and existing files first. Keep the work independent from previous projects. At each phase, implement, test, run the relevant checks, record verified findings and fix failures before moving on. Do not stop at skeletons or pretend incomplete features work.

1. **Engine:** create Go module, typed event catalog, schema parser, deterministic scheduler and unit tests. Validate the curated scenarios without network calls.
2. **Demo merchant:** implement genuine persisted order/payment/fulfillment state with intentionally buggy versus corrected variants. Add test-state endpoint and fresh run isolation. Implement raw HMAC verification. Unit and integration tests.
3. **Delivery and oracle:** execute HTTP sequences, delay/reorder/concurrent copies, handle timeout/retry, collect actual snapshots and assert invariants. Prove buggy fixture fails, corrected passes. Add minimized replay on fresh state.
4. **Report & CI:** persist runs/traces, JSON/JUnit export, CLI exit codes and CI workflow. Verify failure signals and replay reproducibility.
5. **AI:** implement typed provider boundary, schema validation and preview, deterministic fallback and evaluation suite. Supply optional .env values; no embedded keys.
6. **UI:** build the real dashboard against API and data. Test desktop/mobile, empty/error states, keyboard controls. Keep demo self-contained.
7. **Hardening:** validate target isolation, limits, cancellation, concurrency, logs, signatures, migrations, cleanup; run unit, integration, race, lint and build checks. Document genuine limitations.
8. **Release demo:** provide one-command setup, curated suite, usable local demo, honest scorecard, architecture diagrams, screenshots, public-facing product README and a short screen capture script. Deploy only if safe and authorized; do not submit applications on the user's behalf without separate instruction.

## 10. Definition of done

- Fresh clone has documented reproducible setup and one command to run the test suite and demo.
- At least 10 curated scenarios with real assertions; buggy fixture fails on known defects, fixed fixture passes all supported core tests; unsupported observations are not counted as passing.
- Concurrent duplicate deliveries are actually concurrent; test verifies one fulfillment under race, not just sequential duplicate handling.
- Real fixture state persists, different runs stay isolated, timeout-after-commit reproduces a safely resolved duplicate, tampered signature does not mutate anything.
- AI proposal from an input such as "What if capture arrives before authorization and the gateway retries twice?" validates, renders, executes, and has a real invariant result. Offline engine works without API keys.
- Replay same normalized bundle against fresh fixture produces consistent logical outcomes. Export JUnit and JSON. CI fails on invariant regression.
- Test reports, screenshots and evaluation claims originate from real test runs. No fake customer adoption, performance results, production deployment, or real-money savings.
- Verify `go test ./...`, race tests, integration tests, lint, frontend typecheck and build; record exact commands/results. Fix issues before final delivery. Do not weaken security/tests to get green.

## 11. Two-minute demo outline

- 0:00–0:20: show the problem: a payment event can arrive twice and the same order must not ship twice.
- 0:20–0:45: run a duplicate/concurrent event scenario on buggy merchant fixture. Inspect actual fulfillment count and failing invariant.
- 0:45–1:10: replay exact scenario on fixed fixture. Show one fulfillment and PASS, with deterministic trace.
- 1:10–1:35: ask AI to propose a late authorization/timeout scenario, review its structured plan, run it, see real verification.
- 1:35–2:00: show replay bundle, CI report and measured test summary; note use of synthetic/test-only data and any untested limitations.

## References

- Razorpay webhook overview: https://razorpay.com/docs/webhooks/
- Razorpay payment gateway testing and edge cases: https://razorpay.com/blog/payment-gateway-testing/
- Razorpay webhook delivery semantics and duplicate handling: https://razorpay.com/blog/payment-gateway-webhooks-india/
- Razorpay Go integration: https://razorpay.com/docs/payments/server-integration/go/integration-steps/
- Razorpay AI Builders: https://razorpay.com/ai-builders/

Confirm current provider documentation before implementing integration-specific behavior. This project is a fresh developer correctness-testing product; if earlier work informs design, disclose it honestly. 


# Architecture

```mermaid
flowchart LR
  A[YAML scenario] --> C
  B[AI or offline draft] --> C[Strict parser and seeded compiler]
  C --> P[Bounded plan]
  P --> R[Runner and fault injector]
  R -->|signed webhooks| M[Target]
  M -->|read-only state| O[Oracle]
  P -->|reference model| O
  O --> S[(SQLite trace)]
  S --> X[JSON, JUnit, replay bundle, dashboard]
```

| Package | Responsibility |
|---|---|
| `internal/catalog` | Event names, payload bytes, HMAC signatures |
| `internal/scenario` | Format, limits, seeded compile, reference model |
| `internal/target` | Target registry and network policy |
| `internal/runner` | Delivery, concurrency, faults, retries, snapshots |
| `internal/observe` | Read-only state contract |
| `internal/assert` | Invariants and verdicts |
| `internal/engine` | Run lifecycle, outcome digest, minimisation |
| `internal/store` | SQLite runs, evidence, migrations, pruning |
| `internal/report` | JSON, JUnit XML, replay bundles |
| `internal/ai` | Provider clients, offline composer, explanations, evaluation |
| `internal/api`, `cmd/api` | Local JSON API |
| `cmd/quirkettle` | CLI |
| `demo/merchant` | Demo merchants |
| `web` | Dashboard |

## Decisions

**Expected values come from a model, not the author.** `scenario.Expect` folds the set of events a correct merchant would apply. It shares no code with the demo merchant. If a scenario states an expected value that contradicts the model, it does not compile. This also stops an AI draft from declaring a bug to be correct.

**Concurrency is real.** Deliveries in a parallel group wait on one gate and are released together over separate connections. A test checks that their request intervals overlap.

**Timeouts are real.** For `timeout_after_commit` the target commits and then stalls until the client gives up. The state read before the retry proves the commit. If the target answers in time anyway, the run is an error, because the scenario did not test what it claims.

**Outcome digest.** Replays are compared by a hash of the verdict, assertion values and the unordered attempt outcomes of each group. Timing, namespaces and which request won a race are excluded.

**Minimisation.** After a failure, deliveries are removed one at a time. A removal is kept only if a rerun on fresh state still violates the same invariant. It is bounded to 24 reruns and 60 seconds.

## Demo merchants

All three persist to SQLite and handle real requests. None of them knows which scenario is running.

Defects in `demo-buggy`, marked in `demo/merchant/merchant.go`:

1. Logs a signature mismatch and processes the event anyway.
2. Answers 200 when a write failed.
3. Copies status from whichever event arrived last.
4. Fulfils on every `payment.captured` delivery.
5. Adds money for any `refund.*` event, including duplicates and `refund.speed_changed`.

`demo-racy` runs the correct rules without a transaction and pauses 25 ms between reading and writing, standing in for a remote call. `demo-fixed` runs the same rules inside one immediate transaction, backed by unique indexes.

# Evaluation

Measured on 30 December 2026 on an Apple M3, macOS 27.2.1, Go 1.26.0 and Node 22.21.1. All targets are the bundled demo merchants.

## Curated suite

`make suite`

| Target | Pass | Fail | Unknown or error | Invariants violated |
|---|---|---|---|---|
| `demo-fixed` | 12 | 0 | 0 | 0 of 67 |
| `demo-buggy` | 1 | 11 | 0 | 22 of 67 |

`demo-buggy` passes `normal-lifecycle`, because the plain sequence hides all of its defects. The integration test pins which invariants each scenario violates, on `demo-racy` too. That merchant fails only `concurrent-duplicate-capture`.

These defects were planted by the author of the scenarios. The table shows that the oracle detects them, not how many bugs it would find in an unknown backend. The seed of `shuffled-lifecycle` was chosen because its order exposes a defect.

## Race detection

`concurrent-duplicate-capture`, 40 separate CLI runs per target:

| Target | Failed | Passed |
|---|---|---|
| `demo-fixed` | 0 | 40 |
| `demo-buggy` | 40 | 0 |
| `demo-racy` | 40 | 0 |

`demo-racy` has a 25 ms window between check and write. A narrower window would be caught less often.

## Do the tests notice regressions?

Each change was made in a copy of the code, then `go test ./demo/merchant ./tests/integration` was run.

| Change | Result |
|---|---|
| Fixed merchant loses its transaction and unique indexes | Fails |
| Fixed merchant stops enforcing signatures | Fails |
| Fixed merchant lets status move backwards | Fails |
| Runner sends parallel groups one at a time | Fails |

## Scenario drafting

`make eval` drafts a scenario for each of 24 hypotheses in `evals/hypotheses.json` and runs each one twice on both merchants. Results: [`evals/offline-results.json`](../evals/offline-results.json).

| Offline composer | Count |
|---|---|
| Valid scenarios | 24 of 24 |
| Contains every feature the hypothesis asks for | 16 of 24 |
| Distinct scenarios | 17 |
| Fails on `demo-buggy` | 15 |
| Does not pass on `demo-fixed` | 0 |
| Same outcome when repeated | 24 of 24 |

The composer matches keywords, so it misses paraphrases such as "Postgres is unavailable" or "card is declined". The hypotheses were written after the composer and not used to tune it, but by the same author, so this is not an independent benchmark.

### Live models

One run per model on the same 24 hypotheses, on free API quotas. Answers vary between runs, so treat these as a sample. A draft that falls back to the composer counts as invalid for the model.

| | Gemini `gemini-3.5-flash-lite` |
|---|---|
| Valid scenarios | 23 of 24 |
| Valid on the first try | 20 |
| Provider refused or was unavailable | 1 (`503`) |
| Contains every feature the hypothesis asks for | 20 of 24 |
| Distinct scenarios | 23 |
| Left out at least one core check, which Quirkettle added | 23 |
| Fails on `demo-buggy` | 18 |
| Does not pass on `demo-fixed` | 0 |
| Same outcome when repeated | 23 of 23 |

Results: [`gemini-results.json`](../evals/gemini-results.json).

The models describe event sequences well but choose checks poorly. In a first probe, a concurrent duplicate capture passed on `demo-buggy` because the draft never asked for `fulfillment_count`. Quirkettle now adds the core checks that the steps call for and says so on the draft, so the failure counts above reflect the model's sequence with Quirkettle's checks.

## Checks

| Command | Result |
|---|---|
| `make go-test` (unit and integration) | Pass |
| `make go-race` | Pass |
| `make go-lint` (gofmt, vet, staticcheck 0.8.2) | Pass |
| `make web-check` (ESLint, 6 unit tests, build, typecheck) | Pass |
| `make suite` | Pass |
| `make e2e` (9 tests on desktop and mobile sizes, including export contents and AA text contrast in both themes) | 18 passed |
| `docker compose` build, start and smoke test | `demo-fixed` passes, `demo-buggy` and `demo-racy` fail on `concurrent-duplicate-capture`; runs survive an API restart |
| actionlint 1.7.12 on the CI workflow | Pass |
| Scenario parser fuzzing, 8 s, about 618,000 inputs | No crash |

Not run: the workflow on GitHub itself, and any browser other than Chrome.

## Defects found while building

- AI drafts could omit the check that mattered and so pass on a broken merchant. See "Live models".
- A single `503` or `429` from a provider dropped straight to the offline composer. Requests are now tried up to three times.
- On a retry, the fixed merchant recognised the duplicate and answered at once, so the second injected timeout never happened while the trace still showed it. The merchant now stalls in that case, and the oracle reports an error whenever an injected timeout does not occur.
- Two curated scenarios passed on the buggy merchant because they did not reach any of its defects. They were changed so that they do.

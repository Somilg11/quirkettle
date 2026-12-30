# Quirkettle

Quirkettle finds correctness bugs in payment webhook handlers before production. It delivers a planned sequence of Razorpay-shaped events (duplicated, concurrent, late, tampered, timed out), then reads your backend's real state and checks that the money and the fulfillment are right.

A `200 OK` proves nothing here. A run passes only when every invariant was observed and held.

![A failed run: one order fulfilled four times](docs/screenshots/failed-run.png)

## Start

You need Go 1.26 (Go 1.21 or later downloads it automatically), Node 22 and `make`. No account or API key is needed.

```sh
make demo        # installs, builds and serves http://127.0.0.1:3000
make -j4 check   # unit, integration, race, lint, typecheck, build, scenario suite
```

`make e2e` runs the browser tests and needs Google Chrome. If a port is taken, add for example `WEB_PORT=3100 API_PORT=8788` to any of these.

Or use Docker: `docker compose up --build`.

## Use the CLI

```sh
go build -o bin/quirkettle ./cmd/quirkettle
bin/quirkettle run --scenario scenarios/concurrent-duplicate-capture.yaml --target demo-buggy --bundle fail.json
bin/quirkettle replay --bundle fail.json --target demo-fixed --junit report.xml
bin/quirkettle suite --target demo-fixed --junit report.xml
bin/quirkettle explain --run <id>
```

| Exit code | Meaning |
|---|---|
| 0 | Every invariant was observed and held |
| 1 | An invariant was violated |
| 2 | Bad usage, scenario or bundle |
| 3 | The run could not be judged: unreadable state, failed delivery or infrastructure error |
| 130 | Cancelled |

Use the exit code to gate a merge. [The workflow](.github/workflows/ci.yml) in this repository does that.

## Targets

Three demo merchants are bundled. They share one HTTP server and one SQLite database and differ only in how they handle events.

- `demo-fixed` verifies signatures and applies each event in one transaction.
- `demo-buggy` has five deliberate defects, listed in [architecture](docs/architecture.md#demo-merchants).
- `demo-racy` handles sequential duplicates correctly but checks before it acts. Only truly concurrent delivery exposes it.

To test your own staging backend, add three routes to it and register it in a file: see [Test your own backend](docs/scenario-format.md#test-your-own-backend).

## Draft scenarios from a sentence

Type a failure such as "What if capture arrives before authorization and the gateway retries twice?" You get a scenario to review; nothing runs until you say so.

With `GEMINI_API_KEY` or `GROQ_API_KEY` in `.env`, a model writes the draft. Without a key, a deterministic keyword composer does, and it is labelled as such. Either way the draft goes through the same strict compiler, and expected values come from a reference model, never from the AI.

## Measured results

The fixed merchant passes 12 of 12 curated scenarios. The buggy one fails 11 of 12, as intended. [Evaluation](docs/evaluation.md) has the commands, the numbers and what they do not show.

## Limits

- Gemini and Groq both work live, but free quotas run out quickly. When a provider refuses, the offline composer writes the draft and the page says so.
- Razorpay itself is never contacted. Payloads follow its public docs but are synthetic and carry a subset of the documented fields.
- A seed fixes the plan, not operating system thread timing. Race results are repeatable in practice, not guaranteed.
- Only INR and full capture of the order amount are modelled.

## Documents

[Architecture](docs/architecture.md) · [Scenario format](docs/scenario-format.md) · [Threat model](docs/threat-model.md) · [Evaluation](docs/evaluation.md) · [Checklist](docs/checklist.md) · [Original brief](docs/brief.md)

The dashboard uses colour, radius and type values from Razorpay's open-source [Blade](https://github.com/razorpay/blade) design system. Quirkettle is not affiliated with or endorsed by Razorpay.

Test systems only. Never point Quirkettle at a live merchant endpoint or give it live credentials.

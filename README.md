<div align="center">

<img src="web/app/icon.svg" width="88" alt="">

# Quirkettle

**Break your payment webhooks before production does.**

[![ci](https://github.com/Somilg11/quirkettle/actions/workflows/ci.yml/badge.svg)](https://github.com/Somilg11/quirkettle/actions/workflows/ci.yml)

[Quickstart](docs/quickstart.md) · [Test your own backend](docs/your-backend.md) · [Run in CI](docs/ci.md) · [Docs for LLMs](docs/llm.md)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/landing-dark.png">
  <img src="docs/screenshots/landing.png" alt="The Quirkettle landing page">
</picture>

</div>

## What it does

Payment gateways deliver webhooks at least once and in no fixed order. A handler can work in every manual test and still ship an order twice when four copies of one event arrive together.

Quirkettle finds those bugs. It sends signed, Razorpay-style test events late, twice, out of order, all at once, forged or cut off half way. Then it reads the state your backend stored and checks that the money and the fulfillment are right.

A `200 OK` proves nothing here. A run passes only when every invariant was observed and held. State that cannot be read is `unknown`, never a pass.

![A failed run: one order was fulfilled four times](docs/screenshots/failed-run.png)

## Start

You need Go 1.26 (Go 1.21 or later downloads it automatically), Node 22 and `make`. No account or API key is needed.

```sh
git clone https://github.com/Somilg11/quirkettle.git
cd quirkettle
make demo
```

Open http://127.0.0.1:3000, press **Dashboard**, choose **Concurrent duplicate capture** and run it. If a port is taken, use `make demo WEB_PORT=3100 API_PORT=8788`.

Or use Docker: `docker compose up --build`.

## Features

| | |
|---|---|
| **Scenarios as data** | Strict YAML with a seed. The same scenario and seed always give the same plan |
| **12 curated failures** | Duplicates, reordering, overlap, forged signatures, slow answers, lost responses, failed writes and repeated refunds |
| **Real faults** | Requests truly overlap, clients truly time out, writes truly fail. If a fault did not happen, the run is an error |
| **An independent judge** | Expected values come from a reference model that shares no code with the demo backends |
| **Smallest failing sequence** | A failure is rerun with fewer deliveries until only the ones that matter are left |
| **Replay** | Send the same plan again, to the same target or to a fixed one, and compare the outcome |
| **Drafts from a sentence** | Gemini, Groq or an offline keyword composer writes a scenario for you to review |
| **Reports** | JUnit XML, JSON and replay bundles, with exit codes that CI can act on |

## A tour

### Pick or describe a failure

Choose a curated scenario, or type a sentence such as "What if capture arrives before authorization and the gateway retries twice?" You always review the steps before anything is sent.

![A drafted scenario, ready for review](docs/screenshots/draft.png)

With `GEMINI_API_KEY` or `GROQ_API_KEY` in `.env`, a model writes the draft. Without a key, a deterministic keyword composer does, and it is labelled as such. Either way the draft goes through the same strict compiler, and expected values never come from the AI.

### See what went wrong

A run page shows expected and observed values, a likely cause, the smallest failing sequence, and every delivery and state change on one time axis.

### Prove the fix

Compare sends one plan to two targets and shows the invariants side by side.

![The same plan on the buggy and the fixed merchant](docs/screenshots/compare.png)

### Read the docs, or let an agent read them

The app serves its documentation at `/docs`. The same pages are available as Markdown, with an index at `/llms.txt` and everything in one file at `/llms-full.txt`.

![The documentation](docs/screenshots/docs.png)

### On a phone, in light or dark

<img src="docs/screenshots/mobile-dark.png" width="300" alt="A run on a phone in dark mode"> <img src="docs/screenshots/mobile-landing.png" width="300" alt="The landing page on a phone">

## How it works

```mermaid
flowchart LR
  A[YAML scenario] --> C
  B[AI or offline draft] --> C[Strict parser and seeded compiler]
  C --> P[Bounded plan]
  P --> R[Runner and fault injector]
  R -->|signed webhooks| M[Your backend]
  M -->|read-only state| O[Judge]
  P -->|reference model| O
  O --> S[(SQLite trace)]
  S --> X[Dashboard, JSON, JUnit, replay bundle]
```

The core, CLI and API are Go. The dashboard is Next.js. Runs are stored in a local SQLite file that the CLI and the dashboard share. [Architecture](docs/architecture.md) explains the design decisions.

| Folder | Contents |
|---|---|
| `cmd/`, `internal/` | CLI, API and the engine behind both |
| `demo/merchant/` | The demo merchants |
| `scenarios/` | The curated scenarios |
| `web/` | Landing page, dashboard and docs site |
| `docs/` | The only copy of the documentation; the site is built from it |
| `examples/node-backend/` | A complete backend in one file that Quirkettle can test |
| `evals/` | Sentences and results used to measure scenario drafting |

## Command line

```sh
go build -o bin/quirkettle ./cmd/quirkettle
bin/quirkettle run --scenario scenarios/concurrent-duplicate-capture.yaml --target demo-buggy --bundle fail.json
bin/quirkettle replay --bundle fail.json --target demo-fixed --junit report.xml
bin/quirkettle suite --target demo-fixed --junit report.xml
```

| Exit code | Meaning |
|---|---|
| 0 | Every invariant was observed and held |
| 1 | An invariant was violated |
| 2 | Bad usage, scenario or bundle |
| 3 | The run could not be judged: unreadable state, failed delivery or infrastructure error |
| 130 | Cancelled |

All commands and flags are in [CLI](docs/cli.md). [Run in CI](docs/ci.md) has a workflow to copy.

## Targets

Three demo merchants are bundled. They share one HTTP server and one SQLite database and differ only in how they handle events.

| Target | Behaviour | Curated scenarios passed |
|---|---|---|
| `demo-fixed` | Verifies signatures and applies each event in one transaction | 12 of 12 |
| `demo-racy` | Handles duplicates in sequence, but checks before it writes. Only truly concurrent delivery exposes it | 11 of 12 |
| `demo-buggy` | Has five deliberate defects, listed in [architecture](docs/architecture.md#demo-merchants) | 1 of 12 |

The defects were planted by the author of the scenarios. These numbers show that the checks work, not how many bugs your code has. [Evaluation](docs/evaluation.md) has the commands, the AI drafting results and what they do not show.

To test your own staging backend, add three routes to it and register it in a file: see [Test your own backend](docs/your-backend.md).

## Configuration

Everything is optional. Copy `.env.example` to `.env`, which Git ignores.

| Variable | Purpose |
|---|---|
| `GEMINI_API_KEY`, `GROQ_API_KEY` | Let a model draft scenarios and comment on failures |
| `QUIRKETTLE_AI_PROVIDER`, `QUIRKETTLE_AI_MODEL` | Choose the provider and model |
| `QUIRKETTLE_TARGETS` | JSON file with your own test targets |
| `QUIRKETTLE_ALLOW_REMOTE` | Set to `1` to permit targets that are not on this machine |
| `QUIRKETTLE_SITE_URL` | Public address for canonical links, the sitemap and link previews. Read when the site is built |

## Security

**Test systems only. Never point Quirkettle at a live merchant endpoint or give it live credentials.**

- Razorpay hosts and `rzp_live` secrets are refused, and IDs must be synthetic.
- Scenarios, the API and AI drafts can only name a registered target. None of them can supply a URL.
- The API has no login. It listens on loopback, and the dashboard forwards API calls only for `localhost` and `127.0.0.1`.
- With an AI key set, your sentence is sent to that provider. Asking for AI commentary also sends event IDs, statuses and state from the run.

The [threat model](docs/threat-model.md) lists each risk, its control and the test for it, with the risks that remain.

## Development

| Command | What it does |
|---|---|
| `make -j4 check` | Go tests, race detector, lint, web checks and the scenario suite |
| `make e2e` | Browser tests on desktop and phone sizes. Needs Google Chrome |
| `make capture` | Records the demo and these screenshots |
| `make eval` | Measures scenario drafting |

Run `make e2e` on its own, not beside the other checks: its timeouts assume a machine that is not busy.

## Limits

- Only INR and full capture of the order amount are modelled.
- Payloads follow Razorpay's public docs but are synthetic and carry a subset of the documented fields. Razorpay itself is never contacted.
- A seed fixes the plan, not operating system thread timing. Race results are repeatable in practice, not guaranteed.
- Free Gemini and Groq quotas run out quickly. When a provider refuses, the offline composer writes the draft and the page says so.

## More documentation

[Dashboard](docs/dashboard.md) · [Scenario format](docs/scenario-format.md) · [HTTP API](docs/api.md) · [Architecture](docs/architecture.md) · [Evaluation](docs/evaluation.md) · [Checklist](docs/checklist.md) · [Original brief](docs/brief.md)

Built with [shadcn/ui](https://ui.shadcn.com). Some colour and type values come from Razorpay's open-source [Blade](https://github.com/razorpay/blade) design system. Quirkettle is an independent project, not affiliated with or endorsed by Razorpay.

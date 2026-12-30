# Implementation checklist

The specification is [brief.md](brief.md). A phase is ticked only after its checks ran.

- [x] 1. Engine: catalog, strict DSL, seeded compiler, reference model, unit tests
- [x] 2. Demo merchant: buggy / racy / fixed, persisted state, raw-body HMAC, isolation
- [x] 3. Delivery and oracle: faults, concurrency, snapshots, invariants, minimised replay
- [x] 4. Reports and CI: SQLite traces, JSON/JUnit/bundle, CLI exit codes, workflow
- [x] 5. AI: provider boundary, validation, offline fallback, evaluation
- [x] 6. UI: scenarios, run detail, failure inspector, compare
- [x] 7. Hardening: target policy, limits, cancellation, redaction, pruning
- [x] 8. Release: one-command setup, measured scorecard, screenshots, README

Open items, each needing something outside this workspace:

- A full Groq evaluation. A first run hit the free token quota on most hypotheses; a slower run is in progress.
- The first run of the workflow on GitHub.

## Release audit, 30 December 2026

- [x] Dashboard: failing run on `demo-buggy`, replay on `demo-fixed`, expected and observed state, JUnit and JSON contents
- [x] Docker Compose: build, start, runs on all three merchants, data kept across an API restart
- [x] Live Gemini: 24-hypothesis evaluation, and a draft and commentary through the app
- [x] Full local gate and 18 browser tests

Fixed in the audit:

- Ports were hardcoded, and a second build overwrote the running one. Both are now configurable.
- One failed poll froze a run page. Pages now keep trying, and the run list refreshes while runs are active.
- A replay did not say how it related to the original. It now does, with a link to compare.
- A compare link naming only one run showed nothing. It now explains the problem.
- On phones the observed value was off screen.
- Compose ignored the AI provider and model settings. The web container now runs without development dependencies, read-only and without capabilities.

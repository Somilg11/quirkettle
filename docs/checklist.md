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

- Groq drafts are weak: 11 of 24 valid. The cause of its `400` answers is not known.

## Release audit, 30 December 2026

- [x] Dashboard: failing run on `demo-buggy`, replay on `demo-fixed`, expected and observed state, JUnit and JSON contents
- [x] Docker Compose: build, start, runs on all three merchants, data kept across an API restart. Rebuilt with the new interface and docs; pages answer
- [x] Live Gemini and Groq: 24-hypothesis evaluation each; Gemini draft and commentary through the app
- [x] GitHub workflow: all five jobs passed on the first push, before the interface was rebuilt
- [x] Landing page at `/`, dashboard at `/dashboard`, `/runs` and `/compare`, rebuilt on shadcn/ui components
- [x] Docs at `/docs`, as Markdown and `/llms.txt`, from one copy in `docs/`; documented commands run by hand
- [x] Example Node backend passes every scenario that needs no fault hooks
- [x] Search metadata, link previews, error boundaries, loading placeholders and layouts from 320 px
- [x] Full local gate and 30 browser tests

Fixed in the audit:

- The dashboard forwarded API calls for any host name, which allowed DNS rebinding. It now does so for this machine only.
- Go 1.26.0 had known vulnerabilities in packages this code uses. The build now asks for 1.26.12.
- Ports were hardcoded, and a second build overwrote the running one. Both are now configurable.
- One failed poll froze a run page. Pages now keep trying, and the run list refreshes while runs are active.
- A replay did not say how it related to the original. It now does, with a link to compare.
- A compare link naming only one run showed nothing. It now explains the problem.
- On phones the observed value was off screen.
- Compose ignored the AI provider and model settings. The web container now runs without development dependencies, read-only and without capabilities.

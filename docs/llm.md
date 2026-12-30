# Use with an LLM

This page is written for coding agents such as Claude Code, Cursor or Copilot. While the dashboard is running, an agent can read:

| URL | Content |
|---|---|
| `/llms.txt` | An index of the docs |
| `/llms-full.txt` | Every page in one file |
| `/docs/<page>.md` | One page as Markdown |

An agent working in the repository can read the same files in `docs/`.

## Prompt to paste

```text
Read http://127.0.0.1:3000/llms-full.txt. Then test the webhook handler in this
repository with Quirkettle: add the three test routes to the test build only,
register the target, run the suite, and fix what fails. Do not change scenarios
or expected values to make a run pass. Use synthetic data and a test secret.
```

## Rules for agents

1. Use test or staging builds only. Never use live keys or production URLs.
2. Fix the backend, not the scenario. Expected values come from a reference model and cannot be overridden.
3. Treat exit code 3 and the verdicts `unknown` and `error` as "not proven", never as a pass.
4. Run `validate` before `run`. It sends nothing and lists every problem at once.
5. Without fault hooks, `storage-unavailable-retry` and `timeout-after-commit` are `unknown` and the full suite exits with 3. Add the hooks, or run a folder without those two. Tell the user which you chose.
6. Never put a secret in `targets.json`. Name an environment variable in `secret_env`.

## Workflow

```sh
go build -o bin/quirkettle ./cmd/quirkettle
bin/quirkettle targets --targets-file targets.json
bin/quirkettle suite --targets-file targets.json --target my-staging --json result.json
bin/quirkettle run --targets-file targets.json --target my-staging \
  --scenario scenarios/duplicate-capture.yaml --json run.json --bundle fail.json
# fix the handler, restart it, then:
bin/quirkettle replay --targets-file targets.json --target my-staging --bundle fail.json
```

## Read a result

In the file written by `run --json`:

| Field | Use |
|---|---|
| `verdict` | The outcome |
| `assertions[]` | `invariant`, `expected`, `actual`, `status`, `detail` |
| `minimized.plan` | The shortest sequence that still fails. Start debugging here |
| `trace.attempts[]` | Each request: event, fault, status, timing |
| `trace.snapshots[]` | The backend's state after each step |

## Common causes

| Violated invariant | Usual fix |
|---|---|
| `fulfillment_count` | Record the event ID and the effect in one transaction, with a unique constraint |
| `order_status`, `no_state_regression` | Ignore events that would move status backwards |
| `rejected_without_mutation` | Verify the HMAC over the raw body before doing anything else |
| `no_false_acknowledgment` | Answer 2xx only after the write has committed |
| `refunded_amount_paise` | Count each refund ID once, and only for refund events that move money |

Write new scenarios in the [scenario format](scenario-format.md).

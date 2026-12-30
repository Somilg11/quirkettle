# Threat model

Quirkettle sends signed requests, so the main risks are reaching something it should not, and reporting a pass it did not earn.

| Risk | Control | Test |
|---|---|---|
| Requests to arbitrary hosts (SSRF) | Targets come only from startup configuration. Scenarios, the API and AI output cannot name a URL | `api.TestGuards`, `target.TestRegistration` |
| DNS rebinding of a target | The address is checked when dialling, after DNS | `target.TestClientBlocksRebindingAndRedirects` |
| Redirects or proxies | Both disabled | same |
| Live systems | Razorpay hosts and `rzp_live` secrets are refused; IDs must be synthetic; remote targets need two opt-ins | `target.TestRegistration`, `scenario.TestRejects` |
| Another website calling the local API | Host, Origin and content type checks; loopback by default | `api.TestGuards` |
| Another website reading the API through the dashboard | The dashboard forwards API calls only for `localhost` and `127.0.0.1` | `app.spec.ts` |
| Script or frame injection in the dashboard | Content policy limited to the same origin, no framing, model text shown as plain text | `app.spec.ts` |
| Exposed API | Refuses to listen beyond loopback without a flag, and then serves bundled targets only | Checked by hand |
| Resource exhaustion | Limits on scenario size, runtime, concurrency, bodies, responses, queue and history | `scenario.TestRejects`, `api.TestCancelAndQueueBound` |
| Hostile AI output | Strict decoding, then the normal compiler. No tools, URLs, headers or expected values | `ai.TestBadProposalsAreRefused` |
| Secrets in traces | Signatures are never stored; responses are truncated and redacted; provider errors omit keys and bodies | `TestCustomBackendsAreNeverPassedByDefault` |
| Forged signatures | HMAC-SHA256 over raw bytes in constant time, checked against an OpenSSL vector | `catalog` tests |
| Edited bundles | The plan is recompiled and must match the recorded hash | `TestExports` |
| False pass | Missing state is `unknown`; undelivered events and faults that did not happen are errors | `assert.TestVerdicts` |

## Remaining risks

- The API has no authentication. Anyone with an account on the machine can use it.
- The dashboard's content policy allows inline scripts, because its pages are built once and cannot carry a nonce.
- The bundle hash detects accidental edits. It is not a signature.
- Redaction is pattern based. A staging backend that echoes unusual personal data could still leave some in a trace, so use synthetic data only.
- State from a target is stored as returned, limited to the documented fields.
- With an AI key set, your hypothesis text is sent to that provider. Asking for AI commentary also sends event IDs, statuses and state from the run, but not payloads or responses.

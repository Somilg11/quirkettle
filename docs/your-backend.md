# Test your own backend

Quirkettle needs to do three things to a **test or staging** build of your service: create an order, deliver webhooks, and read back what was stored. Never add these routes to production.

[examples/node-backend](../examples/node-backend/server.mjs) is a complete backend in one file, without dependencies. To try it:

```sh
export MY_TEST_WEBHOOK_SECRET=any-test-value
node examples/node-backend/server.mjs &
bin/quirkettle suite --targets-file examples/node-backend/targets.json --target my-staging
```

It passes 10 of the 12 curated scenarios. The other two are `unknown`, because they need [fault hooks](#fault-hooks), so the command exits with 3.

## 1. Add three routes

Each URL contains a run namespace such as `ns_…`. Keep the data of each namespace separate, so that runs cannot affect each other.

| Route | Your code |
|---|---|
| `POST` setup | Receives `{"order_id", "amount_paise", "currency"}`. Create that order in an empty namespace and answer 2xx |
| `POST` webhook | Your real webhook handler, scoped to the namespace |
| `GET` state | Read-only. Returns the JSON below |

```json
{
  "namespace": "ns_…",
  "orders": [{"id": "order_demo_01", "status": "paid", "amount_paise": 125000, "currency": "INR"}],
  "payments": [{"id": "pay_demo_01", "order_id": "order_demo_01", "status": "captured", "captured_paise": 125000, "refunded_paise": 0}],
  "fulfillments": [{"order_id": "order_demo_01", "trigger_event_id": "event_cap_01"}]
}
```

Order status is `created`, `attempted` or `paid`. Payment status is `created`, `authorized`, `failed` or `captured`. Leave out what you cannot report; the related invariants become `unknown`, never `pass`.

## 2. Verify the signature

Webhooks arrive as Razorpay documents them: the raw body signed with HMAC-SHA256, as hex, in `X-Razorpay-Signature`, and the event ID in `x-razorpay-event-id`. Compute the signature over the raw bytes, before parsing any JSON.

## 3. Register the target

```json
{"targets": [{
  "name": "my-staging",
  "description": "Checkout service, local",
  "setup_url": "http://127.0.0.1:4000/test/{namespace}/setup",
  "webhook_url": "http://127.0.0.1:4000/test/{namespace}/webhooks/razorpay",
  "state_url": "http://127.0.0.1:4000/test/{namespace}/state",
  "secret_env": "MY_TEST_WEBHOOK_SECRET",
  "fault_hooks": false,
  "allow_remote": false
}]}
```

`secret_env` names the environment variable that holds your **test** webhook secret. Do not put the secret in the file.

```sh
export MY_TEST_WEBHOOK_SECRET=any-test-value
bin/quirkettle targets --targets-file targets.json
bin/quirkettle suite --targets-file targets.json --target my-staging
```

For the dashboard, set `QUIRKETTLE_TARGETS=targets.json` and the secret in `.env`, then restart `make demo`.

A target that is not on loopback also needs `allow_remote: true`, HTTPS, a public address and `QUIRKETTLE_ALLOW_REMOTE=1`. Razorpay's own hosts and `rzp_live` secrets are always refused.

## Fault hooks

Two faults need help from your test build. With `fault_hooks: true`, honour the `X-Quirkettle-Fault` header:

- `timeout_after_commit`: commit, then stall until the client gives up.
- `storage_unavailable`: fail the write.

Without hooks, scenarios that need these faults are `unknown` and send nothing. Of the curated ones, these are `storage-unavailable-retry` and `timeout-after-commit`. To get exit code 0 without hooks, copy the scenarios you want into your own folder and pass it with `--dir`.

# Scenario format, version 1

A scenario is data. Unknown fields, duplicate keys and out-of-range values are errors. See [scenarios/](../scenarios) for complete examples.

```yaml
version: 1
name: late-authorization
seed: 42
timeout_ms: 400            # how long the gateway waits; Razorpay documents 5 s
fixture:
  order_id: order_demo_01
  payment_id: pay_demo_01
  amount_paise: 125000
  currency: INR
steps:
  - event: payment.captured
    id: event_cap_01
    fault: timeout_after_commit
    retries: 2
  - parallel:              # released together
      - {event: payment.authorized, id: event_auth_01}
      - {event: payment.authorized, id: event_auth_01}
assert:
  - invariant: fulfillment_count
    expected: 1            # optional; must agree with the reference model
```

## Steps

| Field | Meaning |
|---|---|
| `event` | A catalog event name |
| `id` | Event ID. Repeat it for a duplicate, with identical fields. Generated from the seed if omitted |
| `payment_id` | For a second payment on the order |
| `refund_id`, `refund_amount_paise` | Required on refund events |
| `delay_ms`, `jitter_ms` | Fixed wait, plus a seeded random part |
| `occurred_offset_s` | Event time, independent of delivery order |
| `fault`, `fault_attempts` | Fault on the first attempts, one by default |
| `retries`, `retry_backoff_ms` | Redelivery after a timeout or non-2xx answer |
| `parallel` | 2 to 8 deliveries released together |
| `shuffle` | Deliveries sent one by one in a seeded order |

Events: `payment.authorized`, `payment.captured`, `payment.failed`, `order.paid`, `refund.created`, `refund.processed`, `refund.speed_changed`, and `quirkettle.unknown`, which is not a Razorpay event.

Faults: `tampered_body`, `missing_signature`, `connection_drop`, `response_lost`, `timeout_after_commit`, `storage_unavailable`. The last two need a target with fault hooks.

Invariants: `order_status`, `payment_status`, `fulfillment_count`, `captured_amount_paise`, `refunded_amount_paise`, `currency`, `refund_within_captured`, `no_state_regression`, `rejected_without_mutation`, `no_false_acknowledgment`.

Limits: 32 deliveries, 8 at once, 3 retries, 2 s delay, 30 s worst-case runtime, 256 KiB of payload, 64 KiB of source. IDs must be synthetic (`order_demo_`, `pay_demo_`, `rfnd_demo_`, `event_`).

## Test your own backend

Add three routes to a **test or staging** build. Each contains the run namespace, and data must be isolated by it.

- `POST` setup receives `{"order_id", "amount_paise", "currency"}`. Create that order in an empty namespace and answer 2xx.
- `POST` webhook is your real handler, scoped to the namespace.
- `GET` state is read-only and returns:

```json
{
  "namespace": "ns_…",
  "orders": [{"id": "order_demo_01", "status": "paid", "amount_paise": 125000, "currency": "INR"}],
  "payments": [{"id": "pay_demo_01", "order_id": "order_demo_01", "status": "captured", "captured_paise": 125000, "refunded_paise": 0}],
  "fulfillments": [{"order_id": "order_demo_01", "trigger_event_id": "event_cap_01"}]
}
```

Order status is `created`, `attempted` or `paid`. Payment status is `created`, `authorized`, `failed` or `captured`. Leave out what you cannot report; the related invariants become `unknown`, never `pass`.

Register it in a JSON file and pass `--targets-file`, or set `QUIRKETTLE_TARGETS`:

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

A target that is not on loopback also needs `allow_remote: true`, HTTPS, a public address and `QUIRKETTLE_ALLOW_REMOTE=1`.

With `fault_hooks: true`, your test build must honour the `X-Quirkettle-Fault` header: commit and then stall for `timeout_after_commit`, and fail the write for `storage_unavailable`. Without it, scenarios that need these faults are `unknown` and send nothing.

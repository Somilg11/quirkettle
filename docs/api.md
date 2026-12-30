# HTTP API

`make demo` serves a JSON API on `http://127.0.0.1:8787`. The dashboard proxies it at `/api` on its own port. There is no authentication, so it listens on loopback only and refuses requests from other hosts and origins.

## Endpoints

| Method and path | Body | Answer |
|---|---|---|
| `GET /api/health` | | `{"status": "ok"}` |
| `GET /api/catalog` | | Events, faults, invariants, targets and the AI provider |
| `GET /api/scenarios` | | Curated scenarios with YAML and compiled plan |
| `POST /api/scenarios/validate` | `{"source": YAML}` | `{"plan", "plan_hash"}` |
| `POST /api/scenarios/suggest` | `{"hypothesis": text}` | A draft: `yaml`, `plan`, `notes`, `provider` |
| `GET /api/runs` | | The 100 most recent runs |
| `POST /api/runs` | `{"source": YAML, "target": name}`, optional `seed` and `minimize` | 202 and `{"id"}` |
| `GET /api/runs/{id}` | | The run with assertions and trace |
| `GET /api/runs/{id}/events?after=N` | | Evidence recorded since sequence number N |
| `POST /api/runs/{id}/replay` | `{"target": name, "minimized": false}` | 202 and `{"id"}` |
| `POST /api/runs/{id}/cancel` | `{}` | 202 |
| `POST /api/runs/{id}/explain` | `{"ai": false}` | Findings and likely causes |
| `GET /api/runs/{id}/report?format=F` | | A file. `F` is `json`, `junit`, `bundle` or `minimized` |

Send `Content-Type: application/json` with every `POST`. Unknown fields are refused.

## Start a run and wait for it

Runs are asynchronous. This example uses `jq`. Poll until `state` is `finished`, then read `verdict`: `pass`, `fail`, `unknown`, `error` or `cancelled`.

```sh
API=http://127.0.0.1:8787/api
ID=$(jq -n --rawfile s scenarios/duplicate-capture.yaml '{source: $s, target: "demo-buggy"}' |
  curl -s -H 'Content-Type: application/json' -d @- $API/runs | jq -r .id)
until [ "$(curl -s $API/runs/$ID | jq -r .state)" = finished ]; do sleep 0.3; done
curl -s $API/runs/$ID | jq '{verdict, message, failed: [.assertions[] | select(.status == "fail") | {invariant, expected, actual}]}'
```

## Errors

```json
{"error": {"code": "invalid_scenario", "message": "…", "problems": ["…"]}}
```

| Status | Codes |
|---|---|
| 400 | `bad_request` |
| 403 | `forbidden_host`, `forbidden_origin` |
| 404 | `not_found`, `run_not_found` |
| 409 | `run_not_finished`, `not_minimized`, `not_replayable`, `not_active` |
| 413 | `too_large` (bodies over 128 KiB) |
| 415 | `unsupported_media_type` |
| 422 | `invalid_scenario`, `invalid_hypothesis`, `unknown_target` |
| 429 | `queue_full`, `busy` |
| 500 | `storage_error`, `suggest_failed`, `bundle_failed` |

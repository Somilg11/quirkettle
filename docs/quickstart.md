# Quickstart

Quirkettle sends Razorpay-style webhooks to a test backend in awkward ways, reads the state that backend stored, and tells you which guarantees broke. Everything runs on your machine with synthetic data.

## Install and start

You need Go 1.26 (Go 1.21 or later downloads it automatically), Node 22 and `make`. No account or API key is needed.

```sh
git clone https://github.com/Somilg11/quirkettle.git
cd quirkettle
make demo
```

Open http://127.0.0.1:3000/dashboard. If a port is taken, use `make demo WEB_PORT=3100 API_PORT=8788`.

## Find a bug

1. Choose **Concurrent duplicate capture**.
2. Leave the target on `demo-buggy` and press **Run scenario**.

The run fails. One paid order was fulfilled four times, because four copies of the same event arrived together. The page shows the likely cause and the smallest sequence that still fails.

## Check the fix

Under **Replay and export**, change the target to `demo-fixed` and press **Replay this run**. The same plan now passes, and the page links to a side-by-side comparison.

## Do the same in a terminal

```sh
go build -o bin/quirkettle ./cmd/quirkettle
bin/quirkettle run --scenario scenarios/concurrent-duplicate-capture.yaml --target demo-buggy --bundle fail.json
bin/quirkettle replay --bundle fail.json --target demo-fixed
```

The first command exits with 1 and the second with 0.

## Next steps

- [Connect your own backend](your-backend.md)
- [Write a scenario](scenario-format.md)
- [Run it in CI](ci.md)

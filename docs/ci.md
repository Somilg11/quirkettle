# Run in CI

The CLI needs no server and no network beyond your target. Its exit code decides the build.

```sh
bin/quirkettle suite --target demo-fixed --junit report.xml
```

| Exit code | Meaning | In CI |
|---|---|---|
| 0 | Every invariant was observed and held | Pass |
| 1 | An invariant was violated | Fail: there is a bug |
| 2 | Bad usage, scenario or bundle | Fail: fix the setup |
| 3 | The run could not be judged | Fail: check that the target is up and its state route works |
| 130 | Cancelled | |

Do not treat 3 as success. It means that nothing was proven.

## GitHub Actions

Quirkettle is built from source. This job checks it out beside your service. It expects your chosen scenarios in `webhook-scenarios/`; leave out the two that need [fault hooks](your-backend.md#fault-hooks) unless your test build has them, or the job exits with 3. Replace the start command and paths with yours, and pin `ref` to a commit you have reviewed.

```yaml
webhooks:
  runs-on: ubuntu-latest
  steps:
    - uses: actions/checkout@v4
    - uses: actions/checkout@v4
      with: { repository: Somilg11/quirkettle, path: quirkettle, ref: master }
    - uses: actions/setup-go@v5
      with: { go-version-file: quirkettle/go.mod }
    - run: go build -C quirkettle -o bin/quirkettle ./cmd/quirkettle
    - run: ./start-test-server.sh &
    - run: quirkettle/bin/quirkettle suite --dir webhook-scenarios --targets-file targets.json --target my-staging --junit report.xml
      env: { MY_TEST_WEBHOOK_SECRET: ci-test-secret }
    - uses: actions/upload-artifact@v4
      if: always()
      with: { name: webhook-report, path: report.xml }
```

Make sure your server is ready before the suite starts.

## Keep a failure as a regression test

Save the bundle of a failing run, commit it, and replay it on every build:

```sh
bin/quirkettle run --scenario scenarios/duplicate-capture.yaml --target demo-buggy --bundle duplicate.json
bin/quirkettle replay --bundle duplicate.json --target demo-fixed --junit report.xml
```

A bundle holds the plan, not credentials or a URL. It is recompiled and checked against its recorded hash before anything is sent.

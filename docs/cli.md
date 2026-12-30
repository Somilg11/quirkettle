# CLI

```sh
go build -o bin/quirkettle ./cmd/quirkettle
```

## Commands

| Command | What it does |
|---|---|
| `validate --scenario FILE` | Compiles a scenario and prints its plan hash. Sends nothing |
| `run --scenario FILE --target NAME` | Runs one scenario |
| `suite --dir DIR --target NAME` | Runs every scenario in a folder. Defaults: `scenarios`, `demo-fixed` |
| `replay --bundle FILE --target NAME` | Sends a recorded plan again and compares the outcome |
| `explain --run ID [--ai]` | Explains a stored failure. `--ai` adds commentary from the configured provider |
| `targets` | Lists the registered targets |
| `eval [--pause 20s]` | Measures scenario drafting on 24 sample hypotheses |

## Flags

| Flag | Commands | Meaning |
|---|---|---|
| `--seed N` | `run`, `suite` | Overrides the seed in the scenario |
| `--json FILE` | `run`, `suite`, `replay`, `eval` | Writes the full result |
| `--junit FILE` | `run`, `suite`, `replay` | Writes JUnit XML |
| `--bundle FILE` | `run` | Writes a replay bundle |
| `--no-minimize` | `run`, `suite`, `replay` | Skips the search for the smallest failing sequence |
| `--data DIR` | all | Where runs are stored. Default `.quirkettle` |
| `--targets-file FILE` | all | Registers [your own targets](your-backend.md) |

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Every invariant was observed and held |
| 1 | An invariant was violated |
| 2 | Bad usage, scenario or bundle |
| 3 | The run could not be judged: unreadable state, failed delivery or infrastructure error |
| 130 | Cancelled |

## Example

```text
$ bin/quirkettle run --scenario scenarios/concurrent-duplicate-capture.yaml --target demo-buggy
FAIL  concurrent-duplicate-capture @ demo-buggy  seed 42
1 of 5 invariants violated
...
  fail    fulfillment_count    expected 1, got 4
...
smallest failing sequence: 2 of 5 deliveries (7 reruns)
```

The CLI and the dashboard share `.quirkettle`, so a run started in one appears in the other.

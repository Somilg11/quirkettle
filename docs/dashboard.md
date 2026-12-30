# Dashboard

## Scenarios

`/dashboard` lists the curated scenarios. Choosing one shows the deliveries in order and what must hold afterwards. Deliveries beside a blue line are released at the same moment.

- **Draft scenario** turns a sentence such as "What if capture arrives before authorization?" into a scenario. Nothing is sent until you run it.
- **Edit as YAML** changes the scenario. The real compiler checks it as you type.
- **Seed** controls shuffling and jitter. The same scenario and seed always give the same plan.
- **Compare buggy and fixed** runs one plan on both demo merchants.

## Runs

`/runs` lists the 100 most recent runs. A run page has these parts:

| Part | What it tells you |
|---|---|
| Invariants | Expected and observed values, and where each was read |
| Why it failed | A likely cause for each violation, and the smallest failing sequence |
| Trace | Every delivery and state read on one time axis. Open a row for the payload and response |
| Planned steps | What was planned, and what the gateway saw for each step |
| Replay and export | Send the plan again, or download a bundle, JUnit XML or JSON |

## Verdicts

| Verdict | Meaning |
|---|---|
| Pass | Every invariant was observed and held |
| Fail | At least one invariant was violated |
| Unknown | Some state could not be read, so nothing is claimed |
| Error | The run did not test what it planned, for example because a delivery failed |
| Cancelled | You stopped it |

## Compare

`/compare` sends one scenario with one seed to two targets, each starting from empty state, and shows the invariants side by side.

## Use Gemini or Groq for drafting

Copy `.env.example` to `.env`, set `GEMINI_API_KEY` or `GROQ_API_KEY`, and restart `make demo`. With both set, Gemini is used unless `QUIRKETTLE_AI_PROVIDER=groq`. Your sentence is sent to that provider. If it does not answer, a keyword composer writes the draft and the page says so.

A model never sets expected values. Those come from a reference model in the code.

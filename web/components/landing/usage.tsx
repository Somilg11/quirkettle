"use client";

import { Code } from "@/components/landing/code";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";

// Every output below is real, shortened to the lines that matter.
const ways = [
  {
    name: "CLI", file: "Terminal", out: "Output, exit code 1",
    code: `# Build the CLI once
go build -o bin/quirkettle ./cmd/quirkettle

# Run one scenario and keep the failure
bin/quirkettle run \\
  --scenario scenarios/concurrent-duplicate-capture.yaml \\
  --target demo-buggy \\
  --bundle fail.json

# After the fix, send exactly the same plan
bin/quirkettle replay --bundle fail.json --target demo-fixed`,
    output: `FAIL  concurrent-duplicate-capture @ demo-buggy  seed 42
1 of 5 invariants violated

  pass  order_status       expected paid, got paid
  fail  fulfillment_count  expected 1, got 4

smallest failing sequence: 2 of 5 deliveries
  payment.captured event_cap_01
  payment.captured event_cap_01`,
  },
  {
    name: "Scenario", file: "duplicate-capture.yaml", out: "quirkettle validate",
    code: `version: 1
name: duplicate-capture
seed: 42
timeout_ms: 1000
fixture:
  order_id: order_demo_01
  payment_id: pay_demo_01
  amount_paise: 125000
  currency: INR
steps:
  - {event: payment.authorized, id: event_auth_01}
  - {event: payment.captured, id: event_cap_01}
  - {event: payment.captured, id: event_cap_01, delay_ms: 20}
assert:
  - invariant: fulfillment_count
    expected: 1`,
    output: `valid: duplicate-capture, 3 deliveries`,
  },
  {
    name: "HTTP API", file: "Terminal", out: "The finished run",
    code: `API=http://127.0.0.1:8787/api

# Start a run
jq -n --rawfile s scenarios/duplicate-capture.yaml \\
  '{source: $s, target: "demo-buggy"}' |
  curl -s -H 'Content-Type: application/json' \\
    -d @- $API/runs

# Read it back with the id from the answer
curl -s $API/runs/$ID | jq '{verdict, message,
  failed: [.assertions[] | select(.status == "fail")
    | {invariant, expected, actual}]}'`,
    output: `{
  "verdict": "fail",
  "message": "1 of 5 invariants violated",
  "failed": [
    {
      "invariant": "fulfillment_count",
      "expected": 1,
      "actual": 2
    }
  ]
}`,
  },
  {
    name: "CI", file: "workflow step", out: "Output, exit code 0",
    code: `- run: go build -o bin/quirkettle ./cmd/quirkettle

# Exits with 1 on a violation, 3 if nothing was proven
- run: >
    bin/quirkettle suite
    --target demo-fixed
    --junit report.xml

- uses: actions/upload-artifact@v4
  if: always()
  with: { name: webhook-report, path: report.xml }`,
    output: `demo-fixed: 12 pass, 0 fail, 0 unknown, 0 error, 0 cancelled (of 12)`,
  },
];

export function Usage() {
  return (
    <Tabs defaultValue="CLI" className="rule bg-card">
      <TabsList aria-label="Ways to use Quirkettle" className="overflow-x-auto border-b">
        {ways.map((w) => (
          <TabsTrigger key={w.name} value={w.name} className="border-r border-b-2 border-b-transparent px-5 py-2.5 data-[state=active]:border-b-primary">{w.name}</TabsTrigger>
        ))}
      </TabsList>
      {ways.map((w) => (
        <TabsContent key={w.name} value={w.name} className="grid md:min-h-[370px] md:grid-cols-[1.15fr_1fr] *:min-w-0">
          <Code text={w.code} label={w.file} copyable />
          <div className="bg-muted max-md:border-t md:border-l"><Code text={w.output} label={w.out} /></div>
        </TabsContent>
      ))}
    </Tabs>
  );
}

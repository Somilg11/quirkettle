"use client";

import Link from "next/link";
import { FaultTag, VerdictBadge } from "@/components/bits";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";

interface Failure {
  scenario: string;
  name: string;
  text: string;
  /** Steps in order. Several events in one step are released together. */
  steps: { events: string[]; fault?: string }[];
  /** Invariant, expected, demo-buggy, demo-fixed. */
  checks: [string, string, string, string][];
  why: string;
}

// Recorded from runs of the curated scenarios on 30 December 2026.
const failures: Failure[] = [
  {
    scenario: "concurrent-duplicate-capture", name: "Four at once", text: "One captured event, delivered four times together.",
    steps: [{ events: ["payment.authorized"] }, { events: ["payment.captured", "payment.captured", "payment.captured", "payment.captured"] }],
    checks: [["fulfillment_count", "1", "4", "1"], ["order_status", "paid", "paid", "paid"]],
    why: "Every request found the order unfulfilled before any of them had finished writing.",
  },
  {
    scenario: "captured-before-authorized", name: "Out of order", text: "The older event arrives after the newer one.",
    steps: [{ events: ["payment.captured"] }, { events: ["payment.authorized"] }],
    checks: [["order_status", "paid", "attempted", "paid"], ["payment_status", "captured", "authorized", "captured"], ["no_state_regression", "true", "false", "true"]],
    why: "The handler copied its status from whichever event came last, so a paid order became unpaid.",
  },
  {
    scenario: "timeout-after-commit", name: "Slow answer", text: "The work is done, but the reply comes too late.",
    steps: [{ events: ["payment.captured"], fault: "timeout after commit" }, { events: ["payment.captured"] }],
    checks: [["fulfillment_count", "1", "2", "1"]],
    why: "The gateway saw a timeout and sent the event again. The handler shipped the order twice.",
  },
  {
    scenario: "tampered-signature", name: "Forged event", text: "One body changed after signing, one with no signature.",
    steps: [{ events: ["payment.captured"], fault: "tampered body" }, { events: ["payment.captured"], fault: "missing signature" }],
    checks: [["rejected_without_mutation", "true", "false", "true"], ["order_status", "created", "paid", "created"], ["fulfillment_count", "0", "2", "0"]],
    why: "The handler logged the signature mismatch and carried on, so nobody paid and the order shipped.",
  },
  {
    scenario: "storage-unavailable-retry", name: "Database down", text: "The first write fails. A retry should recover it.",
    steps: [{ events: ["payment.captured"], fault: "storage unavailable" }],
    checks: [["no_false_acknowledgment", "true", "false", "true"], ["order_status", "paid", "created", "paid"], ["fulfillment_count", "1", "0", "1"]],
    why: "The handler answered 200 although nothing was saved, so the gateway never tried again.",
  },
  {
    scenario: "partial-duplicate-refund", name: "Repeated refund", text: "Two partial refunds, one of them reported by several events.",
    steps: [{ events: ["payment.captured"] }, { events: ["refund.created"] }, { events: ["refund.processed", "refund.processed"] }, { events: ["refund.processed"] }],
    checks: [["refunded_amount_paise", "75000", "175000", "75000"], ["refund_within_captured", "true", "false", "true"]],
    why: "Every refund event added money, so ₹1,750 was refunded on a ₹1,250 payment.",
  },
];

export function Failures() {
  return (
    <Tabs defaultValue={failures[0]!.scenario} orientation="vertical" className="rule grid md:grid-cols-[270px_minmax(0,1fr)]">
      <TabsList aria-label="Failures" className="flex-col max-md:border-b md:border-r">
        {failures.map((f) => (
          <TabsTrigger key={f.scenario} value={f.scenario}
            className="block w-full border-b border-l-2 border-l-transparent px-4 py-2.5 text-left whitespace-normal last:border-b-0 data-[state=active]:border-l-primary data-[state=active]:bg-accent">
            <span className="block text-base text-foreground">{f.name}</span>
            <span className="block font-normal text-muted-foreground in-data-[state=active]:text-foreground">{f.text}</span>
          </TabsTrigger>
        ))}
      </TabsList>
      {failures.map((f) => (
        <TabsContent key={f.scenario} value={f.scenario} className="flex min-w-0 flex-col bg-card">
          <div className="grid gap-2 border-b p-4">
            <h3 className="text-muted-foreground">What is sent</h3>
            <ol className="flex flex-wrap items-stretch gap-2">
              {f.steps.map((s, i) => (
                <li key={i} className="grid content-start gap-1 rounded-md bg-muted px-2.5 py-2">
                  <span className="text-xs text-muted-foreground">{i + 1}{s.events.length > 1 && `, ${s.events.length} released together`}</span>
                  {s.events.map((e, j) => <code key={j}>{e}</code>)}
                  {s.fault && <span><FaultTag>{s.fault}</FaultTag></span>}
                </li>
              ))}
            </ol>
          </div>
          <Table>
            <TableHeader><TableRow><TableHead className="pl-4">What must hold</TableHead><TableHead className="max-md:hidden">Expected</TableHead><TableHead>demo-buggy</TableHead><TableHead>demo-fixed</TableHead></TableRow></TableHeader>
            <TableBody>
              {f.checks.map(([name, want, buggy, fixed]) => (
                <TableRow key={name}>
                  <TableCell className="pl-4"><code>{name}</code><span className="block text-xs text-muted-foreground md:hidden">expected {want}</span></TableCell>
                  <TableCell className="max-md:hidden"><code>{want}</code></TableCell>
                  {[buggy, fixed].map((got, i) => (
                    <TableCell key={i}><span className="flex flex-wrap items-center gap-1.5"><VerdictBadge verdict={got === want ? "pass" : "fail"} /><code>{got}</code></span></TableCell>
                  ))}
                </TableRow>
              ))}
            </TableBody>
          </Table>
          <div className="mt-auto flex flex-wrap items-center justify-between gap-3 border-t p-4">
            <p className="max-w-[58ch]">{f.why}</p>
            <Button asChild variant="secondary" size="sm" className="bg-muted"><Link href={`/dashboard?scenario=${f.scenario}`}>Run it yourself</Link></Button>
          </div>
        </TabsContent>
      ))}
    </Tabs>
  );
}

"use client";

import Link from "next/link";
import { useState } from "react";
import { ErrorNotice, VerdictBadge } from "@/components/bits";
import { Loading } from "@/components/loading";
import { Logo } from "@/components/logo";
import { Picker } from "@/components/picker";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useRuns } from "@/lib/hooks";
import { title } from "@/lib/trace";

const verdicts = ["All verdicts", "Pass", "Fail", "Unknown", "Error", "Cancelled"].map((label, i) => ({ value: i ? label.toLowerCase() : "all", label }));

// Left out on phones, where the target moves under the scenario.
const wide = ["Target", "Seed", "Took"];

export default function Runs() {
  const { data, error } = useRuns();
  const [query, setQuery] = useState("");
  const [verdict, setVerdict] = useState("");
  const q = query.trim().toLowerCase();
  const shown = data?.filter((r) => (!verdict || r.verdict === verdict) && `${r.scenario} ${r.target} ${r.id}`.toLowerCase().includes(q));
  return (
    <div className="grid gap-3 *:min-w-0">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1>Runs</h1>
        <div className="flex gap-2 max-sm:w-full">
          <Picker bare label="Verdict" value={verdict || "all"} onChange={(v) => setVerdict(v === "all" ? "" : v)} options={verdicts} />
          <Input className="w-48 max-sm:w-auto max-sm:flex-1" type="search" aria-label="Search runs" placeholder="Scenario, target or ID" value={query} onChange={(e) => setQuery(e.target.value)} />
        </div>
      </div>
      {error && <ErrorNotice>{error}</ErrorNotice>}
      {!data && !error && <Loading label="Loading runs" shape="list" />}
      {data?.length === 0 && (
        <Card>
          <CardContent className="grid justify-items-center gap-2 py-8 text-center">
            <Logo height={56} />
            <p>No runs yet. Pick a scenario and run it against a demo merchant.</p>
            <Button asChild><Link href="/dashboard">Choose a scenario</Link></Button>
          </CardContent>
        </Card>
      )}
      {data && data.length > 0 && (
        <Card role="region" aria-label="Run list">
          <Table className="md:min-w-[600px]">
            <TableHeader><TableRow>{["Verdict", "Scenario", "Target", "Seed", "Took", "Started"].map((h) => <TableHead key={h} className={wide.includes(h) ? "max-md:hidden" : undefined}>{h}</TableHead>)}</TableRow></TableHeader>
            <TableBody>
              {shown?.map((r) => (
                <TableRow key={r.id}>
                  <TableCell><VerdictBadge verdict={r.verdict} state={r.state} /></TableCell>
                  <TableCell><Link className="link" href={`/runs/${r.id}`}>{title(r.scenario)}</Link>{r.parent_id && <span className="text-xs text-muted-foreground"> replay</span>}<span className="block text-xs text-muted-foreground md:hidden">{r.target}</span></TableCell>
                  <TableCell className="max-md:hidden">{r.target}</TableCell>
                  <TableCell className="font-mono text-xs max-md:hidden">{r.seed}</TableCell>
                  <TableCell className="font-mono text-xs max-md:hidden">{r.duration_ms} ms</TableCell>
                  <TableCell className="max-md:text-xs max-md:whitespace-normal">{new Date(r.created_at).toLocaleString()}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          {shown?.length === 0 && <p className="p-3 text-muted-foreground">No run matches these filters.</p>}
        </Card>
      )}
    </div>
  );
}

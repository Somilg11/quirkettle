"use client";

import Link from "next/link";
import { useEffect } from "react";
import { Logo } from "@/components/logo";
import { Button } from "@/components/ui/button";

/** A whole page failed to render. The details go to the console only. */
export function Problem({ error, retry }: { error: unknown; retry: () => void }) {
  useEffect(() => console.error(error), [error]);
  const digest = error instanceof Error && "digest" in error ? String(error.digest) : undefined;
  return (
    <div className="grid justify-items-center gap-3 px-4 py-12 text-center" role="alert">
      <Logo height={72} />
      <h1>This page could not be shown</h1>
      <p className="max-w-[52ch] text-muted-foreground">Your runs are stored and were not affected. Try again, or go back to the scenarios. The browser console has the details.</p>
      {digest && <p className="text-xs text-muted-foreground">Reference <code>{digest}</code></p>}
      <div className="flex flex-wrap justify-center gap-2">
        <Button type="button" onClick={() => retry()}>Try again</Button>
        <Button asChild variant="outline"><Link href="/dashboard">Go to scenarios</Link></Button>
      </div>
    </div>
  );
}

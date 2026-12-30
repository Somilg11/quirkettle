"use client";

import { catchError, type ErrorInfo } from "next/error";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";

/** Keeps a failure in one part of a page from hiding the rest, such as the verdict. */
export const Boundary = catchError(function Fallback({ name }: { name: string }, { retry }: ErrorInfo) {
  return (
    <Alert variant="destructive">
      <AlertDescription className="flex flex-wrap items-center justify-between gap-2">
        <p>{name} could not be shown. The rest of this page is not affected.</p>
        <Button type="button" variant="outline" size="sm" onClick={() => retry()}>Try again</Button>
      </AlertDescription>
    </Alert>
  );
});

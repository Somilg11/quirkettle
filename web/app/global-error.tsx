"use client";

import "./globals.css";
import { Problem } from "@/components/problem";
import { fonts } from "@/lib/fonts";

/** Replaces the whole document when the root layout itself fails. */
export default function GlobalError(props: { error: unknown; retry: () => void }) {
  return (
    <html lang="en" className={fonts}>
      <body>
        <title>Something went wrong · Quirkettle</title>
        <main><Problem {...props} /></main>
      </body>
    </html>
  );
}

import type { Metadata } from "next";
import type { ReactNode } from "react";
import { preload } from "react-dom";

export const metadata: Metadata = {
  title: "Scenarios",
  description: "Pick or describe a webhook failure and run it against a test backend.",
  // Local data, of no use in search results.
  robots: { index: false },
};
export default function Layout({ children }: { children: ReactNode }) {
  // Ask for the data together with the scripts instead of after them.
  for (const path of ["/api/scenarios", "/api/catalog"]) preload(path, { as: "fetch", crossOrigin: "anonymous" });
  return children;
}

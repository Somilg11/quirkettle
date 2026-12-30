import type { Metadata } from "next";
import type { ReactNode } from "react";

export const metadata: Metadata = {
  title: "Compare",
  description: "Run one scenario against two targets and see where they differ.",
  // Local data, of no use in search results.
  robots: { index: false },
};
export default function Layout({ children }: { children: ReactNode }) {
  return children;
}

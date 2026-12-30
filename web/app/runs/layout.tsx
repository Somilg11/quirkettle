import type { Metadata } from "next";
import type { ReactNode } from "react";

export const metadata: Metadata = {
  title: "Runs",
  description: "Every run on this machine, with its verdict and trace.",
  // Local data, of no use in search results.
  robots: { index: false },
};
export default function Layout({ children }: { children: ReactNode }) {
  return children;
}

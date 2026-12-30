import "@fontsource-variable/inter";
import "@fontsource-variable/tasa-orbiter";
import "@fontsource/jetbrains-mono/400.css";
import "./globals.css";
import type { Metadata, Viewport } from "next";
import type { ReactNode } from "react";
import { Nav } from "@/components/nav";

export const metadata: Metadata = {
  title: { default: "Scenarios · Quirkettle", template: "%s · Quirkettle" },
  description: "Fault testing for payment webhook integrations.",
};
export const viewport: Viewport = { width: "device-width", initialScale: 1 };

export default function Layout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body>
        <a className="skip" href="#main">Skip to content</a>
        <div className="shell">
          <Nav />
          <main id="main">{children}</main>
          <footer className="foot muted small">Independent test tool, not affiliated with or endorsed by Razorpay. Synthetic data only.</footer>
        </div>
      </body>
    </html>
  );
}

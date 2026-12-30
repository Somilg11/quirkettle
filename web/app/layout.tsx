import "./globals.css";
import type { Metadata, Viewport } from "next";
import type { ReactNode } from "react";
import { Nav } from "@/components/nav";
import { fonts } from "@/lib/fonts";
import { about, share, site } from "@/lib/site";

export const metadata: Metadata = {
  ...share("Quirkettle: fault testing for payment webhooks", about, "/"),
  // Each page states its own canonical address.
  alternates: {},
  metadataBase: new URL(site),
  title: { default: "Quirkettle: fault testing for payment webhooks", template: "%s · Quirkettle" },
  applicationName: "Quirkettle",
  keywords: ["payment webhook testing", "Razorpay webhooks", "webhook idempotency", "duplicate webhook events", "fault injection"],
};
export const viewport: Viewport = { width: "device-width", initialScale: 1, themeColor: "#000000" };

export default function Layout({ children }: { children: ReactNode }) {
  return (
    <html lang="en" className={fonts}>
      <body>
        <a className="skip" href="#main">Skip to content</a>
        <Nav />
        <div className="overflow-x-clip">
          <div className="mx-auto max-w-[1200px] px-4 py-4">
            <main id="main">{children}</main>
            <footer className="mt-6 border-t pt-3 text-xs text-muted-foreground">Independent test tool, not affiliated with or endorsed by Razorpay. Synthetic data only.</footer>
          </div>
        </div>
      </body>
    </html>
  );
}

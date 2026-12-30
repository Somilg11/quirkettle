import type { Metadata } from "next";

/** Public address, read at build time. Canonical links and previews need it. */
export const site = new URL(process.env.QUIRKETTLE_SITE_URL || "http://127.0.0.1:3000").origin;
export const repo = "https://github.com/Somilg11/quirkettle";
export const about = "Test how your backend handles Razorpay-style payment webhooks that arrive late, twice, out of order or all at once. Free, local and open to inspect.";

/** Title, description, canonical address and link preview for one page. */
export function share(title: string, description: string, path: string): Metadata {
  return {
    title,
    description,
    alternates: { canonical: path },
    openGraph: { type: "website", siteName: "Quirkettle", locale: "en_US", title, description, url: path, images: [{ url: "/opengraph-image", width: 1200, height: 630, alt: "Quirkettle: break your payment webhooks before production does" }] },
    twitter: { card: "summary_large_image", title, description, images: ["/opengraph-image"] },
  };
}

/** Structured data for search engines. */
export const jsonLd = (data: object) => ({ __html: JSON.stringify({ "@context": "https://schema.org", ...data }).replaceAll("<", "\\u003c") });

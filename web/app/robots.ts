import type { MetadataRoute } from "next";
import { site } from "@/lib/site";

// Dashboard pages carry noindex themselves, which crawlers must be able to read.
export default function robots(): MetadataRoute.Robots {
  return { rules: { userAgent: "*", allow: "/", disallow: "/api/" }, sitemap: `${site}/sitemap.xml` };
}

import type { MetadataRoute } from "next";
import { pages } from "@/lib/docs";
import { site } from "@/lib/site";

export default function sitemap(): MetadataRoute.Sitemap {
  return ["/", ...pages.map((p) => `/docs/${p.slug}`)].map((path) => ({ url: site + path }));
}

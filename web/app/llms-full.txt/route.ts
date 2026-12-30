import { markdown, pages } from "@/lib/docs";

export const dynamic = "force-static";

export function GET() {
  const body = pages.map((p) => `<!-- /docs/${p.slug}.md -->\n\n${markdown(p.slug).trim()}\n`).join("\n");
  return new Response(body, { headers: { "Content-Type": "text/plain; charset=utf-8" } });
}

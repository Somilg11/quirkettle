import { markdown, pages } from "@/lib/docs";
import { site } from "@/lib/site";

export const dynamic = "force-static";
export const dynamicParams = false;
export const generateStaticParams = () => pages.map(({ slug }) => ({ slug }));

// Served as /docs/<page>.md, see next.config.ts.
export async function GET(_: Request, { params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  return new Response(markdown(slug), { headers: { "Content-Type": "text/markdown; charset=utf-8", Link: `<${site}/docs/${slug}>; rel="canonical"` } });
}

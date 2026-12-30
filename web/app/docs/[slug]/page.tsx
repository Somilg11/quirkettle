import type { Metadata } from "next";
import Link from "next/link";
import { CopyPage, DocBody } from "@/components/doc";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { markdown, pages, render, sections } from "@/lib/docs";
import { jsonLd, share, site } from "@/lib/site";

type Props = { params: Promise<{ slug: string }> };

export const dynamicParams = false;
export const generateStaticParams = () => pages.map(({ slug }) => ({ slug }));

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { slug } = await params;
  const page = pages.find((p) => p.slug === slug);
  if (!page) return {};
  const path = `/docs/${slug}`;
  return { ...share(`${page.title} docs`, `${page.about}. Quirkettle documentation.`, path), alternates: { canonical: path, types: { "text/markdown": `${path}.md` } } };
}

function Pages({ slug }: { slug: string }) {
  return (
    <nav aria-label="Documentation" className="grid gap-3 max-md:grid-cols-2">
      {sections.map((s) => (
        <div key={s.name}>
          <p className="mb-1 px-2 text-xs text-muted-foreground">{s.name}</p>
          <ul className="grid gap-px">
            {s.pages.map((p) => (
              <li key={p.slug}>
                <Link href={`/docs/${p.slug}`} aria-current={p.slug === slug ? "page" : undefined}
                  className="block rounded-md px-2 py-1 hover:bg-accent aria-[current=page]:bg-accent aria-[current=page]:font-medium aria-[current=page]:text-accent-foreground max-md:py-2">
                  {p.title}
                </Link>
              </li>
            ))}
          </ul>
        </div>
      ))}
    </nav>
  );
}

export default async function DocPage({ params }: Props) {
  const { slug } = await params;
  const source = markdown(slug);
  const { html, headings } = render(source);
  const at = pages.findIndex((p) => p.slug === slug);
  const page = pages[at];
  const next = pages[at + 1];
  return (
    <div className="grid items-start gap-4 *:min-w-0 md:grid-cols-[170px_minmax(0,1fr)] lg:grid-cols-[170px_minmax(0,1fr)_180px]">
      <script type="application/ld+json" dangerouslySetInnerHTML={jsonLd({
        "@type": "TechArticle", headline: page?.title, description: page?.about, url: `${site}/docs/${slug}`,
        isPartOf: { "@type": "WebSite", name: "Quirkettle", url: site },
      })} />
      <details className="rounded-lg bg-card md:hidden">
        <summary className="px-3 py-2.5 font-medium">Documentation: {page?.title}</summary>
        <div className="px-1 pb-2"><Pages slug={slug} /></div>
      </details>
      <div className="max-md:hidden md:sticky md:top-4"><Pages slug={slug} /></div>
      <Card>
        <CardContent className="grid gap-5 *:min-w-0 md:px-6 md:py-5">
          <DocBody html={html} />
          {next && <p className="border-t pt-3">Next: <Link className="link" href={`/docs/${next.slug}`}>{next.title}</Link></p>}
        </CardContent>
      </Card>
      <aside className="grid justify-items-start gap-3 md:col-start-2 lg:sticky lg:top-4 lg:col-start-3">
        {headings.length > 1 && (
          <nav aria-label="On this page" className="max-lg:hidden">
            <p className="mb-1 text-xs text-muted-foreground">On this page</p>
            <ul className="grid gap-1">{headings.map((h) => <li key={h.id}><a className="hover:text-link" href={`#${h.id}`}>{h.text}</a></li>)}</ul>
          </nav>
        )}
        <div className="flex flex-wrap gap-1.5">
          <CopyPage text={source} />
          <Button asChild variant="outline" size="sm"><a href={`/docs/${slug}.md`}>View Markdown</a></Button>
          <Button asChild variant="outline" size="sm"><a href="/llms.txt">llms.txt</a></Button>
        </div>
      </aside>
    </div>
  );
}

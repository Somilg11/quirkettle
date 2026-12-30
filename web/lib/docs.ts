import { readFileSync } from "node:fs";
import { join } from "node:path";
import { Marked } from "marked";

// The Markdown in the repository's docs/ folder is the only copy. It is read at
// build time, for people at /docs and for language models as plain Markdown.
export const sections = [
  { name: "Guide", pages: [
    { slug: "quickstart", title: "Quickstart", about: "Install, run a failing scenario and replay it on a fixed merchant" },
    { slug: "dashboard", title: "Dashboard", about: "What each page of the web interface does" },
    { slug: "your-backend", title: "Test your own backend", about: "The three test routes a backend needs, and how to register it" },
    { slug: "ci", title: "Run in CI", about: "Gate merges on exit codes and publish JUnit results" },
  ] },
  { name: "Reference", pages: [
    { slug: "scenario-format", title: "Scenario format", about: "Every field, event, fault, invariant and limit" },
    { slug: "cli", title: "CLI", about: "Commands, flags and exit codes" },
    { slug: "api", title: "HTTP API", about: "Endpoints, request bodies and error codes" },
    { slug: "threat-model", title: "Security", about: "What Quirkettle refuses to do, and remaining risks" },
  ] },
  { name: "Language models", pages: [
    { slug: "llm", title: "Use with an LLM", about: "Instructions a coding agent can follow to test webhooks" },
  ] },
];
export const pages = sections.flatMap((s) => s.pages);

const repo = "https://github.com/Somilg11/quirkettle/blob/master/";

export const markdown = (slug: string) => readFileSync(join(process.cwd(), "..", "docs", `${slug}.md`), "utf8");

const escape = (s: string) => s.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;").replaceAll('"', "&quot;");
const anchor = (s: string) => s.toLowerCase().replace(/[^a-z0-9 -]/g, "").trim().replaceAll(" ", "-");

/** Points links between Markdown files at their pages, and the rest at GitHub. */
function resolve(href: string): string {
  if (/^(https?:|#|\/)/.test(href)) return href;
  const [file = "", hash] = href.split("#");
  const slug = file.replace(/\.md$/, "");
  if (pages.some((p) => p.slug === slug)) return `/docs/${slug}${hash ? `#${hash}` : ""}`;
  return repo + (file.startsWith("../") ? file.slice(3) : `docs/${file}`) + (hash ? `#${hash}` : "");
}

export function render(source: string) {
  const headings: { id: string; text: string }[] = [];
  const md = new Marked({
    renderer: {
      heading({ tokens, depth, text }) {
        const id = anchor(text);
        if (depth === 2) headings.push({ id, text: text.replaceAll("`", "") });
        return `<h${depth} id="${id}">${this.parser.parseInline(tokens)}</h${depth}>`;
      },
      link({ href, tokens }) {
        return `<a href="${escape(resolve(href))}">${this.parser.parseInline(tokens)}</a>`;
      },
      code({ text }) {
        return `<div class="code"><pre tabindex="0"><code>${escape(text)}</code></pre><button type="button" data-copy>Copy</button></div>`;
      },
    },
    hooks: { postprocess: (html) => html.replaceAll("<table>", '<div class="table"><table>').replaceAll("</table>", "</table></div>") },
  });
  return { html: md.parse(source, { async: false }), headings };
}

import { sections } from "@/lib/docs";

export const dynamic = "force-static";

// An index for language models, in the format described at llmstxt.org.
export function GET() {
  const body = [
    "# Quirkettle",
    "> A local tool that tests how a payment backend handles Razorpay-style webhooks when they arrive late, twice, out of order, concurrently or unsigned. It sends signed synthetic events, reads the backend's state, and reports which invariants broke.",
    "Never point it at live systems or use live payment credentials. Start with \"Use with an LLM\". Every page in one file: [/llms-full.txt](/llms-full.txt)",
    ...sections.map((s) => [`## ${s.name}`, "", ...s.pages.map((p) => `- [${p.title}](/docs/${p.slug}.md): ${p.about}`)].join("\n")),
  ];
  return new Response(body.join("\n\n") + "\n", { headers: { "Content-Type": "text/plain; charset=utf-8" } });
}

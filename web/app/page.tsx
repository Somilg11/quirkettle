import { ArrowRight, ChevronDown } from "lucide-react";
import Link from "next/link";
import type { ReactNode } from "react";
import { Flames } from "@/components/flames";
import { Code } from "@/components/landing/code";
import { Failures } from "@/components/landing/failures";
import { Heading, Strip } from "@/components/landing/section";
import { Usage } from "@/components/landing/usage";
import { Logo } from "@/components/logo";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { about, jsonLd, repo, share, site } from "@/lib/site";

export const metadata = { ...share("Quirkettle: fault testing for payment webhooks", about, "/"), title: { absolute: "Quirkettle: fault testing for payment webhooks" } };

const starts = [
  ["duplicate-capture", "Duplicate capture"],
  ["captured-before-authorized", "Out of order"],
  ["timeout-after-commit", "Slow answer"],
  ["tampered-signature", "Forged event"],
] as const;

// What the runner reproduces, as documented by Razorpay.
const wire = [
  ["X-Razorpay-Signature", "HMAC-SHA256 of the raw body"],
  ["x-razorpay-event-id", "Same ID on every redelivery"],
  ["At least once", "Duplicates are normal"],
  ["No fixed order", "Any event can come first"],
] as const;

const stages = [
  {
    name: "Write a scenario", href: "/docs/scenario-format", go: "Scenario format",
    parts: [
      ["Library", "Twelve curated failures, from a plain duplicate to a tampered signature."],
      ["Drafting", "Describe a failure in a sentence. Gemini or Groq drafts it, or a keyword composer when no key is set."],
      ["Compiler", "Rejects unknown events and fields, then turns the YAML and a seed into one fixed plan."],
    ],
  },
  {
    name: "Deliver it", href: "/dashboard", go: "Pick a target",
    parts: [
      ["Runner", "Signs each event as Razorpay does and sends it in order, shuffled or all at once."],
      ["Faults", "Drops connections, loses responses, times out, breaks storage and retries like a gateway."],
      ["Demo merchants", "Three small backends that store orders in SQLite. Every run starts from empty state."],
    ],
  },
  {
    name: "Judge the result", href: "/runs", go: "Open runs",
    parts: [
      ["Reference model", "Works out what the order should look like. The AI never sets expected values."],
      ["Invariants", "Compare that with the state the merchant stored. State that cannot be read never counts as a pass."],
      ["Trace", "Puts every delivery and state change on one time axis, so overlaps are visible."],
    ],
  },
  {
    name: "Reproduce and fix", href: "/compare", go: "Compare targets",
    parts: [
      ["Minimiser", "Reruns a failure with fewer deliveries until only the ones that matter are left."],
      ["Replay and compare", "Sends the same plan again, to the same target or to a fixed one."],
      ["Reports", "JUnit, JSON and a replay bundle, with exit codes that CI can act on."],
    ],
  },
] as const;

const faults = ["Duplicate", "Out of order", "Concurrent", "Tampered body", "Missing signature", "Connection drop", "Response lost", "Timeout after commit", "Storage unavailable", "Up to 3 retries", "Seeded jitter"];

const prompt = `Read http://127.0.0.1:3000/llms-full.txt. Then test the
webhook handler in this repository with Quirkettle:
add the three test routes to the test build only,
register the target, run the suite, and fix what
fails. Do not change scenarios or expected values
to make a run pass.`;

const merchants = [
  ["demo-fixed", "One transaction, unique events", 12, 12],
  ["demo-racy", "Checks first, writes later", 11, 12],
  ["demo-buggy", "Five planted defects", 1, 12],
] as const;

const authors = [
  ["Offline composer", "Keywords, no AI", 16, 24],
  ["Gemini", "gemini-3.5-flash-lite", 20, 24],
  ["Groq", "openai/gpt-oss-20b", 11, 24],
] as const;

const safety = [
  ["Synthetic data only", "Order and payment IDs must carry a demo prefix. No money moves and Razorpay is never contacted."],
  ["Live keys refused", "Secrets that start with rzp_live and Razorpay's own hosts are rejected when a target is registered."],
  ["Targets come from you", "A scenario, the API or an AI draft can only name a registered target. None of them can supply a URL."],
  ["Stays on your machine", "The API listens on loopback and checks the host and origin. Runs are stored in a local SQLite file."],
] as const;

const questions: [string, ReactNode][] = [
  ["Do I need an account or an API key?", "No. Everything works offline. A Gemini or Groq key only changes who drafts a scenario from your sentence."],
  ["Can I test my own backend?", <>Yes, a test or staging build. Add three routes and register it in a small file. <Link className="link" href="/docs/your-backend">The guide</Link> has a complete example in one Node file.</>],
  ["Can the AI make a broken backend pass?", "No. Expected values come from a reference model in the code. If a draft leaves out an important check, Quirkettle adds it and tells you."],
  ["What does “unknown” mean?", "Some state could not be read, or the target cannot simulate a fault. Quirkettle then claims nothing, and the CLI exits with 3 instead of 0."],
  ["Is this a Razorpay product?", "No. It is an independent tool that follows Razorpay's public webhook documentation. It is not affiliated with or endorsed by Razorpay."],
];

function Bars({ rows }: { rows: readonly (readonly [string, string, number, number])[] }) {
  return (
    <ul>
      {rows.map(([name, note, n, of]) => (
        <li key={name} className="grid grid-cols-[150px_minmax(0,1fr)_52px] items-center gap-3 border-t px-4 py-2.5">
          <span><span className="block font-medium">{name}</span><span className="block text-xs text-muted-foreground">{note}</span></span>
          <span className="h-5 rounded-sm bg-[repeating-linear-gradient(90deg,var(--line)_0_6px,transparent_6px_8px)]">
            <span className="block h-full rounded-sm bg-[repeating-linear-gradient(90deg,var(--bar)_0_6px,var(--surface)_6px_8px)]" style={{ width: `${(n / of) * 100}%` }} />
          </span>
          <span className="text-right font-mono text-xs">{n} / {of}</span>
        </li>
      ))}
    </ul>
  );
}

export default function Landing() {
  return (
    <div className="landing -mt-4">
      <script type="application/ld+json" dangerouslySetInnerHTML={jsonLd({
        "@type": "SoftwareApplication", name: "Quirkettle", description: about, url: site, image: `${site}/opengraph-image`,
        applicationCategory: "DeveloperApplication", operatingSystem: "macOS, Linux, Docker", sameAs: repo,
        offers: { "@type": "Offer", price: 0, priceCurrency: "USD" },
      })} />
      <section className="hero relative ml-[calc(50%-50vw)] w-screen">
        <Flames className="absolute inset-x-0 bottom-0 h-52 w-full md:h-[380px]" />
        <div className="relative mx-auto grid max-w-[720px] justify-items-center gap-4 px-4 pt-8 pb-20 text-center *:min-w-0 md:pt-10 md:pb-28">
          <Logo height={72} />
          <h1 className="text-[34px] leading-[1.05] tracking-tight md:text-[54px]">Break your payment webhooks <span className="text-link">before production does</span></h1>
          <p className="max-w-[54ch] text-[15px] text-muted-foreground">
            Quirkettle sends signed, Razorpay-style test events late, twice, out of order or all at once. Then it reads what your backend stored and shows what went wrong.
          </p>
          <div className="flex flex-wrap justify-center gap-2">
            <Button asChild><Link href="/dashboard">Open dashboard<ArrowRight aria-hidden="true" /></Link></Button>
            <Button asChild variant="outline"><Link href="/docs/quickstart">Read the docs</Link></Button>
          </div>
          <form action="/dashboard" className="mt-4 w-full max-w-[600px] rounded-2xl bg-card text-left shadow-[0_16px_48px_rgb(0_0_0/0.16)]">
            <Input name="idea" aria-label="Describe a failure" minLength={5} maxLength={500} required autoComplete="off"
              className="h-12 text-ellipsis rounded-t-2xl rounded-b-none bg-transparent px-4 text-base max-md:h-12" placeholder="What if the gateway sends the same capture three times?" />
            <div className="flex items-center gap-1.5 border-t p-2">
              <div className="flex min-w-0 flex-1 flex-wrap gap-1.5">
                {starts.map(([name, label]) => (
                  <Button key={name} asChild variant="secondary" size="sm" className="bg-muted font-normal"><Link href={`/dashboard?scenario=${name}`}>{label}</Link></Button>
                ))}
              </div>
              <Button aria-label="Continue in the dashboard" className="w-12 self-end"><ArrowRight aria-hidden="true" /></Button>
            </div>
          </form>
        </div>
      </section>

      <div className="mx-auto max-w-[1120px] border-x *:min-w-0">
        <dl className="rule grid grid-cols-2 md:grid-cols-4">
          {wire.map(([name, text]) => (
            <div key={name} className="border-r px-4 py-4 max-md:border-b md:last:border-r-0 max-md:even:border-r-0">
              <dt className="font-mono text-xs font-medium break-words">{name}</dt><dd className="text-muted-foreground">{text}</dd>
            </div>
          ))}
        </dl>
        <div className="rule h-8" />

        <section aria-labelledby="failures">
          <Strip n="01" name="The problem" />
          <Heading id="failures" seed={7} title="A webhook handler can be right once and" accent="wrong the second time">
            Payment gateways retry, reorder and overlap. Pick a failure to see what it did to a careless backend and to a careful one.
          </Heading>
          <Failures />
        </section>
        <div className="rule h-8" />

        <section aria-labelledby="how">
          <Strip n="02" name="How it works" />
          <Heading id="how" seed={23} title="From one sentence to" accent="the smallest failing case">
            Four stages, twelve parts. Each does one job, and you can inspect what passes between them.
          </Heading>
          <ol className="rule grid sm:grid-cols-2 lg:grid-cols-4">
            {stages.map((s, i) => (
              <li key={s.name} className="flex flex-col gap-3 border-r p-4 max-lg:border-b lg:last:border-r-0">
                <h3 className="text-base"><span className="mr-1.5 font-mono text-xs text-link">{i + 1}</span>{s.name}</h3>
                <dl className="grid gap-2">
                  {s.parts.map(([name, text]) => (
                    <div key={name}><dt className="font-medium">{name}</dt><dd className="text-muted-foreground">{text}</dd></div>
                  ))}
                </dl>
                <Link className="link tap mt-auto self-start font-medium" href={s.href}>{s.go}</Link>
              </li>
            ))}
          </ol>
        </section>
        <div className="rule h-8" />

        <section aria-labelledby="use">
          <Strip n="03" name="Use it anywhere" />
          <Heading id="use" seed={41} title="In a browser, a terminal or" accent="your pipeline">
            The dashboard, the CLI and the API run the same engine and share the same history.
          </Heading>
          <Usage />
        </section>
        <div className="rule h-8" />

        <section aria-labelledby="faults">
          <Strip n="04" name="Faults" />
          <div className="rule relative bg-primary text-white">
            <Flames tone="blue" className="absolute inset-x-0 bottom-0 h-40 w-full md:h-[300px]" />
            <div className="relative mx-auto grid max-w-[600px] justify-items-center gap-4 px-4 pt-14 pb-24 text-center">
              <h2 id="faults" className="text-[26px] leading-tight md:text-[34px]">Everything a bad network can do, on demand</h2>
              <p className="max-w-[56ch] text-base">Combine faults in one scenario. The faults really happen: requests overlap, clients time out and writes fail.</p>
              <ul className="flex flex-wrap justify-center gap-1.5">
                {faults.map((f) => <li key={f} className="rounded-full bg-black/30 px-2.5 py-1">{f}</li>)}
              </ul>
              <Button asChild className="bg-white text-black hover:bg-white/90"><Link href="/docs/scenario-format">See every field<ArrowRight aria-hidden="true" /></Link></Button>
            </div>
          </div>
        </section>
        <div className="rule h-8" />

        <section aria-labelledby="agents">
          <Strip n="05" name="For coding agents" />
          <Heading id="agents" seed={59} title="Hand the job to" accent="your coding agent">
            Every page of the documentation is also plain Markdown, with rules that stop an agent from editing the test instead of the bug.
          </Heading>
          <div className="rule grid md:grid-cols-2 *:min-w-0">
            <div className="grid content-start gap-3 p-4 *:min-w-0 max-md:border-b md:border-r">
              <p className="text-base"><strong className="font-semibold">Paste a prompt.</strong> <span className="text-muted-foreground">It points your agent at the docs and says what it must not change.</span></p>
              <div className="rounded-lg bg-card"><Code text={prompt} label="Prompt" copyable /></div>
              <Link className="link tap justify-self-start font-medium" href="/docs/llm">Rules and workflow for agents</Link>
            </div>
            <div className="grid content-start gap-3 p-4 *:min-w-0">
              <p className="text-base"><strong className="font-semibold">Or fetch the docs.</strong> <span className="text-muted-foreground">An index, one page at a time, or everything in one file.</span></p>
              <div className="rounded-lg bg-card">
                <Code label="Terminal" copyable text={`curl -s http://127.0.0.1:3000/llms.txt
curl -s http://127.0.0.1:3000/docs/api.md
curl -s http://127.0.0.1:3000/llms-full.txt`} />
              </div>
              <a className="link tap justify-self-start font-medium" href="/llms.txt">llms.txt</a>
            </div>
          </div>
        </section>
        <div className="rule h-8" />

        <section aria-labelledby="results">
          <Strip n="06" name="Measured results" />
          <Heading id="results" seed={83} title="It finds the planted bugs and" accent="leaves good code alone">
            Measured on 30 December 2026 on one laptop. The defects were planted by the author of the scenarios, so this shows that the checks work, not how many bugs your code has.
          </Heading>
          <div className="rule grid md:grid-cols-2 *:min-w-0">
            <div className="max-md:border-b md:border-r">
              <p className="p-4 text-base"><strong className="font-semibold">Curated scenarios passed.</strong> <span className="text-muted-foreground">The racy merchant fails only when requests truly overlap.</span></p>
              <Bars rows={merchants} />
            </div>
            <div>
              <p className="p-4 text-base"><strong className="font-semibold">Drafts with everything asked for.</strong> <span className="text-muted-foreground">24 sentences, one run each on free quotas. Three Groq misses were rate limits.</span></p>
              <Bars rows={authors} />
            </div>
          </div>
          <p className="border-t px-4 py-3"><Link className="link font-medium" href="https://github.com/Somilg11/quirkettle/blob/master/docs/evaluation.md">Method, commands and limits</Link></p>
        </section>
        <div className="rule h-8" />

        <section aria-labelledby="safety">
          <Strip n="07" name="Safety and questions" />
          <Heading id="safety" seed={101} title="Built to stay away from" accent="real money">
            A tool that forges payment events should be hard to point at the wrong place.
          </Heading>
          <dl className="rule grid sm:grid-cols-2 lg:grid-cols-4">
            {safety.map(([name, text]) => (
              <div key={name} className="border-r p-4 max-lg:border-b lg:last:border-r-0"><dt className="mb-1 text-base font-semibold">{name}</dt><dd className="text-muted-foreground">{text}</dd></div>
            ))}
          </dl>
          <div className="rule">
            {questions.map(([q, a]) => (
              <details key={q} className="group border-b last:border-b-0">
                <summary className="flex list-none items-center justify-between gap-3 px-4 py-3 text-base font-medium hover:bg-accent [&::-webkit-details-marker]:hidden">
                  {q}<ChevronDown className="size-4 shrink-0 text-muted-foreground group-open:rotate-180" aria-hidden="true" />
                </summary>
                <p className="max-w-[75ch] px-4 pb-4 text-muted-foreground">{a}</p>
              </details>
            ))}
          </div>
        </section>
      </div>

      <section className="rule relative after:hidden ml-[calc(50%-50vw)] w-screen">
        <Flames className="absolute inset-x-0 bottom-0 h-40 w-full md:h-[260px]" />
        <div className="relative mx-auto grid max-w-[560px] justify-items-center gap-3 px-4 pt-14 pb-24 text-center">
          <Logo height={52} />
          <h2 className="text-[26px] leading-tight md:text-[34px]">Watch it catch a bug</h2>
          <p className="text-base text-muted-foreground">The demo merchants are ready. Choose a scenario, run it, and watch the careless one ship an order four times.</p>
          <div className="flex flex-wrap justify-center gap-2">
            <Button asChild><Link href="/dashboard?scenario=concurrent-duplicate-capture">Try the four-at-once failure</Link></Button>
            <Button asChild variant="outline"><Link href="/docs/your-backend">Test your own backend</Link></Button>
          </div>
        </div>
      </section>
    </div>
  );
}

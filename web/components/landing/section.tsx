import type { ReactNode } from "react";

const TOTAL = "07";

/** The strip that opens each section, such as "[ 01 / 07 ] The problem". */
export function Strip({ n, name }: { n: string; name: string }) {
  return (
    <div className="rule grid h-10 grid-cols-[1fr_auto] md:grid-cols-2 items-center">
      <p className="px-4 whitespace-nowrap font-mono text-xs text-muted-foreground uppercase">
        [ <span className="text-link">{n}</span> / {TOTAL} ] <span className="ml-1">{name}</span>
      </p>
      <span className="h-full border-l" />
    </div>
  );
}

/** Scattered pixels, denser towards the sides. The same seed gives the same field. */
function Pixels({ seed }: { seed: number }) {
  let path = "";
  let state = seed;
  for (let y = 0; y < 22; y++) {
    for (let x = 0; x < 112; x++) {
      state = (state * 48271) % 2147483647;
      const edge = Math.abs(x / 111 - 0.5) * 2;
      const wave = 0.5 + 0.5 * Math.sin(x * 0.21 + seed) * Math.cos(y * 0.33 + x * 0.05);
      if (state / 2147483647 < (edge - 0.45) * wave) path += `M${x * 10} ${y * 10 + 2}h5`;
    }
  }
  return (
    <svg className="absolute inset-0 size-full text-[var(--line)] max-md:hidden" viewBox="0 0 1120 220" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
      <path d={path} stroke="currentColor" strokeWidth="5" />
    </svg>
  );
}

export function Heading({ id, title, accent, children, seed }: { id: string; title: string; accent: string; children: ReactNode; seed: number }) {
  return (
    <div className="rule">
      <Pixels seed={seed} />
      <div className="relative mx-auto grid max-w-[620px] justify-items-center gap-2 px-4 py-12 text-center">
        <h2 id={id} className="text-[26px] leading-tight md:text-[34px]">{title} <span className="text-link">{accent}</span></h2>
        <p className="max-w-[60ch] text-base text-muted-foreground">{children}</p>
      </div>
    </div>
  );
}

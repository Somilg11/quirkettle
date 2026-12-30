"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Logo } from "@/components/logo";
import { Button } from "@/components/ui/button";

const links = [
  { href: "/dashboard", label: "Scenarios" },
  { href: "/runs", label: "Runs" },
  { href: "/compare", label: "Compare" },
  { href: "/docs", label: "Docs" },
];

export function Nav() {
  const path = usePathname();
  return (
    <header className={`bg-[#000] text-white dark:border-b [&_:focus-visible]:outline-white ${path === "/" ? "sticky top-0 z-20" : ""}`}>
      <div className="mx-auto flex h-11 max-w-[1200px] items-stretch gap-5 px-4 max-sm:gap-3">
        <Link className="flex items-center gap-1.5 font-display text-base font-bold" href="/">
          <Logo />
          <span className="max-[359px]:sr-only">Quirkettle</span>
        </Link>
        {path === "/" ? (
          <nav aria-label="Main" className="ml-auto flex items-stretch gap-4">
            <a className="flex items-center text-white/80 hover:text-white max-md:hidden" href="#failures">Failures</a>
            <a className="flex items-center text-white/80 hover:text-white max-md:hidden" href="#how">How it works</a>
            <a className="flex items-center text-white/80 hover:text-white max-md:hidden" href="#results">Results</a>
            <Link className="flex items-center text-white/80 hover:text-white" href="/docs">Docs</Link>
            <a className="flex items-center text-white/80 hover:text-white" href="https://github.com/Somilg11/quirkettle">GitHub</a>
            <Button asChild size="sm" className="self-center max-md:h-8"><Link href="/dashboard">Dashboard</Link></Button>
          </nav>
        ) : (
          <nav aria-label="Main" className="flex gap-4 max-sm:gap-3">
            {links.map((l) => (
              <Link key={l.href} href={l.href} aria-current={path.startsWith(l.href) ? "page" : undefined}
                className="flex items-center border-y-2 border-transparent text-white/80 hover:text-white aria-[current=page]:border-b-[#3d8eff] aria-[current=page]:text-white">
                {l.label}
              </Link>
            ))}
          </nav>
        )}
      </div>
    </header>
  );
}

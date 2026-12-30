"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

const links = [
  { href: "/", label: "Scenarios", on: (p: string) => p === "/" },
  { href: "/runs", label: "Runs", on: (p: string) => p.startsWith("/runs") },
  { href: "/compare", label: "Compare", on: (p: string) => p.startsWith("/compare") },
];

export function Nav() {
  const path = usePathname();
  return (
    <header className="top">
      <Link className="brand" href="/">
        <svg width="22" height="22" viewBox="0 0 32 32" aria-hidden="true">
          <rect width="32" height="32" rx="8" fill="#1566f1" />
          <path d="M7 11h13M7 16h18M7 21h9" stroke="#fff" strokeWidth="3" strokeLinecap="round" />
        </svg>
        Quirkettle
      </Link>
      <nav aria-label="Main">
        {links.map((l) => (
          <Link key={l.href} href={l.href} aria-current={l.on(path) ? "page" : undefined}>{l.label}</Link>
        ))}
      </nav>
    </header>
  );
}

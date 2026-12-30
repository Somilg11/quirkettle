"use client";

import type { MouseEvent } from "react";
import { Button } from "@/components/ui/button";

export async function copy(button: HTMLButtonElement, text: string) {
  const label = button.textContent;
  try {
    await navigator.clipboard.writeText(text);
    button.textContent = "Copied";
  } catch {
    button.textContent = "Copy failed";
  }
  setTimeout(() => { button.textContent = label; }, 1500);
}

/** Shows Markdown from this repository, already rendered at build time. */
export function DocBody({ html }: { html: string }) {
  function onClick(e: MouseEvent) {
    const button = e.target instanceof HTMLElement ? e.target.closest<HTMLButtonElement>("button[data-copy]") : null;
    if (button) void copy(button, button.previousElementSibling?.textContent ?? "");
  }
  return <article className="md" onClick={onClick} dangerouslySetInnerHTML={{ __html: html }} />;
}

export const CopyPage = ({ text }: { text: string }) => (
  <Button type="button" variant="outline" size="sm" onClick={(e) => void copy(e.currentTarget, text)}>Copy as Markdown</Button>
);

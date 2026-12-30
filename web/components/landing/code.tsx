"use client";

import { copy } from "@/components/doc";
import { Button } from "@/components/ui/button";

/** Numbered code. Quoted text is coloured and comments are dimmed. */
export function Code({ text, label, copyable }: { text: string; label: string; copyable?: boolean }) {
  return (
    <div className="flex h-full min-w-0 flex-col">
      <div className="flex h-9 items-center justify-between border-b px-3 font-mono text-xs text-muted-foreground">
        {label}
        {copyable && <Button type="button" variant="ghost" size="xs" className="font-sans" onClick={(e) => void copy(e.currentTarget, text)}>Copy</Button>}
      </div>
      <pre className="flex-1 overflow-x-auto py-3 pr-3 leading-[1.7]" tabIndex={0} aria-label={label}>
        <code>
          {text.split("\n").map((line, i) => (
            <span key={i} className="block">
              <span className="mr-3 inline-block w-8 text-right text-muted-foreground select-none" aria-hidden="true">{i + 1}</span>
              {line.split(/("[^"]*"|(?:^|\s)#.*$)/).map((part, j) =>
                part.startsWith('"') ? <span key={j} className="text-link">{part}</span>
                  : part.trimStart().startsWith("#") ? <span key={j} className="text-muted-foreground">{part}</span>
                    : part)}
              {"\n"}
            </span>
          ))}
        </code>
      </pre>
    </div>
  );
}

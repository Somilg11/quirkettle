import { cn } from "@/lib/utils";

const Block = ({ className }: { className?: string }) => <div className={cn("rounded-lg bg-border motion-safe:animate-pulse", className)} />;

/** Grey shapes in the size of what is coming, so the page does not jump. */
export function Loading({ label, shape }: { label: string; shape: "scenarios" | "run" | "list" }) {
  return (
    <div role="status">
      <span className="sr-only">{label}</span>
      {shape === "scenarios" && <div className="grid gap-3 md:grid-cols-[230px_minmax(0,1fr)]"><Block className="h-[400px]" /><Block className="h-[400px]" /></div>}
      {shape === "run" && <div className="grid gap-3"><Block className="h-7 w-64 max-w-full" /><Block className="h-4 w-40" /><Block className="h-[190px]" /><Block className="h-[320px]" /></div>}
      {shape === "list" && <Block className="h-[320px]" />}
    </div>
  );
}

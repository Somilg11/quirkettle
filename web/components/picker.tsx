import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { cn } from "@/lib/utils";

interface Props {
  label: string;
  value: string;
  onChange: (value: string) => void;
  options: { value: string; label: string }[];
  /** Keeps the label for screen readers only. */
  bare?: boolean;
  className?: string;
}

export function Picker({ label, value, onChange, options, bare, className }: Props) {
  return (
    <div className="grid gap-1">
      {!bare && <span className="text-xs font-medium" aria-hidden="true">{label}</span>}
      <Select value={value} onValueChange={onChange}>
        <SelectTrigger aria-label={label} className={cn("min-w-32", className)}><SelectValue /></SelectTrigger>
        <SelectContent position="popper" align="start">
          {options.map((o) => <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>)}
        </SelectContent>
      </Select>
    </div>
  );
}

export const names = (targets: { name: string }[]) => targets.map((t) => ({ value: t.name, label: t.name }));

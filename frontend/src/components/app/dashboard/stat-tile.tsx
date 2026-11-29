import type { LucideIcon } from "lucide-react";

type Tone = "primary" | "success" | "warning" | "neutral";

const TONE: Record<Tone, string> = {
  primary: "bg-primary/10 text-primary",
  success: "bg-success/10 text-success",
  warning: "bg-warning/10 text-warning",
  neutral: "bg-muted text-muted-foreground",
};

interface StatTileProps {
  label: string;
  value: string;
  hint?: string;
  icon?: LucideIcon;
  tone?: Tone;
  /** Legacy emphasis from the older pages: "amber" is rendered as the primary tone. */
  accent?: "dark" | "amber";
  valueClassName?: string;
}

export function StatTile({ label, value, hint, icon: Icon, tone, accent, valueClassName = "text-foreground" }: StatTileProps) {
  const resolvedTone: Tone = tone ?? (accent === "amber" ? "primary" : "neutral");
  return (
    <div className="rounded-xl border border-border bg-card p-4 shadow-sm">
      <div className="flex items-start justify-between gap-3">
        <p className="text-xs font-medium text-muted-foreground">{label}</p>
        {Icon && (
          <span className={`inline-flex size-8 shrink-0 items-center justify-center rounded-lg ${TONE[resolvedTone]}`}>
            <Icon className="size-4" strokeWidth={1.8} />
          </span>
        )}
      </div>
      <p className={`mt-2 text-2xl font-semibold tracking-tight tabular-nums ${valueClassName}`}>{value}</p>
      {hint && <p className="mt-1 truncate text-xs text-muted-foreground">{hint}</p>}
    </div>
  );
}

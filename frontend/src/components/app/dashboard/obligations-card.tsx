import { Landmark } from "lucide-react";
import type { Obligation } from "./obligations";

const MONTH_SHORT = ["JAN", "FEB", "MAR", "APR", "MEI", "JUN", "JUL", "AGU", "SEP", "OKT", "NOV", "DES"];

export function ObligationsCard({ items }: { items: Obligation[] }) {
  return (
    <div className="h-full rounded-xl border border-border bg-card p-5 shadow-sm">
      <h2 className="text-sm font-semibold text-foreground">Kalender kewajiban</h2>
      <p className="text-xs text-muted-foreground">Setoran dan pelaporan terdekat</p>
      <ul className="mt-4 space-y-3">
        {items.slice(0, 5).map((o) => {
          const urgent = o.daysLeft <= 7;
          return (
            <li key={o.key} className="flex items-center gap-3">
              <div className={`w-11 shrink-0 rounded-lg py-1 text-center ${urgent ? "bg-warning/10 text-warning" : "bg-muted text-muted-foreground"}`}>
                <p className="text-[9px] font-semibold">{MONTH_SHORT[o.due.getMonth()]}</p>
                <p className="text-base font-semibold leading-4 text-foreground">{o.due.getDate()}</p>
              </div>
              <div className="min-w-0 flex-1">
                <p className="flex items-center gap-1.5 truncate text-sm text-foreground">
                  <Landmark className="size-3.5 shrink-0 text-muted-foreground" strokeWidth={1.6} /> {o.title}
                </p>
                <p className="text-xs text-muted-foreground">Masa {o.masa}</p>
              </div>
              <span className={`shrink-0 text-xs tabular-nums ${urgent ? "font-medium text-warning" : "text-muted-foreground"}`}>
                {o.daysLeft === 0 ? "hari ini" : `${o.daysLeft} hari`}
              </span>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

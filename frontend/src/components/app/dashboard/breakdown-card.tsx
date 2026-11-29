"use client";

import { Cell, Pie, PieChart } from "recharts";
import { ChartContainer, type ChartConfig } from "@/components/ui/chart";
import { CHART_COLORS } from "./chart-theme";

export interface Slice {
  name: string;
  value: number;
}

const config = {} satisfies ChartConfig;

export function DonutCard({ title, slices, centerLabel }: { title: string; slices: Slice[]; centerLabel: string }) {
  const total = slices.reduce((a, s) => a + s.value, 0);
  return (
    <div className="rounded-xl border border-border bg-card p-5 shadow-sm h-full">
      <h2 className="text-sm font-semibold text-foreground">{title}</h2>
      {total === 0 ? (
        <p className="py-12 text-center text-sm text-muted-foreground">Belum ada data.</p>
      ) : (
        <div className="mt-4 flex items-center gap-6">
          <div className="relative size-36 shrink-0">
            <ChartContainer config={config} className="size-36">
              <PieChart>
                <Pie data={slices} dataKey="value" innerRadius={50} outerRadius={68} stroke="none" paddingAngle={1}>
                  {slices.map((_, i) => (
                    <Cell key={i} fill={CHART_COLORS[i % CHART_COLORS.length]} />
                  ))}
                </Pie>
              </PieChart>
            </ChartContainer>
            <div className="absolute inset-0 flex flex-col items-center justify-center">
              <span className="text-xl font-semibold text-foreground">{total}</span>
              <span className="text-xs text-muted-foreground">{centerLabel}</span>
            </div>
          </div>
          <ul className="flex-1 space-y-2">
            {slices.map((s, i) => (
              <li key={s.name} className="flex items-center gap-2 text-sm text-foreground">
                <span className="size-2.5 rounded-full" style={{ background: CHART_COLORS[i % CHART_COLORS.length] }} />
                <span className="flex-1 truncate">{s.name}</span>
                <span className="w-10 text-right tabular-nums">{s.value}</span>
                <span className="w-10 text-right text-xs text-muted-foreground">{Math.round((s.value / total) * 100)}%</span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}

export function BarsCard({ title, rows, footer }: { title: string; rows: Slice[]; footer?: string }) {
  const max = Math.max(1, ...rows.map((r) => r.value));
  return (
    <div className="rounded-xl border border-border bg-card p-5 shadow-sm h-full">
      <h2 className="text-sm font-semibold text-foreground">{title}</h2>
      {rows.length === 0 ? (
        <p className="py-12 text-center text-sm text-muted-foreground">Belum ada data.</p>
      ) : (
        <ul className="mt-4 space-y-3">
          {rows.map((r, i) => (
            <li key={r.name} className="flex items-center gap-3 text-sm text-foreground">
              <span className="w-28 truncate">{r.name}</span>
              <span className="flex-1 h-2 rounded-full bg-muted overflow-hidden">
                <span className="block h-full rounded-full" style={{ width: `${(r.value / max) * 100}%`, background: CHART_COLORS[i % CHART_COLORS.length] }} />
              </span>
              <span className="w-8 text-right tabular-nums">{r.value}</span>
            </li>
          ))}
        </ul>
      )}
      {footer && <p className="mt-4 text-xs text-muted-foreground">{footer}</p>}
    </div>
  );
}

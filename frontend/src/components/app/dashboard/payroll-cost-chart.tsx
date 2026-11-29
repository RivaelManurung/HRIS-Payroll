"use client";

import { Area, AreaChart, CartesianGrid, XAxis, YAxis } from "recharts";
import { ChartContainer, ChartTooltip, ChartTooltipContent, type ChartConfig } from "@/components/ui/chart";
import { formatRupiah, formatRupiahCompact } from "@/lib/formatters";

export interface PeriodTotal {
  label: string;
  net: number;
}

const config = { net: { label: "Gaji bersih", color: "hsl(var(--chart-1))" } } satisfies ChartConfig;

export function PayrollCostChart({ data }: { data: PeriodTotal[] }) {
  const latest = data[data.length - 1];
  const previous = data[data.length - 2];
  const delta = latest && previous && previous.net > 0 ? ((latest.net - previous.net) / previous.net) * 100 : null;

  return (
    <div className="h-full rounded-xl border border-border bg-card p-5 shadow-sm">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h2 className="text-sm font-semibold text-foreground">Gaji bersih per periode</h2>
          <p className="text-xs text-muted-foreground">{data.length} periode terakhir</p>
        </div>
        {latest && (
          <div className="text-right">
            <p className="text-lg font-semibold tabular-nums text-foreground">{formatRupiahCompact(latest.net)}</p>
            {delta !== null && (
              <p className={`text-xs tabular-nums ${delta >= 0 ? "text-success" : "text-destructive"}`}>
                {delta >= 0 ? "▲" : "▼"} {Math.abs(delta).toFixed(1)}% dari bulan lalu
              </p>
            )}
          </div>
        )}
      </div>
      {data.length === 0 ? (
        <p className="py-16 text-center text-sm text-muted-foreground">Belum ada periode yang dihitung.</p>
      ) : (
        <ChartContainer config={config} className="mt-4 h-56 w-full">
          <AreaChart data={data} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
            <defs>
              <linearGradient id="netFill" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="hsl(var(--chart-1))" stopOpacity={0.35} />
                <stop offset="100%" stopColor="hsl(var(--chart-1))" stopOpacity={0.02} />
              </linearGradient>
            </defs>
            <CartesianGrid vertical={false} stroke="hsl(var(--border))" />
            <XAxis dataKey="label" tickLine={false} axisLine={false} tick={{ fontSize: 11, fill: "hsl(var(--muted-foreground))" }} />
            <YAxis
              width={56}
              tickLine={false}
              axisLine={false}
              tick={{ fontSize: 11, fill: "hsl(var(--muted-foreground))" }}
              tickFormatter={(v) => formatRupiahCompact(Number(v))}
            />
            <ChartTooltip content={<ChartTooltipContent formatter={(v) => formatRupiah(Number(v))} />} />
            <Area type="monotone" dataKey="net" stroke="hsl(var(--chart-1))" strokeWidth={2} fill="url(#netFill)" />
          </AreaChart>
        </ChartContainer>
      )}
    </div>
  );
}

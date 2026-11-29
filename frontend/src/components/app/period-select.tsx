"use client";

import { useEffect, useState } from "react";
import { apiFetch } from "@/lib/api";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

export interface PeriodOption {
  id: string;
  name: string;
  status: string;
}

interface PeriodSelectProps {
  value: string;
  onChange: (id: string, period: PeriodOption | undefined) => void;
  onLoaded?: (periods: PeriodOption[]) => void;
}

export function usePeriods(): PeriodOption[] {
  const [periods, setPeriods] = useState<PeriodOption[]>([]);
  useEffect(() => {
    apiFetch<PeriodOption[]>("/api/admin/payroll/periods").then((l) => setPeriods(l || [])).catch(() => setPeriods([]));
  }, []);
  return periods;
}

export function PeriodSelect({ value, onChange, periods }: PeriodSelectProps & { periods: PeriodOption[] }) {
  return (
    <Select value={value} onValueChange={(v) => onChange(v, periods.find((p) => p.id === v))} disabled={periods.length === 0}>
      <SelectTrigger aria-label="Pilih periode payroll" className="h-9 w-56 bg-card text-sm">
        <SelectValue placeholder="Belum ada periode" />
      </SelectTrigger>
      <SelectContent>
        {periods.map((p) => <SelectItem key={p.id} value={p.id} className="text-sm">{p.name}</SelectItem>)}
      </SelectContent>
    </Select>
  );
}

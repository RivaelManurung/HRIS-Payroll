"use client";

import { useEffect, useState } from "react";
import { apiFetch } from "@/lib/api";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

interface Dept {
  id: string;
  name: string;
  is_active: boolean;
}

export const ALL_DIVISIONS = "all";

/** Division filter shared by the recruitment lists; "all" means no filter. */
export function DivisionSelect({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const [depts, setDepts] = useState<Dept[]>([]);
  useEffect(() => {
    apiFetch<Dept[]>("/api/admin/departments").then((l) => setDepts((l ?? []).filter((d) => d.is_active))).catch(() => undefined);
  }, []);
  return (
    <Select value={value} onValueChange={onChange}>
      <SelectTrigger aria-label="Divisi" className="h-9 w-52 bg-card"><SelectValue /></SelectTrigger>
      <SelectContent>
        <SelectItem value={ALL_DIVISIONS}>Semua divisi</SelectItem>
        {depts.map((d) => <SelectItem key={d.id} value={d.id}>{d.name}</SelectItem>)}
      </SelectContent>
    </Select>
  );
}

export const divisionQuery = (value: string): string => (value === ALL_DIVISIONS ? "" : `?department_id=${value}`);

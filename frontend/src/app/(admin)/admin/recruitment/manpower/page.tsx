"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { Input } from "@/components/ui/input";
import { getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { useList } from "@/lib/use-list";
import { RecordTable } from "@/components/app/record-table";

interface Row {
  department_id: string;
  department: string;
  planned: string;
  actual: string;
  open_requisitions: string;
}

export default function ManpowerPage() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.recruitmentManage);
  const [year, setYear] = useState(String(new Date().getFullYear()));
  const [rows] = useList<Row>(`/api/admin/recruitment/manpower?year=${year}`);
  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Manpower Plan</h2>
        <Input aria-label="Tahun" inputMode="numeric" value={year} onChange={(e) => setYear(e.target.value.replace(/\D/g, "").slice(0, 4))} className="h-9 w-24 bg-card" />
      </div>
      <RecordTable<Row>
        rows={rows}
        rowKey={(r) => r.department_id}
        empty="Belum ada departemen."
        onRowClick={canManage ? (r) => router.push(`/admin/recruitment/manpower/${r.department_id}?year=${year}&name=${encodeURIComponent(r.department)}&planned=${r.planned}`) : undefined}
        columns={[
          { header: "Departemen", cell: (r) => <span className="font-medium text-foreground">{r.department}</span> },
          { header: "Rencana", cell: (r) => r.planned || "-", className: "text-right" },
          { header: "Aktif saat ini", cell: (r) => r.actual, className: "text-right" },
          { header: "Kebutuhan terbuka", cell: (r) => r.open_requisitions, className: "text-right" },
          { header: "Selisih", cell: (r) => (r.planned ? String(Number(r.planned) - Number(r.actual)) : "-"), className: "text-right" },
        ]}
      />
    </div>
  );
}

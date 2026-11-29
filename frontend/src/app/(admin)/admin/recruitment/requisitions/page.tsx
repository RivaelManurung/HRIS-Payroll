"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus } from "lucide-react";
import { getAuthUser } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { useList } from "@/lib/use-list";
import { ALL_DIVISIONS, DivisionSelect, divisionQuery } from "@/components/app/division-select";
import { REQUISITION_STATUS, statusOf } from "@/components/app/recruitment-meta";
import { RecordTable } from "@/components/app/record-table";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";

interface Row {
  id: string;
  title: string;
  department: string;
  headcount: string;
  hired: string;
  monthly_budget: string;
  status: string;
  created_by: string;
  created_at: string;
  approval_state: string;
  approval_label: string;
}

const APPROVAL_TEXT = (r: Row): string =>
  r.approval_state === "pending" ? `Menunggu ${r.approval_label}` : r.approval_state === "approved" ? "Semua tahap disetujui" : r.approval_state === "rejected" ? "Ditolak" : "-";

export default function RequisitionsPage() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.recruitmentManage);
  const [division, setDivision] = useState(ALL_DIVISIONS);
  const [rows] = useList<Row>(`/api/admin/recruitment/requisitions${divisionQuery(division)}`);
  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Requisition</h2>
        <div className="flex items-center gap-2">
          <DivisionSelect value={division} onChange={setDivision} />
          {canManage && <Button asChild size="sm" className="h-9 gap-1.5"><Link href="/admin/recruitment/requisitions/new"><Plus className="size-4" /> Requisition baru</Link></Button>}
        </div>
      </div>
      <RecordTable<Row>
        rows={rows}
        rowKey={(r) => r.id}
        empty="Belum ada requisition."
        onRowClick={(r) => router.push(`/admin/recruitment/requisitions/${r.id}`)}
        columns={[
          { header: "Posisi", cell: (r) => <span className="font-medium text-foreground">{r.title}</span> },
          { header: "Divisi", cell: (r) => r.department || "-" },
          { header: "Terisi", cell: (r) => `${r.hired} / ${r.headcount}`, className: "text-right" },
          { header: "Anggaran / bulan", cell: (r) => formatRupiah(Number(r.monthly_budget)), className: "text-right" },
          { header: "Persetujuan", cell: APPROVAL_TEXT },
          { header: "Dibuat oleh", cell: (r) => <div><p>{r.created_by}</p><p className="text-muted-foreground">{formatTanggal(r.created_at)}</p></div> },
          { header: "Status", cell: (r) => { const s = statusOf(REQUISITION_STATUS, r.status); return <Badge variant="outline" className={`font-medium ${s.className}`}>{s.label}</Badge>; } },
        ]}
      />
    </div>
  );
}

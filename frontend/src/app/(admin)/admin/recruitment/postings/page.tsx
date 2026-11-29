"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus } from "lucide-react";
import { getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { useList } from "@/lib/use-list";
import { ALL_DIVISIONS, DivisionSelect, divisionQuery } from "@/components/app/division-select";
import { POSTING_STATUS, statusOf } from "@/components/app/recruitment-meta";
import { RecordTable } from "@/components/app/record-table";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";

interface Row {
  id: string;
  title: string;
  channel: string;
  status: string;
  requisition: string;
  department: string;
  applicants: string;
}

export default function PostingsPage() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.recruitmentManage);
  const [division, setDivision] = useState(ALL_DIVISIONS);
  const [rows] = useList<Row>(`/api/admin/recruitment/postings${divisionQuery(division)}`);
  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Lowongan</h2>
        <div className="flex items-center gap-2">
          <DivisionSelect value={division} onChange={setDivision} />
          {canManage && <Button asChild size="sm" className="h-9 gap-1.5"><Link href="/admin/recruitment/postings/new"><Plus className="size-4" /> Lowongan baru</Link></Button>}
        </div>
      </div>
      <RecordTable<Row>
        rows={rows}
        rowKey={(r) => r.id}
        empty="Belum ada lowongan."
        onRowClick={(r) => router.push(`/admin/recruitment/postings/${r.id}`)}
        columns={[
          { header: "Lowongan", cell: (r) => <span className="font-medium text-foreground">{r.title}</span> },
          { header: "Requisition", cell: (r) => r.requisition },
          { header: "Divisi", cell: (r) => r.department || "-" },
          { header: "Kanal", cell: (r) => r.channel || "-" },
          { header: "Pelamar", cell: (r) => r.applicants, className: "text-right" },
          { header: "Status", cell: (r) => { const s = statusOf(POSTING_STATUS, r.status); return <Badge variant="outline" className={`font-medium ${s.className}`}>{s.label}</Badge>; } },
        ]}
      />
    </div>
  );
}

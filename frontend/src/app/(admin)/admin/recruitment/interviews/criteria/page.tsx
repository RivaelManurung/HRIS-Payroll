"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus } from "lucide-react";
import { getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { useList } from "@/lib/use-list";
import { RecordTable } from "@/components/app/record-table";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";

interface Row {
  id: string;
  name: string;
  position: string;
  is_active: string;
}

export default function CriteriaPage() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.recruitmentManage);
  const [rows] = useList<Row>("/api/admin/recruitment/criteria");
  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Kriteria Penilaian Interview</h2>
        {canManage && <Button asChild size="sm" className="h-9 gap-1.5"><Link href="/admin/recruitment/interviews/criteria/new"><Plus className="size-4" /> Kriteria baru</Link></Button>}
      </div>
      <RecordTable<Row>
        rows={rows}
        rowKey={(r) => r.id}
        empty="Belum ada kriteria."
        onRowClick={canManage ? (r) => router.push(`/admin/recruitment/interviews/criteria/${r.id}?name=${encodeURIComponent(r.name)}&position=${r.position}&active=${r.is_active}`) : undefined}
        columns={[
          { header: "Kriteria", cell: (r) => <span className="font-medium text-foreground">{r.name}</span> },
          { header: "Urutan", cell: (r) => r.position, className: "text-right" },
          { header: "Status", cell: (r) => <Badge variant="outline" className={`font-medium ${r.is_active === "true" ? "bg-success/10 text-success border-success/30" : "bg-muted/50 text-muted-foreground border-border"}`}>{r.is_active === "true" ? "Aktif" : "Nonaktif"}</Badge> },
        ]}
      />
    </div>
  );
}

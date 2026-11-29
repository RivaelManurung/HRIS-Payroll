"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus } from "lucide-react";
import { getAuthUser } from "@/lib/api";
import { BALANCE_MODE_LABEL, GENDER_LABEL } from "@/lib/leave-types";
import { can, P } from "@/lib/roles";
import { useList } from "@/lib/use-list";
import { RecordTable } from "@/components/app/record-table";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";

interface Row {
  id: string;
  code: string;
  name: string;
  is_paid: string;
  requires_attachment: string;
  max_consecutive_days: string;
  gender: string;
  half_day_allowed: string;
  is_active: string;
  allow_negative: string;
  max_negative: string;
  balance_mode: string;
  requests: string;
}

export default function LeaveTypesPage() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.settingsManage);
  const [rows] = useList<Row>("/api/admin/leave-types");
  const edit = (r: Row) =>
    router.push(`/admin/settings/leave-types/${r.id}?${new URLSearchParams({ code: r.code, name: r.name, max: r.max_consecutive_days, gender: r.gender, paid: r.is_paid, attachment: r.requires_attachment, half: r.half_day_allowed, active: r.is_active, mode: r.balance_mode, neg: r.allow_negative, maxneg: r.max_negative })}`);
  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Jenis Cuti</h2>
        {canManage && <Button asChild size="sm" className="h-9 gap-1.5"><Link href="/admin/settings/leave-types/new"><Plus className="size-4" /> Jenis cuti baru</Link></Button>}
      </div>
      <RecordTable<Row>
        rows={rows}
        rowKey={(r) => r.id}
        empty="Belum ada jenis cuti."
        onRowClick={canManage ? edit : undefined}
        columns={[
          { header: "Jenis cuti", cell: (r) => <div><p className="font-medium text-foreground">{r.name}</p><p className="text-muted-foreground">{r.code}</p></div> },
          { header: "Dibayar", cell: (r) => (r.is_paid === "true" ? "Ya" : "Tidak") },
          { header: "Maksimal berturut-turut", cell: (r) => `${r.max_consecutive_days} hari`, className: "text-right" },
          { header: "Berlaku untuk", cell: (r) => GENDER_LABEL[r.gender] ?? r.gender },
          { header: "Perlu lampiran", cell: (r) => (r.requires_attachment === "true" ? "Ya" : "Tidak") },
          { header: "Setengah hari", cell: (r) => (r.half_day_allowed === "true" ? "Boleh" : "Tidak") },
          { header: "Saldo", cell: (r) => <div><p>{(BALANCE_MODE_LABEL[r.balance_mode] ?? r.balance_mode).split(" (")[0]}</p>{r.allow_negative === "true" && <p className="text-muted-foreground">Boleh minus sampai {Number(r.max_negative)} hari</p>}</div> },
          { header: "Pengajuan", cell: (r) => r.requests, className: "text-right" },
          { header: "Status", cell: (r) => <Badge variant="outline" className={`font-medium ${r.is_active === "true" ? "bg-success/10 text-success border-success/30" : "bg-muted/50 text-muted-foreground border-border"}`}>{r.is_active === "true" ? "Aktif" : "Nonaktif"}</Badge> },
        ]}
      />
    </div>
  );
}

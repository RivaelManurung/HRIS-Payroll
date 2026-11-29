"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus } from "lucide-react";
import { getAuthUser } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { useList } from "@/lib/use-list";
import { OFFER_STATUS, statusOf } from "@/components/app/recruitment-meta";
import { RecordTable } from "@/components/app/record-table";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";

interface Row {
  id: string;
  candidate: string;
  email: string;
  posting: string;
  monthly_salary: string;
  start_date: string;
  status: string;
  letter_number: string;
  created_by: string;
  created_at: string;
  approval_state: string;
  approval_label: string;
  can_decide: string;
}

const APPROVAL_TEXT = (r: Row): string =>
  r.approval_state === "pending" ? `Menunggu ${r.approval_label}` : r.approval_state === "approved" ? "Semua tahap disetujui" : r.approval_state === "rejected" ? "Ditolak" : "-";

export default function OffersPage() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.recruitmentManage);
  const [rows] = useList<Row>("/api/admin/recruitment/offers");
  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Offering</h2>
        {canManage && <Button asChild size="sm" className="h-9 gap-1.5"><Link href="/admin/recruitment/offers/new"><Plus className="size-4" /> Penawaran baru</Link></Button>}
      </div>
      <RecordTable<Row>
        rows={rows}
        rowKey={(r) => r.id}
        empty="Belum ada penawaran."
        onRowClick={(r) => router.push(`/admin/recruitment/offers/${r.id}`)}
        columns={[
          { header: "Kandidat", cell: (r) => <div><p className="font-medium text-foreground">{r.candidate}</p><p className="text-muted-foreground">{r.letter_number}</p></div> },
          { header: "Posisi", cell: (r) => r.posting.replace(/^Lowongan /, "") },
          { header: "Gaji / bulan", cell: (r) => formatRupiah(Number(r.monthly_salary)), className: "text-right" },
          { header: "Mulai", cell: (r) => formatTanggal(r.start_date) },
          { header: "Persetujuan", cell: APPROVAL_TEXT },
          { header: "Dibuat oleh", cell: (r) => <div><p>{r.created_by}</p><p className="text-muted-foreground">{formatTanggal(r.created_at)}</p></div> },
          { header: "Status", cell: (r) => { const s = statusOf(OFFER_STATUS, r.status); return <Badge variant="outline" className={`font-medium ${s.className}`}>{s.label}</Badge>; } },
        ]}
      />
    </div>
  );
}

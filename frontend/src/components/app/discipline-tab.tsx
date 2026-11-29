"use client";

import Link from "next/link";
import { Plus } from "lucide-react";
import { getAuthUser } from "@/lib/api";
import { downloadFile } from "@/lib/download";
import { formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { useList } from "@/lib/use-list";
import { DISCIPLINE_KIND, DISCIPLINE_STATE } from "@/components/app/discipline-meta";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Case {
  id: string;
  kind: string;
  document_number: string;
  issued_date: string;
  valid_until: string;
  violation: string;
  state: string;
}

export function DisciplineTab({ ext }: { ext: string }) {
  const [rows] = useList<Case>(`/api/admin/discipline?employee=${encodeURIComponent(ext)}`);
  const canManage = can(getAuthUser(), P.irManage);
  const active = (rows ?? []).filter((r) => r.state === "active");

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm text-muted-foreground">
          {active.length > 0 ? `${active.length} tindakan masih berlaku: ${active.map((r) => DISCIPLINE_KIND[r.kind] ?? r.kind).join(", ")}.` : "Tidak ada tindakan disiplin yang berlaku."}
        </p>
        {canManage && <Button asChild size="sm" className="h-9 gap-1.5"><Link href={`/admin/discipline/new?employee=${encodeURIComponent(ext)}`}><Plus className="size-4" /> Terbitkan SP</Link></Button>}
      </div>
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead className="px-4">Tindakan</TableHead>
              <TableHead>Pelanggaran</TableHead>
              <TableHead>Diterbitkan</TableHead>
              <TableHead>Berlaku sampai</TableHead>
              <TableHead>Status</TableHead>
              <TableHead className="text-right pr-4">Surat</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {(rows ?? []).map((r) => {
              const st = DISCIPLINE_STATE[r.state] ?? DISCIPLINE_STATE.expired;
              return (
                <TableRow key={r.id}>
                  <TableCell className="px-4"><Link href={`/admin/discipline/${r.id}`} className="font-medium text-foreground hover:underline">{DISCIPLINE_KIND[r.kind] ?? r.kind}</Link><p className="text-sm text-muted-foreground">{r.document_number || "Belum bernomor"}</p></TableCell>
                  <TableCell className="max-w-xs truncate">{r.violation}</TableCell>
                  <TableCell>{formatTanggal(r.issued_date)}</TableCell>
                  <TableCell>{formatTanggal(r.valid_until)}</TableCell>
                  <TableCell><Badge variant="outline" className={`text-sm font-medium ${st.className}`}>{st.label}</Badge></TableCell>
                  <TableCell className="text-right pr-4">
                    {r.kind !== "verbal" && <Button variant="outline" size="sm" className="h-8 bg-card" onClick={() => downloadFile(`/api/admin/discipline/${r.id}/letter`, `${r.document_number || r.id}.pdf`)}>Unduh PDF</Button>}
                  </TableCell>
                </TableRow>
              );
            })}
            {rows && rows.length === 0 && <TableRow className="hover:bg-transparent"><TableCell colSpan={6} className="py-10 text-center text-sm text-muted-foreground">Karyawan ini belum pernah menerima tindakan disiplin.</TableCell></TableRow>}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}

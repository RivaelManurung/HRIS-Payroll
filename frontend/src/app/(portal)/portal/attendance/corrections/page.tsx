"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { correctionStatus, type Correction } from "@/lib/attendance-corrections";
import { friendlyMessage } from "@/lib/error-message";
import { formatTanggal } from "@/lib/formatters";
import { imageText } from "@/components/app/attendance-history-dialog";
import { ConfirmDialog } from "@/components/app/confirm-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

export default function MyCorrectionsPage() {
  const [items, setItems] = useState<Correction[] | null>(null);
  const [target, setTarget] = useState<Correction | null>(null);

  const load = useCallback(async () => {
    try {
      setItems((await apiFetch<Correction[]>("/api/portal/attendance/corrections")) ?? []);
    } catch (e) {
      toast.error(friendlyMessage(e, "Daftar pengajuan belum bisa dimuat"));
      setItems([]);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const cancel = async () => {
    if (!target) return;
    try {
      await apiFetch(`/api/portal/attendance/corrections/${target.id}/cancel`, { method: "POST" });
      toast.success("Pengajuan dibatalkan");
      setTarget(null);
      await load();
    } catch (e) {
      toast.error(friendlyMessage(e, "Pengajuan belum bisa dibatalkan"));
      setTarget(null);
      await load();
    }
  };

  return (
    <div className="w-full space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Pengajuan Koreksi Absensi Saya</h2>
        <div className="flex gap-2">
          <Button asChild variant="outline" size="sm" className="bg-card"><Link href="/portal/attendance">Kembali ke kehadiran</Link></Button>
          <Button asChild size="sm" className="gap-1.5"><Link href="/portal/attendance/corrections/new"><Plus className="size-4" /> Ajukan koreksi</Link></Button>
        </div>
      </div>
      <div className="overflow-hidden rounded-xl border border-border bg-card">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Tanggal</TableHead>
              <TableHead>Sebelum</TableHead>
              <TableHead>Diminta</TableHead>
              <TableHead>Alasan</TableHead>
              <TableHead>Status</TableHead>
              <TableHead className="text-right">Aksi</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items?.map((c) => {
              const st = correctionStatus(c.status);
              return (
                <TableRow key={c.id}>
                  <TableCell>{formatTanggal(c.work_date)}</TableCell>
                  <TableCell className="text-sm">{imageText(c.original)}</TableCell>
                  <TableCell className="tabular-nums">{c.requested_clock_in} / {c.requested_clock_out || "-"}</TableCell>
                  <TableCell className="max-w-xs text-sm">{c.reason}{c.decision_note && <span className="block text-muted-foreground">Keputusan: {c.decision_note}</span>}</TableCell>
                  <TableCell><Badge variant="outline" className={`text-sm font-medium ${st.className}`}>{st.label}</Badge></TableCell>
                  <TableCell className="text-right">{c.status === "pending" && <Button variant="outline" size="sm" onClick={() => setTarget(c)}>Batalkan</Button>}</TableCell>
                </TableRow>
              );
            })}
            {items && items.length === 0 && <TableRow className="hover:bg-transparent"><TableCell colSpan={6} className="py-12 text-center text-sm text-muted-foreground">Belum ada pengajuan koreksi.</TableCell></TableRow>}
          </TableBody>
        </Table>
      </div>
      <ConfirmDialog
        open={target !== null}
        onOpenChange={(o) => !o && setTarget(null)}
        title="Batalkan pengajuan koreksi?"
        description={target ? `Pengajuan koreksi tanggal ${formatTanggal(target.work_date)} dibatalkan dan tidak akan diputuskan. Absensi Anda tidak berubah. Anda dapat mengajukan lagi selama masih dalam batas koreksi.` : ""}
        confirmLabel="Batalkan pengajuan"
        destructive
        onConfirm={cancel}
      />
    </div>
  );
}

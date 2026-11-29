"use client";

import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";
import { ApiError, apiFetch, getAuthUser } from "@/lib/api";
import { correctionErrorTitle, correctionStatus, type Correction } from "@/lib/attendance-corrections";
import { friendlyMessage } from "@/lib/error-message";
import { formatTanggal } from "@/lib/formatters";
import { imageText } from "@/components/app/attendance-history-dialog";
import { ConfirmDialog } from "@/components/app/confirm-dialog";
import { ReasonDialog } from "@/components/app/reason-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

const PAGE_SIZE = 25;
const STATUS_OPTIONS = [
  { value: "pending", label: "Menunggu keputusan" },
  { value: "approved", label: "Disetujui" },
  { value: "rejected", label: "Ditolak" },
  { value: "cancelled", label: "Dibatalkan" },
  { value: "all", label: "Semua" },
];

function decisionError(e: unknown): string {
  const title = e instanceof ApiError ? correctionErrorTitle(e.code) : null;
  const message = friendlyMessage(e, "Keputusan belum bisa disimpan");
  return title ? `${title}. ${message}` : message;
}

export function AttendanceCorrectionsTab() {
  const self = getAuthUser()?.employee_external_id;
  const [status, setStatus] = useState("pending");
  const [page, setPage] = useState(1);
  const [items, setItems] = useState<Correction[] | null>(null);
  const [detail, setDetail] = useState<Correction | null>(null);
  const [approving, setApproving] = useState<Correction | null>(null);
  const [rejecting, setRejecting] = useState<Correction | null>(null);

  const load = useCallback(async () => {
    try {
      const filter = status === "all" ? "" : `&status=${status}`;
      setItems((await apiFetch<Correction[]>(`/api/admin/attendance/corrections?page=${page}&limit=${PAGE_SIZE}${filter}`)) ?? []);
    } catch (e) {
      toast.error(friendlyMessage(e, "Daftar koreksi belum bisa dimuat"));
      setItems([]);
    }
  }, [status, page]);

  useEffect(() => {
    load();
  }, [load]);

  const decide = async (c: Correction, outcome: "approve" | "reject", note: string) => {
    try {
      await apiFetch(`/api/admin/attendance/corrections/${c.id}/${outcome}`, { method: "POST", body: JSON.stringify({ note }) });
      toast.success(outcome === "approve" ? "Koreksi disetujui dan absensi diperbarui" : "Koreksi ditolak");
      setApproving(null);
      setRejecting(null);
      setDetail(null);
    } catch (e) {
      toast.error(decisionError(e));
      setApproving(null);
      setRejecting(null);
    }
    await load();
  };

  const canAct = (c: Correction) => c.status === "pending" && c.employee_id !== self;

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <div className="w-56">
          <Select value={status} onValueChange={(v) => { setStatus(v); setPage(1); }}>
            <SelectTrigger aria-label="Status pengajuan" className="bg-card"><SelectValue /></SelectTrigger>
            <SelectContent>{STATUS_OPTIONS.map((o) => <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>)}</SelectContent>
          </Select>
        </div>
        <p className="text-sm text-muted-foreground">Atasan langsung melihat timnya; pemegang izin kelola kehadiran melihat semua. Anda tidak dapat memutuskan pengajuan sendiri.</p>
      </div>
      <div className="overflow-hidden rounded-xl border border-border bg-card">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Karyawan</TableHead>
              <TableHead>Tanggal</TableHead>
              <TableHead>Sebelum</TableHead>
              <TableHead>Diminta</TableHead>
              <TableHead>Status</TableHead>
              <TableHead className="text-right">Aksi</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items?.map((c) => {
              const st = correctionStatus(c.status);
              return (
                <TableRow key={c.id}>
                  <TableCell><span className="font-medium text-foreground">{c.employee_name}</span><span className="ml-2 text-sm text-muted-foreground">{c.employee_id}</span></TableCell>
                  <TableCell>{formatTanggal(c.work_date)}</TableCell>
                  <TableCell className="text-sm">{imageText(c.original)}</TableCell>
                  <TableCell className="tabular-nums">{c.requested_clock_in} / {c.requested_clock_out || "-"}</TableCell>
                  <TableCell><Badge variant="outline" className={`text-sm font-medium ${st.className}`}>{st.label}</Badge></TableCell>
                  <TableCell className="text-right"><Button variant="outline" size="sm" onClick={() => setDetail(c)}>Detail</Button></TableCell>
                </TableRow>
              );
            })}
            {items && items.length === 0 && <TableRow className="hover:bg-transparent"><TableCell colSpan={6} className="py-12 text-center text-sm text-muted-foreground">Tidak ada pengajuan koreksi.</TableCell></TableRow>}
          </TableBody>
        </Table>
        <div className="flex items-center justify-between border-t border-border px-4 py-2 text-sm text-muted-foreground">
          <span>Halaman {page}</span>
          <div className="flex gap-2">
            <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => setPage(page - 1)}>Sebelumnya</Button>
            <Button variant="outline" size="sm" disabled={(items?.length ?? 0) < PAGE_SIZE} onClick={() => setPage(page + 1)}>Berikutnya</Button>
          </div>
        </div>
      </div>

      <Dialog open={detail !== null} onOpenChange={(o) => !o && setDetail(null)}>
        <DialogContent className="max-w-xl">
          {detail && (
            <>
              <DialogHeader>
                <DialogTitle>Koreksi absensi {detail.employee_name}</DialogTitle>
                <DialogDescription>Tanggal {formatTanggal(detail.work_date)}</DialogDescription>
              </DialogHeader>
              <div className="space-y-2 text-sm">
                <p className="text-muted-foreground">Sebelum: <span className="text-foreground">{imageText(detail.original)}</span></p>
                <p className="text-muted-foreground">Diminta: <span className="text-foreground">Masuk {detail.requested_clock_in} · Pulang {detail.requested_clock_out || "-"}</span></p>
                <p className="text-muted-foreground">Alasan: <span className="text-foreground">{detail.reason}</span></p>
                {detail.status !== "pending" && (
                  <p className="text-muted-foreground">Keputusan: <span className="text-foreground">{correctionStatus(detail.status).label}{detail.decided_by_name ? ` oleh ${detail.decided_by_name}` : ""}{detail.decision_note ? `. ${detail.decision_note}` : ""}</span></p>
                )}
                {detail.status === "pending" && detail.employee_id === self && <p className="text-muted-foreground">Ini pengajuan Anda sendiri; orang lain yang harus memutuskannya.</p>}
              </div>
              <DialogFooter>
                <Button variant="outline" onClick={() => setDetail(null)}>Tutup</Button>
                {canAct(detail) && <Button variant="outline" onClick={() => setRejecting(detail)}>Tolak</Button>}
                {canAct(detail) && <Button onClick={() => setApproving(detail)}>Setujui</Button>}
              </DialogFooter>
            </>
          )}
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={approving !== null}
        onOpenChange={(o) => !o && setApproving(null)}
        title="Setujui koreksi absensi?"
        description={approving ? `Absensi ${approving.employee_name} tanggal ${formatTanggal(approving.work_date)} langsung diganti menjadi masuk ${approving.requested_clock_in}, pulang ${approving.requested_clock_out || "-"}, dan keterlambatan dihitung ulang. Nilai lama tersimpan di riwayat. Bila periode payroll tanggal itu sudah dihitung, hitungan menjadi basi dan harus dihitung ulang.` : ""}
        confirmLabel="Setujui koreksi"
        onConfirm={() => (approving ? decide(approving, "approve", "") : undefined)}
      />
      <ReasonDialog
        open={rejecting !== null}
        onOpenChange={(o) => !o && setRejecting(null)}
        title="Tolak koreksi absensi?"
        description={rejecting ? `Pengajuan ${rejecting.employee_name} tanggal ${formatTanggal(rejecting.work_date)} ditolak dan absensi tidak berubah. Tulis alasan penolakan; karyawan akan menerimanya.` : ""}
        confirmLabel="Tolak pengajuan"
        onConfirm={async (reason) => { if (rejecting) await decide(rejecting, "reject", reason); }}
      />
    </div>
  );
}

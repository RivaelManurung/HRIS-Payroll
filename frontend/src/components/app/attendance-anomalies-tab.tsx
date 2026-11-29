"use client";

import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { DEVICE_LABELS, GEOFENCE_LABELS, KIND_LABELS, severityLabel, type Anomaly, type AnomalyEvent } from "@/lib/attendance-admin";
import { flagLabel } from "@/lib/attendance-evidence";
import { friendlyMessage } from "@/lib/error-message";
import { formatTanggal } from "@/lib/formatters";
import { Pagination } from "@/components/app/pagination";
import { ReasonDialog } from "@/components/app/reason-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

const STATUS_OPTIONS = [
  { value: "needs_review", label: "Menunggu tinjauan" },
  { value: "reviewed", label: "Sudah ditinjau" },
  { value: "all", label: "Semua" },
];

function eventSummary(e: AnomalyEvent): string {
  const parts = [KIND_LABELS[e.kind] ?? e.kind, GEOFENCE_LABELS[e.geofence_status] ?? e.geofence_status];
  if (e.distance_m !== null) parts.push(`${e.distance_m} m`);
  if (e.device_status !== "off") parts.push(DEVICE_LABELS[e.device_status] ?? e.device_status);
  return parts.join(" · ");
}

export function AttendanceAnomaliesTab({ canManage }: { canManage: boolean }) {
  const self = getAuthUser()?.employee_external_id;
  const [status, setStatus] = useState("needs_review");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(25);
  const [items, setItems] = useState<Anomaly[] | null>(null);
  const [total, setTotal] = useState(0);
  const [target, setTarget] = useState<Anomaly | null>(null);
  const [photo, setPhoto] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await apiFetch<{ items: Anomaly[]; total: number }>(`/api/admin/attendance/anomalies?status=${status}&page=${page}&limit=${pageSize}`);
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (e) {
      toast.error(friendlyMessage(e, "Gagal memuat daftar tinjauan"));
    }
  }, [status, page, pageSize]);

  useEffect(() => {
    load();
  }, [load]);

  useEffect(() => () => { if (photo) URL.revokeObjectURL(photo); }, [photo]);

  const review = async (reason: string) => {
    if (!target) return;
    try {
      await apiFetch(`/api/admin/attendance/anomalies/${target.record_id}/review`, { method: "POST", body: JSON.stringify({ reason }) });
      toast.success("Absensi ditandai sudah ditinjau");
      setTarget(null);
      await load();
    } catch (e) {
      toast.error(friendlyMessage(e, "Gagal menyimpan tinjauan"));
    }
  };

  const viewSelfie = async (eventId: string) => {
    try {
      const blob = await apiFetch<Blob>(`/api/admin/attendance/evidence/${eventId}/selfie`);
      setPhoto(URL.createObjectURL(blob));
    } catch (e) {
      toast.error(friendlyMessage(e, "Selfie tidak dapat ditampilkan"));
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <div className="w-56">
          <Select value={status} onValueChange={(v) => { setStatus(v); setPage(1); }}>
            <SelectTrigger aria-label="Status tinjauan" className="bg-card"><SelectValue /></SelectTrigger>
            <SelectContent>{STATUS_OPTIONS.map((o) => <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>)}</SelectContent>
          </Select>
        </div>
        <p className="text-sm text-muted-foreground">Tanda hanya menunjukkan absen yang janggal, bukan bukti kecurangan. Tinjau dengan konfirmasi ke karyawan atau atasannya.</p>
      </div>
      <div className="overflow-hidden rounded-xl border border-border bg-card">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Karyawan</TableHead>
              <TableHead>Tanggal</TableHead>
              <TableHead>Masuk / Pulang</TableHead>
              <TableHead>Tanda</TableHead>
              <TableHead>Bukti</TableHead>
              <TableHead>Tingkat</TableHead>
              {canManage && <TableHead className="text-right">Aksi</TableHead>}
            </TableRow>
          </TableHeader>
          <TableBody>
            {items?.map((a) => {
              const sev = severityLabel(a.severity);
              return (
                <TableRow key={a.record_id}>
                  <TableCell><span className="font-medium text-foreground">{a.name}</span><span className="ml-2 text-sm text-muted-foreground">{a.employee_external_id}</span></TableCell>
                  <TableCell>{formatTanggal(a.work_date)}</TableCell>
                  <TableCell className="tabular-nums">{a.clock_in || "-"} / {a.clock_out || "-"}</TableCell>
                  <TableCell>
                    <div className="flex flex-wrap gap-1">{a.flags.map((f) => <Badge key={f} variant="outline" className="text-sm font-medium">{flagLabel(f)}</Badge>)}</div>
                    {a.review_reason && <p className="mt-1 text-sm text-muted-foreground">Alasan tinjauan: {a.review_reason}</p>}
                  </TableCell>
                  <TableCell>
                    <ul className="space-y-1 text-sm text-muted-foreground">
                      {a.events.map((e) => (
                        <li key={e.id}>
                          {eventSummary(e)}
                          {e.has_selfie && <Button variant="link" size="sm" className="ml-1 h-auto p-0" onClick={() => viewSelfie(e.id)}>Lihat selfie</Button>}
                        </li>
                      ))}
                    </ul>
                  </TableCell>
                  <TableCell><Badge variant="outline" className={`text-sm font-medium ${sev.className}`}>{sev.label}</Badge></TableCell>
                  {canManage && (
                    <TableCell className="text-right">
                      {a.review_status === "needs_review" && (
                        a.employee_external_id === self
                          ? <span className="text-sm text-muted-foreground">Absen Anda sendiri</span>
                          : <Button variant="outline" size="sm" onClick={() => setTarget(a)}>Tinjau</Button>
                      )}
                    </TableCell>
                  )}
                </TableRow>
              );
            })}
            {items && items.length === 0 && <TableRow className="hover:bg-transparent"><TableCell colSpan={canManage ? 7 : 6} className="py-12 text-center text-sm text-muted-foreground">Tidak ada absensi yang perlu ditinjau.</TableCell></TableRow>}
          </TableBody>
        </Table>
        <Pagination page={page} pageSize={pageSize} total={total} onPage={setPage} onPageSize={(n) => { setPageSize(n); setPage(1); }} />
      </div>
      <ReasonDialog
        open={target !== null}
        onOpenChange={(o) => !o && setTarget(null)}
        title="Tandai sudah ditinjau?"
        description={target ? `Absensi ${target.name} tanggal ${formatTanggal(target.work_date)} ditandai sudah ditinjau. Tulis hasil tinjauan, misalnya dikonfirmasi atasan. Alasan tercatat di jejak audit.` : ""}
        confirmLabel="Tandai ditinjau"
        onConfirm={review}
      />
      <Dialog open={photo !== null} onOpenChange={(o) => !o && setPhoto(null)}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>Selfie absen</DialogTitle>
            <DialogDescription>Hanya untuk meninjau absen. Setiap tampilan tercatat di jejak audit; jangan disalin atau dibagikan.</DialogDescription>
          </DialogHeader>
          {photo && (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={photo} alt="Selfie yang dilampirkan pada absen" className="w-full rounded-lg border border-border" />
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}

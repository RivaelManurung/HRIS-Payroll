"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { OFFBOARDING_KIND, OFFBOARDING_STATUS } from "@/components/app/offboarding-meta";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { Badge } from "@/components/ui/badge";
import { CustomValuesCard } from "@/components/app/forms/entity-fields";
import { MAX_REASON, MIN_REASON, reasonHint } from "@/components/app/recruitment-decision";
import { Textarea } from "@/components/ui/textarea";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";

interface Detail {
  offboarding: { id: string; employee_id: string; employee_name: string; kind: string; last_working_date: string; reason: string; status: string; tasks_done: number; tasks_total: number };
  tasks: Array<{ id: string; title: string; done: boolean }>;
  settlement: { leave_balance_days: number; suggested_leave_payout: number; loan_outstanding: number; pending_requests: number };
  severance?: {
    service_years: number;
    service_months: number;
    wage_basis: number;
    up_standard_months: number;
    up_multiplier: number;
    up_amount: number;
    upmk_standard_months: number;
    upmk_multiplier: number;
    upmk_amount: number;
    uph_amount: number;
    leave_payout_amount: number;
    compensation_amount: number;
    total_severance: number;
    reason_description: string;
  };
}

export default function OffboardingDetailPage() {
  const { id } = useParams<{ id: string }>();
  const canManage = can(getAuthUser(), P.offboardingManage);
  const [data, setData] = useState<Detail | null>(null);
  const [missing, setMissing] = useState(false);
  const [dialog, setDialog] = useState<"complete" | "cancel" | null>(null);
  const [busy, setBusy] = useState(false);
  const [reason, setReason] = useState("");

  const load = useCallback(() => apiFetch<Detail>(`/api/admin/offboardings/${id}`).then(setData).catch(() => setMissing(true)), [id]);

  useEffect(() => {
    load();
  }, [load]);

  const toggle = async (taskId: string, done: boolean) => {
    try {
      await apiFetch(`/api/admin/offboardings/${id}/tasks/${taskId}`, { method: "POST", body: JSON.stringify({ done }) });
      await load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal memperbarui tugas");
    }
  };

  const act = async (action: "complete" | "cancel") => {
    setBusy(true);
    try {
      const res = await apiFetch<{ message: string; orphaned_reports?: number }>(`/api/admin/offboardings/${id}/${action}`, { method: "POST", body: JSON.stringify(action === "cancel" ? { reason: reason.trim() } : {}) });
      toast.success(res.message);
      if (res.orphaned_reports) toast.warning(`${res.orphaned_reports} karyawan kehilangan atasan. Atur atasan baru lewat Mutasi.`);
      setDialog(null);
      setReason("");
      await load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Aksi gagal");
      setDialog(null);
    } finally {
      setBusy(false);
    }
  };

  if (missing) return <p className="text-sm text-muted-foreground">Offboarding tidak ditemukan.</p>;
  if (!data) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  const { offboarding: o, tasks, settlement: s } = data;
  const st = OFFBOARDING_STATUS[o.status] ?? OFFBOARDING_STATUS.cancelled;
  const running = o.status === "in_progress";

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{o.employee_name}</h2>
            <p className="mt-1 text-sm text-muted-foreground">{OFFBOARDING_KIND[o.kind]} · hari kerja terakhir {formatTanggal(o.last_working_date)}{o.reason ? ` · ${o.reason}` : ""}</p>
          </div>
          <div className="flex items-center gap-2">
            <Badge variant="outline" className={`text-sm font-medium ${st.className}`}>{st.label}</Badge>
            {canManage && running && (
              <>
                <Button variant="outline" size="sm" onClick={() => setDialog("cancel")} className="h-8 text-sm bg-card text-destructive border-destructive/30 hover:bg-destructive/10">Batalkan</Button>
                <Button size="sm" onClick={() => setDialog("complete")} className="h-8 text-sm">Selesaikan</Button>
              </>
            )}
          </div>
        </div>
      </section>

      <div className="grid grid-cols-1 sm:grid-cols-4 gap-4">
        <StatTile label="Sisa cuti berbayar" value={`${s.leave_balance_days} hari`} />
        <StatTile label="Usulan uang cuti" value={formatRupiah(s.suggested_leave_payout)} hint="Tambahkan lewat Input Variabel bila dibayarkan" accent="amber" />
        <StatTile label="Sisa pinjaman" value={formatRupiah(s.loan_outstanding)} hint={s.loan_outstanding > 0 ? "Tutup pinjaman sebelum menyelesaikan" : undefined} />
        <StatTile label="Pengajuan menunggu" value={String(s.pending_requests)} hint="Dibatalkan saat selesai" />
      </div>

      {data.severance && (
        <div className="rounded-xl border border-border bg-card p-5 space-y-4">
          <div className="flex items-center justify-between border-b border-border pb-3">
            <div>
              <h3 className="text-sm font-semibold text-foreground">Perhitungan Pesangon & Kompensasi (PP 35/2021)</h3>
              <p className="text-xs text-muted-foreground mt-0.5">{data.severance.reason_description}</p>
            </div>
            <div className="text-right">
              <span className="text-xs text-muted-foreground">Total Hak:</span>
              <p className="text-lg font-bold text-success tabular-nums">{formatRupiah(data.severance.total_severance)}</p>
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4 text-xs">
            <div className="p-3 rounded-lg bg-muted/50 border border-border">
              <span className="text-muted-foreground">Masa Kerja:</span>
              <p className="font-semibold text-foreground text-sm mt-0.5">{data.severance.service_years} Tahun {data.severance.service_months % 12} Bulan</p>
              <p className="text-[11px] text-muted-foreground mt-1">Upah Dasar: {formatRupiah(data.severance.wage_basis)}</p>
            </div>

            <div className="p-3 rounded-lg bg-muted/50 border border-border">
              <span className="text-muted-foreground">Uang Pesangon (UP):</span>
              <p className="font-semibold text-foreground text-sm mt-0.5">{formatRupiah(data.severance.up_amount)}</p>
              <p className="text-[11px] text-muted-foreground mt-1">{data.severance.up_standard_months} bln × {data.severance.up_multiplier}x tarif</p>
            </div>

            <div className="p-3 rounded-lg bg-muted/50 border border-border">
              <span className="text-muted-foreground">Uang Penghargaan (UPMK):</span>
              <p className="font-semibold text-foreground text-sm mt-0.5">{formatRupiah(data.severance.upmk_amount)}</p>
              <p className="text-[11px] text-muted-foreground mt-1">{data.severance.upmk_standard_months} bln × {data.severance.upmk_multiplier}x tarif</p>
            </div>
          </div>

          {data.severance.compensation_amount > 0 && (
            <div className="flex items-center justify-between p-3 rounded-lg bg-indigo-50 border border-indigo-100 text-xs">
              <span className="font-medium text-indigo-900">Uang Kompensasi PKWT (Pasal 15):</span>
              <span className="font-bold text-indigo-700 tabular-nums">{formatRupiah(data.severance.compensation_amount)}</span>
            </div>
          )}
        </div>
      )}

      <div className="rounded-xl border border-border bg-card p-5">
        <h3 className="text-sm font-medium text-foreground">Checklist ({o.tasks_done} dari {o.tasks_total})</h3>
        <ul className="mt-3 divide-y divide-border">
          {tasks.map((t) => (
            <li key={t.id} className="flex items-center gap-3 py-2.5">
              <Checkbox id={t.id} checked={t.done} disabled={!canManage || !running} onCheckedChange={(v) => toggle(t.id, v === true)} />
              <Label htmlFor={t.id} className={`text-sm font-normal ${t.done ? "text-muted-foreground line-through" : "text-foreground"}`}>{t.title}</Label>
            </li>
          ))}
        </ul>
      </div>

      <Dialog open={dialog !== null} onOpenChange={(open) => !open && setDialog(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{dialog === "complete" ? "Selesaikan offboarding?" : "Batalkan offboarding?"}</DialogTitle>
            <DialogDescription>
              {dialog === "complete"
                ? "Karyawan dan akun loginnya dinonaktifkan, kontrak berjalan diakhiri di hari kerja terakhir, dan pengajuan yang menunggu dibatalkan. Pastikan gaji terakhir sudah dihitung. Tindakan ini tidak dapat dibatalkan."
                : "Proses dihentikan dan karyawan tetap aktif."}
            </DialogDescription>
          </DialogHeader>
          {dialog === "cancel" && (
            <div className="space-y-2">
              <label htmlFor="off-reason" className="text-sm font-medium text-foreground">Alasan pembatalan</label>
              <Textarea id="off-reason" maxLength={MAX_REASON} value={reason} onChange={(e) => setReason(e.target.value)} />
              <p className="text-sm text-muted-foreground">{reasonHint(reason)}</p>
            </div>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={() => setDialog(null)}>Kembali</Button>
            <Button disabled={busy || (dialog === "cancel" && reason.trim().length < MIN_REASON)} onClick={() => dialog && act(dialog)} className={dialog === "cancel" ? "bg-destructive hover:bg-destructive/90 text-white" : "bg-primary hover:bg-primary/90 text-primary-foreground"}>
              {dialog === "complete" ? "Selesaikan" : "Batalkan"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <CustomValuesCard entity="offboarding" recordId={id} />
    </div>
  );
}
